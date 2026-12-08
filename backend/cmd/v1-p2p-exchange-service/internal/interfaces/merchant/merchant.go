// Package merchant_interface 商家端（/merchant/*）的請求與回應結構。
package merchant_interface

// LoginRequest 商家登入。已綁定二次驗證的帳號必須帶 code。
type LoginRequest struct {
	Email    string `json:"email" example:"owner@example.com"`
	Password string `json:"password" example:"Xk7mPq2rTz9wNb4c"`
	Code     string `json:"code,optional" example:"123456"` // 6 位數二次驗證碼
}

// TokenResponse 登入、改密碼或完成綁定後的 token 與設定進度。
// status 為 pending 時 token 只能呼叫 GET /merchant/me、PUT /merchant/me/password、
// POST /merchant/me/totp、POST /merchant/me/totp/confirm。
type TokenResponse struct {
	Token              string `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJtaWQiOjEsImV4cCI6MTc5NTI0MjYwMH0.abc123"`
	ExpiresIn          int64  `json:"expiresIn" example:"86400"`
	Status             string `json:"status" example:"pending" enums:"pending,active"`
	MustChangePassword bool   `json:"mustChangePassword" example:"true"`
	TOTPBound          bool   `json:"totpBound" example:"false"`
}

// ChangePasswordRequest 修改密碼。新密碼 8 字元以上、不超過 72 bytes，不得與目前密碼相同。
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" example:"Xk7mPq2rTz9wNb4c"`
	NewPassword     string `json:"newPassword" example:"n3w-Passw0rd"`
}

// TOTPSetupResponse 新產生的二次驗證秘密，只在此回應出現一次。
type TOTPSetupResponse struct {
	Secret     string `json:"secret" example:"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`
	OtpauthURI string `json:"otpauthUri" example:"otpauth://totp/P2P%20Exchange:owner@example.com?algorithm=SHA1&digits=6&issuer=P2P+Exchange&period=30&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`
}

// ConfirmTOTPRequest 以驗證器 App 顯示的 6 位數驗證碼確認綁定。
type ConfirmTOTPRequest struct {
	Code string `json:"code" example:"123456"`
}

// MeResponse 目前登入的商家。
type MeResponse struct {
	ID                 int64  `json:"id" example:"1"`
	Name               string `json:"name" example:"範例商行"`
	LoginEmail         string `json:"loginEmail" example:"owner@example.com"`
	Status             string `json:"status" example:"pending" enums:"pending,active"`
	MustChangePassword bool   `json:"mustChangePassword" example:"true"`
	TOTPBound          bool   `json:"totpBound" example:"false"`
}
