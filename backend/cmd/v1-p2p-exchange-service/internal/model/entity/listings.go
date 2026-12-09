package entity

import (
	"time"

	"github.com/shopspring/decimal"
)

type Listing struct {
	ID               int64           `db:"id"`
	UserID           int64           `db:"user_id"`
	Type             string          `db:"type"`
	CryptoCurrency   string          `db:"crypto_currency"`
	FiatCurrency     string          `db:"fiat_currency"`
	TotalAmount      decimal.Decimal `db:"total_amount"`
	RemainingAmount  decimal.Decimal `db:"remaining_amount"`
	Price            decimal.Decimal `db:"price"`
	MinOrderFiat     decimal.Decimal `db:"min_order_fiat"`
	MaxOrderFiat     decimal.Decimal `db:"max_order_fiat"`
	PlatformFeeBase  decimal.Decimal `db:"platform_fee_base"`
	PlatformFeeRate  decimal.Decimal `db:"platform_fee_rate"`
	PaymentFeeBase   decimal.Decimal `db:"payment_fee_base"`
	PaymentFeeRate   decimal.Decimal `db:"payment_fee_rate"`
	PaymentTimeLimit int64           `db:"payment_time_limit"`
	PaymentMethodID  *int64          `db:"payment_method_id"`
	Status           string          `db:"status"`
	CreatedAt        time.Time       `db:"created_at"`
	UpdatedAt        time.Time       `db:"updated_at"`
}

// 掛單狀態。
const (
	ListingStatusActive    = "active"
	ListingStatusPaused    = "paused"
	ListingStatusCompleted = "completed"
	ListingStatusCancelled = "cancelled"
)

// ListingTypeSell 賣出掛單：本版唯一可建立與成交的掛單類型。
const ListingTypeSell = "sell"

// IsOpen 掛單仍可被下架、修改或恢復（active 或 paused）。
func (l *Listing) IsOpen() bool {
	return l.Status == ListingStatusActive || l.Status == ListingStatusPaused
}

// MarketListing 市場列表與掛單詳情：掛單加上擁有者商家的名稱與已完成訂單數。
// 擁有者不是商家時 MerchantName 為空字串、CompletedOrders 為 0。
type MarketListing struct {
	Listing
	MerchantName    string `db:"merchant_name"`
	CompletedOrders int64  `db:"completed_orders"`
}

// BackendListing 營運掛單管理列表：掛單加上擁有者名稱（商家為商戶名稱，否則為使用者帳號）、
// 擁有者的商家 ID（非商家為 0）、matched 與 paid 訂單保留的數量、completed 訂單的成交數量
// 與進行中訂單（matched、paid、releasing）筆數。
type BackendListing struct {
	Listing
	OwnerName        string          `db:"owner_name"`
	MerchantID       int64           `db:"merchant_id"`
	ReservedAmount   decimal.Decimal `db:"reserved_amount"`
	FilledAmount     decimal.Decimal `db:"filled_amount"`
	ActiveOrderCount int64           `db:"active_order_count"`
}

// ListingActionForceCancel 營運強制下架。
const ListingActionForceCancel = "force_cancel"

// ListingOperationLog 營運對掛單的操作紀錄（只新增）。
type ListingOperationLog struct {
	ListingID    int64
	Action       string
	StatusBefore string
	StatusAfter  string
	OperatorID   int64
}
