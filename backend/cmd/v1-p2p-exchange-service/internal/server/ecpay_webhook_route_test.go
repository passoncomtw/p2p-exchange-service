package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	ecpaywebhook_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/pkg/ecpay"
)

// 日誌斷言用的通知欄位（測試資料）。
const logTestVirtualAccount = "9103522175887271"

// webhookBehaviour 控制綠界查詢與付款嘗試查詢的延遲或 panic。
type webhookBehaviour struct {
	mu    sync.Mutex
	delay time.Duration
	panic bool
}

func (b *webhookBehaviour) set(delay time.Duration, doPanic bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.delay, b.panic = delay, doPanic
}

func (b *webhookBehaviour) run(ctx context.Context) error {
	b.mu.Lock()
	delay, doPanic := b.delay, b.panic
	b.mu.Unlock()
	if doPanic {
		panic("webhook dependency exploded")
	}
	select {
	case <-time.After(delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type behaviourQuerier struct{ b *webhookBehaviour }

func (q behaviourQuerier) QueryTradeInfo(ctx context.Context, _ string) (*ecpay.TradeInfo, error) {
	if err := q.b.run(ctx); err != nil {
		return nil, err
	}
	return nil, errors.New("not paid")
}

type behaviourPaymentRepo struct {
	orderpaymentrepo.OrderPaymentRepository
	b *webhookBehaviour
}

func (r behaviourPaymentRepo) FindByMerchantTradeNo(ctx context.Context, no string) (*entity.OrderPayment, error) {
	if err := r.b.run(ctx); err != nil {
		return nil, err
	}
	return &entity.OrderPayment{ID: 1, OrderID: 1, Method: entity.OrderPaymentMethodATM, MerchantTradeNo: no, Amount: 300, Status: entity.OrderPaymentStatusPending}, nil
}

type panickingDepositRepo struct {
	fiatdepositrepo.FiatDepositRepository
}

func (panickingDepositRepo) FindByMerchantTradeNo(context.Context, string) (*entity.FiatDeposit, error) {
	panic("deposit lookup exploded")
}

// newBehaviourWebhookHandler query 控制綠界查詢，lookup 控制付款嘗試查詢。
func newBehaviourWebhookHandler(query, lookup *webhookBehaviour) *handlers.ECPayWebhookHandler {
	cfg := &config.Config{}
	cfg.ECPay = config.ECPayConf{MerchantID: payTestMerchantID, HashKey: payTestHashKey, HashIV: payTestHashIV, BaseURL: "https://ecpay.example.test"}
	return handlers.NewECPayWebhookHandler(ecpaywebhook_service.New(ecpaywebhook_service.Params{
		Config:      cfg,
		DepositRepo: panickingDepositRepo{},
		PaymentRepo: behaviourPaymentRepo{b: lookup},
		Querier:     behaviourQuerier{b: query},
	}))
}

// startWebhookLogTestServer 以正式的 newRestServer 組合（含 go-zero 預設中介層與 extendNetworkTimeouts）啟動伺服器，
// 另註冊一條一般 go-zero 路由作為對照：讀取請求內容後回 500。
func startWebhookLogTestServer(t *testing.T, routes map[string]http.Handler) string {
	t.Helper()
	port := freePort(t)
	var c rest.RestConf
	if err := conf.LoadFromJsonBytes([]byte(fmt.Sprintf(`{"Name":"ecpay-log-test","Mode":"test","Host":"127.0.0.1","Port":%d}`, port)), &c); err != nil {
		t.Fatal(err)
	}
	srv := newRestServer(c, http.NotFoundHandler(), routes, http.NotFoundHandler())
	srv.AddRoute(rest.Route{Method: http.MethodPost, Path: "/control/echo-fail", Handler: func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusInternalServerError)
	}})
	started := make(chan *http.Server, 1)
	go srv.StartWithOpts(extendNetworkTimeouts, func(s *http.Server) { started <- s })
	httpSrv := <-started
	t.Cleanup(func() { _ = httpSrv.Close() })
	waitForPort(t, port)
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

func waitForPort(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
		if err == nil {
			resp.Body.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// signedWebhookBody 已簽章的付款結果與 ATM 取號欄位，回傳 form 內容與 CheckMacValue。
func signedWebhookBody(rtnCode string) (string, string) {
	p := map[string]string{
		"MerchantID": payTestMerchantID, "MerchantTradeNo": "OLOGTEST000000000001", "RtnCode": rtnCode, "RtnMsg": "x",
		"TradeNo": "2612091000000001", "TradeAmt": "300", "PaymentType": "ATM_TAISHIN", "TradeDate": "2026/12/09 09:59:00",
		"PaymentDate": "2026/12/09 10:00:00", "SimulatePaid": "0", "BankCode": "812", "vAccount": logTestVirtualAccount,
		"ExpireDate": "2026/12/10",
	}
	p["CheckMacValue"] = ecpay.CheckMacValue(p, payTestHashKey, payTestHashIV)
	form := url.Values{}
	for k, v := range p {
		form.Set(k, v)
	}
	return form.Encode(), p["CheckMacValue"]
}

func postForm(t *testing.T, target, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(target, "application/x-www-form-urlencoded", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

// TestECPayWebhookNeverLogsRequestBody 綠界通知路由（含充值取號）在逾時、panic 與請求過大時，日誌都不含簽章與帳號；
// 對照組證明一般 go-zero 路由在 5xx 時確實會把請求內容寫入日誌。
func TestECPayWebhookNeverLogsRequestBody(t *testing.T) {
	query, lookup := &webhookBehaviour{}, &webhookBehaviour{}
	base := startWebhookLogTestServer(t, newECPayWebhookRoutes(newBehaviourWebhookHandler(query, lookup), 4096, 300*time.Millisecond))
	notifyBody, signature := signedWebhookBody("1")
	infoBody, _ := signedWebhookBody("2")

	logs := captureLogs(t)
	if code, _ := postForm(t, base+"/control/echo-fail", notifyBody); code != http.StatusInternalServerError {
		t.Fatalf("control status = %d", code)
	}
	waitForLog(t, logs, "/control/echo-fail")
	if !strings.Contains(logs.String(), signature) {
		t.Fatalf("對照組未記錄請求內容，日誌擷取無效：\n%s", logs.String())
	}

	logs = captureLogs(t)
	cases := []struct {
		name, path, body string
		queryDelay       time.Duration
		lookupDelay      time.Duration
		queryPanic       bool
		wantCode         int
		wantBody         string
	}{
		{"慢查詢逾時", ecpayOrderNotifyPath, notifyBody, time.Second, 0, false, http.StatusServiceUnavailable, ecpayWebhookTimeoutBody},
		{"路徑正規化", "/webhook/ecpay/order-notify/", notifyBody, time.Second, 0, false, http.StatusServiceUnavailable, ecpayWebhookTimeoutBody},
		{"路徑正規化2", "//webhook/./ecpay/order-notify", notifyBody, time.Second, 0, false, http.StatusServiceUnavailable, ecpayWebhookTimeoutBody},
		{"取號逾時", ecpayPaymentInfoPath, infoBody, 0, time.Second, false, http.StatusServiceUnavailable, ecpayWebhookTimeoutBody},
		{"查詢 panic", ecpayOrderNotifyPath, notifyBody, 0, 0, true, http.StatusInternalServerError, ecpayWebhookPanicBody},
		{"入金 panic", ecpayNotifyPath, notifyBody, 0, 0, false, http.StatusInternalServerError, ecpayWebhookPanicBody},
		{"充值取號 panic", ecpayDepositPaymentInfoPath, infoBody, 0, 0, false, http.StatusInternalServerError, ecpayWebhookPanicBody},
		{"充值取號請求過大", ecpayDepositPaymentInfoPath, infoBody + "&pad=" + strings.Repeat("A", 8192), 0, 0, false, http.StatusRequestEntityTooLarge, ""},
		{"請求過大", ecpayOrderNotifyPath, notifyBody + "&pad=" + strings.Repeat("A", 8192), 0, 0, false, http.StatusRequestEntityTooLarge, ""},
		{"正常回應", ecpayOrderNotifyPath, notifyBody, 0, 0, false, http.StatusOK, "0|payment not confirmed"},
	}
	for _, tc := range cases {
		query.set(tc.queryDelay, tc.queryPanic)
		lookup.set(tc.lookupDelay, false)
		code, body := postForm(t, base+tc.path, tc.body)
		if code != tc.wantCode || body != tc.wantBody {
			t.Errorf("%s: got %d %q, want %d %q", tc.name, code, body, tc.wantCode, tc.wantBody)
		}
	}
	time.Sleep(1200 * time.Millisecond) // 等逾時情境的 handler 結束並寫完日誌
	out := logs.String()
	if !strings.Contains(out, "[ecpay-webhook] handler panic") {
		t.Fatalf("panic 情境應有堆疊日誌（確認擷取有效）：\n%s", out)
	}
	for _, secret := range []string{signature, logTestVirtualAccount, "CheckMacValue"} {
		if strings.Contains(out, secret) {
			t.Fatalf("日誌含通知內容 %q：\n%s", secret, out)
		}
	}
}

// TestECPayWebhookOutlastsDefaultRouteTimeout 綠界查詢耗時超過 go-zero 預設路由逾時（3 秒）時，
// 正式的通知逾時仍讓請求正常完成。
func TestECPayWebhookOutlastsDefaultRouteTimeout(t *testing.T) {
	query := &webhookBehaviour{}
	base := startWebhookLogTestServer(t, newECPayWebhookRoutes(newBehaviourWebhookHandler(query, &webhookBehaviour{}), 1<<20, ecpayWebhookTimeout))
	notifyBody, _ := signedWebhookBody("1")
	query.set(3500*time.Millisecond, false)
	if code, body := postForm(t, base+ecpayOrderNotifyPath, notifyBody); code != http.StatusOK || body != "0|payment not confirmed" {
		t.Fatalf("got %d %q", code, body)
	}
}

// TestECPayWebhookTimeoutBudget 通知逾時涵蓋綠界查詢逾時，且不超過放寬後的伺服器讀寫逾時。
func TestECPayWebhookTimeoutBudget(t *testing.T) {
	if ecpayWebhookTimeout <= ecpay.QueryTimeout {
		t.Fatalf("webhook timeout %s must exceed query timeout %s", ecpayWebhookTimeout, ecpay.QueryTimeout)
	}
	svr := &http.Server{ReadTimeout: 2400 * time.Millisecond, WriteTimeout: 3300 * time.Millisecond}
	extendNetworkTimeouts(svr)
	if svr.ReadTimeout < ecpayWebhookTimeout || svr.WriteTimeout < ecpayWebhookTimeout {
		t.Fatalf("network timeouts %s/%s shorter than webhook timeout %s", svr.ReadTimeout, svr.WriteTimeout, ecpayWebhookTimeout)
	}
}

// TestECPayWebhookRouterKeepsOtherRoutes 只有 POST 綠界通知路徑由 ecpayWebhookRouter 處理，其餘交給原本的 router。
func TestECPayWebhookRouterKeepsOtherRoutes(t *testing.T) {
	bypass := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	inner := http.NewServeMux()
	inner.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := newECPayWebhookRouter(routerAdapter{inner}, map[string]http.Handler{
		ecpayNotifyPath: bypass, ecpayOrderNotifyPath: bypass, ecpayPaymentInfoPath: bypass, ecpayDepositPaymentInfoPath: bypass,
	})
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, ecpayNotifyPath, http.StatusTeapot},
		{http.MethodPost, ecpayOrderNotifyPath, http.StatusTeapot},
		{http.MethodPost, ecpayPaymentInfoPath, http.StatusTeapot},
		{http.MethodPost, ecpayDepositPaymentInfoPath, http.StatusTeapot},
		{http.MethodPost, "//webhook/ecpay/./deposit-payment-info/", http.StatusTeapot},
		{http.MethodGet, ecpayDepositPaymentInfoPath, http.StatusNoContent},
		{http.MethodPost, "/webhook/ecpay/notify/", http.StatusTeapot},
		{http.MethodGet, ecpayOrderNotifyPath, http.StatusNoContent},
		{http.MethodPost, "/webhook/ecpay", http.StatusNoContent},
		{http.MethodPost, "/webhook/ecpay/notify/extra", http.StatusNoContent},
		{http.MethodPost, "/app/kyc", http.StatusNoContent},
	} {
		req, _ := http.NewRequest(tc.method, "http://x"+tc.path, nil)
		rec := &statusRecorder{header: http.Header{}}
		r.ServeHTTP(rec, req)
		if rec.code != tc.want {
			t.Errorf("%s %s: %d, want %d", tc.method, tc.path, rec.code, tc.want)
		}
	}
}

// TestECPayWebhookRoutesIncludeDepositPaymentInfo 正式的通知路由表包含充值取號路徑，且與表單送出的 PaymentInfoURL 路徑相同。
func TestECPayWebhookRoutesIncludeDepositPaymentInfo(t *testing.T) {
	if ecpayDepositPaymentInfoPath != fiatdeposit_service.PaymentInfoPath {
		t.Fatalf("route %q != PaymentInfoURL path %q", ecpayDepositPaymentInfoPath, fiatdeposit_service.PaymentInfoPath)
	}
	routes := newECPayWebhookRoutes(newBehaviourWebhookHandler(&webhookBehaviour{}, &webhookBehaviour{}), 1<<20, ecpayWebhookTimeout)
	for _, p := range []string{ecpayNotifyPath, ecpayOrderNotifyPath, ecpayPaymentInfoPath, ecpayDepositPaymentInfoPath} {
		if routes[p] == nil {
			t.Fatalf("webhook route %s missing", p)
		}
	}
}
