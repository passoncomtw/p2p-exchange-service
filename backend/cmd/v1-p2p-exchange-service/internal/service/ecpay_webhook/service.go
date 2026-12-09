// Package ecpaywebhook_service 處理 ECPay 的伺服器端通知（Webhook）：法幣入金付款結果、
// 購買訂單付款結果與 ATM 取號結果。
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
//   - 法幣入金：必須與入金記錄的金額完全相同；不符時不入帳，記一筆金額不符異常供人工處理。
//   - 購買訂單：實付金額寫入訂單，少付與多付都轉為已付款（放行數量依實付金額換算，不超過訂單數量）；
//     多付另記金額不符異常供人工處理。實付金額不為正或換算放行數量為 0 時不轉狀態，記金額不符異常，訂單照常逾時。
package ecpaywebhook_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/orderallocation"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/mq"
)

const (
	// ledgerTypeFiatDeposit TWD 入金的帳本類型（與 legacy 相同）。
	ledgerTypeFiatDeposit = "fiat_deposit"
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

// ECPayWebhookService 處理 ECPay 通知。
//
// 回傳的 ok/message 直接對應 ECPay 通知協定的回應內容（"1|OK" / "0|<message>"）：
// ok=true 代表本次通知已處理完畢、ECPay 不需再重送；ok=false 代表未被接受，ECPay 會依其重送機制再送一次。
type ECPayWebhookService interface {
	// HandleNotify 處理法幣入金的付款結果通知：確認付款且金額相符後，入金記錄由 pending 轉為 paid 並入帳。
	HandleNotify(ctx context.Context, params map[string]string) (ok bool, message string)
	// HandleOrderNotify 處理購買訂單的付款結果通知：確認付款後記錄實付金額，訂單由 matched 轉為 paid。
	HandleOrderNotify(ctx context.Context, params map[string]string) (ok bool, message string)
	// HandleOrderPaymentInfo 處理購買訂單的 ATM 取號結果通知：只記錄虛擬帳號與繳費期限，不改變訂單。
	HandleOrderPaymentInfo(ctx context.Context, params map[string]string) (ok bool, message string)
}

// Params 由 fx 注入。Querier 未提供時依 ECPay 設定建立綠界查詢客戶端。
type Params struct {
	fx.In

	Config        *config.Config
	DB            sqlx.SqlConn
	DepositRepo   fiatdepositrepo.FiatDepositRepository
	WalletRepo    walletrepo.WalletRepository
	OrderRepo     orderrepo.OrderRepository
	PaymentRepo   orderpaymentrepo.OrderPaymentRepository
	AnomalyRepo   paymentanomalyrepo.PaymentAnomalyRepository
	StatusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	// SettingRepo 付款確認的交易內讀取放行逾時分鐘數，寫入訂單的放行期限。
	SettingRepo systemsettingrepo.SystemSettingRepository
	MQPublisher mq.Publisher           `optional:"true"`
	Querier     ecpay.TradeInfoQuerier `optional:"true"`
}

type ecpayWebhookService struct {
	cfg           *config.Config
	db            sqlx.SqlConn
	repo          fiatdepositrepo.FiatDepositRepository
	walletRepo    walletrepo.WalletRepository
	orderRepo     orderrepo.OrderRepository
	paymentRepo   orderpaymentrepo.OrderPaymentRepository
	anomalyRepo   paymentanomalyrepo.PaymentAnomalyRepository
	statusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	settingRepo   systemsettingrepo.SystemSettingRepository
	publisher     mq.Publisher
	querier       ecpay.TradeInfoQuerier
	now           func() time.Time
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
		cfg:           p.Config,
		db:            p.DB,
		repo:          p.DepositRepo,
		walletRepo:    p.WalletRepo,
		orderRepo:     p.OrderRepo,
		paymentRepo:   p.PaymentRepo,
		anomalyRepo:   p.AnomalyRepo,
		statusLogRepo: p.StatusLogRepo,
		settingRepo:   p.SettingRepo,
		publisher:     p.MQPublisher,
		querier:       querier,
		now:           time.Now,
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

	// 付款失敗：標記 failed 後仍回 1|OK，避免 ECPay 對一筆已成定局的失敗通知無限重送。
	// UpdateFailed 自帶 WHERE status='pending'，已入帳的記錄不會被改成 failed。
	if params["RtnCode"] != rtnCodeSuccess {
		if err := s.repo.UpdateFailed(ctx, deposit.ID); err != nil {
			logx.WithContext(ctx).Errorf("[%s] UpdateFailed deposit %d: %v", tag, deposit.ID, err)
		}
		return true, "OK"
	}
	if s.simulatedPaymentRejected(params) {
		logx.WithContext(ctx).Infof("[%s] simulated payment ignored: tradeNo=%s", tag, tradeNo)
		return true, "OK"
	}

	info, err := s.confirmPaid(ctx, tradeNo, params["TradeNo"])
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] payment not confirmed: tradeNo=%s: %v", tag, tradeNo, err)
		return false, "payment not confirmed"
	}

	expected, err := decimal.NewFromString(deposit.Amount)
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] deposit %d amount unreadable", tag, deposit.ID)
		return false, "internal error"
	}
	if !expected.Equal(decimal.NewFromInt(info.TradeAmt)) {
		if err := s.anomalyRepo.Create(ctx, s.db, &entity.PaymentAnomaly{
			MerchantTradeNo: tradeNo,
			GatewayTradeNo:  info.TradeNo,
			Type:            entity.PaymentAnomalyAmountMismatch,
			Amount:          info.TradeAmt,
		}); err != nil {
			logx.WithContext(ctx).Errorf("[%s] record amount mismatch: tradeNo=%s: %v", tag, tradeNo, err)
			return false, "internal error"
		}
		logx.WithContext(ctx).Errorf("[%s] amount mismatch recorded: tradeNo=%s", tag, tradeNo)
		return true, "OK"
	}

	// 入帳金額取自 DB 記錄（已確認與綠界查詢金額相同）。
	if err := s.confirmAndCredit(ctx, deposit.ID, deposit.UserID, deposit.Currency, deposit.Amount,
		info.TradeNo, info.PaymentType, s.now()); err != nil {
		logx.WithContext(ctx).Errorf("[%s] confirm+credit deposit %d: %v", tag, deposit.ID, err)
		return false, "internal error"
	}

	logx.WithContext(ctx).Infof("[%s] paid deposit id=%d tradeNo=%s", tag, deposit.ID, tradeNo)
	return true, "OK"
}

// confirmAndCredit 在同一個交易內完成 pending → paid 的狀態轉換與入帳。
//
// 條件式 UPDATE（WHERE status='pending'）的 RowsAffected 是唯一的入帳依據：
// ECPay 在收到 1|OK 前會重送通知，兩個幾乎同時抵達的通知只有一個能讓 affected=1，
// 另一個直接冪等結束，不會重複入帳；狀態轉換與入帳同屬一個交易。
func (s *ecpayWebhookService) confirmAndCredit(
	ctx context.Context,
	depositID, userID int64,
	currency, amount string,
	ecpayOrderNo, paymentType string,
	paidAt time.Time,
) error {
	return s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		affected, err := s.repo.ConfirmPaidInTx(ctx, session, depositID, ecpayOrderNo, paymentType, paidAt)
		if err != nil {
			return err
		}
		if affected == 0 {
			// 已被其他通知處理過，冪等結束，絕對不能再入帳一次。
			return nil
		}
		return s.walletRepo.DepositWithLedgerTypeInTx(ctx, session, userID, currency, amount, ledgerTypeFiatDeposit, "")
	})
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

// orderNotifyOutcome 訂單付款通知在交易內的處理結果。
type orderNotifyOutcome int

const (
	outcomeAlreadyPaid orderNotifyOutcome = iota
	outcomeMarkedPaid
	outcomeLatePayment
	outcomeUnreleasableAmount
)

func (s *ecpayWebhookService) HandleOrderNotify(ctx context.Context, params map[string]string) (bool, string) {
	const tag = "ecpay-order-notify"
	if ok, msg := s.authenticate(ctx, tag, params); !ok {
		return false, msg
	}
	payment, ok, msg := s.findOrderPayment(ctx, tag, params)
	if !ok {
		return false, msg
	}

	// 付款未成功：不取消訂單、不釋放數量，訂單照常等待付款或逾時。
	if params["RtnCode"] != rtnCodeSuccess {
		logx.WithContext(ctx).Infof("[%s] payment not successful: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}
	if s.simulatedPaymentRejected(params) {
		logx.WithContext(ctx).Infof("[%s] simulated payment ignored: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
		return true, "OK"
	}

	// 查詢綠界在交易外進行，不在持有訂單列鎖時等待外部回應。
	info, err := s.confirmPaid(ctx, payment.MerchantTradeNo, params["TradeNo"])
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] payment not confirmed: order=%d tradeNo=%s: %v", tag, payment.OrderID, payment.MerchantTradeNo, err)
		return false, "payment not confirmed"
	}

	var (
		outcome orderNotifyOutcome
		order   *entity.Order
	)
	now := s.now()
	// 鎖序：訂單列 → 付款嘗試列（與建立付款嘗試相同）。訂單逾時與取消以條件式 UPDATE 鎖同一訂單列，
	// 因此付款確認、逾時、取消只有一個能讓訂單離開 matched。
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		order, err = s.orderRepo.FindByIDForUpdateInTx(ctx, session, payment.OrderID)
		if err != nil {
			return err
		}
		locked, err := s.paymentRepo.FindByIDForUpdateInTx(ctx, session, payment.ID)
		if err != nil {
			return err
		}

		if locked.Status == entity.OrderPaymentStatusPaid {
			if locked.GatewayTradeNo != nil && *locked.GatewayTradeNo == info.TradeNo {
				outcome = outcomeAlreadyPaid
				return nil
			}
			outcome = outcomeLatePayment
			return s.recordAnomaly(ctx, session, locked, info, entity.PaymentAnomalyLatePayment)
		}
		if order.Status != "matched" {
			outcome = outcomeLatePayment
			return s.recordAnomaly(ctx, session, locked, info, entity.PaymentAnomalyLatePayment)
		}

		// 實付金額只取綠界查詢確認的金額。換算放行數量為 0（含金額不為正）時不轉狀態，訂單照常逾時。
		paidAmount := decimal.NullDecimal{Decimal: decimal.NewFromInt(info.TradeAmt), Valid: true}
		if !orderallocation.ReleasableAmountFor(order.CryptoAmount, order.Price, paidAmount).IsPositive() {
			outcome = outcomeUnreleasableAmount
			return s.recordAnomaly(ctx, session, locked, info, entity.PaymentAnomalyAmountMismatch)
		}
		if info.TradeAmt > locked.Amount {
			// 多付：照常轉為已付款（放行數量以訂單數量為上限），超出部分記異常供人工處理。
			if err := s.recordAnomaly(ctx, session, locked, info, entity.PaymentAnomalyAmountMismatch); err != nil {
				return err
			}
		}

		// 放行期限取自交易內讀到的系統設定；讀不到時整筆回滾，回 0| 讓綠界重送。
		settings, err := s.settingRepo.GetInTx(ctx, session)
		if err != nil {
			return err
		}
		n, err := s.orderRepo.UpdateStatusInTx(ctx, session, order.ID, "matched", "paid", map[string]interface{}{
			"paid_at":          now,
			"paid_amount":      paidAmount,
			"release_deadline": order_service.ReleaseDeadlineFor(now, settings),
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("order %d not in matched status while locked", order.ID)
		}
		n, err = s.paymentRepo.MarkPaidInTx(ctx, session, locked.ID, info.TradeNo, now)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("payment %d could not be marked paid", locked.ID)
		}
		if _, err := s.paymentRepo.VoidPendingInTx(ctx, session, order.ID, locked.ID); err != nil {
			return err
		}
		fromStatus := "matched"
		remark := paidRemark(info.TradeAmt, locked.Amount)
		if err := s.statusLogRepo.AppendInTx(ctx, session, &orderstatuslogrepo.OrderStatusLog{
			OrderID:      order.ID,
			FromStatus:   &fromStatus,
			ToStatus:     "paid",
			OperatorType: "system",
			Remark:       &remark,
		}); err != nil {
			return err
		}
		outcome = outcomeMarkedPaid
		return nil
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("[%s] confirm payment: order=%d tradeNo=%s: %v", tag, payment.OrderID, payment.MerchantTradeNo, err)
		return false, "internal error"
	}

	switch outcome {
	case outcomeMarkedPaid:
		logx.WithContext(ctx).Infof("[%s] order paid: order=%d tradeNo=%s", tag, order.ID, payment.MerchantTradeNo)
		order_service.PublishOrderStatusChanged(s.publisher, order, "paid")
	case outcomeLatePayment:
		logx.WithContext(ctx).Errorf("[%s] late payment recorded: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
	case outcomeUnreleasableAmount:
		logx.WithContext(ctx).Errorf("[%s] amount mismatch recorded, order unchanged: order=%d tradeNo=%s", tag, payment.OrderID, payment.MerchantTradeNo)
	}
	return true, "OK"
}

// paidRemark 付款確認的狀態紀錄備註：金額相符為 "ecpay"；少付與多付註明實付與應付金額。
func paidRemark(paid, due int64) string {
	switch {
	case paid < due:
		return fmt.Sprintf("ecpay 少付：實付 %d 元，應付 %d 元", paid, due)
	case paid > due:
		return fmt.Sprintf("ecpay 多付：實付 %d 元，應付 %d 元", paid, due)
	default:
		return "ecpay"
	}
}

func (s *ecpayWebhookService) recordAnomaly(ctx context.Context, session sqlx.Session, p *entity.OrderPayment, info *ecpay.TradeInfo, kind string) error {
	orderID := p.OrderID
	return s.anomalyRepo.Create(ctx, session, &entity.PaymentAnomaly{
		OrderID:         &orderID,
		MerchantTradeNo: p.MerchantTradeNo,
		GatewayTradeNo:  info.TradeNo,
		Type:            kind,
		Amount:          info.TradeAmt,
	})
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
