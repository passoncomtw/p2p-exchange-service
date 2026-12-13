package app_interface

// CryptoWithdrawRequest 鏈上 USDT 提幣申請；提幣歸屬人取自 JWT，不接受呼叫端指定。
type CryptoWithdrawRequest struct {
	ToAddress string `json:"toAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"` // Tron Base58Check 地址
	// Amount 自可用額度鎖定的總額（含平台手續費與網路費）：十進位正數字串，最多 6 位小數，最低 10 USDT，
	// 且須大於手續費加網路費。鏈上送出 Amount - 手續費 - 網路費。
	Amount string `json:"amount" example:"10"`
	// ExpectedFee 畫面顯示的平台手續費；有帶且與目前設定不同時回 409，不建立提幣。
	ExpectedFee string `json:"expectedFee,optional" example:"1"`
	// ExpectedNetworkFee 畫面顯示的鏈上網路費（必填）；空白或無效回 400，與目前設定不同時回 409，不建立提幣。
	ExpectedNetworkFee string `json:"expectedNetworkFee" example:"0.5"`
}

// 對外提幣狀態。
const (
	// CryptoWithdrawStatusReviewing 審核中。
	CryptoWithdrawStatusReviewing = "reviewing"
	// CryptoWithdrawStatusProcessing 已通過，出金處理中。
	CryptoWithdrawStatusProcessing = "processing"
	// CryptoWithdrawStatusCompleted 已完成（鏈上確認）。
	CryptoWithdrawStatusCompleted = "completed"
	// CryptoWithdrawStatusRejected 已駁回，全額退回可用。
	CryptoWithdrawStatusRejected = "rejected"
	// CryptoWithdrawStatusFailed 出金失敗，全額退回可用。
	CryptoWithdrawStatusFailed = "failed"
)

type AppListCryptoWithdrawalsRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// CryptoWithdrawalItem 單筆鏈上提幣記錄（App 與商家共用）。
//
// Amount 為自可用額度鎖定的總額；Fee 為平台手續費；NetworkFee 為鏈上網路費（兩者皆建立時保存在單上，從 Amount 內扣）；
// ReceiveAmount = Amount - Fee - NetworkFee 為鏈上送出的數量。
type CryptoWithdrawalItem struct {
	ID            int64   `json:"id" example:"1"`
	OrderNo       string  `json:"orderNo" example:"CW20261209012345678901"`
	Amount        string  `json:"amount" example:"10"`
	Fee           string  `json:"fee" example:"1"`
	NetworkFee    string  `json:"networkFee" example:"0.5"`
	ReceiveAmount string  `json:"receiveAmount" example:"8.5"`
	ToAddress     string  `json:"toAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	Status        string  `json:"status" example:"reviewing" enums:"reviewing,processing,completed,rejected,failed"` // reviewing 審核中 / processing 出金處理中 / completed 已完成 / rejected 已駁回 / failed 出金失敗
	RejectReason  *string `json:"rejectReason" example:"收款地址有誤"`                                                     // 駁回原因；未駁回時為 null
	TxHash        *string `json:"txHash" example:"9f2c1b7e5a3d4c8b6e0f1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f"` // 尚未送出時為 null
	CreatedAt     string  `json:"createdAt" example:"2026-12-09T04:30:00Z"`
	ConfirmedAt   *string `json:"confirmedAt" example:"2026-12-09T04:35:00Z"` // 尚未完成時為 null
}

type AppListCryptoWithdrawalsResponse struct {
	List  []CryptoWithdrawalItem `json:"list"`
	Total int64                  `json:"total" example:"1"`
}

// CryptoWithdrawInfoResponse 建立提幣前顯示的費用資訊；預估到帳 = 輸入數量 - Fee - NetworkFee。
type CryptoWithdrawInfoResponse struct {
	Currency   string `json:"currency" example:"USDT"`
	Network    string `json:"network" example:"TRC20"`
	Fee        string `json:"fee" example:"1"`          // 平台手續費（USDT），建立時保存在單上
	NetworkFee string `json:"networkFee" example:"0.5"` // 鏈上網路費（USDT），建立時保存在單上；送出時以 expectedNetworkFee 帶入
	MinAmount  string `json:"minAmount" example:"10"`   // 單筆最低數量（含手續費與網路費）
}
