package entity

import (
	"time"

	"github.com/shopspring/decimal"
)

// 充值訂單狀態（fiat_deposits.status）。
const (
	FiatDepositStatusPending   = "pending"   // 待付款，鎖定 LockedUSDT
	FiatDepositStatusPaid      = "paid"      // 已入帳
	FiatDepositStatusFailed    = "failed"    // 未完成：付款方式不符、實付換算為 0，或改版前未完成的舊單
	FiatDepositStatusExpired   = "expired"   // 未完成：逾期且綠界確認未付款
	FiatDepositStatusCancelled = "cancelled" // 使用者主動取消，鎖定已釋放
)

// 充值訂單付款方式（fiat_deposits.payment_method）。
const (
	FiatDepositMethodCredit = "credit" // 信用卡
	FiatDepositMethodATM    = "atm"    // ATM 虛擬帳號
)

// FiatDeposit 對應 fiat_deposits 表（綠界充值訂單，信用卡或 ATM 虛擬帳號）。
// Amount 為訂單新台幣整數元；MerchantTradeNo 為平台產生的唯一交易號（送給綠界），EcpayOrderNo 為綠界交易編號。
// 改版前的舊列沒有匯率與鎖定欄位（皆為 NULL），付款方式為 credit。
// BankCode、VirtualAccount、PaymentExpireAt 為 ATM 取號結果，未取號時為 NULL；PageOpenedAt 為付款頁第一次送出表單的時間。
type FiatDeposit struct {
	ID              int64               `db:"id"`
	UserID          int64               `db:"user_id"`
	Currency        string              `db:"currency"`
	Amount          string              `db:"amount"`
	EcpayOrderNo    *string             `db:"ecpay_order_no"`
	MerchantTradeNo string              `db:"merchant_trade_no"`
	Status          string              `db:"status"`
	PaymentType     *string             `db:"payment_type"`
	PaidAt          *time.Time          `db:"paid_at"`
	ExchangeRate    decimal.NullDecimal `db:"exchange_rate"`
	RateRecordID    *int64              `db:"rate_record_id"`
	RateSource      *string             `db:"rate_source"`
	LockedUSDT      decimal.NullDecimal `db:"locked_usdt"`
	CreditedUSDT    decimal.NullDecimal `db:"credited_usdt"`
	PaidAmount      decimal.NullDecimal `db:"paid_amount"`
	ExpiresAt       *time.Time          `db:"expires_at"`
	NotifiedAt      *time.Time          `db:"notified_at"`
	PaymentMethod   string              `db:"payment_method"`
	BankCode        *string             `db:"bank_code"`
	VirtualAccount  *string             `db:"virtual_account"`
	PaymentExpireAt *time.Time          `db:"payment_expire_at"`
	PageOpenedAt    *time.Time          `db:"page_opened_at"`
	CreatedAt       time.Time           `db:"created_at"`
	UpdatedAt       time.Time           `db:"updated_at"`
}
