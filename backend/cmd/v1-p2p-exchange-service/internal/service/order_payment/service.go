// Package orderpayment_service 建立與查詢購買訂單的綠界付款嘗試（App 端），以及付款頁的一次性連結。
//
// 只有 payment_channel 為 ecpay 的訂單可建立付款嘗試；訂單轉為已付款只發生在綠界付款通知
// 經驗章與查詢確認之後（見 ecpaywebhook_service），本服務不改變訂單狀態。
package orderpayment_service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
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

	// PaymentPagePathPrefix 付款頁路徑前綴，其後接一次性連結代碼。
	PaymentPagePathPrefix = "/pay/ecpay/"
	// pageTokenBytes 付款頁連結代碼的隨機位元組數（base64url 編碼後 43 字元）。
	pageTokenBytes = 32
	// pageTokenTTL 付款頁連結的有效時間；開啟一次即失效。
	pageTokenTTL = 5 * time.Minute
	// pageTokenKeyPrefix Redis 鍵前綴，其後接連結代碼的 SHA-256（hex），不存放代碼本身。
	pageTokenKeyPrefix = "order_payment:page:"
)

// taipei 綠界 MerchantTradeDate 使用台灣時間（UTC+8，無日光節約）。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

var (
	errInvalidMethod       = apierrors.New(400, "method must be atm or credit")
	errNotECPayOrder       = apierrors.New(400, "this order does not use ECPay payment")
	errOrderNotPayable     = apierrors.New(400, "order is not awaiting payment")
	errPaymentDeadlinePast = apierrors.New(400, "payment deadline has passed")
	errECPayUnavailable    = apierrors.New(503, "ECPay payment is not available")
	errPageUnavailable     = apierrors.New(503, "payment page is temporarily unavailable")
)

// ErrPaymentPageNotFound 付款頁連結不存在、已使用、已過期，或付款嘗試與訂單已不可付款。
// 各種情況刻意不區分，付款頁一律回相同的 404。
var ErrPaymentPageNotFound = errors.New("payment page not found")

// PaymentPage 付款頁要以 POST 表單送往綠界的內容。
type PaymentPage struct {
	Action string            // 綠界 AioCheckOut 網址（設定的 BaseURL）
	Fields map[string]string // 已含 CheckMacValue
	Amount int64             // 新台幣整數元
	Method string            // atm 或 credit
}

// methodToChoosePayment App 的付款方式對應綠界 ChoosePayment。
var methodToChoosePayment = map[string]string{
	entity.OrderPaymentMethodATM:    ecpay.ChoosePaymentATM,
	entity.OrderPaymentMethodCredit: ecpay.ChoosePaymentCredit,
}

// OrderPaymentService 購買訂單的綠界付款嘗試。非該訂單買方（含賣方）一律視為訂單不存在（404）。
type OrderPaymentService interface {
	// CreatePayment 為 matched、未逾付款時限的 ecpay 訂單建立（或沿用）付款嘗試並回傳綠界表單參數。
	// 已有同方式的 pending 嘗試時回傳原嘗試；換方式時舊嘗試改為 void。
	// 另回傳付款頁一次性連結（pageUrl）：每次呼叫產生新連結；無法保存連結時回 503。
	CreatePayment(ctx context.Context, uid, orderID int64, method string) (*app_interface.OrderPaymentFormResponse, error)
	// GetPayment 回傳訂單最新的付款嘗試。
	GetPayment(ctx context.Context, uid, orderID int64) (*app_interface.OrderPaymentResponse, error)
	// RedeemPaymentPage 以付款頁連結代碼取出付款表單；代碼取出即失效。
	// 代碼無效、已使用、已過期，或付款嘗試非 pending、訂單非 matched、已逾付款時限時回 ErrPaymentPageNotFound。
	RedeemPaymentPage(ctx context.Context, token string) (*PaymentPage, error)
}

type orderPaymentService struct {
	cfg         *config.Config
	db          sqlx.SqlConn
	orderRepo   orderrepo.OrderRepository
	paymentRepo orderpaymentrepo.OrderPaymentRepository
	rdb         *rdb.Client
	now         func() time.Time
}

// New 建立服務。rdbClient 為 nil（未設定 Redis）時無法產生付款頁連結，建立付款回 503。
func New(cfg *config.Config, db sqlx.SqlConn, orderRepo orderrepo.OrderRepository, paymentRepo orderpaymentrepo.OrderPaymentRepository, rdbClient *rdb.Client) OrderPaymentService {
	return &orderPaymentService{cfg: cfg, db: db, orderRepo: orderRepo, paymentRepo: paymentRepo, rdb: rdbClient, now: time.Now}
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

	token, err := s.issuePageToken(ctx, payment.ID)
	if err != nil {
		logx.WithContext(ctx).Errorf("[order-payment] issue payment page order=%d payment=%d: %v", orderID, payment.ID, err)
		return nil, errPageUnavailable
	}
	return &app_interface.OrderPaymentFormResponse{
		MerchantTradeNo: payment.MerchantTradeNo,
		Method:          payment.Method,
		Status:          payment.Status,
		Amount:          payment.Amount,
		PaymentURL:      s.checkoutURL(),
		FormParams:      s.checkoutFields(payment, choosePayment),
		PageURL:         conf.PublicURL(PaymentPagePathPrefix + token),
	}, nil
}

func (s *orderPaymentService) checkoutURL() string {
	return s.cfg.ECPay.BaseURL + "/Cashier/AioCheckOut/V5"
}

// checkoutFields 由付款嘗試組出綠界 AioCheckOut 表單欄位；同一付款嘗試每次組出的欄位與簽章相同。
func (s *orderPaymentService) checkoutFields(payment *entity.OrderPayment, choosePayment string) map[string]string {
	conf := s.cfg.ECPay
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
	if payment.Method == entity.OrderPaymentMethodATM {
		req.ExpireDays = atmExpireDays
		req.PaymentInfoURL = conf.PublicURL(OrderPaymentInfoPath)
	}
	return ecpay.BuildAioCheckOut(req, conf.HashKey, conf.HashIV)
}

// issuePageToken 產生付款頁連結代碼，Redis 只存代碼的 SHA-256 對應付款嘗試 ID。
func (s *orderPaymentService) issuePageToken(ctx context.Context, paymentID int64) (string, error) {
	if s.rdb == nil {
		return "", errors.New("redis not configured")
	}
	raw := make([]byte, pageTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.rdb.Set(ctx, pageTokenKey(token), strconv.FormatInt(paymentID, 10), pageTokenTTL); err != nil {
		return "", err
	}
	return token, nil
}

func (s *orderPaymentService) RedeemPaymentPage(ctx context.Context, token string) (*PaymentPage, error) {
	if !validPageToken(token) {
		return nil, ErrPaymentPageNotFound
	}
	if !s.cfg.ECPay.OrderPaymentEnabled() {
		return nil, ErrPaymentPageNotFound
	}
	if s.rdb == nil {
		return nil, errors.New("redis not configured")
	}
	val, found, err := s.rdb.GetDel(ctx, pageTokenKey(token))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrPaymentPageNotFound
	}
	paymentID, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return nil, ErrPaymentPageNotFound
	}
	payment, err := s.paymentRepo.FindByID(ctx, paymentID)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, ErrPaymentPageNotFound
		}
		return nil, err
	}
	order, err := s.orderRepo.FindByID(ctx, payment.OrderID)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, ErrPaymentPageNotFound
		}
		return nil, err
	}
	choosePayment, ok := methodToChoosePayment[payment.Method]
	if !ok || payment.Status != entity.OrderPaymentStatusPending ||
		order.PaymentChannel != entity.PaymentChannelECPay || order.Status != "matched" ||
		!s.now().Before(order.PaymentDeadline) {
		return nil, ErrPaymentPageNotFound
	}
	return &PaymentPage{
		Action: s.checkoutURL(),
		Fields: s.checkoutFields(payment, choosePayment),
		Amount: payment.Amount,
		Method: payment.Method,
	}, nil
}

// validPageToken 連結代碼須為 32 位元組的標準 base64url（無補位）編碼。
func validPageToken(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(pageTokenBytes) {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(raw) == pageTokenBytes
}

func pageTokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return pageTokenKeyPrefix + hex.EncodeToString(sum[:])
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
