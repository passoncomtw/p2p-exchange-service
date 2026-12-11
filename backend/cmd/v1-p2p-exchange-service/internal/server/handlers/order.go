package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	"p2p-exchange/internal/response"
)

type OrderHandler struct {
	svc order_service.OrderService
}

func NewOrderHandler(svc order_service.OrderService) *OrderHandler {
	return &OrderHandler{svc: svc}
}

// Create 建立訂單（接單）。
//
//	@Summary		建立訂單（接單）
//	@Description	以新台幣金額（fiatAmount，正整數）下單，不收手續費；可得 USDT 依掛單單價換算並無條件捨去至 18 位小數。
//	@Description	fiatAmount 須落在掛單與系統的單筆上下限內，換算數量不可超過掛單剩餘量；不可接自己的掛單。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.CreateOrderRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.CreateOrderResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、驗證失敗或掛單不可交易"
//	@Failure		403	{object}	response.ErrorBody	"下單功能已被後台暫停（訊息含原因），或未通過實名認證（body code 40303）"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders [post]
func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req app_interface.CreateOrderRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	resp, err := h.svc.Create(r.Context(), uid, req)
	if err != nil {
		writeAppError(w, r, err)
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// List 查詢目前使用者的訂單列表。
//
//	@Summary		查詢訂單列表
//	@Description	role 為 buyer / seller 時只回該身分的訂單；留空則買賣雙方皆含。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query		app_interface.ListOrdersRequest	false	"查詢條件"
//	@Success		200		{object}	response.Body{data=app_interface.ListOrdersResponse}
//	@Failure		400		{object}	response.ErrorBody
//	@Router			/app/orders [get]
func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	var req app_interface.ListOrdersRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	resp, err := h.svc.List(r.Context(), uid, req)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Get 查詢訂單詳情。
//
//	@Summary		查詢訂單詳情
//	@Description	只能查詢本人為買方或賣方的訂單。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=app_interface.OrderItem}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders/{id} [get]
func (h *OrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	var req app_interface.GetOrderRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), ctxUID(r), req.ID)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Pay 標記已付款。
//
//	@Summary		標記已付款
//	@Description	訂單必須為 matched 狀態，成功後轉為 paid。綠界付款的訂單（paymentChannel=ecpay）不可手動標記，回 400。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders/{id}/pay [put]
func (h *OrderHandler) Pay(w http.ResponseWriter, r *http.Request) {
	var req app_interface.UpdateOrderPathRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	if err := h.svc.Pay(r.Context(), uid, req.ID); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
}

// Confirm 放行訂單。
//
//	@Summary		放行訂單
//	@Description	訂單必須為待放行（paid，或建立時已有放行期限的 matched）且呼叫者為賣方，成功後轉為 completed；
//	@Description	部署前遺留、沒有放行期限的 matched 訂單回 400。依實付金額換算的數量（沒有實付金額時為訂單數量）放行給買方，
//	@Description	未放行的數量退回掛單（掛單已下架或完成時解除鎖定）。放行不可撤回；同一訂單只會放行一次。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤，或訂單不是待放行"
//	@Failure		403	{object}	response.ErrorBody	"呼叫者不是賣方"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單狀態已變更，或沒有可放行的數量"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders/{id}/confirm [put]
func (h *OrderHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	var req app_interface.UpdateOrderPathRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	if err := h.svc.Confirm(r.Context(), uid, req.ID); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
}

// Cancel 取消訂單。
//
//	@Summary		取消訂單
//	@Description	僅 matched 狀態可取消。綠界付款的訂單（paymentChannel=ecpay）只有買方可取消，賣方回 400。
//	@Tags			app-orders
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"訂單 ID"	Example(1)
//	@Param			request	body	app_interface.CancelOrderRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/orders/{id}/cancel [put]
func (h *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	var req app_interface.CancelOrderRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	if err := h.svc.Cancel(r.Context(), uid, req); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
}
