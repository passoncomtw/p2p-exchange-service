package entity

import "time"

// 綠界付款嘗試的付款方式（order_payments.method）。
const (
	OrderPaymentMethodATM    = "atm"
	OrderPaymentMethodCredit = "credit"
)

// 綠界付款嘗試的狀態（order_payments.status）。
const (
	OrderPaymentStatusPending = "pending"
	OrderPaymentStatusPaid    = "paid"
	OrderPaymentStatusVoid    = "void"
)

// OrderPayment 訂單的一筆綠界付款嘗試（order_payments）。
type OrderPayment struct {
	ID              int64      `db:"id"`
	OrderID         int64      `db:"order_id"`
	Method          string     `db:"method"`
	MerchantTradeNo string     `db:"merchant_trade_no"`
	Amount          int64      `db:"amount"`
	Status          string     `db:"status"`
	GatewayTradeNo  *string    `db:"gateway_trade_no"`
	BankCode        *string    `db:"bank_code"`
	VirtualAccount  *string    `db:"virtual_account"`
	ExpireAt        *time.Time `db:"expire_at"`
	PaidAt          *time.Time `db:"paid_at"`
	CreatedAt       time.Time  `db:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at"`
}

// 付款異常類型（payment_anomalies.type）。
const (
	PaymentAnomalyLatePayment    = "late_payment"
	PaymentAnomalyAmountMismatch = "amount_mismatch"
	// PaymentAnomalyWrongPaymentType 充值訂單：綠界確認的付款方式不是信用卡。
	PaymentAnomalyWrongPaymentType = "wrong_payment_type"
	// PaymentAnomalyCallbackMissing 充值訂單：逾期後綠界查詢為已付款，寬限時間內仍未收到付款通知。
	PaymentAnomalyCallbackMissing = "callback_missing"
)

// PaymentAnomaly 需人工處理的付款紀錄（payment_anomalies）。OrderID 為 nil 代表法幣入金。
type PaymentAnomaly struct {
	ID              int64     `db:"id"`
	OrderID         *int64    `db:"order_id"`
	MerchantTradeNo string    `db:"merchant_trade_no"`
	GatewayTradeNo  string    `db:"gateway_trade_no"`
	Type            string    `db:"type"`
	Amount          int64     `db:"amount"`
	CreatedAt       time.Time `db:"created_at"`
}
