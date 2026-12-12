package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

// BackendKYCHandler 營運後台的實名審核（超級管理員與客服；財務無權限）。
// 審核人與查看人一律取自授權中介層放入的目前管理員，不接受 request body 指定。
type BackendKYCHandler struct {
	svc kyc_service.KYCService
}

func NewBackendKYCHandler(svc kyc_service.KYCService) *BackendKYCHandler {
	return &BackendKYCHandler{svc: svc}
}

// ListKYC 實名審核列表。
//
//	@Summary		實名審核列表
//	@Description	可依狀態篩選，依送審時間倒序分頁（limit 預設 20、上限 100）。姓名只回遮罩結果 maskedName（保留首字與末字，
//	@Description	金鑰未設定或解密失敗時為空字串），不含完整姓名、身分證字號與照片，不寫查看紀錄；不含商家專屬帳號。
//	@Tags			backend-kyc
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListKYCRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListKYCResponse}
//	@Failure		400	{object}	response.ErrorBody	"狀態不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/kyc [get]
func (h *BackendKYCHandler) ListKYC(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListKYCRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// GetKYC 實名詳情。
//
//	@Summary		實名詳情
//	@Description	回傳姓名、完整身分證字號、照片格式與審核紀錄（審核人與時間）；照片內容另以照片端點取得。
//	@Description	每次查看都會先寫入查看紀錄（管理員、對象、時間），寫入失敗回 500 且不回資料。回應禁止快取。
//	@Description	實名功能未開放時回 503。
//	@Tags			backend-kyc
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"App 使用者 ID"	Example(12)
//	@Success		200	{object}	response.Body{data=backend_interface.KYCDetailResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"沒有實名資料"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"實名認證功能暫不開放"
//	@Router			/backend/kyc/{id} [get]
func (h *BackendKYCHandler) GetKYC(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.KYCIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), admin.User.ID, req.ID)
	writeNoStore(w)
	writeResult(w, r, resp, err)
}

// GetKYCPhoto 查看身分證照片。
//
//	@Summary		查看身分證照片
//	@Description	side 為 front（正面）或 back（反面）；回傳 MIME 類型與標準 base64。
//	@Description	每次查看都會先寫入查看紀錄，寫入失敗回 500 且不回資料。回應禁止快取。實名功能未開放時回 503。
//	@Tags			backend-kyc
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id		path	int		true	"App 使用者 ID"	Example(12)
//	@Param			side	path	string	true	"照片面"			Enums(front, back)
//	@Success		200	{object}	response.Body{data=backend_interface.KYCPhotoResponse}
//	@Failure		400	{object}	response.ErrorBody	"side 不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"沒有實名資料"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"實名認證功能暫不開放"
//	@Router			/backend/kyc/{id}/photos/{side} [get]
func (h *BackendKYCHandler) GetKYCPhoto(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.KYCPhotoRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.GetPhoto(r.Context(), admin.User.ID, req.ID, req.Side)
	writeNoStore(w)
	writeResult(w, r, resp, err)
}

// ApproveKYC 通過實名申請。
//
//	@Summary		通過實名申請
//	@Description	只有審核中（pending）可通過；通過後本版不可撤銷。審核人與時間寫入審核紀錄（與狀態變更同一交易）。
//	@Description	並發審核只有一筆生效，其餘回 409。實名功能未開放時回 503。
//	@Tags			backend-kyc
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"App 使用者 ID"	Example(12)
//	@Success		200	{object}	response.Body
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"沒有實名資料"
//	@Failure		409	{object}	response.ErrorBody	"不是審核中狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"實名認證功能暫不開放"
//	@Router			/backend/kyc/{id}/approve [post]
func (h *BackendKYCHandler) ApproveKYC(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.KYCIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	writeResult(w, r, nil, h.svc.Approve(r.Context(), admin.User.ID, req.ID))
}

// RejectKYC 駁回實名申請。
//
//	@Summary		駁回實名申請
//	@Description	只有審核中（pending）可駁回；原因去除前後空白後須為 1-100 字，會顯示給使用者，使用者可重新送出。
//	@Description	審核人、時間與原因寫入審核紀錄（與狀態變更同一交易）。並發審核只有一筆生效，其餘回 409。實名功能未開放時回 503。
//	@Tags			backend-kyc
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int									true	"App 使用者 ID"	Example(12)
//	@Param			request	body	backend_interface.RejectKYCRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"原因不合規定"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"沒有實名資料"
//	@Failure		409	{object}	response.ErrorBody	"不是審核中狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"實名認證功能暫不開放"
//	@Router			/backend/kyc/{id}/reject [post]
func (h *BackendKYCHandler) RejectKYC(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.RejectKYCRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	writeResult(w, r, nil, h.svc.Reject(r.Context(), admin.User.ID, req.ID, req.Reason))
}
