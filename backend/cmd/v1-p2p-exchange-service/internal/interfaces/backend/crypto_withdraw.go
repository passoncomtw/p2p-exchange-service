package backend_interface

// ListCryptoWithdrawalsRequest 後台下發（USDT 提幣）列表查詢。
type ListCryptoWithdrawalsRequest struct {
	// Tab 分頁籤：pending_review 待審核、auto 自動通過、processed 已人工通過或駁回、all 全部（預設）。
	Tab    string `form:"tab,optional,default=all" default:"all" example:"pending_review" enums:"pending_review,auto,processed,all"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"` // 1-100；小於 1 時為 20，超過 100 時為 100
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// CryptoWithdrawalIDRequest 只帶路徑參數 id（提幣 ID）的請求。
type CryptoWithdrawalIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// RejectCryptoWithdrawalRequest 駁回提幣。Reason 會顯示給使用者，去除前後空白後須為 1-100 字；審核人一律取自授權中介層。
type RejectCryptoWithdrawalRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Reason string `json:"reason" example:"收款地址有誤"`
}

// CryptoWithdrawalReviewItem 後台下發列表單筆。
//
// Amount 為使用者鎖定的總額；Fee 為平台手續費；NetworkFee 為鏈上網路費；ReceiveAmount = Amount - Fee - NetworkFee 為鏈上送出的數量。
type CryptoWithdrawalReviewItem struct {
	ID            int64  `json:"id" example:"1"`
	OrderNo       string `json:"orderNo" example:"CW20261209012345678901"`
	UserID        int64  `json:"userId" example:"12"`
	Username      string `json:"username" example:"0912345678"`
	Amount        string `json:"amount" example:"150"`
	Fee           string `json:"fee" example:"1"`
	NetworkFee    string `json:"networkFee" example:"0.5"`
	ReceiveAmount string `json:"receiveAmount" example:"148.5"`
	ToAddress     string `json:"toAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	// Status pending_review 待審核 / approved 已通過待出金 / sending、broadcasting 出金處理中 / confirmed 已完成 /
	// failed 出金失敗（已退回可用） / rejected 已駁回（已退回可用）。
	Status string `json:"status" example:"pending_review" enums:"pending_review,approved,sending,broadcasting,confirmed,failed,rejected"`
	// ApprovalMode auto 自動通過 / manual 人工通過 / legacy 升級前的既有提領；待審核與駁回為 null。
	ApprovalMode *string `json:"approvalMode" example:"manual" enums:"auto,manual,legacy"`
	ReviewerName *string `json:"reviewerName" example:"財務王小明"`                      // 審核人；未經人工審核時為 null
	ReviewedAt   *string `json:"reviewedAt" example:"2026-12-09T04:00:00Z"`         // 審核時間；未經人工審核時為 null
	RejectReason *string `json:"rejectReason" example:"收款地址有誤"`                     // 駁回原因；未駁回時為 null
	TxHash       *string `json:"txHash" example:"9f2c1b7e5a3d4c8b6e0f1a2b3c4d5e6f"` // 尚未送出時為 null
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
	ConfirmedAt  *string `json:"confirmedAt" example:"2026-12-09T04:10:00Z"` // 尚未完成時為 null
}

// ListCryptoWithdrawalsResponse 後台下發列表。
type ListCryptoWithdrawalsResponse struct {
	List  []CryptoWithdrawalReviewItem `json:"list"`
	Total int64                        `json:"total" example:"1"`
}
