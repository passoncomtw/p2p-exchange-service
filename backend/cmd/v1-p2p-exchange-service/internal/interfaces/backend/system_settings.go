package backend_interface

import "p2p-exchange/internal/money"

// UpdateSystemSettingsRequest 修改系統設定：整份取代，所有欄位皆必填（缺欄回 400）。
// 金額為十進位字串、小數最多 4 位；單筆上下限與信用卡充值上下限為 TWD，提幣手續費、網路費與自動通過門檻為 USDT。
// 提幣手續費加網路費須小於最低提幣數量（提幣資訊的 minAmount）。
// rateSource 只能是 binance_currency 或 binance_fiat_price（各自對應程式寫死的幣安網址）。
// 操作人一律取自授權中介層，不在此結構出現。
type UpdateSystemSettingsRequest struct {
	PaymentTimeLimitMinutes      int64        `json:"paymentTimeLimitMinutes" example:"15"`                            // 付款時限（分鐘），5-60
	ReleaseTimeoutMinutes        int64        `json:"releaseTimeoutMinutes" example:"15"`                              // 放行逾時（分鐘），5-60
	OrderMinFiat                 money.Amount `json:"orderMinFiat" swaggertype:"string" example:"500"`                 // 單筆下限（TWD），>= 1
	OrderMaxFiat                 money.Amount `json:"orderMaxFiat" swaggertype:"string" example:"500000"`              // 單筆上限（TWD），>= 下限且 <= 100000000
	MaxActiveOrders              int64        `json:"maxActiveOrders" example:"1"`                                     // 同時進行中訂單上限，1-100
	MaxDailyCancellations        int64        `json:"maxDailyCancellations" example:"3"`                               // 每日取消上限，1-100
	WithdrawFee                  money.Amount `json:"withdrawFee" swaggertype:"string" example:"1"`                    // 提幣平台手續費（USDT），>= 0
	WithdrawNetworkFee           money.Amount `json:"withdrawNetworkFee" swaggertype:"string" example:"0.5"`           // 提幣鏈上網路費（USDT），>= 0；與手續費合計須小於最低提幣數量
	WithdrawAutoApproveThreshold money.Amount `json:"withdrawAutoApproveThreshold" swaggertype:"string" example:"100"` // 小額提幣自動通過門檻（USDT），>= 0
	CardDepositMinFiat           money.Amount `json:"cardDepositMinFiat" swaggertype:"string" example:"100"`           // 信用卡充值下限（TWD），>= 1
	CardDepositMaxFiat           money.Amount `json:"cardDepositMaxFiat" swaggertype:"string" example:"50000"`         // 信用卡充值上限（TWD），>= 下限且 <= 100000000

	// 使用中的匯率來源
	RateSource string `json:"rateSource,options=binance_currency|binance_fiat_price" enums:"binance_currency,binance_fiat_price" example:"binance_fiat_price"`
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
	WithdrawNetworkFee           money.Amount `json:"withdrawNetworkFee" swaggertype:"string" example:"0.5"`
	WithdrawAutoApproveThreshold money.Amount `json:"withdrawAutoApproveThreshold" swaggertype:"string" example:"100"`
	CardDepositMinFiat           money.Amount `json:"cardDepositMinFiat" swaggertype:"string" example:"100"`
	CardDepositMaxFiat           money.Amount `json:"cardDepositMaxFiat" swaggertype:"string" example:"50000"`
	RateSource                   string       `json:"rateSource" enums:"binance_currency,binance_fiat_price" example:"binance_fiat_price"`
	UpdatedBy                    *int64       `json:"updatedBy" example:"1"`
	UpdatedAt                    string       `json:"updatedAt" example:"2026-12-08T09:02:00Z"`
	ExchangeRateStatus
}

// ExchangeRateStatus 匯率同步狀態（唯讀，不在 PUT 的欄位內）。
// rateAvailable 為使用中來源在 180 分鐘內是否有成功同步；exchangeRates 依來源列出最近一次同步與最近一次成功。
type ExchangeRateStatus struct {
	RateAvailable bool                       `json:"rateAvailable" example:"true"`
	ExchangeRates []ExchangeRateSourceStatus `json:"exchangeRates"`
}

// ExchangeRateSourceStatus 單一匯率來源的同步狀態；從未同步過的欄位為 null。時間為 RFC 3339。
type ExchangeRateSourceStatus struct {
	Source          string  `json:"source" enums:"binance_currency,binance_fiat_price" example:"binance_fiat_price"`
	LastSyncAt      *string `json:"lastSyncAt" example:"2026-12-09T03:00:00Z"`               // 最近一次同步時間
	LastSyncSuccess *bool   `json:"lastSyncSuccess" example:"true"`                          // 最近一次同步是否成功
	LastError       *string `json:"lastError" example:"http_status: 503"`                    // 最近一次同步失敗的摘要，成功時為 null
	LastSuccessAt   *string `json:"lastSuccessAt" example:"2026-12-09T03:00:00Z"`            // 最近一次成功的時間
	LastSuccessRate *string `json:"lastSuccessRate" swaggertype:"string" example:"32.5"`     // 最近一次成功的匯率（1 USDT 可換多少 TWD）
	LastSuccessRaw  *string `json:"lastSuccessRawRate" swaggertype:"string" example:"32.97"` // 最近一次成功的端點原始值
}
