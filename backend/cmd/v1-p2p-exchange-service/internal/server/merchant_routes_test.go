package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	"p2p-exchange/internal/response"
)

const testMerchantSecret = "test-merchant-secret-at-least-32-chars"

// expectedMerchantRoutes 已核准的 /merchant/* 路由：值為「待啟用商家可否呼叫」，公開路由另列。
// 業務路由（#37 第二階段）只開放正常商家；訂單詳情、付款、吃單、取消訂單、公開掛單、法幣出入金刻意不開放。
var expectedMerchantRoutes = map[string]bool{
	"GET /merchant/me":               true,
	"PUT /merchant/me/password":      true,
	"POST /merchant/me/totp":         true,
	"POST /merchant/me/totp/confirm": true,

	"GET /merchant/wallets":                      false,
	"GET /merchant/wallets/USDT/ledgers":         false,
	"GET /merchant/wallets/crypto/deposit-info":  false,
	"GET /merchant/wallets/crypto/deposits":      false,
	"GET /merchant/wallets/crypto/withdrawals":   false,
	"GET /merchant/wallets/crypto/withdraw-info": false,
	"POST /merchant/wallets/crypto/withdraw":     false,
	"GET /merchant/payment-methods":              false,
	"POST /merchant/payment-methods":             false,
	"PUT /merchant/payment-methods/:id":          false,
	"GET /merchant/listings":                     false,
	"POST /merchant/listings":                    false,
	"PUT /merchant/listings/:id":                 false,
	"PUT /merchant/listings/:id/pause":           false,
	"PUT /merchant/listings/:id/resume":          false,
	"PUT /merchant/listings/:id/cancel":          false,
	"GET /merchant/orders":                       false,
	"GET /merchant/orders/summary":               false,
	"GET /merchant/orders/:id":                   false,
	"GET /merchant/orders/:id/logs":              false,
	"PUT /merchant/orders/:id/confirm":           false,
	"POST /merchant/ws-ticket":                   false,
}

var publicMerchantRoutes = map[string]bool{
	"POST /merchant/auth/login": true,
}

const (
	midActive int64 = iota + 1
	midPending
	midSuspended
)

// fakeMerchants 只實作授權需要的 FindByID；其餘方法走到即 panic。
type fakeMerchants struct {
	merchantrepo.MerchantRepository
	merchants map[int64]*entity.Merchant
}

func (f *fakeMerchants) FindByID(_ context.Context, id int64) (*entity.Merchant, error) {
	m, ok := f.merchants[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *m
	return &copied, nil
}

func newFakeMerchants() *fakeMerchants {
	return &fakeMerchants{merchants: map[int64]*entity.Merchant{
		midActive:    {ID: midActive, AppUserID: 101, Status: "active", TokenVersion: 2, TOTPConfirmed: true},
		midPending:   {ID: midPending, AppUserID: 102, Status: "pending", MustChangePassword: true},
		midSuspended: {ID: midSuspended, AppUserID: 103, Status: "suspended", TokenVersion: 1},
	}}
}

func enabledMerchantSettings() config.MerchantSettings {
	return config.MerchantSettings{Enabled: true, AccessSecret: testMerchantSecret, AccessExpire: 3600, TOTPKey: make([]byte, 32)}
}

func merchantClaims(mid, tv int64) jwt.MapClaims {
	return jwt.MapClaims{"mid": mid, "platform": "merchant", "tv": tv}
}

// merchantProbe 取代實際 handler：確認中介層放入的身分只有 app_user_id，且 context 中沒有 uid claim。
func merchantProbe(w http.ResponseWriter, r *http.Request) {
	current, ok := middleware.MerchantFromContext(r.Context())
	if !ok || current.AppUserID != current.Merchant.AppUserID || r.Context().Value("uid") != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusTeapot, response.Fail(http.StatusTeapot, "unexpected identity"))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(current.AppUserID))
}

// buildMerchantRoutes 以正式的路由表與包裝函式組出 handler，只把最內層的業務 handler 換成 probe。
func buildMerchantRoutes(t *testing.T, settings config.MerchantSettings, merchants *fakeMerchants) map[string]http.Handler {
	t.Helper()
	authz := middleware.NewMerchantAuthz(merchant_auth_service.New(settings, merchants))
	routes := merchantRoutes(nil, nil, nil)
	for i := range routes {
		routes[i].Handler = merchantProbe
	}
	built := make(map[string]http.Handler)
	for _, r := range wrapMerchantRoutes(routes, settings, authz) {
		built[r.Method+" "+r.Path] = r.Handler
	}
	return built
}

// buildAppRoute 與 server.go 的 App 路由相同的 JWT 驗證（rest.WithJwt 底層即 handler.Authorize）。
func buildAppRoute() http.Handler {
	return handler.Authorize(testAppSecret, handler.WithUnauthorizedCallback(
		func(w http.ResponseWriter, r *http.Request, _ error) {
			httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
		}))(http.HandlerFunc(reachedHandler))
}

// signHS256 直接以 HMAC-SHA256 組出 JWT（不經 jwt 套件，可使用空字串密鑰）。
func signHS256(t *testing.T, secret string, claims map[string]any) string {
	t.Helper()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signing := header + "." + enc.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signing))
	return signing + "." + enc.EncodeToString(mac.Sum(nil))
}

// TestMerchantRouteTable 已註冊的 /merchant/* 路由與期望表完全一致。
func TestMerchantRouteTable(t *testing.T) {
	seen := make(map[string]bool)
	for _, r := range merchantRoutes(nil, nil, nil) {
		key := r.Method + " " + r.Path
		if seen[key] {
			t.Errorf("duplicate route %s", key)
		}
		seen[key] = true
		if r.Public {
			if !publicMerchantRoutes[key] {
				t.Errorf("route %s is public but not in the approved public list", key)
			}
			continue
		}
		allowPending, ok := expectedMerchantRoutes[key]
		if !ok {
			t.Errorf("route %s is registered but missing from the expected table", key)
		}
		if r.AllowPending != allowPending {
			t.Errorf("route %s AllowPending=%v, want %v", key, r.AllowPending, allowPending)
		}
	}
	for key := range expectedMerchantRoutes {
		if !seen[key] {
			t.Errorf("expected route %s is not registered", key)
		}
	}
	for key := range publicMerchantRoutes {
		if !seen[key] {
			t.Errorf("expected public route %s is not registered", key)
		}
	}
}

// TestMerchantTokenReachesMerchantRoutes 正常商家的 token 能抵達全部商家路由、待啟用商家只能抵達首次設定相關路由
// （業務路由回 403、code 40302）；中介層放入的身分為商家專屬 app_users 列的 ID。
func TestMerchantTokenReachesMerchantRoutes(t *testing.T) {
	merchants := newFakeMerchants()
	built := buildMerchantRoutes(t, enabledMerchantSettings(), merchants)
	for _, mid := range []int64{midActive, midPending} {
		token := signToken(t, testMerchantSecret, merchantClaims(mid, merchants.merchants[mid].TokenVersion))
		for key, allowPending := range expectedMerchantRoutes {
			code, body := call(built[key], methodOf(key), token)
			if mid == midPending && !allowPending {
				if code != http.StatusForbidden || body.Code != middleware.CodeMerchantSetupRequired {
					t.Errorf("pending merchant on %s: got %d code=%d, want 403 code=%d", key, code, body.Code, middleware.CodeMerchantSetupRequired)
				}
				continue
			}
			if code != http.StatusOK {
				t.Errorf("merchant %d on %s: got %d", mid, key, code)
				continue
			}
			if got, _ := body.Data.(float64); int64(got) != merchants.merchants[mid].AppUserID {
				t.Errorf("merchant %d on %s: context app_user_id = %v", mid, key, body.Data)
			}
		}
	}
}

// TestPendingMerchantRestricted 待啟用商家呼叫不允許待啟用的路由時回 403（code 40302），正常商家可通過。
func TestPendingMerchantRestricted(t *testing.T) {
	merchants := newFakeMerchants()
	authz := middleware.NewMerchantAuthz(merchant_auth_service.New(enabledMerchantSettings(), merchants))
	activeOnly := authz.Require(false, merchantProbe)

	pending := signToken(t, testMerchantSecret, merchantClaims(midPending, 0))
	code, body := call(activeOnly, http.MethodGet, pending)
	if code != http.StatusForbidden || body.Code != middleware.CodeMerchantSetupRequired {
		t.Fatalf("pending merchant: got %d code=%d, want 403 code=%d", code, body.Code, middleware.CodeMerchantSetupRequired)
	}
	active := signToken(t, testMerchantSecret, merchantClaims(midActive, 2))
	if code, _ := call(activeOnly, http.MethodGet, active); code != http.StatusOK {
		t.Fatalf("active merchant: got %d, want 200", code)
	}
}

// TestRevokedOrInvalidMerchantSessionsGet401 停權、token_version 不符、偽造或無效 token 在每條商家路由都回 401。
func TestRevokedOrInvalidMerchantSessionsGet401(t *testing.T) {
	merchants := newFakeMerchants()
	built := buildMerchantRoutes(t, enabledMerchantSettings(), merchants)
	noneAlg := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`)) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(`{"mid":1,"platform":"merchant","tv":2,"exp":9999999999}`)) + "."

	cases := map[string]string{
		"suspended merchant":       signToken(t, testMerchantSecret, merchantClaims(midSuspended, 1)),
		"stale token version":      signToken(t, testMerchantSecret, merchantClaims(midActive, 1)),
		"unknown merchant":         signToken(t, testMerchantSecret, merchantClaims(999, 0)),
		"merchant id zero":         signToken(t, testMerchantSecret, merchantClaims(0, 0)),
		"app platform":             signToken(t, testMerchantSecret, jwt.MapClaims{"mid": midActive, "platform": "app", "tv": 2}),
		"uid instead of mid":       signToken(t, testMerchantSecret, jwt.MapClaims{"uid": midActive, "platform": "merchant", "tv": 2}),
		"missing token version":    signToken(t, testMerchantSecret, jwt.MapClaims{"mid": midActive, "platform": "merchant"}),
		"missing exp":              signHS256WithoutExp(t, testMerchantSecret),
		"expired":                  signToken(t, testMerchantSecret, jwt.MapClaims{"mid": midActive, "platform": "merchant", "tv": 2, "exp": time.Now().Add(-time.Minute).Unix()}),
		"alg none":                 noneAlg,
		"signed with empty secret": signHS256(t, "", map[string]any{"mid": midActive, "platform": "merchant", "tv": 2}),
		"no token":                 "",
	}
	for name, token := range cases {
		for key := range expectedMerchantRoutes {
			if code, _ := call(built[key], methodOf(key), token); code != http.StatusUnauthorized {
				t.Errorf("%s on %s: got %d, want 401", name, key, code)
			}
		}
	}
}

func signHS256WithoutExp(t *testing.T, secret string) string {
	t.Helper()
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." +
		enc.EncodeToString([]byte(`{"mid":1,"platform":"merchant","tv":2}`))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signing))
	return signing + "." + enc.EncodeToString(mac.Sum(nil))
}

// TestTokensCannotCrossPlatforms App、後台、商家三種 token 打另外兩組路由皆回 401
// （三組密鑰不同，由設定驗證保證；一般使用者的 App token 無法使用商家 API）。
func TestTokensCannotCrossPlatforms(t *testing.T) {
	merchants := newFakeMerchants()
	merchantBuilt := buildMerchantRoutes(t, enabledMerchantSettings(), merchants)
	backendUsers := newFakeUsers()
	backendBuilt := buildRoutes(t, backendUsers)
	appRoute := buildAppRoute()

	appToken := signToken(t, testAppSecret, jwt.MapClaims{"uid": int64(101), "username": "alice", "platform": "app"})
	backendToken := signToken(t, testBackendSecret, backendClaims(uidSuper, backendUsers.users[uidSuper].TokenVersion))
	merchantToken := signToken(t, testMerchantSecret, merchantClaims(midActive, 2))

	// 自身路由可通過，確認測試中的 token 本身有效。
	if code, _ := call(appRoute, http.MethodGet, appToken); code != http.StatusOK {
		t.Fatalf("app token on app route: got %d", code)
	}
	if code, _ := call(backendBuilt["GET /backend/dashboard"], http.MethodGet, backendToken); code != http.StatusOK {
		t.Fatalf("backend token on backend route: got %d", code)
	}
	if code, _ := call(merchantBuilt["GET /merchant/me"], http.MethodGet, merchantToken); code != http.StatusOK {
		t.Fatalf("merchant token on merchant route: got %d", code)
	}

	for key := range expectedMerchantRoutes {
		for name, token := range map[string]string{"app": appToken, "backend": backendToken} {
			if code, _ := call(merchantBuilt[key], methodOf(key), token); code != http.StatusUnauthorized {
				t.Errorf("%s token on %s: got %d, want 401", name, key, code)
			}
		}
	}
	for key, h := range backendBuilt {
		for name, token := range map[string]string{"app": appToken, "merchant": merchantToken} {
			if code, _ := call(h, methodOf(key), token); code != http.StatusUnauthorized {
				t.Errorf("%s token on %s: got %d, want 401", name, key, code)
			}
		}
	}
	for name, token := range map[string]string{"backend": backendToken, "merchant": merchantToken} {
		if code, _ := call(appRoute, http.MethodGet, token); code != http.StatusUnauthorized {
			t.Errorf("%s token on app route: got %d, want 401", name, code)
		}
	}
}

// TestMerchantRoutesReturn503WhenDisabled 商家設定停用時，以空字串密鑰簽章的 token（或不帶 token）
// 打任何 /merchant/* 路由（含登入）一律回 503，不會抵達 handler。
func TestMerchantRoutesReturn503WhenDisabled(t *testing.T) {
	disabled := config.MerchantSettings{DisabledReason: "test"}
	built := buildMerchantRoutes(t, disabled, newFakeMerchants())
	emptySecretToken := signHS256(t, "", map[string]any{"mid": midActive, "platform": "merchant", "tv": 2})

	keys := []string{"POST /merchant/auth/login"}
	for key := range expectedMerchantRoutes {
		keys = append(keys, key)
	}
	for _, key := range keys {
		for name, token := range map[string]string{"empty-secret token": emptySecretToken, "no token": ""} {
			code, body := call(built[key], methodOf(key), token)
			if code != http.StatusServiceUnavailable || body.Code != http.StatusServiceUnavailable {
				t.Errorf("%s on %s: got %d code=%d, want 503", name, key, code, body.Code)
			}
		}
	}
	if len(built) != len(keys) {
		t.Fatalf("built %d routes, want %d", len(built), len(keys))
	}
}

// TestMerchantAuthzFailsClosedWhenDisabled 即使中介層被直接套用，設定停用時也只回 503。
func TestMerchantAuthzFailsClosedWhenDisabled(t *testing.T) {
	authz := middleware.NewMerchantAuthz(merchant_auth_service.New(config.MerchantSettings{}, newFakeMerchants()))
	h := authz.Require(true, merchantProbe)
	token := signHS256(t, "", map[string]any{"mid": midActive, "platform": "merchant", "tv": 2})
	if code, _ := call(h, http.MethodGet, token); code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", code)
	}
}
