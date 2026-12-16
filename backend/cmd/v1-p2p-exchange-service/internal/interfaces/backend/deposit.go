package backend_interface

// ListCryptoDepositsRequest 後台鏈上充值列表查詢。
type ListCryptoDepositsRequest struct {
	// Status 狀態篩選：pending 等待區塊確認、confirmed 已入帳、failed 失敗；未帶或 all 為全部。
	Status string `form:"status,optional,default=all" default:"all" example:"confirmed" enums:"pending,confirmed,failed,all"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"` // 1-100；小於 1 時為 20，超過 100 時為 100
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// CryptoDepositItem 後台鏈上充值列表單筆。
type CryptoDepositItem struct {
	ID       int64  `json:"id" example:"1"`
	OrderNo  string `json:"orderNo" example:"CD20261209012345678901"` // 充值訂單編號
	UserID   int64  `json:"userId" example:"12"`
	Username string `json:"username" example:"0912345678"`
	// DepositAddress 使用者的專屬充值地址；轉入熱錢包並以 memo 對應的舊資料為 null。
	DepositAddress *string `json:"depositAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	Currency       string  `json:"currency" example:"USDT"`
	Amount         string  `json:"amount" example:"150"`
	TxHash         string  `json:"txHash" example:"9f2c1b7e5a3d4c8b6e0f1a2b3c4d5e6f"`
	// Status pending 等待區塊確認 / confirmed 已入帳 / failed 失敗。
	Status      string  `json:"status" example:"confirmed" enums:"pending,confirmed,failed"`
	CreatedAt   string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
	ConfirmedAt *string `json:"confirmedAt" example:"2026-12-09T03:05:00Z"` // 尚未入帳時為 null
}

// ListCryptoDepositsResponse 後台鏈上充值列表。
type ListCryptoDepositsResponse struct {
	List  []CryptoDepositItem `json:"list"`
	Total int64               `json:"total" example:"1"`
}

// ListFiatDepositsRequest 後台信用卡充值列表查詢。
type ListFiatDepositsRequest struct {
	// Status 對外狀態篩選：waiting_payment 待付款、awaiting_result 等待結果、credited 已入帳、incomplete 未完成；未帶或 all 為全部。
	Status string `form:"status,optional,default=all" default:"all" example:"credited" enums:"waiting_payment,awaiting_result,credited,incomplete,all"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"` // 1-100；小於 1 時為 20，超過 100 時為 100
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// FiatDepositItem 後台信用卡充值列表單筆。
//
// Amount 為訂單新台幣金額；PaidAmount 為綠界查詢確認的實付新台幣；ExchangeRate 為建單時固定的匯率（1 USDT 的新台幣價）；
// LockedUSDT 為建單鎖定的 USDT，CreditedUSDT 為實際入帳的 USDT。改版前的舊單沒有匯率與鎖定欄位，這些欄位為 null。
type FiatDepositItem struct {
	ID              int64   `json:"id" example:"1"`
	MerchantTradeNo string  `json:"merchantTradeNo" example:"FD20261209010203"` // 訂單號（平台交易編號）
	UserID          int64   `json:"userId" example:"12"`
	Username        string  `json:"username" example:"0912345678"`
	Amount          string  `json:"amount" example:"1000"`
	PaidAmount      *string `json:"paidAmount" example:"1000"`
	ExchangeRate    *string `json:"exchangeRate" example:"32.5"`
	LockedUSDT      *string `json:"lockedUsdt" example:"30.769230769230769230"`
	CreditedUSDT    *string `json:"creditedUsdt" example:"30.769230769230769230"`
	EcpayOrderNo    *string `json:"ecpayOrderNo" example:"2612090102031234"` // 綠界交易編號；尚未取得時為 null
	// Status 對外狀態：waiting_payment 待付款 / awaiting_result 等待結果 / credited 已入帳 / incomplete 未完成 / cancelled 已取消。
	Status    string  `json:"status" example:"credited" enums:"waiting_payment,awaiting_result,credited,incomplete,cancelled"`
	CreatedAt string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
	ExpiresAt *string `json:"expiresAt" example:"2026-12-09T03:30:00Z"` // 舊單為 null
	PaidAt    *string `json:"paidAt" example:"2026-12-09T03:05:00Z"`    // 尚未入帳時為 null
}

// ListFiatDepositsResponse 後台信用卡充值列表。
type ListFiatDepositsResponse struct {
	List  []FiatDepositItem `json:"list"`
	Total int64             `json:"total" example:"1"`
}

// CancelFiatDepositRequest 後台取消信用卡充值訂單。
type CancelFiatDepositRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}
