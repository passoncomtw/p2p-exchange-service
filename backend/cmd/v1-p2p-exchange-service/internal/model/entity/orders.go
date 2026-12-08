package entity

import (
	"time"

	"github.com/shopspring/decimal"
)

// 訂單付款管道（orders.payment_channel）：建單時決定、之後不變。
const (
	// PaymentChannelManual 買方自行標記已付款。
	PaymentChannelManual = "manual"
	// PaymentChannelECPay 只能由綠界付款確認轉為已付款。
	PaymentChannelECPay = "ecpay"
)

type Order struct {
	ID                int64           `db:"id"`
	OrderNo           string          `db:"order_no"`
	ListingID         int64           `db:"listing_id"`
	ListingType       string          `db:"listing_type"`
	SellerID          int64           `db:"seller_id"`
	BuyerID           int64           `db:"buyer_id"`
	CryptoCurrency    string          `db:"crypto_currency"`
	FiatCurrency      string          `db:"fiat_currency"`
	CryptoAmount      decimal.Decimal `db:"crypto_amount"`
	Price             decimal.Decimal `db:"price"`
	FiatAmount        decimal.Decimal `db:"fiat_amount"`
	PlatformFeeBase   decimal.Decimal `db:"platform_fee_base"`
	PlatformFeeAmount decimal.Decimal `db:"platform_fee_amount"`
	PaymentFeeBase    decimal.Decimal `db:"payment_fee_base"`
	PaymentFeeAmount  decimal.Decimal `db:"payment_fee_amount"`
	TotalFee          decimal.Decimal `db:"total_fee"`
	TotalAmount       decimal.Decimal `db:"total_amount"`
	PaymentMethodID   int64           `db:"payment_method_id"`
	Status            string          `db:"status"`
	PaymentChannel    string          `db:"payment_channel"`
	PaymentDeadline   time.Time       `db:"payment_deadline"`
	// PaidAmount 綠界查詢確認的實付金額（新台幣元）；manual 訂單與尚未付款的訂單為 NULL。
	PaidAmount decimal.NullDecimal `db:"paid_amount"`
	// ReleasedAmount 放行時實際轉給買方的數量；completed 且為 NULL 時視為 CryptoAmount（見 orderallocation.SettledReleasedAmount）。
	ReleasedAmount decimal.NullDecimal `db:"released_amount"`
	PaidAt         *time.Time          `db:"paid_at"`
	ConfirmedAt    *time.Time          `db:"confirmed_at"`
	CompletedAt    *time.Time          `db:"completed_at"`
	CancelledAt    *time.Time          `db:"cancelled_at"`
	CancelReason   *string             `db:"cancel_reason"`
	CreatedAt      time.Time           `db:"created_at"`
	UpdatedAt      time.Time           `db:"updated_at"`
}
