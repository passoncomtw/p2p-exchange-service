package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	apierrors "p2p-exchange/internal/errors"
)

// 日誌斷言用的個資（測試資料）。
const (
	piiName     = "測試姓名甲乙"
	piiIDNumber = "A123456789"
)

var piiBody = fmt.Sprintf(`{"name":%q,"idNumber":%q,"frontPhoto":"AA==","backPhoto":"AA=="}`, piiName, piiIDNumber)

// syncBuffer 供 logx 並發寫入的緩衝。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// submitBehaviourService 依 mode 決定送審的結果；其餘方法走到即 panic。
type submitBehaviourService struct {
	kyc_service.KYCService
	mu   sync.Mutex
	mode string
}

func (s *submitBehaviourService) setMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = mode
}

func (s *submitBehaviourService) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

func (s *submitBehaviourService) PrecheckSubmit(context.Context, int64) error {
	if s.current() == "unavailable" {
		return kyc_service.ErrUnavailable
	}
	return nil
}

func (s *submitBehaviourService) Submit(_ context.Context, _ int64, _ app_interface.SubmitKYCRequest) (*app_interface.KYCStatusResponse, error) {
	switch s.current() {
	case "panic":
		panic("submit exploded")
	case "slow":
		time.Sleep(600 * time.Millisecond)
	case "internal":
		return nil, apierrors.ErrInternal
	}
	return &app_interface.KYCStatusResponse{Status: "pending"}, nil
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// startLogTestServer 以正式的 newRestServer 組合（含 go-zero 預設中介層）啟動伺服器，
// 另註冊一條一般 go-zero 路由作為對照：讀取請求內容後回 500。
func startLogTestServer(t *testing.T, svc kyc_service.KYCService, submitTimeout time.Duration) (string, *http.Server) {
	t.Helper()
	port := freePort(t)
	var c rest.RestConf
	if err := conf.LoadFromJsonBytes([]byte(fmt.Sprintf(`{"Name":"kyc-log-test","Mode":"test","Host":"127.0.0.1","Port":%d}`, port)), &c); err != nil {
		t.Fatal(err)
	}
	srv := newRestServer(c, newKYCSubmitHandler(testAppSecret, submitTimeout, handlers.NewKYCHandler(svc).Submit), nil, http.NotFoundHandler())
	srv.AddRoute(rest.Route{Method: http.MethodPost, Path: "/control/echo-fail", Handler: func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusInternalServerError)
	}})

	started := make(chan *http.Server, 1)
	go srv.StartWithOpts(extendNetworkTimeouts, func(s *http.Server) { started <- s })
	httpSrv := <-started
	t.Cleanup(func() { _ = httpSrv.Close() })

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return base, httpSrv
}

func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	logx.SetLevel(logx.InfoLevel)
	logx.SetWriter(logx.NewWriter(buf))
	t.Cleanup(logx.Disable)
	return buf
}

func postRaw(t *testing.T, url, token, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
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
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode
}

// TestKYCSubmitNeverLogsRequestBody 送審路由在 5xx、panic、逾時、未登入與功能未開放時，
// 日誌都不含姓名與身分證字號；對照組證明一般 go-zero 路由在 5xx 時確實會把請求內容寫入日誌。
func TestKYCSubmitNeverLogsRequestBody(t *testing.T) {
	svc := &submitBehaviourService{}
	base, _ := startLogTestServer(t, svc, 300*time.Millisecond)
	logs := captureLogs(t)
	token := signToken(t, testAppSecret, jwt.MapClaims{"uid": 11})

	if code := postRaw(t, base+"/control/echo-fail", token, piiBody); code != http.StatusInternalServerError {
		t.Fatalf("control status = %d", code)
	}
	waitForLog(t, logs, "/control/echo-fail")
	if !strings.Contains(logs.String(), piiIDNumber) {
		t.Fatalf("對照組未記錄請求內容，日誌擷取無效：\n%s", logs.String())
	}

	// 以下情境改用新的擷取緩衝，只檢查送審路由產生的日誌。
	logs = captureLogs(t)
	cases := []struct {
		mode, path, token string
		want              int
	}{
		{"internal", "/app/kyc", token, http.StatusInternalServerError},
		{"panic", "/app/kyc", token, http.StatusInternalServerError},
		{"slow", "/app/kyc", token, http.StatusServiceUnavailable},
		{"unavailable", "/app/kyc", token, http.StatusServiceUnavailable},
		{"ok", "/app/kyc", "not-a-jwt", http.StatusUnauthorized},
		{"ok", "/app/kyc", signToken(t, "wrong-secret", jwt.MapClaims{"uid": 11}), http.StatusUnauthorized},
		{"internal", "/app/kyc/", token, http.StatusInternalServerError},
		{"internal", "//app/./kyc", token, http.StatusInternalServerError},
		{"ok", "/app/kyc", token, http.StatusOK},
	}
	for _, tc := range cases {
		svc.setMode(tc.mode)
		if code := postRaw(t, base+tc.path, tc.token, piiBody); code != tc.want {
			t.Errorf("%s %s: status = %d, want %d", tc.mode, tc.path, code, tc.want)
		}
	}
	time.Sleep(800 * time.Millisecond) // 等逾時情境的 handler 結束並寫完日誌
	if !strings.Contains(logs.String(), "submit handler panic") {
		t.Fatalf("panic 情境應有堆疊日誌（確認擷取有效）：\n%s", logs.String())
	}
	for _, pii := range []string{piiIDNumber, piiName, `"idNumber"`} {
		if strings.Contains(logs.String(), pii) {
			t.Fatalf("日誌含個資 %q：\n%s", pii, logs.String())
		}
	}
}

func waitForLog(t *testing.T, logs *syncBuffer, needle string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(logs.String(), needle) {
		if time.Now().After(deadline) {
			t.Fatalf("log %q not written:\n%s", needle, logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestKYCSubmitRouteKeepsOtherRoutes 其他方法與路徑仍交給 go-zero router（GET /app/kyc 走一般 JWT 群組）。
func TestKYCSubmitRouteKeepsOtherRoutes(t *testing.T) {
	submit := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	inner := http.NewServeMux()
	inner.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := &kycSubmitRouter{Router: nil, submit: submit}
	r.Router = routerAdapter{inner}

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/app/kyc", http.StatusTeapot},
		{http.MethodPost, "/app/kyc/", http.StatusTeapot},
		{http.MethodGet, "/app/kyc", http.StatusNoContent},
		{http.MethodPut, "/app/kyc", http.StatusNoContent},
		{http.MethodPost, "/app/kyc/extra", http.StatusNoContent},
		{http.MethodPost, "/app/kycx", http.StatusNoContent},
	} {
		req, _ := http.NewRequest(tc.method, "http://x"+tc.path, nil)
		rec := &statusRecorder{header: http.Header{}}
		r.ServeHTTP(rec, req)
		if rec.code != tc.want {
			t.Errorf("%s %s: %d, want %d", tc.method, tc.path, rec.code, tc.want)
		}
	}
}

type routerAdapter struct{ *http.ServeMux }

func (routerAdapter) Handle(string, string, http.Handler) error { return nil }
func (routerAdapter) SetNotFoundHandler(http.Handler)           {}
func (routerAdapter) SetNotAllowedHandler(http.Handler)         {}

type statusRecorder struct {
	header http.Header
	code   int
}

func (s *statusRecorder) Header() http.Header         { return s.header }
func (s *statusRecorder) Write(p []byte) (int, error) { return len(p), nil }
func (s *statusRecorder) WriteHeader(code int)        { s.code = code }

func TestExtendNetworkTimeouts(t *testing.T) {
	svr := &http.Server{ReadTimeout: 2400 * time.Millisecond, WriteTimeout: 3300 * time.Millisecond}
	extendNetworkTimeouts(svr)
	if svr.ReadHeaderTimeout != 2400*time.Millisecond || svr.ReadTimeout != kycSubmitTimeout || svr.WriteTimeout != kycSubmitTimeout*11/10 {
		t.Fatalf("timeouts = header %s read %s write %s", svr.ReadHeaderTimeout, svr.ReadTimeout, svr.WriteTimeout)
	}
	none := &http.Server{}
	extendNetworkTimeouts(none)
	if none.ReadTimeout != 0 || none.WriteTimeout != 0 || none.ReadHeaderTimeout != 0 {
		t.Fatalf("未設逾時時不應變更: %+v", none)
	}
}
