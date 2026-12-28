package fiatdeposit_service

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	expiryInterval = 60 * time.Second
	// expiryBatch 每輪最多處理的逾期充值訂單數。
	expiryBatch = 100
	// CallbackGrace 逾期後綠界查詢為已付款時，等待付款通知的寬限時間；超過仍未收到通知即記異常交人工。
	CallbackGrace = 10 * time.Minute
)

// 綠界查詢訂單 TradeStatus 中代表未付款的值：0 訂單成立未付款；10200095 交易未成立（消費者未完成付款）；
// 10200047 查無交易（從未開啟付款頁，綠界沒有這筆訂單）；逾期後付款頁不再開放。
// 付款失敗的訂單回傳各銀行的失敗代碼（例如 10100058），無法列舉，見 isUnpaid。
var unpaidTradeStatuses = map[string]bool{"0": true, "10200095": true, "10200047": true}

// isUnpaid 綠界確認未付款，或已收到付款失敗通知且查詢結果仍不是已付款；其餘未知值保持原狀，不逾期。
func isUnpaid(d *entity.FiatDeposit, tradeStatus string) bool {
	return unpaidTradeStatuses[tradeStatus] || (d.NotifiedAt != nil && tradeStatus != "" && tradeStatus != ecpay.TradeStatusPaid)
}

// ExpiryRunnerParams 由 fx 注入。Querier 未提供時依 ECPay 設定建立綠界查詢客戶端。
type ExpiryRunnerParams struct {
	fx.In

	Config      *config.Config
	DB          sqlx.SqlConn
	Repo        fiatdepositrepo.FiatDepositRepository
	Settler     Settler
	AnomalyRepo paymentanomalyrepo.PaymentAnomalyRepository
	Querier     ecpay.TradeInfoQuerier `optional:"true"`
	Publisher   mq.Publisher
}

// ExpiryRunner 每 60 秒處理已逾付款期限的 pending 充值訂單：
//   - 先在交易外向綠界查詢；查詢錯誤、回應不符或狀態不明時保持原狀，下輪再查。
//   - 綠界確認未付款或查無交易：轉為 expired 並移除鎖定（可用不變）。
//   - 綠界為已付款：不逾期，等待付款通知入帳；逾期超過寬限時間仍未收到通知時記 callback_missing 異常，
//     不入帳也不移除鎖定，交人工處理。
//
// 本 runner 永不依查詢結果入帳。
type ExpiryRunner struct {
	cfg       *config.Config
	db        sqlx.SqlConn
	repo      fiatdepositrepo.FiatDepositRepository
	settler   Settler
	anomalies paymentanomalyrepo.PaymentAnomalyRepository
	querier   ecpay.TradeInfoQuerier
	publisher mq.Publisher
}

func NewExpiryRunner(p ExpiryRunnerParams) *ExpiryRunner {
	querier := p.Querier
	if querier == nil && p.Config.ECPay.IsEnabled() {
		client, err := ecpay.NewClient(ecpay.ClientConfig{
			BaseURL:    p.Config.ECPay.BaseURL,
			MerchantID: p.Config.ECPay.MerchantID,
			HashKey:    p.Config.ECPay.HashKey,
			HashIV:     p.Config.ECPay.HashIV,
		}, nil)
		if err != nil {
			logx.Errorf("[fiat-deposit-expiry] gateway query client unavailable: %v", err)
		} else {
			querier = client
		}
	}
	return &ExpiryRunner{cfg: p.Config, db: p.DB, repo: p.Repo, settler: p.Settler, anomalies: p.AnomalyRepo, querier: querier, publisher: p.Publisher}
}

func (r *ExpiryRunner) Name() string { return "fiat-deposit-expiry" }

func (r *ExpiryRunner) Run(ctx context.Context) {
	ticker := time.NewTicker(expiryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.RunOnce(ctx)
		}
	}
}

// RunOnce 處理一輪逾期的 pending 充值訂單；單筆失敗不影響其他訂單。
func (r *ExpiryRunner) RunOnce(ctx context.Context) {
	if r.querier == nil {
		return
	}
	rows, err := r.repo.ListExpiredPending(ctx, CallbackGrace, expiryBatch)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] list expired: %v", err)
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		r.processOne(ctx, row)
	}
}

func (r *ExpiryRunner) processOne(ctx context.Context, row *fiatdepositrepo.ExpiredDeposit) {
	d := &row.FiatDeposit
	info, err := r.querier.QueryTradeInfo(ctx, d.MerchantTradeNo)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] query tradeNo=%s: %v", d.MerchantTradeNo, err)
		return
	}
	if info.MerchantID != r.cfg.ECPay.MerchantID || info.MerchantTradeNo != d.MerchantTradeNo {
		logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] query response mismatch: tradeNo=%s", d.MerchantTradeNo)
		return
	}

	switch {
	case info.TradeStatus == ecpay.TradeStatusPaid:
		if !row.PastGrace {
			return
		}
		inserted, err := r.anomalies.Create(ctx, r.db, &entity.PaymentAnomaly{
			MerchantTradeNo: d.MerchantTradeNo,
			GatewayTradeNo:  info.TradeNo,
			Type:            entity.PaymentAnomalyCallbackMissing,
			Amount:          info.TradeAmt,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] record callback missing: tradeNo=%s: %v", d.MerchantTradeNo, err)
			return
		}
		// 同一筆異常每輪都會重新寫入並被忽略，只在首次新增時通知。
		if inserted {
			appevent.BackendChanged(r.publisher, pkgws.EventPaymentAnomalyChanged)
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] paid but no callback: tradeNo=%s", d.MerchantTradeNo)
	case isUnpaid(d, info.TradeStatus):
		expired, err := r.settler.ExpireUnpaid(ctx, d)
		if err != nil {
			logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] expire tradeNo=%s: %v", d.MerchantTradeNo, err)
			return
		}
		if expired {
			logx.WithContext(ctx).Infof("[fiat-deposit-expiry] expired: id=%d tradeNo=%s", d.ID, d.MerchantTradeNo)
		}
	default:
		logx.WithContext(ctx).Errorf("[fiat-deposit-expiry] unknown trade status %q: tradeNo=%s", info.TradeStatus, d.MerchantTradeNo)
	}
}
