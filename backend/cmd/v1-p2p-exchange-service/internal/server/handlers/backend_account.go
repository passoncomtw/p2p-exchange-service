package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_account_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_account"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	"p2p-exchange/internal/response"
)

// BackendAccountHandler 「我的」與管理員帳號管理。
// 操作人一律取自授權中介層放入的目前管理員，不接受 request body 指定。
type BackendAccountHandler struct {
	authSvc    backend_auth_service.BackendAuthService
	accountSvc backend_account_service.BackendAccountService
}

func NewBackendAccountHandler(authSvc backend_auth_service.BackendAuthService, accountSvc backend_account_service.BackendAccountService) *BackendAccountHandler {
	return &BackendAccountHandler{authSvc: authSvc, accountSvc: accountSvc}
}

// Me 目前登入的管理員資料與自己的最近登入紀錄。
//
//	@Summary		目前登入的管理員
//	@Description	須改密碼的帳號也可呼叫。最近登入紀錄只回傳自己的。
//	@Tags			backend-me
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.MeResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/me [get]
func (h *BackendAccountHandler) Me(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	resp, err := h.accountSvc.Me(r.Context(), admin.User.ID)
	writeResult(w, r, resp, err)
}

// ChangePassword 修改自己的密碼。
//
//	@Summary		修改自己的密碼
//	@Description	驗證目前密碼；新密碼 8 字元以上、不超過 72 bytes，不得與目前密碼或系統預設密碼相同。
//	@Description	成功後舊 token 立即失效，請改用回應中的新 token。
//	@Tags			backend-me
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	backend_interface.ChangePasswordRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.ChangePasswordResponse}
//	@Failure		400	{object}	response.ErrorBody	"目前密碼錯誤或新密碼不符合規則"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/me/password [put]
func (h *BackendAccountHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.ChangePasswordRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	out, err := h.authSvc.ChangePassword(r.Context(), backend_auth_service.ChangePasswordInput{
		Session:         admin.Session,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	})
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	writeResult(w, r, backend_interface.ChangePasswordResponse{Token: out.Token, ExpiresIn: out.ExpiresIn}, nil)
}

// ListAdmins 管理員列表。
//
//	@Summary		管理員列表
//	@Description	僅超級管理員。
//	@Tags			backend-admins
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.ListAdminsResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/admins [get]
func (h *BackendAccountHandler) ListAdmins(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	resp, err := h.accountSvc.ListAdmins(r.Context())
	writeResult(w, r, resp, err)
}

// CreateAdmin 新增管理員。
//
//	@Summary		新增管理員
//	@Description	僅超級管理員。伺服器產生臨時密碼並只在此回應出現一次；新帳號首次登入須改密碼。
//	@Tags			backend-admins
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	backend_interface.CreateAdminRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.TemporaryPasswordResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		409	{object}	response.ErrorBody	"帳號已存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/admins [post]
func (h *BackendAccountHandler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.CreateAdminRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.accountSvc.CreateAdmin(r.Context(), admin.User.ID, req)
	writeResult(w, r, resp, err)
}

// UpdateAdmin 變更管理員角色或狀態。
//
//	@Summary		變更管理員角色或狀態
//	@Description	僅超級管理員。role 與 status 至少擇一；不可停用自己或變更自己的角色；至少保留一位啟用中的超級管理員。
//	@Description	變更後該帳號既有 token 立即失效。
//	@Tags			backend-admins
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int									true	"管理員 ID"	Example(2)
//	@Param			request	body	backend_interface.UpdateAdminRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"管理員不存在"
//	@Failure		409	{object}	response.ErrorBody	"至少需保留一位啟用中的超級管理員"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/admins/{id} [put]
func (h *BackendAccountHandler) UpdateAdmin(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.UpdateAdminRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.accountSvc.UpdateAdmin(r.Context(), backend_account_service.UpdateAdminInput{
		ActorID:  admin.User.ID,
		TargetID: req.ID,
		Role:     req.Role,
		Status:   req.Status,
	})
	writeResult(w, r, nil, err)
}

// ResetAdminPassword 重設管理員密碼。
//
//	@Summary		重設管理員密碼
//	@Description	僅超級管理員，不可重設自己。產生臨時密碼並只在此回應出現一次；該帳號既有 token 立即失效，下次登入須改密碼。
//	@Tags			backend-admins
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"管理員 ID"	Example(2)
//	@Success		200	{object}	response.Body{data=backend_interface.TemporaryPasswordResponse}
//	@Failure		400	{object}	response.ErrorBody	"不可重設自己的密碼"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"管理員不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/admins/{id}/reset-password [post]
func (h *BackendAccountHandler) ResetAdminPassword(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.AdminIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.accountSvc.ResetPassword(r.Context(), admin.User.ID, req.ID)
	writeResult(w, r, resp, err)
}

// requireAdmin 取出授權中介層放入的目前管理員；缺少時回 401（路由未掛授權中介層時不會誤放行）。
func requireAdmin(w http.ResponseWriter, r *http.Request) (middleware.CurrentAdmin, bool) {
	admin, ok := middleware.AdminFromContext(r.Context())
	if !ok {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	}
	return admin, ok
}

func writeResult(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(data))
}
