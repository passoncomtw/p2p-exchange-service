package entity

import (
	"database/sql"
	"time"
)

const (
	BackendUserStatusActive   = "active"
	BackendUserStatusDisabled = "disabled"
)

// BackendUser 後台管理員帳號。
// TokenVersion 於變更角色、停用、改密碼、重設密碼時遞增，JWT 內的版本不符即視為失效。
type BackendUser struct {
	ID                 int64  `db:"id"`
	Username           string `db:"username"`
	Name               string `db:"name"`
	PasswordHash       string `db:"password_hash"`
	Role               string `db:"role"`
	Status             string `db:"status"`
	TokenVersion       int64  `db:"token_version"`
	MustChangePassword bool   `db:"must_change_password"`
}

// IsActive 帳號是否為啟用狀態。
func (u *BackendUser) IsActive() bool {
	return u.Status == BackendUserStatusActive
}

// BackendUserSummary 管理員列表的單筆資料（不含密碼雜湊）。
type BackendUserSummary struct {
	ID                 int64        `db:"id"`
	Username           string       `db:"username"`
	Name               string       `db:"name"`
	Role               string       `db:"role"`
	Status             string       `db:"status"`
	MustChangePassword bool         `db:"must_change_password"`
	LastLoginAt        sql.NullTime `db:"last_login_at"`
	CreatedAt          time.Time    `db:"created_at"`
}

// BackendLoginLog 後台登入紀錄（成功與失敗皆寫入）。
// IP 取自連線來源位址；ForwardedFor 為 X-Forwarded-For 原值，可被偽造，僅供參考。
type BackendLoginLog struct {
	ID            int64         `db:"id"`
	BackendUserID sql.NullInt64 `db:"backend_user_id"`
	Username      string        `db:"username"`
	Success       bool          `db:"success"`
	Reason        string        `db:"reason"`
	IP            string        `db:"ip"`
	ForwardedFor  string        `db:"forwarded_for"`
	UserAgent     string        `db:"user_agent"`
	CreatedAt     time.Time     `db:"created_at"`
}
