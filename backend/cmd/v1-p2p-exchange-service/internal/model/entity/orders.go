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
	// PaymentMethodID 訂單成立時記錄的收款帳戶；沒有收款帳戶的訂單為 nil（migration 027 起可為 NULL）。
	PaymentMethodID *int64    `db:"payment_method_id"`
	Status          string    `db:"status"`
	PaymentChannel  string    `db:"payment_channel"`
	PaymentDeadline time.Time `db:"payment_deadline"`
	// PaidAmount 綠界查詢確認的實付金額（新台幣元）；manual 訂單與尚未付款的訂單為 NULL。
	PaidAmount decimal.NullDecimal `db:"paid_amount"`
	// ReleasedAmount 放行時實際轉給買方的數量；completed 且為 NULL 時視為 CryptoAmount（見 orderallocation.SettledReleasedAmount）。
	ReleasedAmount decimal.NullDecimal `db:"released_amount"`
	PaidAt         *time.Time          `db:"paid_at"`
	ConfirmedAt    *time.Time          `db:"confirmed_at"`
	CompletedAt    *time.Time          `db:"completed_at"`
	CancelledAt    *time.Time          `db:"cancelled_at"`
	CancelReason   *string             `db:"cancel_reason"`
	// ReleaseDeadline 放行期限：建立訂單時寫入（下單時間 + 當下系統設定的放行逾時分鐘數）。
	// 部署前遺留的 matched 訂單為 NULL；遺留訂單轉為 paid 時寫入（付款時間 + 放行逾時分鐘數）。
	ReleaseDeadline *time.Time `db:"release_deadline"`
	// RemindedAt 最近一次營運催辦放行的時間；未催辦為 NULL。
	RemindedAt *time.Time `db:"reminded_at"`
	CreatedAt  time.Time  `db:"created_at"`
	UpdatedAt  time.Time  `db:"updated_at"`
}

// OwnerID 掛單擁有者：sell 掛單為賣方、buy 掛單為買方。依建立後不變的 listing_type 判斷，未知類型回 0（一律不授權）。
func (o *Order) OwnerID() int64 {
	switch o.ListingType {
	case ListingTypeSell:
		return o.SellerID
	case ListingTypeBuy:
		return o.BuyerID
	default:
		return 0
	}
}

// TakerID 吃單者：sell 掛單為買方、buy 掛單為賣方；未知類型回 0。
func (o *Order) TakerID() int64 {
	switch o.ListingType {
	case ListingTypeSell:
		return o.BuyerID
	case ListingTypeBuy:
		return o.SellerID
	default:
		return 0
	}
}

// AwaitingRelease 訂單是否可由掛單擁有者放行：建立時已寫入放行期限的 matched（v1.0.0 起的待放行訂單），
// 或 sell 掛單的 paid 舊資料。
// 部署前遺留的 matched 訂單放行期限為 NULL，不可放行；buy 掛單的 paid 舊資料原本由賣方使用者放行，一律不可放行。
func (o *Order) AwaitingRelease() bool {
	switch o.Status {
	case "matched":
		return o.ReleaseDeadline != nil
	case "paid":
		return o.ListingType == ListingTypeSell
	default:
		return false
	}
}

// IsReleaseOverdue 訂單是否放行逾時：status 為 matched 或 paid 且已超過放行期限。放行逾時不是訂單狀態，不影響放行。
func (o *Order) IsReleaseOverdue(now time.Time) bool {
	return (o.Status == "matched" || o.Status == "paid") && o.ReleaseDeadline != nil && o.ReleaseDeadline.Before(now)
}

// OrderReminder 營運催辦放行的紀錄（order_reminders），附操作管理員名稱。
type OrderReminder struct {
	ID        int64     `db:"id"`
	OrderID   int64     `db:"order_id"`
	AdminID   int64     `db:"admin_id"`
	AdminName string    `db:"admin_name"`
	CreatedAt time.Time `db:"created_at"`
}
