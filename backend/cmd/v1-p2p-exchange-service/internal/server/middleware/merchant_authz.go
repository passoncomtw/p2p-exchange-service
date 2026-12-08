package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/httpx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/response"
)

// CodeMerchantSetupRequired 待啟用（須改密碼或尚未完成二次驗證綁定）的商家呼叫其他商家 API 時，
// 回 HTTP 403 並以此作為 body 的 code，前端據此導向首次設定流程。
const CodeMerchantSetupRequired = 40302

const messageMerchantSetupRequired = "請先完成首次登入設定"

// MerchantSessionValidator 解析並以 DB 現況驗證商家 token。
type MerchantSessionValidator interface {
	Enabled() bool
	ParseToken(token string) (merchant_auth_service.Session, error)
	ValidateSession(ctx context.Context, s merchant_auth_service.Session) (*entity.Merchant, error)
}

// CurrentMerchant 已通過授權的商家（DB 現況）與其 token 欄位。
// AppUserID 為商家專屬 app_users 列的 ID，是後續商家業務唯一可信的使用者身分來源。
type CurrentMerchant struct {
	Merchant  *entity.Merchant
	Session   merchant_auth_service.Session
	AppUserID int64
}

type currentMerchantKey struct{}

// MerchantFromContext 取出商家授權中介層放入的目前商家。
func MerchantFromContext(ctx context.Context) (CurrentMerchant, bool) {
	m, ok := ctx.Value(currentMerchantKey{}).(CurrentMerchant)
	return m, ok && m.Merchant != nil && m.AppUserID > 0
}

// WithMerchant 將目前商家放入 context（供授權中介層與測試使用）。
func WithMerchant(ctx context.Context, m CurrentMerchant) context.Context {
	return context.WithValue(ctx, currentMerchantKey{}, m)
}

// MerchantAuthz 商家授權中介層：自行驗證商家 JWT（不經 go-zero 的 JWT 中介層，失敗時不記錄請求內容），
// 每次請求以 DB 現況判斷。
//
//   - 商家設定停用：503
//   - token 缺漏、簽章或效期不符、platform 不是 merchant、商家不存在、已停權、token_version 不符：401
//   - 待啟用且路由不允許待啟用：403（code 40302）
type MerchantAuthz struct {
	validator MerchantSessionValidator
}

func NewMerchantAuthz(authSvc merchant_auth_service.MerchantAuthService) *MerchantAuthz {
	return &MerchantAuthz{validator: authSvc}
}

// Require 包裝需要商家 token 的 handler；allowPending 為 true 時待啟用的商家也可呼叫。
func (a *MerchantAuthz) Require(allowPending bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.validator.Enabled() {
			WriteMerchantUnavailable(w, r)
			return
		}
		ctx := r.Context()
		session, err := a.validator.ParseToken(bearerToken(r))
		if err != nil {
			writeError(w, r, merchantAuthError(err))
			return
		}
		m, err := a.validator.ValidateSession(ctx, session)
		if err != nil {
			writeError(w, r, merchantAuthError(err))
			return
		}
		if m.Status != entity.MerchantStatusActive && !allowPending {
			httpx.WriteJsonCtx(ctx, w, http.StatusForbidden, response.Fail(CodeMerchantSetupRequired, messageMerchantSetupRequired))
			return
		}
		next(w, r.WithContext(WithMerchant(ctx, CurrentMerchant{Merchant: m, Session: session, AppUserID: m.AppUserID})))
	}
}

// WriteMerchantUnavailable 商家設定停用時的固定回應（503）。
func WriteMerchantUnavailable(w http.ResponseWriter, r *http.Request) {
	err := merchant_auth_service.ErrMerchantUnavailable
	httpx.WriteJsonCtx(r.Context(), w, err.Code, response.Fail(err.Code, err.Message))
}

// merchantAuthError 只放行預期的錯誤（503、401、500），其餘一律視為 401。
func merchantAuthError(err error) error {
	switch {
	case errors.Is(err, merchant_auth_service.ErrMerchantUnavailable),
		errors.Is(err, apierrors.ErrInternal):
		return err
	default:
		return merchant_auth_service.ErrSessionInvalid
	}
}

// bearerToken 取出 Authorization header 的 token；可帶或不帶 Bearer 前綴（與 go-zero 相同）。
// 刻意不接受 query string 中的 token。
func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return h
}
