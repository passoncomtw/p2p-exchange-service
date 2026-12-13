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
	// PaymentAnomalyWrongPaymentType 充值訂單：綠界確認的付款方式與訂單的付款方式（信用卡或 ATM）不符。
	PaymentAnomalyWrongPaymentType = "wrong_payment_type"
	// PaymentAnomalyCallbackMissing 充值訂單：逾期後綠界查詢為已付款，寬限時間內仍未收到付款通知。
	PaymentAnomalyCallbackMissing = "callback_missing"
)

// 付款異常處理狀態（payment_anomalies.status）；只能由 pending 改為 resolved。
const (
	PaymentAnomalyStatusPending  = "pending"
	PaymentAnomalyStatusResolved = "resolved"
)

// PaymentAnomaly 需人工處理的付款紀錄（payment_anomalies）。OrderID 為 nil 代表法幣入金。
// 新增時 Status 由資料庫預設為 pending，處理欄位皆為 nil。
type PaymentAnomaly struct {
	ID              int64      `db:"id"`
	OrderID         *int64     `db:"order_id"`
	MerchantTradeNo string     `db:"merchant_trade_no"`
	GatewayTradeNo  string     `db:"gateway_trade_no"`
	Type            string     `db:"type"`
	Amount          int64      `db:"amount"`
	Status          string     `db:"status"`
	ResolvedBy      *int64     `db:"resolved_by"`
	ResolvedAt      *time.Time `db:"resolved_at"`
	ResolveNote     *string    `db:"resolve_note"`
	CreatedAt       time.Time  `db:"created_at"`
}

// PaymentAnomalyRow 後台付款異常列表的單筆：異常紀錄加上處理人名稱。
type PaymentAnomalyRow struct {
	PaymentAnomaly
	ResolvedByName *string `db:"resolved_by_name"`
}
