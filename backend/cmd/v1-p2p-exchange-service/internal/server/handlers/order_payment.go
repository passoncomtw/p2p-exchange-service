package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	"p2p-exchange/internal/response"
)

// OrderPaymentHandler 購買訂單的綠界付款（App）。
type OrderPaymentHandler struct {
	svc orderpayment_service.OrderPaymentService
}

func NewOrderPaymentHandler(svc orderpayment_service.OrderPaymentService) *OrderPaymentHandler {
	return &OrderPaymentHandler{svc: svc}
}

// Create 建立訂單的綠界付款。
//
//	@Summary		建立訂單的綠界付款
//	@Description	只有該訂單的買方可呼叫，其他人（含賣方）回 404。訂單須為綠界付款（paymentChannel=ecpay）、matched 且未逾付款時限。
//	@Description	已有同方式的待付款嘗試時回傳原嘗試；改用另一種方式時原嘗試作廢。回傳綠界付款表單，前端以 POST form 將 formParams 送往 paymentUrl。
//	@Description	ATM 虛擬帳號繳費期限為 1 天；訂單只在綠界確認付款且金額相符時轉為 paid，付款時限內未確認仍會逾時。
//	@Description	回應另含付款頁一次性連結 pageUrl（GET /pay/ecpay/{token}）：5 分鐘內有效、開啟一次即失效，每次呼叫都產生新連結。無法產生連結時回 503。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int										true	"訂單 ID"	Example(1)
//	@Param			request	body	app_interface.CreateOrderPaymentRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.OrderPaymentFormResponse}
//	@Failure		400	{object}	response.ErrorBody	"付款方式錯誤、訂單非綠界付款、非待付款或已逾付款時限"
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"綠界付款未開放或暫時無法產生付款頁連結"
//	@Router			/app/orders/{id}/payment [post]
func (h *OrderPaymentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req app_interface.CreateOrderPaymentRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.CreatePayment(r.Context(), ctxUID(r), req.ID, req.Method)
	writeAppResult(w, r, resp, err)
}

// Get 查詢訂單的綠界付款。
//
//	@Summary		查詢訂單的綠界付款
//	@Description	只有該訂單的買方可呼叫，其他人（含賣方）回 404。回傳最新一筆付款嘗試；ATM 取號完成後才有銀行代碼、虛擬帳號與繳費期限。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=app_interface.OrderPaymentResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在或尚未建立付款"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders/{id}/payment [get]
func (h *OrderPaymentHandler) Get(w http.ResponseWriter, r *http.Request) {
	var req app_interface.GetOrderRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.GetPayment(r.Context(), ctxUID(r), req.ID)
	writeAppResult(w, r, resp, err)
}
