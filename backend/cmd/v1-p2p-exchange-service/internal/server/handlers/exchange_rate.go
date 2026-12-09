package handlers

import (
	"net/http"

	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
)

type ExchangeRateHandler struct {
	svc exchangerate_service.ExchangeRateService
}

func NewExchangeRateHandler(svc exchangerate_service.ExchangeRateService) *ExchangeRateHandler {
	return &ExchangeRateHandler{svc: svc}
}

// Get 查詢目前使用中的 USDT／新台幣匯率。
//
//	@Summary		查詢 USDT／新台幣匯率
//	@Description	回傳使用中來源最近一次成功同步的匯率（1 USDT 可換多少 TWD）與同步時間；每小時自幣安同步。
//	@Description	使用中來源超過 180 分鐘沒有成功同步時 available 為 false，且不回傳 rate 與 updatedAt。
//	@Tags			app-exchange-rate
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.ExchangeRateResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/exchange-rate [get]
func (h *ExchangeRateHandler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.AppRate(r.Context())
	writeResult(w, r, resp, err)
}
