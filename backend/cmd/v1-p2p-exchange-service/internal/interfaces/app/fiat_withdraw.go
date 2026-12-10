package app_interface

// FiatWithdrawRequest 建立 TWD 提領申請的請求。
// 金額以字串傳遞（避免浮點誤差），由 service 驗證格式與上下限。
type FiatWithdrawRequest struct {
	Amount      string `json:"amount" example:"1000"`              // 字串，範圍 100 ~ 100000 TWD
	BankCode    string `json:"bankCode" example:"004"`             // 3 位數字
	BankAccount string `json:"bankAccount" example:"123456789012"` // 6~20 位數字
	AccountName string `json:"accountName" example:"王小明"`
}

// FiatWithdrawResponse 提領申請建立結果（狀態固定為 pending，等待後台審核）。
type FiatWithdrawResponse struct {
	ID     int64  `json:"id" example:"1"`
	Status string `json:"status" example:"pending"` // 固定為 pending，等待後台審核
}
