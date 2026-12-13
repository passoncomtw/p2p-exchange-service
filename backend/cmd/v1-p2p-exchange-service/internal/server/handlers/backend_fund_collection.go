package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	backendfundcollection_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_fund_collection"
	"p2p-exchange/internal/response"
)

// BackendFundCollectionHandler 後台資金歸集（觸發、查詢；僅超級管理員）。
type BackendFundCollectionHandler struct {
	svc backendfundcollection_service.FundCollectionAdminService
}

func NewBackendFundCollectionHandler(svc backendfundcollection_service.FundCollectionAdminService) *BackendFundCollectionHandler {
	return &BackendFundCollectionHandler{svc: svc}
}

// Trigger 手動觸發資金歸集。
//
//	@Summary		手動觸發資金歸集
//	@Description	建立一筆 manual 類型的歸集請求（status=pending），由 collector 程序輪詢後執行。僅超級管理員可呼叫。
//	@Tags			backend-fund-collection
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.TriggerFundCollectionResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fund-collection/trigger [post]
func (h *BackendFundCollectionHandler) Trigger(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Trigger(r.Context(), admin.User.ID)
	writeResult(w, r, resp, err)
}

// List 歸集請求列表。
//
//	@Summary		資金歸集請求列表
//	@Description	依建立時間倒序分頁列出歸集請求（limit 預設 20、上限 100），回傳 total。僅超級管理員可呼叫。
//	@Tags			backend-fund-collection
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListFundCollectionRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListFundCollectionResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fund-collection [get]
func (h *BackendFundCollectionHandler) List(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListFundCollectionRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// Get 歸集請求詳情。
//
//	@Summary		資金歸集請求詳情
//	@Description	取得指定 id 的歸集請求，含每筆地址的歸集記錄。僅超級管理員可呼叫。
//	@Tags			backend-fund-collection
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"歸集請求 id"
//	@Success		200	{object}	response.Body{data=backend_interface.GetFundCollectionResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限"
//	@Failure		404	{object}	response.ErrorBody	"歸集請求不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fund-collection/{id} [get]
func (h *BackendFundCollectionHandler) Get(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.FundCollectionIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), req.ID)
	writeResult(w, r, resp, err)
}
