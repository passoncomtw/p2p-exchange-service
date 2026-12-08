package app_interface

// ExchangeRateResponse 目前使用中的 USDT／新台幣匯率。
// available 為 false 時（使用中來源超過 180 分鐘沒有成功同步）不回傳 rate 與 updatedAt。
type ExchangeRateResponse struct {
	Available bool    `json:"available" example:"true"`
	Source    string  `json:"source" enums:"binance_currency,binance_fiat_price" example:"binance_fiat_price"` // 使用中的匯率來源
	Rate      *string `json:"rate,omitempty" swaggertype:"string" example:"32.5"`                              // 1 USDT 可換多少 TWD，十進位字串
	UpdatedAt *string `json:"updatedAt,omitempty" example:"2026-12-09T03:00:00Z"`                              // 該匯率的同步時間（RFC 3339）
}
