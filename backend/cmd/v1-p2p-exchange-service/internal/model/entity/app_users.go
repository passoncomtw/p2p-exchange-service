package entity

import "time"

type AppUser struct {
	ID           int64   `db:"id"`
	Username     string  `db:"username"`
	PasswordHash string  `db:"password_hash"`
	Email        *string `db:"email"`
	// Phone 正規化後的手機號碼（09 開頭 10 碼）；以帳號名建立的既有帳號為 NULL。未經簡訊驗證。
	Phone *string `db:"phone"`
	// TermsAgreedAt 註冊時同意服務條款的伺服器時間；既有帳號為 NULL。
	TermsAgreedAt *time.Time `db:"terms_agreed_at"`
	ExpoPushToken *string    `db:"expo_push_token"`
	CreatedAt     time.Time  `db:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at"`
	// OrderSuspendedAt 非 NULL 代表目前被後台暫停下單；原因與操作人同時有值。
	OrderSuspendedAt   *time.Time `db:"order_suspended_at"`
	OrderSuspendReason *string    `db:"order_suspend_reason"`
	OrderSuspendedBy   *int64     `db:"order_suspended_by"`
}

const (
	OrderSuspensionActionSuspend = "suspend"
	OrderSuspensionActionResume  = "resume"
)

// OrderSuspension 下單交易內讀到的使用者暫停狀態。
type OrderSuspension struct {
	UserID    int64  `db:"id"`
	Suspended bool   `db:"suspended"`
	Reason    string `db:"reason"`
}

// OrderSuspensionLog 暫停與恢復下單的操作紀錄（只新增）。
type OrderSuspensionLog struct {
	ID         int64     `db:"id"`
	UserID     int64     `db:"user_id"`
	Action     string    `db:"action"`
	Reason     string    `db:"reason"`
	OperatorID int64     `db:"operator_id"`
	CreatedAt  time.Time `db:"created_at"`
}
