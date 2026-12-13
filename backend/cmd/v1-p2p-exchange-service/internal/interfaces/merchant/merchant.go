// Package merchant_interface 商家端（/merchant/*）的請求與回應結構。
package merchant_interface

import "p2p-exchange/internal/money"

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

// CreateListingRequest 商家建立掛單。type 可省略（視為 sell），sell 為賣幣、buy 為買幣，其他值回 400。
// 賣幣掛單建立時鎖定 totalAmount 的 USDT，收款帳戶固定為商家唯一啟用中的收款方式（沒有時 400）；
// 買幣掛單建立時不鎖定、不需要收款方式。訂單付款時限取自系統設定。paymentTimeLimit 與 paymentMethodId 為舊版欄位，送出時忽略。
type CreateListingRequest struct {
	Type             string       `json:"type,optional" enums:"sell,buy" example:"sell"`
	CryptoCurrency   string       `json:"cryptoCurrency" example:"USDT"`
	FiatCurrency     string       `json:"fiatCurrency" example:"TWD"`                       // 本版只接受 TWD
	TotalAmount      money.Amount `json:"totalAmount" swaggertype:"string" example:"500"`   // 字串，必須大於 0
	Price            money.Amount `json:"price" swaggertype:"string" example:"32.5"`        // 字串，必須大於 0，最多 8 位小數
	MinOrderFiat     money.Amount `json:"minOrderFiat" swaggertype:"string" example:"500"`  // 字串，不可低於系統單筆下限
	MaxOrderFiat     money.Amount `json:"maxOrderFiat" swaggertype:"string" example:"5000"` // 字串，不可小於 minOrderFiat、不可高於系統單筆上限
	PaymentTimeLimit int64        `json:"paymentTimeLimit,optional" swaggerignore:"true"`
	PaymentMethodID  int64        `json:"paymentMethodId,optional" swaggerignore:"true"`
}

// UpdateListingRequest 修改本人上架中或暫停中掛單的單價與單筆限額；只套用到之後成立的訂單。
type UpdateListingRequest struct {
	ID           int64        `path:"id" swaggerignore:"true"`
	Price        money.Amount `json:"price" swaggertype:"string" example:"32.6"`        // 字串，必須大於 0，最多 8 位小數
	MinOrderFiat money.Amount `json:"minOrderFiat" swaggertype:"string" example:"500"`  // 字串，不可低於系統單筆下限
	MaxOrderFiat money.Amount `json:"maxOrderFiat" swaggertype:"string" example:"5000"` // 字串，不可小於 minOrderFiat、不可高於系統單筆上限
}

// ListListingsRequest 本人掛單列表查詢；status 為空時不過濾。
type ListListingsRequest struct {
	Status string `form:"status,optional" example:"active" enums:"active,paused,completed,cancelled"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// ListOrdersRequest 本人掛單的訂單列表查詢；status 多個以逗號分隔（matched、paid、releasing、completed、cancelled、timeout），空值不過濾。
type ListOrdersRequest struct {
	Status string `form:"status,optional" example:"matched,paid"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// PageRequest 分頁查詢。
type PageRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// IDPathRequest 只帶路徑參數 id 的請求。
type IDPathRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// CryptoWithdrawRequest 商家 USDT 提領（下發）申請；須附二次驗證碼。
type CryptoWithdrawRequest struct {
	ToAddress string `json:"toAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"` // Tron Base58Check 地址
	// Amount 自可用額度鎖定的總額（含平台手續費與網路費）：十進位正數字串，最多 6 位小數，最低 10 USDT，
	// 且須大於手續費加網路費。鏈上送出 Amount - 手續費 - 網路費。
	Amount string `json:"amount" example:"10"`
	// ExpectedFee 畫面顯示的平台手續費；有帶且與目前設定不同時回 409，不建立提幣。
	ExpectedFee string `json:"expectedFee,optional" example:"1"`
	// ExpectedNetworkFee 畫面顯示的鏈上網路費（必填）；空白或無效回 400，與目前設定不同時回 409，不建立提幣。
	ExpectedNetworkFee string `json:"expectedNetworkFee" example:"0.5"`
	TOTPCode           string `json:"totpCode,optional" example:"123456"` // 6 位數二次驗證碼；未帶時回 400
}

// ChangePaymentMethodRequest 更換本人唯一啟用中的收款帳戶；須附二次驗證碼。type 由伺服器固定為 bank_transfer。
type ChangePaymentMethodRequest struct {
	ID            int64  `path:"id" swaggerignore:"true"`
	BankName      string `json:"bankName" example:"台灣銀行"`               // 去除前後空白後必填，最多 100 字
	AccountName   string `json:"accountName" example:"王小明"`             // 去除前後空白後必填，最多 100 字
	AccountNumber string `json:"accountNumber" example:"123-456789012"` // 去除前後空白後必填，最多 50 字，只允許數字與連字號
	TOTPCode      string `json:"totpCode,optional" example:"123456"`    // 6 位數二次驗證碼；未帶時回 400
}

// ChangePaymentMethodResponse 更換收款帳戶的結果。
type ChangePaymentMethodResponse struct {
	// ID 新的收款帳戶 id（之後成立的訂單使用此帳戶）。
	ID int64 `json:"id" example:"2"`
	// ActiveOrderCount 本人為賣方的進行中訂單（matched、paid、releasing）筆數；這些訂單仍使用更換前的收款帳戶。
	ActiveOrderCount int64 `json:"activeOrderCount" example:"1"`
}

// ListLedgersRequest 商家 USDT 帳本流水查詢。
type ListLedgersRequest struct {
	// Category 流水分類：deposit 充值、lock 掛單與訂單的鎖定與解除、release 放行轉出、withdraw 提幣（含提幣的鎖定與解除、手續費、網路費）；未帶為全部。
	Category string `form:"category,optional" example:"deposit" enums:"deposit,lock,release,receive,withdraw"`
	// Ref 關聯單號搜尋：前綴比對（輸入完整單號即精確），區分大小寫，至多 30 字元；未帶為不搜尋。
	Ref    string `form:"ref,optional" example:"P2P20261209"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// WSTicketResponse 商家後台 WebSocket 連線票券：以 GET /ws/merchant?ticket=<ticket> 連線，只能使用一次。
type WSTicketResponse struct {
	Ticket    string `json:"ticket" example:"q3Vn0b2c9cWm8YJ7xg5yq0m3e2b6r1t4u8w9z0a1b2c"`
	ExpiresIn int64  `json:"expiresIn" example:"30"` // 票券有效秒數
}
