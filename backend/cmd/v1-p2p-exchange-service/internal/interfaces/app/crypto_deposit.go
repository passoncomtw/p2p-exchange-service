package app_interface

// GetCryptoDepositInfoResponse USDT 充值資訊：使用者將 USDT 轉入 Address 即可在交易固化後自動入帳。
// MemoRequired 為 false 時 Address 為該使用者的專屬地址，Memo 為空字串、轉帳不需帶 memo；
// MemoRequired 為 true 時 Address 為平台收款地址，轉帳時須在鏈上交易的 memo 欄位帶入 Memo 才能自動入帳。
type GetCryptoDepositInfoResponse struct {
	Address         string `json:"address" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	Memo            string `json:"memo"`                         // MemoRequired 為 true 時為 8 位小寫十六進位的 userID，否則為空字串
	MemoRequired    bool   `json:"memoRequired" example:"false"` // 轉帳是否必須帶 memo
	Network         string `json:"network" example:"nile"`
	Currency        string `json:"currency" example:"USDT"`
	ContractAddress string `json:"contractAddress" example:"TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"`
}

type AppListCryptoDepositsRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// CryptoDepositItem 單筆鏈上充值記錄（充值訂單）。OrderNo 與錢包帳本的關聯單號相同。
// Status: pending（等待區塊確認）/ confirmed（已入帳）/ failed（保留狀態值）。
type CryptoDepositItem struct {
	ID          int64   `json:"id" example:"1"`
	OrderNo     string  `json:"orderNo" example:"CD20261209123456789012"`
	Currency    string  `json:"currency" example:"USDT"`
	Amount      string  `json:"amount" example:"100.000000000000000000"`
	TxHash      string  `json:"txHash" example:"9f2c1b7e5a3d4c8b6e0f1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f"`
	Status      string  `json:"status" example:"confirmed" enums:"pending,confirmed,failed"` // pending / confirmed / failed
	ConfirmedAt *string `json:"confirmedAt" example:"2026-11-21T04:30:00Z"`                  // 尚未確認時為 null
	CreatedAt   string  `json:"createdAt" example:"2026-11-21T04:30:00Z"`
}

type AppListCryptoDepositsResponse struct {
	List  []CryptoDepositItem `json:"list"`
	Total int64               `json:"total" example:"1"`
}
