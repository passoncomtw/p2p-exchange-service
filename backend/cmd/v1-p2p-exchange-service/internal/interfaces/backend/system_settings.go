package backend_interface

import "p2p-exchange/internal/money"

// UpdateSystemSettingsRequest 修改系統設定：整份取代，所有欄位皆必填（缺欄回 400）。
// 金額為十進位字串、小數最多 4 位；單筆上下限與信用卡充值上下限為 TWD，提幣手續費與自動通過門檻為 USDT。
// 操作人一律取自授權中介層，不在此結構出現。
type UpdateSystemSettingsRequest struct {
	PaymentTimeLimitMinutes      int64        `json:"paymentTimeLimitMinutes" example:"15"`                            // 付款時限（分鐘），5-60
	ReleaseTimeoutMinutes        int64        `json:"releaseTimeoutMinutes" example:"15"`                              // 放行逾時（分鐘），5-60
	OrderMinFiat                 money.Amount `json:"orderMinFiat" swaggertype:"string" example:"500"`                 // 單筆下限（TWD），>= 1
	OrderMaxFiat                 money.Amount `json:"orderMaxFiat" swaggertype:"string" example:"500000"`              // 單筆上限（TWD），>= 下限且 <= 100000000
	MaxActiveOrders              int64        `json:"maxActiveOrders" example:"1"`                                     // 同時進行中訂單上限，1-100
	MaxDailyCancellations        int64        `json:"maxDailyCancellations" example:"3"`                               // 每日取消上限，1-100
	WithdrawFee                  money.Amount `json:"withdrawFee" swaggertype:"string" example:"1"`                    // 提幣平台手續費（USDT），>= 0
	WithdrawAutoApproveThreshold money.Amount `json:"withdrawAutoApproveThreshold" swaggertype:"string" example:"100"` // 小額提幣自動通過門檻（USDT），>= 0
	CardDepositMinFiat           money.Amount `json:"cardDepositMinFiat" swaggertype:"string" example:"100"`           // 信用卡充值下限（TWD），>= 1
	CardDepositMaxFiat           money.Amount `json:"cardDepositMaxFiat" swaggertype:"string" example:"50000"`         // 信用卡充值上限（TWD），>= 下限且 <= 100000000
}

// SystemSettingsResponse 目前的系統設定。updatedBy 為最後修改的管理員 ID，從未修改過時為 null。
type SystemSettingsResponse struct {
	PaymentTimeLimitMinutes      int64        `json:"paymentTimeLimitMinutes" example:"15"`
	ReleaseTimeoutMinutes        int64        `json:"releaseTimeoutMinutes" example:"15"`
	OrderMinFiat                 money.Amount `json:"orderMinFiat" swaggertype:"string" example:"500"`
	OrderMaxFiat                 money.Amount `json:"orderMaxFiat" swaggertype:"string" example:"500000"`
	MaxActiveOrders              int64        `json:"maxActiveOrders" example:"1"`
	MaxDailyCancellations        int64        `json:"maxDailyCancellations" example:"3"`
	WithdrawFee                  money.Amount `json:"withdrawFee" swaggertype:"string" example:"1"`
	WithdrawAutoApproveThreshold money.Amount `json:"withdrawAutoApproveThreshold" swaggertype:"string" example:"100"`
	CardDepositMinFiat           money.Amount `json:"cardDepositMinFiat" swaggertype:"string" example:"100"`
	CardDepositMaxFiat           money.Amount `json:"cardDepositMaxFiat" swaggertype:"string" example:"50000"`
	UpdatedBy                    *int64       `json:"updatedBy" example:"1"`
	UpdatedAt                    string       `json:"updatedAt" example:"2026-12-08T09:02:00Z"`
}
