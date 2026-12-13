package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	perm "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	"p2p-exchange/internal/response"
)

const (
	testBackendSecret = "test-backend-secret"
	testAppSecret     = "test-app-secret"
)

// expectedAccess 為已核准的路由權限表（執行合約文末），true 為允許、false 為拒絕（403）。
// 新增或修改 /backend/* 路由時必須同步更新此表，否則測試失敗。
var expectedAccess = map[string]map[perm.Role]bool{
	"GET /backend/dashboard":                  {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: true},
	"GET /backend/listings":                   {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/listings/:id/force-cancel": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/orders":                     {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	// 營運訂單管理（issue #43）：查詢、催辦與強制取消為 super、cs（v1.0.0 客服可強制取消）。
	"GET /backend/orders/:id":               {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/orders/:id/remind":       {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/orders/:id/force-cancel": {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"GET /backend/payment-anomalies":        {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	// 標記付款異常已處理：路由層為 orders full；信用卡充值的異常另由 service 要求 wallet full（客服回 403）。
	"POST /backend/payment-anomalies/:id/resolve": {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"GET /backend/members":                        {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/members/:id/deposit":           {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/members/:id/suspend":           {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/members/:id/resume":            {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"GET /backend/platform/wallet-info":           {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"GET /backend/crypto-deposits":                {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"GET /backend/fiat-deposits":                  {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	// 營運帳務流水（issue #46）：沿用錢包模組 view，超級管理員與財務，客服不可。
	"GET /backend/ledgers":                     {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"GET /backend/fiat-withdrawals":            {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"PUT /backend/fiat-withdrawals/:id/review": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	// 下發（USDT 提幣，issue #27）：超級管理員與財務，客服不可。
	"GET /backend/crypto-withdrawals":              {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"POST /backend/crypto-withdrawals/:id/approve": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	"POST /backend/crypto-withdrawals/:id/reject":  {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: true},
	// 稽核紀錄（唯讀）：只給超級管理員。
	"GET /backend/audit-logs":                 {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/settings":                   {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"PUT /backend/settings":                   {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/me":                         {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: true},
	"PUT /backend/me/password":                {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: true},
	"GET /backend/admins":                     {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/admins":                    {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"PUT /backend/admins/:id":                 {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/admins/:id/reset-password": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	// 商家管理（issue #37）僅超級管理員。
	"GET /backend/merchants":                     {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/merchants":                    {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/merchants/:id":                 {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/merchants/:id/suspend":        {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/merchants/:id/resume":         {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/merchants/:id/reset-password": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"POST /backend/merchants/:id/reset-totp":     {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	// 實名審核（issue #35）：超級管理員與客服，財務不可。
	"GET /backend/kyc":                  {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"GET /backend/kyc/:id":              {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"GET /backend/kyc/:id/photos/:side": {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/kyc/:id/approve":     {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	"POST /backend/kyc/:id/reject":      {perm.RoleSuper: true, perm.RoleCS: true, perm.RoleFinance: false},
	// 資金歸集（issue #70）：僅超級管理員。
	"POST /backend/fund-collection/trigger": {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/fund-collection":          {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
	"GET /backend/fund-collection/:id":      {perm.RoleSuper: true, perm.RoleCS: false, perm.RoleFinance: false},
}

// selfRoutes 須改密碼的帳號仍可呼叫的路由。
var selfRoutes = map[string]bool{
	"GET /backend/me":          true,
	"PUT /backend/me/password": true,
}

// fakeBackendUsers 只實作授權需要的 FindByID；其餘方法走到即 panic。
type fakeBackendUsers struct {
	backenduserrepo.BackendUserRepository
	users map[int64]*entity.BackendUser
}

func (f *fakeBackendUsers) FindByID(_ context.Context, id int64) (*entity.BackendUser, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *u
	return &copied, nil
}

const (
	uidSuper int64 = iota + 1
	uidCS
	uidFinance
	uidMustChange
	uidDisabled
)

func newFakeUsers() *fakeBackendUsers {
	return &fakeBackendUsers{users: map[int64]*entity.BackendUser{
		uidSuper:      {ID: uidSuper, Username: "super", Role: "super", Status: "active", TokenVersion: 3},
		uidCS:         {ID: uidCS, Username: "cs", Role: "cs", Status: "active", TokenVersion: 0},
		uidFinance:    {ID: uidFinance, Username: "finance", Role: "finance", Status: "active", TokenVersion: 0},
		uidMustChange: {ID: uidMustChange, Username: "pending", Role: "super", Status: "active", MustChangePassword: true},
		uidDisabled:   {ID: uidDisabled, Username: "disabled", Role: "super", Status: "disabled"},
	}}
}

func uidOf(role perm.Role) int64 {
	switch role {
	case perm.RoleSuper:
		return uidSuper
	case perm.RoleCS:
		return uidCS
	default:
		return uidFinance
	}
}

func signToken(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func backendClaims(uid, tv int64) jwt.MapClaims {
	return jwt.MapClaims{"uid": uid, "platform": "backend", "tv": tv}
}

// reachedHandler 取代實際 handler：只要被呼叫就回 200，代表通過授權。
func reachedHandler(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success("reached"))
}

// buildRoutes 以正式的路由表與授權中介層組出 handler，並在外層套上 go-zero 的 JWT 驗證
// （與 rest.WithJwt 相同的 handler.Authorize），只把最內層的業務 handler 換成 reachedHandler。
func buildRoutes(t *testing.T, users *fakeBackendUsers) map[string]http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, users, nil))

	routes := backendRoutes(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	for i := range routes {
		routes[i].Handler = reachedHandler
	}
	jwtLayer := handler.Authorize(testBackendSecret, handler.WithUnauthorizedCallback(
		func(w http.ResponseWriter, r *http.Request, _ error) {
			httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
		}))

	built := make(map[string]http.Handler)
	for _, r := range wrapBackendRoutes(routes, authz) {
		built[r.Method+" "+r.Path] = jwtLayer(r.Handler)
	}
	return built
}

func call(h http.Handler, method, token string) (int, response.Body) {
	req := httptest.NewRequest(method, "/x", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body response.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func methodOf(key string) string {
	return strings.SplitN(key, " ", 2)[0]
}

// TestEveryBackendRouteDeclaresPermission 已註冊的 /backend/* 路由與期望表完全一致，且每條都有權限宣告。
func TestEveryBackendRouteDeclaresPermission(t *testing.T) {
	routes := backendRoutes(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	seen := make(map[string]bool)
	for _, r := range routes {
		key := r.Method + " " + r.Path
		if seen[key] {
			t.Errorf("duplicate route %s", key)
		}
		seen[key] = true
		if !r.Requirement.Declared() {
			t.Errorf("route %s has no permission declaration", key)
		}
		if _, ok := expectedAccess[key]; !ok {
			t.Errorf("route %s is registered but missing from the expected permission table", key)
		}
	}
	for key := range expectedAccess {
		if !seen[key] {
			t.Errorf("expected route %s is not registered", key)
		}
	}
}

// TestRoleRouteMatrix 每個角色 x 每條路由：允許時抵達 handler（200），拒絕時 403。
func TestRoleRouteMatrix(t *testing.T) {
	users := newFakeUsers()
	built := buildRoutes(t, users)
	for key, h := range built {
		for _, role := range perm.Roles {
			uid := uidOf(role)
			token := signToken(t, testBackendSecret, backendClaims(uid, users.users[uid].TokenVersion))
			code, _ := call(h, methodOf(key), token)
			want := http.StatusForbidden
			if expectedAccess[key][role] {
				want = http.StatusOK
			}
			if code != want {
				t.Errorf("%s as %s: got %d, want %d", key, role, code, want)
			}
		}
	}
}

// TestMustChangePasswordOnlyReachesSelfRoutes 須改密碼的帳號（即使是超級管理員）
// 只能呼叫「目前管理員」與「改密碼」，其餘回 403 並帶固定錯誤碼 40301。
func TestMustChangePasswordOnlyReachesSelfRoutes(t *testing.T) {
	users := newFakeUsers()
	built := buildRoutes(t, users)
	token := signToken(t, testBackendSecret, backendClaims(uidMustChange, 0))
	for key, h := range built {
		code, body := call(h, methodOf(key), token)
		if selfRoutes[key] {
			if code != http.StatusOK {
				t.Errorf("%s: got %d, want 200", key, code)
			}
			continue
		}
		if code != http.StatusForbidden || body.Code != middleware.CodePasswordChangeRequired {
			t.Errorf("%s: got %d code=%d, want 403 code=%d", key, code, body.Code, middleware.CodePasswordChangeRequired)
		}
	}
}

// TestRevokedOrInvalidSessionsGet401 撤銷與無效 token 在每條路由都回 401。
func TestRevokedOrInvalidSessionsGet401(t *testing.T) {
	users := newFakeUsers()
	built := buildRoutes(t, users)

	cases := map[string]string{
		"disabled account":       signToken(t, testBackendSecret, backendClaims(uidDisabled, 0)),
		"stale token version":    signToken(t, testBackendSecret, backendClaims(uidSuper, 2)),
		"unknown account":        signToken(t, testBackendSecret, backendClaims(999, 0)),
		"uid zero":               signToken(t, testBackendSecret, backendClaims(0, 0)),
		"app platform":           signToken(t, testBackendSecret, jwt.MapClaims{"uid": uidSuper, "platform": "app", "tv": 3}),
		"missing token version":  signToken(t, testBackendSecret, jwt.MapClaims{"uid": uidSuper, "platform": "backend"}),
		"legacy token with role": signToken(t, testBackendSecret, jwt.MapClaims{"uid": uidSuper, "platform": "backend", "role": "admin"}),
		"signed with app secret": signToken(t, testAppSecret, backendClaims(uidSuper, 3)),
		"expired":                signToken(t, testBackendSecret, jwt.MapClaims{"uid": uidSuper, "platform": "backend", "tv": 3, "exp": time.Now().Add(-time.Minute).Unix()}),
		"no token":               "",
	}
	for name, token := range cases {
		for key, h := range built {
			if code, _ := call(h, methodOf(key), token); code != http.StatusUnauthorized {
				t.Errorf("%s on %s: got %d, want 401", name, key, code)
			}
		}
	}
}

// TestRoleIsReadFromDatabase token 內帶 role 也不影響授權：cs 帳號在 token 加上 role=super 仍被拒絕。
func TestRoleIsReadFromDatabase(t *testing.T) {
	users := newFakeUsers()
	built := buildRoutes(t, users)
	token := signToken(t, testBackendSecret, jwt.MapClaims{"uid": uidCS, "platform": "backend", "tv": 0, "role": "super"})
	if code, _ := call(built["GET /backend/admins"], http.MethodGet, token); code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", code)
	}
}

// TestUndeclaredRequirementIsForbidden 未宣告權限的路由一律 403，即使是超級管理員。
func TestUndeclaredRequirementIsForbidden(t *testing.T) {
	users := newFakeUsers()
	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, users, nil))
	h := handler.Authorize(testBackendSecret)(authz.Require(perm.Requirement{}, reachedHandler))
	token := signToken(t, testBackendSecret, backendClaims(uidSuper, 3))
	if code, _ := call(h, http.MethodGet, token); code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", code)
	}
}
