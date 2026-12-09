// Package middleware 提供後台路由的授權中介層。
package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/response"
)

// CodePasswordChangeRequired 帳號須先改密碼時，後台 API 回 HTTP 403 並以此作為 body 的 code，
// 前端據此導向改密碼頁。
const CodePasswordChangeRequired = 40301

const messagePasswordChangeRequired = "請先修改密碼"

// SessionValidator 以 DB 現況驗證後台 token。
type SessionValidator interface {
	ValidateSession(ctx context.Context, s backend_auth_service.Session) (*entity.BackendUser, error)
}

// CurrentAdmin 已通過授權的管理員（DB 現況）與其 token 欄位。
type CurrentAdmin struct {
	User    *entity.BackendUser
	Session backend_auth_service.Session
}

type currentAdminKey struct{}

// AdminFromContext 取出授權中介層放入的目前管理員。
func AdminFromContext(ctx context.Context) (CurrentAdmin, bool) {
	admin, ok := ctx.Value(currentAdminKey{}).(CurrentAdmin)
	return admin, ok && admin.User != nil
}

// WithAdmin 將目前管理員放入 context（供授權中介層與測試使用）。
func WithAdmin(ctx context.Context, admin CurrentAdmin) context.Context {
	return context.WithValue(ctx, currentAdminKey{}, admin)
}

// BackendAuthz 後台授權中介層：掛在 go-zero JWT 驗證之後，每次請求以 DB 現況判斷。
//
//   - uid 缺漏或為 0、platform 不是 backend、帳號不存在、已停用、token_version 不符：401
//   - 路由未宣告權限：403
//   - 帳號須改密碼且路由不是「目前管理員 / 改密碼」：403（code 40301）
//   - 角色權限不足：403
//
// 角色一律以 DB 為準，不信任 token 內的任何角色資訊。
type BackendAuthz struct {
	validator SessionValidator
}

func NewBackendAuthz(authSvc backend_auth_service.BackendAuthService) *BackendAuthz {
	return &BackendAuthz{validator: authSvc}
}

// NewBackendAuthzWithValidator 供測試注入替身。
func NewBackendAuthzWithValidator(v SessionValidator) *BackendAuthz {
	return &BackendAuthz{validator: v}
}

// Require 以權限要求包裝 handler。
func (a *BackendAuthz) Require(req backend_permission.Requirement, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		session, err := backend_auth_service.SessionFromClaims(func(key string) any { return ctx.Value(key) })
		if err != nil {
			writeError(w, r, backend_auth_service.ErrSessionInvalid)
			return
		}
		user, err := a.validator.ValidateSession(ctx, session)
		if err != nil {
			writeError(w, r, err)
			return
		}
		if !req.Declared() {
			writeError(w, r, apierrors.ErrForbidden)
			return
		}
		if user.MustChangePassword && !req.AllowsPendingPasswordChange() {
			httpx.WriteJsonCtx(ctx, w, http.StatusForbidden, response.Fail(CodePasswordChangeRequired, messagePasswordChangeRequired))
			return
		}
		if !req.Allows(backend_permission.Role(user.Role)) {
			writeError(w, r, apierrors.ErrForbidden)
			return
		}
		next(w, r.WithContext(WithAdmin(ctx, CurrentAdmin{User: user, Session: session})))
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	code := http.StatusInternalServerError
	message := apierrors.ErrInternal.Message
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		code, message = appErr.Code, appErr.Message
	}
	httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, message))
}
