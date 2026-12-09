package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	"p2p-exchange/internal/response"
)

// BackendPaymentAnomalyHandler 後台付款異常查詢。
type BackendPaymentAnomalyHandler struct {
	svc paymentanomaly_service.PaymentAnomalyService
}

func NewBackendPaymentAnomalyHandler(svc paymentanomaly_service.PaymentAnomalyService) *BackendPaymentAnomalyHandler {
	return &BackendPaymentAnomalyHandler{svc: svc}
}

// List 後台查詢付款異常列表。
//
//	@Summary		後台查詢付款異常列表
//	@Description	需人工處理的付款紀錄，依建立時間新到舊。late_payment：訂單已不在待付款或付款嘗試已非有效時收到付款；
//	@Description	amount_mismatch：綠界確認的付款金額與應付金額不符（充值訂單為多付或實付換算為 0）；
//	@Description	wrong_payment_type：充值訂單的付款方式不是信用卡；callback_missing：充值訂單逾期後綠界查詢為已付款，但寬限時間內未收到付款通知。
//	@Description	orderId 為空代表信用卡充值訂單。權限同後台訂單查詢。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListPaymentAnomaliesRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListPaymentAnomaliesResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/payment-anomalies [get]
func (h *BackendPaymentAnomalyHandler) List(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendListPaymentAnomaliesRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req.Limit, req.Offset)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}
