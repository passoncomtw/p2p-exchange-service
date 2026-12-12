package app_interface

// SystemSettingsResponse App 可唯讀查詢的交易限制（系統設定的子集）。
// 只列出下單與信用卡充值會套用的欄位；提幣門檻、匯率來源與修改人等後台欄位不在此回應中。
// 金額為 TWD 十進位字串。
type SystemSettingsResponse struct {
	PaymentTimeLimitMinutes int64  `json:"paymentTimeLimitMinutes" example:"15"` // 買家付款時限（分鐘）
	ReleaseTimeoutMinutes   int64  `json:"releaseTimeoutMinutes" example:"15"`   // 放行時限（分鐘）：下單時間加上此值為訂單的放行期限
	OrderMinFiat            string `json:"orderMinFiat" example:"500"`           // 單筆下限
	OrderMaxFiat            string `json:"orderMaxFiat" example:"500000"`        // 單筆上限
	MaxActiveOrders         int64  `json:"maxActiveOrders" example:"1"`          // 同時進行中訂單上限
	MaxDailyCancellations   int64  `json:"maxDailyCancellations" example:"3"`    // 每日取消上限
	CardDepositMinFiat      string `json:"cardDepositMinFiat" example:"100"`     // 充值下限（信用卡與 ATM 共用）
	CardDepositMaxFiat      string `json:"cardDepositMaxFiat" example:"50000"`   // 充值上限（信用卡與 ATM 共用）
}
