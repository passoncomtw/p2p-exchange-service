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
