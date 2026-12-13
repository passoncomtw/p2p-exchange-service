package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
	"p2p-exchange/internal/response"
)

// BackendMerchantHandler 營運後台的商家開通與管理（僅超級管理員）。
// 操作人一律取自授權中介層放入的目前管理員，不接受 request body 指定。
type BackendMerchantHandler struct {
	svc merchant_admin_service.MerchantAdminService
}

func NewBackendMerchantHandler(svc merchant_admin_service.MerchantAdminService) *BackendMerchantHandler {
	return &BackendMerchantHandler{svc: svc}
}

// CreateMerchant 開通商家。
//
//	@Summary		開通商家
//	@Description	僅超級管理員。建立待啟用的商家與其專屬帳號（不連結任何既有帳號）。
//	@Description	伺服器產生初始密碼並只在此回應出現一次（目前沒有寄信功能，由營運轉交商家）；商家首次登入須改密碼並綁定二次驗證。
//	@Description	商家設定未啟用時回 503。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	backend_interface.CreateMerchantRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.MerchantTemporaryPasswordResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		409	{object}	response.ErrorBody	"商戶名稱或登入 Email 已存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/backend/merchants [post]
func (h *BackendMerchantHandler) CreateMerchant(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.CreateMerchantRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Create(r.Context(), admin.User.ID, req)
	writeNoStore(w)
	writeResult(w, r, resp, err)
}

// ListMerchants 商家列表。
//
//	@Summary		商家列表
//	@Description	僅超級管理員。可依狀態篩選，依 ID 倒序分頁（limit 上限 100）。
//	@Description	每筆附 activeListings（上架中掛單數）與 lockedAmount（USDT 錢包鎖定額度），定義與詳情 stats 相同。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListMerchantsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListMerchantsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或狀態不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/merchants [get]
func (h *BackendMerchantHandler) ListMerchants(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListMerchantsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// GetMerchant 商家詳情（基本資料）。
//
//	@Summary		商家詳情
//	@Description	僅超級管理員。回傳基本資料與狀態（不含密碼與二次驗證秘密），以及統計：
//	@Description	active 與 paused 掛單數、USDT 鎖定額度、待付款（matched）與待放行（paid）訂單數，與最近 20 筆充值、下發紀錄。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"商家 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=backend_interface.MerchantDetailResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"商家不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/merchants/{id} [get]
func (h *BackendMerchantHandler) GetMerchant(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.MerchantIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), req.ID)
	writeResult(w, r, resp, err)
}

// SuspendMerchant 停權商家。
//
//	@Summary		停權商家
//	@Description	僅超級管理員。記錄停權前狀態（待啟用或正常），商家既有 token 立即失效且無法登入，
//	@Description	全部商家 API 拒絕；同一交易內把該商家所有 active 掛單改為 paused（鎖定額度不變），復權後不自動恢復。
//	@Description	進行中訂單不受影響（付款期限與逾時照常），復權後由商家處理。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"商家 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"商家不存在"
//	@Failure		409	{object}	response.ErrorBody	"商家已是停權狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/merchants/{id}/suspend [post]
func (h *BackendMerchantHandler) SuspendMerchant(w http.ResponseWriter, r *http.Request) {
	h.withMerchantID(w, r, func(actorID, id int64) (any, error) {
		return nil, h.svc.Suspend(r.Context(), actorID, id)
	})
}

// ResumeMerchant 復權商家。
//
//	@Summary		復權商家
//	@Description	僅超級管理員。回到停權前狀態（待啟用或正常），商家既有 token 失效，須重新登入。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"商家 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"商家不存在"
//	@Failure		409	{object}	response.ErrorBody	"商家不是停權狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/merchants/{id}/resume [post]
func (h *BackendMerchantHandler) ResumeMerchant(w http.ResponseWriter, r *http.Request) {
	h.withMerchantID(w, r, func(actorID, id int64) (any, error) {
		return nil, h.svc.Resume(r.Context(), actorID, id)
	})
}

// ResetMerchantPassword 重設商家密碼。
//
//	@Summary		重設商家密碼
//	@Description	僅超級管理員。產生臨時密碼並只在此回應出現一次；商家須改密碼，正常狀態回到待啟用（停權中則復權後為待啟用），
//	@Description	既有 token 立即失效並解除登入失敗鎖定。已綁定的二次驗證保留，登入時仍須驗證碼。商家設定未啟用時回 503。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"商家 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=backend_interface.MerchantTemporaryPasswordResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"商家不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/backend/merchants/{id}/reset-password [post]
func (h *BackendMerchantHandler) ResetMerchantPassword(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	h.withMerchantID(w, r, func(actorID, id int64) (any, error) {
		return h.svc.ResetPassword(r.Context(), actorID, id)
	})
}

// ResetMerchantTOTP 重設商家二次驗證。
//
//	@Summary		重設商家二次驗證
//	@Description	僅超級管理員。清除二次驗證綁定，商家須重新綁定；正常狀態回到待啟用（停權中則復權後為待啟用），
//	@Description	既有 token 立即失效並解除登入失敗鎖定。商家設定未啟用時回 503。
//	@Tags			backend-merchants
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"商家 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"商家不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/backend/merchants/{id}/reset-totp [post]
func (h *BackendMerchantHandler) ResetMerchantTOTP(w http.ResponseWriter, r *http.Request) {
	h.withMerchantID(w, r, func(actorID, id int64) (any, error) {
		return nil, h.svc.ResetTOTP(r.Context(), actorID, id)
	})
}

// withMerchantID 取出目前管理員與路徑參數 id 後執行 fn 並寫出結果。
func (h *BackendMerchantHandler) withMerchantID(w http.ResponseWriter, r *http.Request, fn func(actorID, id int64) (any, error)) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.MerchantIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	data, err := fn(admin.User.ID, req.ID)
	writeResult(w, r, data, err)
}

// writeNoStore 回應含密碼、二次驗證秘密或 token 時禁止任何快取。
func writeNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}
