package auditlogrepo

import (
	"errors"
	"time"
)

// ErrUnknownSource 來源不在白名單內。
var ErrUnknownSource = errors.New("unknown audit log source")

// OrderStatusRow order_status_logs 一筆。OperatorName 只有 operator_type = 'admin' 時有值。
type OrderStatusRow struct {
	ID           int64     `db:"id"`
	OrderID      int64     `db:"order_id"`
	FromStatus   *string   `db:"from_status"`
	ToStatus     string    `db:"to_status"`
	OperatorType string    `db:"operator_type"`
	OperatorID   *int64    `db:"operator_id"`
	Remark       *string   `db:"remark"`
	CreatedAt    time.Time `db:"created_at"`
	OperatorName *string   `db:"operator_name"`
}

// BackendLoginRow backend_login_logs 一筆。Username 已在查詢中處理：對應到帳號時為該帳號，否則為遮罩後的輸入。
type BackendLoginRow struct {
	ID            int64     `db:"id"`
	BackendUserID *int64    `db:"backend_user_id"`
	Username      string    `db:"username"`
	Success       bool      `db:"success"`
	Reason        string    `db:"reason"`
	IP            string    `db:"ip"`
	ForwardedFor  string    `db:"forwarded_for"`
	UserAgent     string    `db:"user_agent"`
	CreatedAt     time.Time `db:"created_at"`
}

// OperationRow listing_operation_logs 或 merchant_operation_logs 一筆；TargetID 為掛單或商家 ID。
type OperationRow struct {
	ID           int64     `db:"id"`
	TargetID     int64     `db:"target_id"`
	Action       string    `db:"action"`
	StatusBefore string    `db:"status_before"`
	StatusAfter  string    `db:"status_after"`
	OperatorID   int64     `db:"operator_id"`
	CreatedAt    time.Time `db:"created_at"`
	OperatorName *string   `db:"operator_name"`
}

// KYCAccessRow user_kyc_access_logs 一筆；UserID 為 App 使用者 ID。
type KYCAccessRow struct {
	ID           int64     `db:"id"`
	UserID       int64     `db:"user_id"`
	Resource     string    `db:"resource"`
	OperatorID   int64     `db:"operator_id"`
	CreatedAt    time.Time `db:"created_at"`
	OperatorName *string   `db:"operator_name"`
}

// UserActionRow user_kyc_review_logs 或 user_order_suspension_logs 一筆；UserID 為 App 使用者 ID。
type UserActionRow struct {
	ID           int64     `db:"id"`
	UserID       int64     `db:"user_id"`
	Action       string    `db:"action"`
	Reason       string    `db:"reason"`
	OperatorID   int64     `db:"operator_id"`
	CreatedAt    time.Time `db:"created_at"`
	OperatorName *string   `db:"operator_name"`
}
