package server

import (
	"context"
	"net/http"
	"path"
	"runtime/debug"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/token"
	"p2p-exchange/internal/response"
)

// 送審實名資料（POST /app/kyc）不經 go-zero 的路由中介層：go-zero 的請求日誌在 5xx（含逾時）時會把請求內容
// 寫進日誌，JWT 驗證失敗時也會傾印整個請求，兩者都會讓姓名與身分證字號進入日誌。
// 因此這條路由由 kycSubmitRouter 在進入 go-zero router 之前攔截，改用不記錄請求內容的
// 復原、逾時與 App JWT 驗證；請求大小由 handler 自行以 http.MaxBytesReader 限制。
const (
	kycSubmitPath = "/app/kyc"
	// kycSubmitTimeout 送審請求的處理逾時（含上傳最多 6 MiB 的請求內容）。
	kycSubmitTimeout = 30 * time.Second
)

const kycSubmitTimeoutBody = `{"code":503,"message":"request timeout","data":null}`

// jwtStandardClaims 與 go-zero handler.Authorize 相同：標準欄位不放入 context。
var jwtStandardClaims = map[string]bool{"aud": true, "exp": true, "jti": true, "iat": true, "iss": true, "nbf": true, "sub": true}

// kycSubmitRouter 把 POST /app/kyc（路徑正規化後比對）交給 submit，其餘請求交給原本的 go-zero router。
type kycSubmitRouter struct {
	httpx.Router
	submit http.Handler
}

func newKYCSubmitRouter(inner httpx.Router, submit http.Handler) *kycSubmitRouter {
	return &kycSubmitRouter{Router: inner, submit: submit}
}

func (k *kycSubmitRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && path.Clean(r.URL.Path) == kycSubmitPath {
		k.submit.ServeHTTP(w, r)
		return
	}
	k.Router.ServeHTTP(w, r)
}

// newKYCSubmitHandler 組出送審路由：復原（不記錄請求）→ 逾時 → App JWT 驗證（不記錄請求）→ handler。
func newKYCSubmitHandler(appSecret string, timeout time.Duration, next http.HandlerFunc) http.Handler {
	authed := requireAppJWTWithoutDump(appSecret, next)
	return recoverWithoutDump(http.TimeoutHandler(authed, timeout, kycSubmitTimeoutBody))
}

// requireAppJWTWithoutDump 與 go-zero handler.Authorize 相同的驗證與 context 內容，但驗證失敗時不傾印請求。
func requireAppJWTWithoutDump(secret string, next http.HandlerFunc) http.HandlerFunc {
	parser := token.NewTokenParser()
	return func(w http.ResponseWriter, r *http.Request) {
		tok, err := parser.ParseToken(r, secret, "")
		if err != nil || !tok.Valid {
			writeUnauthorized(w, r)
			return
		}
		claims, ok := tok.Claims.(jwt.MapClaims)
		if !ok {
			writeUnauthorized(w, r)
			return
		}
		ctx := r.Context()
		for k, v := range claims {
			if !jwtStandardClaims[k] {
				ctx = context.WithValue(ctx, k, v)
			}
		}
		next(w, r.WithContext(ctx))
	}
}

// recoverWithoutDump panic 時只記錄堆疊（不含請求內容）並回 500。
func recoverWithoutDump(next http.Handler) http.Handler {
	return recoverWithoutRequestDump("[kyc] submit handler panic", next, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusInternalServerError,
			response.Fail(http.StatusInternalServerError, "internal server error"))
	})
}

// recoverWithoutRequestDump panic 時只記錄 message 與堆疊（不含請求內容與 panic 值），再以 fail 回應。
func recoverWithoutRequestDump(message string, next http.Handler, fail http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				logx.WithContext(r.Context()).Errorf("%s\n%s", message, debug.Stack())
				fail(w, r)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeUnauthorized(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
}

// extendNetworkTimeouts go-zero 以路由逾時（預設 3 秒）的 0.8 與 1.1 倍設定 http.Server 的讀寫逾時，
// 不足以上傳最多 6 MiB 的送審內容；把讀寫逾時放寬到送審逾時，並以原讀取逾時限制讀取 header 的時間。
// 原本沒有逾時（0）時維持不變。
func extendNetworkTimeouts(svr *http.Server) {
	if svr.ReadTimeout > 0 {
		if svr.ReadHeaderTimeout == 0 {
			svr.ReadHeaderTimeout = svr.ReadTimeout
		}
		if svr.ReadTimeout < kycSubmitTimeout {
			svr.ReadTimeout = kycSubmitTimeout
		}
	}
	if svr.WriteTimeout > 0 && svr.WriteTimeout < kycSubmitTimeout*11/10 {
		svr.WriteTimeout = kycSubmitTimeout * 11 / 10
	}
}
