package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	perm "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	"p2p-exchange/internal/response"
)

// BackendPaymentAnomalyHandler 後台付款異常查詢與標記處理。處理人一律取自授權中介層放入的目前管理員，不接受 request body 指定。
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
//	@Description	wrong_payment_type：充值訂單實際付款方式與建立時選擇的付款方式（信用卡或 ATM）不符；callback_missing：充值訂單逾期後綠界查詢為已付款，但寬限時間內未收到付款通知。
//	@Description	orderId 為空代表充值訂單。status 篩選處理狀態（pending 待處理、resolved 已處理），type 篩選異常類型，空白為不篩選；
//	@Description	其他值回 400。total 為符合篩選條件的總筆數。權限同後台訂單查詢。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListPaymentAnomaliesRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListPaymentAnomaliesResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或篩選條件不正確"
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
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// Resolve 將付款異常標記為已處理。
//
//	@Summary		標記付款異常為已處理
//	@Description	只記錄處理人、時間與說明，不會移動任何款項，也不會變更錢包、訂單或充值訂單；已處理的異常不會改回待處理。
//	@Description	說明去除前後空白後須為 1-200 字，超過不截斷而是回 400。需訂單操作權限（超級管理員、客服）；
//	@Description	沒有訂單編號（信用卡充值）的異常另需錢包操作權限，因此客服只能處理訂單的異常。
//	@Description	處理人與時間取自目前登入的管理員。並發或重複處理只有一筆生效，其餘回 409。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int												true	"付款異常 ID"	Example(1)
//	@Param			request	body	backend_interface.ResolvePaymentAnomalyRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"說明不合規定"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限、無權處理信用卡充值的異常或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"付款異常不存在"
//	@Failure		409	{object}	response.ErrorBody	"已非待處理狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/payment-anomalies/{id}/resolve [post]
func (h *BackendPaymentAnomalyHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.ResolvePaymentAnomalyRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	writeResult(w, r, nil, h.svc.Resolve(r.Context(), admin.User.ID, perm.Role(admin.User.Role), req.ID, req.Note))
}
