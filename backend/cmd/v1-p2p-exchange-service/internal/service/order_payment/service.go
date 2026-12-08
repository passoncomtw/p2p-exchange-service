// Package orderpayment_service 建立與查詢購買訂單的綠界付款嘗試（App 端）。
//
// 只有 payment_channel 為 ecpay 的訂單可建立付款嘗試；訂單轉為已付款只發生在綠界付款通知
// 經驗章與查詢確認之後（見 ecpaywebhook_service），本服務不改變訂單狀態。
package orderpayment_service

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/ecpay"
)

const (
	// OrderNotifyPath 綠界付款結果通知（ReturnURL）的路徑。
	OrderNotifyPath = "/webhook/ecpay/order-notify"
	// OrderPaymentInfoPath 綠界 ATM 取號結果通知（PaymentInfoURL）的路徑。
	OrderPaymentInfoPath = "/webhook/ecpay/order-payment-info"

	// atmExpireDays ATM 虛擬帳號繳費期限（天，綠界允許的最小值）。
	atmExpireDays = 1
	// tradeNoPrefix 訂單付款交易號的前綴（法幣入金為 P）。
	tradeNoPrefix = "O"
	// tradeNoRandomLength 前綴之後的隨機字元數；交易號總長 20（綠界上限）。
	tradeNoRandomLength = 19
	tradeNoAlphabet     = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	paymentTradeDesc = "P2P訂單付款"
	paymentItemName  = "P2P訂單付款"
)

// taipei 綠界 MerchantTradeDate 使用台灣時間（UTC+8，無日光節約）。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

var (
	errInvalidMethod       = apierrors.New(400, "method must be atm or credit")
	errNotECPayOrder       = apierrors.New(400, "this order does not use ECPay payment")
	errOrderNotPayable     = apierrors.New(400, "order is not awaiting payment")
	errPaymentDeadlinePast = apierrors.New(400, "payment deadline has passed")
	errECPayUnavailable    = apierrors.New(503, "ECPay payment is not available")
)

// methodToChoosePayment App 的付款方式對應綠界 ChoosePayment。
var methodToChoosePayment = map[string]string{
	entity.OrderPaymentMethodATM:    ecpay.ChoosePaymentATM,
	entity.OrderPaymentMethodCredit: ecpay.ChoosePaymentCredit,
}

// OrderPaymentService 購買訂單的綠界付款嘗試。非該訂單買方（含賣方）一律視為訂單不存在（404）。
type OrderPaymentService interface {
	// CreatePayment 為 matched、未逾付款時限的 ecpay 訂單建立（或沿用）付款嘗試並回傳綠界表單參數。
	// 已有同方式的 pending 嘗試時回傳原嘗試；換方式時舊嘗試改為 void。
	CreatePayment(ctx context.Context, uid, orderID int64, method string) (*app_interface.OrderPaymentFormResponse, error)
	// GetPayment 回傳訂單最新的付款嘗試。
	GetPayment(ctx context.Context, uid, orderID int64) (*app_interface.OrderPaymentResponse, error)
}

type orderPaymentService struct {
	cfg         *config.Config
	db          sqlx.SqlConn
	orderRepo   orderrepo.OrderRepository
	paymentRepo orderpaymentrepo.OrderPaymentRepository
	now         func() time.Time
}

func New(cfg *config.Config, db sqlx.SqlConn, orderRepo orderrepo.OrderRepository, paymentRepo orderpaymentrepo.OrderPaymentRepository) OrderPaymentService {
	return &orderPaymentService{cfg: cfg, db: db, orderRepo: orderRepo, paymentRepo: paymentRepo, now: time.Now}
}

func (s *orderPaymentService) CreatePayment(ctx context.Context, uid, orderID int64, method string) (*app_interface.OrderPaymentFormResponse, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	choosePayment, ok := methodToChoosePayment[method]
	if !ok {
		return nil, errInvalidMethod
	}
	conf := s.cfg.ECPay
	if !conf.OrderPaymentEnabled() {
		return nil, errECPayUnavailable
	}

	var payment *entity.OrderPayment
	// 鎖序：訂單列（FOR UPDATE）→ 付款嘗試列，與綠界付款通知相同。
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		order, err := s.orderRepo.FindByIDForUpdateInTx(ctx, session, orderID)
		if err != nil {
			if errors.Is(err, sqlx.ErrNotFound) {
				return apierrors.ErrNotFound
			}
			return err
		}
		if order.BuyerID != uid {
			return apierrors.ErrNotFound
		}
		if order.PaymentChannel != entity.PaymentChannelECPay {
			return errNotECPayOrder
		}
		if order.Status != "matched" {
			return errOrderNotPayable
		}
		if !s.now().Before(order.PaymentDeadline) {
			return errPaymentDeadlinePast
		}
		amount := order.TotalAmount
		if !amount.IsPositive() || !amount.IsInteger() {
			return errors.New("order total amount is not a positive whole number")
		}

		pending, err := s.paymentRepo.FindPendingByOrderForUpdateInTx(ctx, session, order.ID)
		switch {
		case err == nil && pending.Method == method:
			payment = pending
			return nil
		case err == nil:
			if _, err := s.paymentRepo.VoidPendingInTx(ctx, session, order.ID, 0); err != nil {
				return err
			}
		case !errors.Is(err, sqlx.ErrNotFound):
			return err
		}

		tradeNo, err := newMerchantTradeNo()
		if err != nil {
			return err
		}
		payment = &entity.OrderPayment{
			OrderID:         order.ID,
			Method:          method,
			MerchantTradeNo: tradeNo,
			Amount:          amount.IntPart(),
		}
		return s.paymentRepo.CreateInTx(ctx, session, payment)
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		logx.WithContext(ctx).Errorf("[order-payment] create payment order=%d: %v", orderID, err)
		return nil, apierrors.ErrInternal
	}

	req := ecpay.CheckoutRequest{
		MerchantID:        conf.MerchantID,
		MerchantTradeNo:   payment.MerchantTradeNo,
		MerchantTradeDate: payment.CreatedAt.In(taipei).Format("2006/01/02 15:04:05"),
		TotalAmount:       payment.Amount,
		TradeDesc:         paymentTradeDesc,
		ItemName:          paymentItemName,
		ReturnURL:         conf.PublicURL(OrderNotifyPath),
		ChoosePayment:     choosePayment,
	}
	if method == entity.OrderPaymentMethodATM {
		req.ExpireDays = atmExpireDays
		req.PaymentInfoURL = conf.PublicURL(OrderPaymentInfoPath)
	}
	return &app_interface.OrderPaymentFormResponse{
		MerchantTradeNo: payment.MerchantTradeNo,
		Method:          payment.Method,
		Status:          payment.Status,
		Amount:          payment.Amount,
		PaymentURL:      conf.BaseURL + "/Cashier/AioCheckOut/V5",
		FormParams:      ecpay.BuildAioCheckOut(req, conf.HashKey, conf.HashIV),
	}, nil
}

func (s *orderPaymentService) GetPayment(ctx context.Context, uid, orderID int64) (*app_interface.OrderPaymentResponse, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	order, err := s.orderRepo.FindByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}
	if order.BuyerID != uid {
		return nil, apierrors.ErrNotFound
	}
	p, err := s.paymentRepo.FindLatestByOrder(ctx, order.ID)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}
	resp := &app_interface.OrderPaymentResponse{
		MerchantTradeNo: p.MerchantTradeNo,
		Method:          p.Method,
		Status:          p.Status,
		Amount:          p.Amount,
		BankCode:        p.BankCode,
		VirtualAccount:  p.VirtualAccount,
		ExpireAt:        formatTime(p.ExpireAt),
		PaidAt:          formatTime(p.PaidAt),
		CreatedAt:       p.CreatedAt.UTC().Format(time.RFC3339),
	}
	return resp, nil
}

func formatTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// newMerchantTradeNo 產生付款交易號：前綴 O 加 19 個以 crypto/rand 均勻抽樣的英數字元（共 20 字元）。
func newMerchantTradeNo() (string, error) {
	out := make([]byte, 0, len(tradeNoPrefix)+tradeNoRandomLength)
	out = append(out, tradeNoPrefix...)
	// 256 不是 36 的倍數：捨棄 >= 252 的位元組，避免取餘數造成的偏差。
	const limit = 256 - 256%len(tradeNoAlphabet)
	buf := make([]byte, 32)
	for len(out) < cap(out) {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= limit || len(out) == cap(out) {
				continue
			}
			out = append(out, tradeNoAlphabet[int(b)%len(tradeNoAlphabet)])
		}
	}
	return string(out), nil
}
