// Package ecpaywebhook_service 處理 ECPay 的伺服器端通知（Webhook）：充值付款結果、充值 ATM 取號結果、
// 購買訂單付款結果與購買訂單 ATM 取號結果。
//
// 這些端點沒有 JWT 保護，呼叫方身分完全靠 ECPay 的 CheckMacValue 簽章驗證。任何寫入之前依序確認：
//  1. conf.IsEnabled()：HashKey/HashIV 未注入時一律拒絕（空金鑰任何人都能自算出合法簽章）。
//  2. CheckMacValue 驗章通過。
//  3. 通知的 MerchantID 與本服務設定相同。
//  4. 交易號對應到本服務建立的入金記錄或付款嘗試。
//
// 付款成功（RtnCode=1）的通知只是付款的線索：本服務另以綠界「查詢訂單」確認已付款
// （回應驗章通過、商店代號與交易號相符、TradeStatus=1），查詢失敗或未確認時回 0| 讓綠界重送。
// 一律只採用查詢確認的金額：
//   - 充值（信用卡或 ATM）：入帳數量依實付金額與建立時固定的匯率換算，不超過建立時鎖定的數量（見 fiatdeposit_service.Settler）。
//
// 充值的 ATM 取號結果只寫入銀行代碼、虛擬帳號、繳費期限並延長付款期限，不改狀態、不碰錢包（見 HandleDepositPaymentInfo）。
//   - 購買訂單：v1.0.0 起訂單建立即待放行，付款確認不再改變訂單狀態與實付金額，
//     確認付款的通知一律記一筆逾期付款異常（late_payment）供人工處理。
package ecpaywebhook_service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	// rtnCodeSuccess 付款結果通知的成功回傳碼，其餘一律視為付款未成功。
	rtnCodeSuccess = "1"
	// rtnCodeATMIssued ATM 取號結果通知的取號成功回傳碼。
	rtnCodeATMIssued = "2"
	// simulatePaidFlag 綠界後台模擬付款通知的 SimulatePaid 值。
	simulatePaidFlag = "1"
)

// taipei 綠界日期欄位使用台灣時間（UTC+8，無日光節約）。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

var errNotConfirmed = errors.New("payment not confirmed by gateway")

// 充值 ATM 取號結果的格式：銀行代碼 3 位數字、虛擬帳號 1-16 位數字、通知金額為整數元。
var (
	bankCodePattern       = regexp.MustCompile(`^[0-9]{3}$`)
	virtualAccountPattern = regexp.MustCompile(`^[0-9]{1,16}$`)
	tradeAmtPattern       = regexp.MustCompile(`^[0-9]{1,12}$`)
)

// ECPayWebhookService 處理 ECPay 通知。
//
// 回傳的 ok/message 直接對應 ECPay 通知協定的回應內容（"1|OK" / "0|<message>"）：
// ok=true 代表本次通知已處理完畢、ECPay 不需再重送；ok=false 代表未被接受，ECPay 會依其重送機制再送一次。
type ECPayWebhookService interface {
	// HandleNotify 處理充值的付款結果通知：確認付款後依實付金額入帳（或不入帳並記異常）；付款未成功只記錄通知時間。
	HandleNotify(ctx context.Context, params map[string]string) (ok bool, message string)
	// HandleDepositPaymentInfo 處理充值的 ATM 取號結果通知：格式與金額相符時只寫入一次取號結果並延長付款期限，
	// 不改狀態、不碰錢包；不符或已寫入過一律回 1|OK 不寫入。
	HandleDepositPaymentInfo(ctx context.Context, params map[string]string) (ok bool, message string)
	// HandleOrderNotify 處理購買訂單的付款結果通知：確認付款後只記付款異常，不改變訂單與付款嘗試。
	HandleOrderNotify(ctx context.Context, params map[string]string) (ok bool, message string)
	// HandleOrderPaymentInfo 處理購買訂單的 ATM 取號結果通知：只記錄虛擬帳號與繳費期限，不改變訂單。
	HandleOrderPaymentInfo(ctx context.Context, params map[string]string) (ok bool, message string)
}

// Params 由 fx 注入。Querier 未提供時依 ECPay 設定建立綠界查詢客戶端。
type Params struct {
	fx.In

	Config      *config.Config
	DB          sqlx.SqlConn
	DepositRepo fiatdepositrepo.FiatDepositRepository
	WalletRepo  walletrepo.WalletRepository
	PaymentRepo orderpaymentrepo.OrderPaymentRepository
	AnomalyRepo paymentanomalyrepo.PaymentAnomalyRepository
	// DepositSettler 充值訂單付款確認後的入帳或不入帳（與逾期共用鎖序與狀態轉換）。
	DepositSettler fiatdeposit_service.Settler
	MQPublisher    mq.Publisher           `optional:"true"`
	Querier        ecpay.TradeInfoQuerier `optional:"true"`
}

type ecpayWebhookService struct {
	cfg            *config.Config
	db             sqlx.SqlConn
	repo           fiatdepositrepo.FiatDepositRepository
	walletRepo     walletrepo.WalletRepository
	paymentRepo    orderpaymentrepo.OrderPaymentRepository
	anomalyRepo    paymentanomalyrepo.PaymentAnomalyRepository
	depositSettler fiatdeposit_service.Settler
	publisher      mq.Publisher
	querier        ecpay.TradeInfoQuerier
	now            func() time.Time
}

func New(p Params) ECPayWebhookService {
	querier := p.Querier
	if querier == nil && p.Config.ECPay.IsEnabled() {
		client, err := ecpay.NewClient(ecpay.ClientConfig{
			BaseURL:    p.Config.ECPay.BaseURL,
			MerchantID: p.Config.ECPay.MerchantID,
			HashKey:    p.Config.ECPay.HashKey,
			HashIV:     p.Config.ECPay.HashIV,
		}, nil)
		if err != nil {
			logx.Errorf("[ecpay-webhook] gateway query client unavailable: %v", err)
		} else {
			querier = client
		}
	}
	return &ecpayWebhookService{
		cfg:            p.Config,
		db:             p.DB,
		repo:           p.DepositRepo,
		walletRepo:     p.WalletRepo,
		paymentRepo:    p.PaymentRepo,
		anomalyRepo:    p.AnomalyRepo,
		depositSettler: p.DepositSettler,
		publisher:      p.MQPublisher,
		querier:        querier,
		now:            time.Now,
	}
}

// authenticate 依序檢查 ECPay 已設定、簽章與商店代號；任一不符回 ok=false 與 ECPay 回應訊息。
func (s *ecpayWebhookService) authenticate(ctx context.Context, tag string, params map[string]string) (bool, string) {
	conf := s.cfg.ECPay
	if !conf.IsEnabled() {
		logx.WithContext(ctx).Errorf("[%s] rejected: ECPay not configured", tag)
		return false, "ECPay not configured"
	}
	if !ecpay.VerifyCheckMacValue(params, conf.HashKey, conf.HashIV) {
		// 只記錄交易號，不把整包 params 寫進日誌（含簽章與付款資訊）。
		logx.WithContext(ctx).Errorf("[%s] CheckMacValue mismatch: tradeNo=%s", tag, params["MerchantTradeNo"])
		return false, "signature mismatch"
	}
	if params["MerchantID"] != conf.MerchantID {
		logx.WithContext(ctx).Errorf("[%s] MerchantID mismatch: tradeNo=%s", tag, params["MerchantTradeNo"])
		return false, "merchant mismatch"
	}
	return true, ""
}

// simulatedPaymentRejected 綠界後台的模擬付款通知且不接受模擬付款。
func (s *ecpayWebhookService) simulatedPaymentRejected(params map[string]string) bool {
	return params["SimulatePaid"] == simulatePaidFlag && !s.cfg.AcceptsSimulatedPayment()
}

// confirmPaid 以綠界查詢訂單確認交易已付款：回應驗章通過、商店代號與交易號相符、TradeStatus=1，
// 有綠界交易編號，且通知帶有綠界交易編號時兩者相同。
func (s *ecpayWebhookService) confirmPaid(ctx context.Context, merchantTradeNo, notifiedTradeNo string) (*ecpay.TradeInfo, error) {
	if s.querier == nil {
		return nil, errors.New("gateway query client unavailable")
	}
	info, err := s.querier.QueryTradeInfo(ctx, merchantTradeNo)
	if err != nil {
		return nil, err
	}
	switch {
	case info.MerchantID != s.cfg.ECPay.MerchantID,
		info.MerchantTradeNo != merchantTradeNo,
		info.TradeStatus != ecpay.TradeStatusPaid,
		info.TradeNo == "",
		notifiedTradeNo != "" && info.TradeNo != notifiedTradeNo:
		return nil, errNotConfirmed
	}
	return info, nil
}

func (s *ecpayWebhookService) HandleNotify(ctx context.Context, params map[string]string) (bool, string) {
	const tag = "ecpay-webhook"
	if ok, msg := s.authenticate(ctx, tag, params); !ok {
		return false, msg
	}

	tradeNo := params["MerchantTradeNo"]
	deposit, err := s.repo.FindByMerchantTradeNo(ctx, tradeNo)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			logx.WithContext(ctx).Errorf("[%s] deposit not found: %s", tag, tradeNo)
			return false, "deposit not found"
		}
		logx.WithContext(ctx).Errorf("[%s] FindByMerchantTradeNo %s: %v", tag, tradeNo, err)
		return false, "internal error"
	}

	// 付款未成功：不結案，只記錄通知時間後回 1|OK；鎖定留到逾期移除，之後同一訂單付款成功仍可入帳。
	if params["RtnCode"] != rtnCodeSuccess {
		if err := s.repo.MarkNotified(ctx, deposit.ID); err != nil {
			logx.WithContext(ctx).Errorf("[%s] MarkNotified deposit %d: %v", tag, deposit.ID, err)
		}
		return true, "OK"
	}
	if s.simulatedPaymentRejected(params) {
		logx.WithContext(ctx).Infof("[%s] simulated payment ignored: tradeNo=%s", tag, tradeNo)
		return true, "OK"
	}

	// 查詢綠界在交易外進行，不在持有錢包列鎖時等待外部回應。
	info, err := s.confirmPaid(ctx, tradeNo, params["TradeNo"])
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] payment not confirmed: tradeNo=%s: %v", tag, tradeNo, err)
		return false, "payment not confirmed"
	}

	outcome, err := s.depositSettler.SettleConfirmedPayment(ctx, deposit, info)
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] settle deposit %d: %v", tag, deposit.ID, err)
		return false, "internal error"
	}
	switch outcome {
	case fiatdeposit_service.OutcomeCredited:
		logx.WithContext(ctx).Infof("[%s] deposit credited: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
		appevent.WalletChangedWithPush(s.publisher, deposit.UserID, fiatdeposit_service.CreditCurrency, "充值已入帳", "充值已完成")
	case fiatdeposit_service.OutcomeRejected:
		logx.WithContext(ctx).Errorf("[%s] deposit not credited, anomaly recorded: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
	case fiatdeposit_service.OutcomeLatePayment:
		logx.WithContext(ctx).Errorf("[%s] late deposit payment recorded: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
	}
	return true, "OK"
}

func (s *ecpayWebhookService) HandleDepositPaymentInfo(ctx context.Context, params map[string]string) (bool, string) {
	const tag = "ecpay-deposit-payment-info"
	if ok, msg := s.authenticate(ctx, tag, params); !ok {
		return false, msg
	}
	tradeNo := params["MerchantTradeNo"]
	deposit, err := s.repo.FindByMerchantTradeNo(ctx, tradeNo)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			logx.WithContext(ctx).Errorf("[%s] deposit not found: tradeNo=%s", tag, tradeNo)
			return false, "deposit not found"
		}
		logx.WithContext(ctx).Errorf("[%s] find deposit tradeNo=%s: %v", tag, tradeNo, err)
		return false, "internal error"
	}
	// 以下日誌只記充值訂單 ID 與交易號，不記銀行代碼、虛擬帳號、簽章或整包通知。
	if params["RtnCode"] != rtnCodeATMIssued || deposit.PaymentMethod != entity.FiatDepositMethodATM {
		logx.WithContext(ctx).Infof("[%s] ignored: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
		return true, "OK"
	}
	bankCode, account := params["BankCode"], params["vAccount"]
	expireAt := parseExpireDate(params["ExpireDate"])
	if !bankCodePattern.MatchString(bankCode) || !virtualAccountPattern.MatchString(account) || expireAt == nil {
		logx.WithContext(ctx).Errorf("[%s] invalid payment info format, not recorded: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
		return true, "OK"
	}
	if !tradeAmtEquals(params["TradeAmt"], deposit.Amount) {
		logx.WithContext(ctx).Errorf("[%s] trade amount mismatch, not recorded: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
		return true, "OK"
	}
	n, err := s.repo.RecordATMInfo(ctx, deposit.ID, bankCode, account, *expireAt)
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] record payment info: id=%d tradeNo=%s: %v", tag, deposit.ID, tradeNo, err)
		return false, "internal error"
	}
	if n == 0 {
		logx.WithContext(ctx).Infof("[%s] not recorded (already recorded or no longer pending): id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
		return true, "OK"
	}
	logx.WithContext(ctx).Infof("[%s] payment info recorded: id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
	return true, "OK"
}

// tradeAmtEquals 通知的 TradeAmt（整數元）是否等於充值訂單金額；缺漏或格式不合一律視為不符。
func tradeAmtEquals(notified, orderAmount string) bool {
	if !tradeAmtPattern.MatchString(notified) {
		return false
	}
	want, err := decimal.NewFromString(orderAmount)
	if err != nil {
		return false
	}
	return decimal.RequireFromString(notified).Equal(want)
}

// findOrderPayment 依通知的交易號查付款嘗試；查不到或查詢失敗回 ok=false。
func (s *ecpayWebhookService) findOrderPayment(ctx context.Context, tag string, params map[string]string) (*entity.OrderPayment, bool, string) {
	tradeNo := params["MerchantTradeNo"]
	p, err := s.paymentRepo.FindByMerchantTradeNo(ctx, tradeNo)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			logx.WithContext(ctx).Errorf("[%s] payment not found: tradeNo=%s", tag, tradeNo)
			return nil, false, "payment not found"
		}
		logx.WithContext(ctx).Errorf("[%s] find payment tradeNo=%s: %v", tag, tradeNo, err)
		return nil, false, "internal error"
	}
	return p, true, ""
}

func (s *ecpayWebhookService) HandleOrderNotify(ctx context.Context, params map[string]string) (bool, string) {
	const tag = "ecpay-order-notify"
	if ok, msg := s.authenticate(ctx, tag, params); !ok {
		return false, msg
	}
	payment, ok, msg := s.findOrderPayment(ctx, tag, params)
	if !ok {
		return false, msg
	}

	if params["RtnCode"] != rtnCodeSuccess {
		logx.WithContext(ctx).Infof("[%s] payment not successful: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}
	if s.simulatedPaymentRejected(params) {
		logx.WithContext(ctx).Infof("[%s] simulated payment ignored: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}

	// 查詢綠界在交易外進行，只把綠界確認的付款記為異常。
	info, err := s.confirmPaid(ctx, payment.MerchantTradeNo, params["TradeNo"])
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] payment not confirmed: order=%d tradeNo=%s: %v", tag, payment.OrderID, payment.MerchantTradeNo, err)
		return false, "payment not confirmed"
	}

	// 訂單建立即待放行，付款確認不改變訂單狀態、實付金額與付款嘗試；
	// 本版之前已由同一綠界交易轉為已付款的付款嘗試視為已處理，其餘一律記逾期付款異常（重送不重複）。
	recorded := false
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		locked, err := s.paymentRepo.FindByIDForUpdateInTx(ctx, session, payment.ID)
		if err != nil {
			return err
		}
		if locked.Status == entity.OrderPaymentStatusPaid && locked.GatewayTradeNo != nil && *locked.GatewayTradeNo == info.TradeNo {
			return nil
		}
		recorded = true
		return s.recordAnomaly(ctx, session, locked, info, entity.PaymentAnomalyLatePayment)
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] record payment anomaly: order=%d tradeNo=%s: %v", tag, payment.OrderID, payment.MerchantTradeNo, err)
		return false, "internal error"
	}
	if recorded {
		logx.WithContext(ctx).Errorf("[%s] payment recorded as anomaly, order unchanged: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		appevent.BackendChanged(s.publisher, pkgws.EventPaymentAnomalyChanged)
	}
	return true, "OK"
}

func (s *ecpayWebhookService) recordAnomaly(ctx context.Context, session sqlx.Session, p *entity.OrderPayment, info *ecpay.TradeInfo, kind string) error {
	orderID := p.OrderID
	_, err := s.anomalyRepo.Create(ctx, session, &entity.PaymentAnomaly{
		OrderID:         &orderID,
		MerchantTradeNo: p.MerchantTradeNo,
		GatewayTradeNo:  info.TradeNo,
		Type:            kind,
		Amount:          info.TradeAmt,
	})
	return err
}

func (s *ecpayWebhookService) HandleOrderPaymentInfo(ctx context.Context, params map[string]string) (bool, string) {
	const tag = "ecpay-order-payment-info"
	if ok, msg := s.authenticate(ctx, tag, params); !ok {
		return false, msg
	}
	payment, ok, msg := s.findOrderPayment(ctx, tag, params)
	if !ok {
		return false, msg
	}
	if params["RtnCode"] != rtnCodeATMIssued || payment.Method != entity.OrderPaymentMethodATM {
		logx.WithContext(ctx).Infof("[%s] ignored: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}
	bankCode, account := params["BankCode"], params["vAccount"]
	if bankCode == "" || account == "" {
		logx.WithContext(ctx).Errorf("[%s] missing account fields: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}
	expireAt := parseExpireDate(params["ExpireDate"])
	if _, err := s.paymentRepo.UpdateATMInfo(ctx, payment.ID, bankCode, account, expireAt); err != nil {
		logx.WithContext(ctx).Errorf("[%s] update ATM info: order=%d tradeNo=%s: %v", tag, payment.OrderID, payment.MerchantTradeNo, err)
		return false, "internal error"
	}
	return true, "OK"
}

// parseExpireDate 解析 ATM 繳費期限（台灣時間）。只有日期（yyyy/MM/dd）時為當日 23:59:59；無法解析時回 nil。
func parseExpireDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	if t, err := time.ParseInLocation("2006/01/02 15:04:05", value, taipei); err == nil {
		return &t
	}
	if d, err := time.ParseInLocation("2006/01/02", value, taipei); err == nil {
		t := d.Add(24*time.Hour - time.Second)
		return &t
	}
	return nil
}
