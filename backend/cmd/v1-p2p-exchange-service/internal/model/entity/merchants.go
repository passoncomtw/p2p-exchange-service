package entity

import (
	"database/sql"
	"time"
)

// 商家狀態。
const (
	MerchantStatusPending   = "pending"
	MerchantStatusActive    = "active"
	MerchantStatusSuspended = "suspended"
)

// 營運對商家的操作（merchant_operation_logs.action）。
const (
	MerchantActionCreate        = "create"
	MerchantActionSuspend       = "suspend"
	MerchantActionResume        = "resume"
	MerchantActionResetPassword = "reset_password"
	MerchantActionResetTOTP     = "reset_totp"
)

// MerchantAppUserPasswordHash 商家專屬 app_users 列的 password_hash。
// 不是合法的 bcrypt 雜湊，任何密碼都無法比對成功，商家帳號因此無法經 App 登入。
const MerchantAppUserPasswordHash = "!merchant"

// Merchant 商家（merchants 表）。TOTPSecretEnc 為加密後的二次驗證秘密，不可輸出到任何回應或 log。
type Merchant struct {
	ID                  int64          `db:"id"`
	AppUserID           int64          `db:"app_user_id"`
	Name                string         `db:"name"`
	LegalEntity         string         `db:"legal_entity"`
	TaxID               string         `db:"tax_id"`
	ContactName         string         `db:"contact_name"`
	ContactPhone        string         `db:"contact_phone"`
	LoginEmail          string         `db:"login_email"`
	PasswordHash        string         `db:"password_hash"`
	MustChangePassword  bool           `db:"must_change_password"`
	Status              string         `db:"status"`
	StatusBeforeSuspend sql.NullString `db:"status_before_suspend"`
	TokenVersion        int64          `db:"token_version"`
	TOTPSecretEnc       []byte         `db:"totp_secret_enc"`
	TOTPConfirmed       bool           `db:"totp_confirmed"`
	TOTPLastStep        sql.NullInt64  `db:"totp_last_step"`
	FailedAttempts      int64          `db:"failed_attempts"`
	LockedUntil         sql.NullTime   `db:"locked_until"`
	CreatedBy           int64          `db:"created_by"`
	CreatedAt           time.Time      `db:"created_at"`
	UpdatedAt           time.Time      `db:"updated_at"`
}

// SetupComplete 是否已改密碼並完成二次驗證綁定。
func (m *Merchant) SetupComplete() bool {
	return !m.MustChangePassword && m.TOTPConfirmed
}

// LockedAt 在 now 時是否處於失敗鎖定期間。
func (m *Merchant) LockedAt(now time.Time) bool {
	return m.LockedUntil.Valid && m.LockedUntil.Time.After(now)
}

// MerchantOperationLog 營運對商家的操作紀錄（只新增）。
type MerchantOperationLog struct {
	ID           int64     `db:"id"`
	MerchantID   int64     `db:"merchant_id"`
	Action       string    `db:"action"`
	StatusBefore string    `db:"status_before"`
	StatusAfter  string    `db:"status_after"`
	OperatorID   int64     `db:"operator_id"`
	CreatedAt    time.Time `db:"created_at"`
}

// MerchantStats 營運詳情的統計（以商家專屬的 app_users.id 查詢）。LockedAmount 為十進位字串。
// MerchantListStats 營運商家列表的統計（定義同 MerchantStats 的同名欄位）。
type MerchantListStats struct {
	AppUserID      int64  `db:"app_user_id"`
	ActiveListings int64  `db:"active_listings"`
	LockedAmount   string `db:"locked_amount"`
}

type MerchantStats struct {
	ActiveListings int64  `db:"active_listings"`
	PausedListings int64  `db:"paused_listings"`
	LockedAmount   string `db:"locked_amount"`
	MatchedOrders  int64  `db:"matched_orders"`
	PaidOrders     int64  `db:"paid_orders"`
}
