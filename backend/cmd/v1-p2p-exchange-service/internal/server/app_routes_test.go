package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
)

// expectedAppRoutes 為 App JWT 群組應註冊的路由；新增或移除 App 路由時必須同步更新此表。
var expectedAppRoutes = []string{
	"PUT /app/profile/push-token",
	"POST /app/payment-methods",
	"GET /app/payment-methods",
	"DELETE /app/payment-methods/:id",
	"GET /app/wallets",
	"GET /app/wallets/:currency/ledgers",
	"GET /app/exchange-rate",
	"GET /app/system-settings",
	"GET /app/kyc",
	"POST /app/wallets/fiat/deposit",
	"GET /app/wallets/fiat/deposits",
	"GET /app/wallets/fiat/deposits/:id",
	"POST /app/wallets/fiat/deposits/:id/payment-url",
	"GET /app/wallets/crypto/deposit-info",
	"GET /app/wallets/crypto/deposits",
	"GET /app/wallets/crypto/withdraw-info",
	"POST /app/wallets/crypto/withdraw",
	"GET /app/wallets/crypto/withdrawals",
	"POST /app/listings",
	"GET /app/listings",
	"GET /app/listings/mine",
	"GET /app/listings/:id",
	"PUT /app/listings/:id/cancel",
	"POST /app/orders",
	"GET /app/orders",
	"GET /app/orders/:id",
	"PUT /app/orders/:id/confirm",
	"PUT /app/orders/:id/cancel",
	"GET /app/orders/:id/payment",
}

// startAppRoutesServer 以正式的 newRestServer 組合，用與 NewServer 相同的方式（rest.WithJwt）註冊 appRoutes(p)。
// 只有測試會實際執行到的 handler 需要注入 p，其餘維持零值。
func startAppRoutesServer(t *testing.T, p Params) string {
	t.Helper()
	logx.Disable()
	port := freePort(t)
	var c rest.RestConf
	if err := conf.LoadFromJsonBytes([]byte(fmt.Sprintf(`{"Name":"app-routes-test","Mode":"test","Host":"127.0.0.1","Port":%d}`, port)), &c); err != nil {
		t.Fatal(err)
	}
	srv := newRestServer(c, http.NotFoundHandler(), nil, http.NotFoundHandler())
	srv.AddRoutes(appRoutes(p), rest.WithJwt(testAppSecret))

	started := make(chan *http.Server, 1)
	go srv.StartWithOpts(extendNetworkTimeouts, func(s *http.Server) { started <- s })
	httpSrv := <-started
	t.Cleanup(func() { _ = httpSrv.Close() })
	waitForPort(t, port)
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// sendApp 送出請求並回傳狀態碼；token 為空時不帶 Authorization。
func sendApp(t *testing.T, method, url, token string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// concretePath 把路由參數換成實際值，供實際發送請求。
func concretePath(path string) string {
	return strings.NewReplacer(":currency", "USDT", ":id", "1").Replace(path)
}

// TestAppRoutesMatchExpected App JWT 群組的路由與期望表完全一致，且沒有重複。
func TestAppRoutesMatchExpected(t *testing.T) {
	expected := make(map[string]bool, len(expectedAppRoutes))
	for _, key := range expectedAppRoutes {
		expected[key] = true
	}
	seen := make(map[string]bool)
	for _, r := range appRoutes(Params{}) {
		key := r.Method + " " + r.Path
		if seen[key] {
			t.Errorf("duplicate route %s", key)
		}
		seen[key] = true
		if !expected[key] {
			t.Errorf("route %s is registered but missing from the expected table", key)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("expected route %s is not registered", key)
		}
	}
}

// TestAppRoutesRequireAppJWT 每條 App 路由在沒有 token 或以其他密鑰簽章時都回 401，不會進入 handler。
func TestAppRoutesRequireAppJWT(t *testing.T) {
	base := startAppRoutesServer(t, Params{})
	tokens := map[string]string{
		"no token":                   "",
		"signed with backend secret": signToken(t, testBackendSecret, jwt.MapClaims{"uid": 11}),
	}
	for name, token := range tokens {
		for _, r := range appRoutes(Params{}) {
			if code := sendApp(t, r.Method, base+concretePath(r.Path), token); code != http.StatusUnauthorized {
				t.Errorf("%s on %s %s: got %d, want 401", name, r.Method, r.Path, code)
			}
		}
	}
}

// TestFiatWithdrawRouteNotMounted v1.0.0 只有 USDT 錢包：帶有效 App JWT 呼叫新台幣提領申請得 404；
// 同一組路由中相鄰的 USDT 提幣申請仍存在（未帶 token 得 401，而非 404）。
func TestFiatWithdrawRouteNotMounted(t *testing.T) {
	base := startAppRoutesServer(t, Params{})
	token := signToken(t, testAppSecret, jwt.MapClaims{"uid": 11})

	if code := sendApp(t, http.MethodPost, base+"/app/wallets/fiat/withdraw", token); code != http.StatusNotFound {
		t.Errorf("POST /app/wallets/fiat/withdraw with valid token: got %d, want 404", code)
	}
	if code := sendApp(t, http.MethodPost, base+"/app/wallets/crypto/withdraw", ""); code != http.StatusUnauthorized {
		t.Errorf("POST /app/wallets/crypto/withdraw without token: got %d, want 401", code)
	}
}

// TestOrderPaymentRoutesNotMounted v1.0.0 訂單建立即待放行：手動標記付款（PUT /app/orders/:id/pay）
// 與建立綠界付款（POST /app/orders/:id/payment）都已移除。帶有效 App JWT 呼叫標記付款得 404；
// 建立付款因同路徑仍保留查詢付款（GET），go-zero 回 405；兩者都不會進入 handler。
func TestOrderPaymentRoutesNotMounted(t *testing.T) {
	base := startAppRoutesServer(t, Params{})
	token := signToken(t, testAppSecret, jwt.MapClaims{"uid": 11})

	if code := sendApp(t, http.MethodPut, base+"/app/orders/1/pay", token); code != http.StatusNotFound {
		t.Errorf("PUT /app/orders/1/pay with valid token: got %d, want 404", code)
	}
	if code := sendApp(t, http.MethodPost, base+"/app/orders/1/payment", token); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("POST /app/orders/1/payment with valid token: got %d, want 404 or 405", code)
	}
	if code := sendApp(t, http.MethodGet, base+"/app/orders/1/payment", ""); code != http.StatusUnauthorized {
		t.Errorf("GET /app/orders/1/payment without token: got %d, want 401", code)
	}
}
