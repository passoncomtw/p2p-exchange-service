package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	"p2p-exchange/internal/response"
)

// BackendOrderHandler 營運訂單管理：列表、詳情、催辦放行與強制取消。
type BackendOrderHandler struct {
	svc backend_order_service.BackendOrderService
}

func NewBackendOrderHandler(svc backend_order_service.BackendOrderService) *BackendOrderHandler {
	return &BackendOrderHandler{svc: svc}
}

// List 後台查詢訂單列表。
//
//	@Summary		後台查詢訂單列表
//	@Description	依 tab 與 status 篩選並分頁（新到舊，total 為總筆數），兩者同時指定時皆須符合。
//	@Description	tab：matched、paid（皆不含放行逾時）、overdue（matched 或 paid 且超過放行期限）、completed、cancelled、timeout；其他值回 400。
//	@Description	limit 為 1-100、offset 不可為負，否則回 400。每筆附放行期限、是否放行逾時與最近一次催辦時間，以及賣方、買方顯示名稱 sellerName、buyerName（商家為商戶名稱，帳號名即手機號碼時遮蔽中間四碼）。
//	@Tags			backend-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListOrdersRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListOrdersResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、分頁不在列舉內或分頁參數超出範圍"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/orders [get]
func (h *BackendOrderHandler) List(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendListOrdersRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// Get 後台查詢訂單詳情。
//
//	@Summary		後台查詢訂單詳情
//	@Description	訂單欄位、付款方式（paymentMethod）、綠界交易編號（gatewayTradeNo）、最近一次催辦時間、
//	@Description	處理紀錄（管理員操作附管理員名稱）與催辦紀錄。不含虛擬帳號、銀行代碼、付款連結、收款帳號與實名資料。
//	@Tags			backend-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=backend_interface.BackendOrderDetailResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/orders/{id} [get]
func (h *BackendOrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.OrderIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), req.ID)
	writeResult(w, r, resp, err)
}

// Remind 後台催辦放行。
//
//	@Summary		後台催辦放行
//	@Description	只適用放行逾時（matched 或 paid 且超過放行期限）的訂單；同一訂單 5 分鐘內只能催辦一次，並發催辦只會成功一次。
//	@Description	寫入催辦時間與催辦紀錄（操作人取自 Backend JWT）。不改變訂單狀態。
//	@Tags			backend-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單不是放行逾時，或 5 分鐘內已催辦"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/orders/{id}/remind [post]
func (h *BackendOrderHandler) Remind(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.OrderIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.svc.Remind(r.Context(), admin.User.ID, req.ID)
	writeResult(w, r, nil, err)
}

// ForceCancel 後台強制取消待付款訂單。
//
//	@Summary		後台強制取消待付款訂單
//	@Description	僅超級管理員（獨立權限）。只適用待付款（matched）且沒有待付款綠界付款嘗試的訂單；訂單轉為 cancelled，
//	@Description	佔用的額度依掛單狀態退回（與使用者取消相同）。reason 去除前後空白後須為 1-100 字，寫入取消原因，買賣雙方可見。
//	@Description	不計入買方的每日取消次數；同一交易寫入處理紀錄（操作人取自 Backend JWT）。
//	@Tags			backend-orders
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Param			request	body	backend_interface.ForceCancelOrderRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或原因不合規定"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單不是待付款，或付款進行中（由付款逾時處理）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/orders/{id}/force-cancel [post]
func (h *BackendOrderHandler) ForceCancel(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.ForceCancelOrderRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.svc.ForceCancel(r.Context(), admin.User.ID, req.ID, req.Reason)
	writeResult(w, r, nil, err)
}
