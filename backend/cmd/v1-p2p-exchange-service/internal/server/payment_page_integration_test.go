package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/router"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/ecpay"
)

var (
	pageCSPPattern   = regexp.MustCompile(`^default-src 'none'; script-src 'nonce-([A-Za-z0-9_-]{22})'; form-action (\S+); frame-ancestors 'none'$`)
	pageInputPattern = regexp.MustCompile(`<input type="hidden" name="([^"]*)" value="([^"]*)">`)
	pageFormPattern  = regexp.MustCompile(`<form id="ecpay-form" method="post" action="([^"]*)"`)
)

const pageNotice = "請轉入與訂單完全相同的金額；少付依實付金額計算放行數量，多付部分由客服人工處理；逾時後付款不會成交，以人工退款處理"

type pageResult struct {
	status int
	header http.Header
	body   string
}

func (h *payHarness) openPage(t *testing.T, method, path string) pageResult {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return pageResult{status: rec.Code, header: rec.Header(), body: rec.Body.String()}
}

// pagePath 由 pageUrl 取出路徑（/pay/ecpay/<token>）與代碼。
func pagePath(t *testing.T, pageURL string) (string, string) {
	t.Helper()
	i := strings.LastIndex(pageURL, orderpayment_service.PaymentPagePathPrefix)
	if i < 0 {
		t.Fatalf("pageUrl %q has no payment page path", pageURL)
	}
	p := pageURL[i:]
	return p, strings.TrimPrefix(p, orderpayment_service.PaymentPagePathPrefix)
}

// pageRedis 直接連線測試 Redis，用來檢查與調整付款頁連結的存活時間。
func pageRedis(t *testing.T) *redis.Client {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR")})
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func pageKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "order_payment:page:" + hex.EncodeToString(sum[:])
}

// assertPageHeaders 檢查付款頁共用標頭，回傳 CSP。
func assertPageHeaders(t *testing.T, label string, res pageResult) string {
	t.Helper()
	for k, want := range map[string]string{
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
		"X-Content-Type-Options": "nosniff",
		"Content-Type":           "text/html; charset=utf-8",
	} {
		if got := res.header.Get(k); got != want {
			t.Fatalf("%s: header %s = %q, want %q", label, k, got, want)
		}
	}
	return res.header.Get("Content-Security-Policy")
}

// parsePageForm 檢查訂單付款頁內容（CSP nonce、表單網址、說明文字）並回傳解跳脫後的表單欄位。
func (h *payHarness) parsePageForm(t *testing.T, res pageResult) map[string]string {
	t.Helper()
	return h.parsePageFormWith(t, res, pageNotice)
}

// parsePageFormWith 同 parsePageForm，說明文字由呼叫端指定（訂單付款頁或信用卡充值付款頁）。
func (h *payHarness) parsePageFormWith(t *testing.T, res pageResult, notice string) map[string]string {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("page status %d: %s", res.status, res.body)
	}
	csp := pageCSPPattern.FindStringSubmatch(assertPageHeaders(t, "page", res))
	if csp == nil {
		t.Fatalf("CSP = %q", res.header.Get("Content-Security-Policy"))
	}
	if csp[2] != h.gateway.URL {
		t.Fatalf("form-action %q, want gateway origin %q", csp[2], h.gateway.URL)
	}
	if !strings.Contains(res.body, fmt.Sprintf(`<script nonce="%s">`, csp[1])) || strings.Count(res.body, "<script") != 1 {
		t.Fatalf("script nonce mismatch:\n%s", res.body)
	}
	action := pageFormPattern.FindStringSubmatch(res.body)
	if action == nil || html.UnescapeString(action[1]) != h.gateway.URL+"/Cashier/AioCheckOut/V5" {
		t.Fatalf("form action = %v", action)
	}
	if !strings.Contains(res.body, notice) || !strings.Contains(res.body, `<button type="submit">`) {
		t.Fatalf("page text or submit button missing:\n%s", res.body)
	}
	fields := map[string]string{}
	for _, m := range pageInputPattern.FindAllStringSubmatch(res.body, -1) {
		fields[html.UnescapeString(m[1])] = html.UnescapeString(m[2])
	}
	return fields
}

// TestPaymentPageOneTimeLink 付款頁連結：每次建立付款產生不同連結；開啟一次後、過期、亂數、格式錯誤、
// 付款嘗試作廢、訂單已非待付款或已逾付款時限，一律回相同的 404；表單欄位與簽章與 API 回傳一致。
func TestPaymentPageOneTimeLink(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	rc := pageRedis(t)
	ctx := context.Background()

	first := h.startPayment(t, p, orderID, "atm")
	second := h.startPayment(t, p, orderID, "atm")
	if first.MerchantTradeNo != second.MerchantTradeNo || first.PageURL == second.PageURL {
		t.Fatalf("same pending payment must get a new page link: %+v / %+v", first, second)
	}
	if !strings.HasPrefix(first.PageURL, payTestPublicBase+"/pay/ecpay/") {
		t.Fatalf("pageUrl = %q", first.PageURL)
	}
	firstPath, firstToken := pagePath(t, first.PageURL)
	if len(firstToken) != 43 {
		t.Fatalf("token length %d", len(firstToken))
	}
	if ttl := rc.TTL(ctx, pageKey(firstToken)).Val(); ttl <= 4*time.Minute || ttl > 5*time.Minute {
		t.Fatalf("page link ttl = %s", ttl)
	}
	if n := rc.Exists(ctx, "order_payment:page:"+firstToken).Val(); n != 0 {
		t.Fatal("Redis key must not contain the raw token")
	}

	// 開啟付款頁：表單欄位與 API 回傳完全相同且簽章有效。
	fields := h.parsePageForm(t, h.openPage(t, http.MethodGet, firstPath))
	if len(fields) != len(first.FormParams) {
		t.Fatalf("page fields %v != api fields %v", fields, first.FormParams)
	}
	for k, v := range first.FormParams {
		if fields[k] != v {
			t.Fatalf("field %s = %q, want %q", k, fields[k], v)
		}
	}
	if !ecpay.VerifyCheckMacValue(fields, payTestHashKey, payTestHashIV) {
		t.Fatal("page form signature invalid")
	}

	notFound := h.openPage(t, http.MethodGet, firstPath)
	if notFound.status != http.StatusNotFound || notFound.body != handlers.PaymentPageNotFoundBody {
		t.Fatalf("reused link: %d %s", notFound.status, notFound.body)
	}
	if csp := assertPageHeaders(t, "404", notFound); csp != "default-src 'none'; frame-ancestors 'none'" {
		t.Fatalf("404 CSP = %q", csp)
	}
	assertSame404 := func(label string, res pageResult) {
		t.Helper()
		if res.status != notFound.status || res.body != notFound.body {
			t.Fatalf("%s: %d %q, want the same 404", label, res.status, res.body)
		}
		for _, k := range []string{"Cache-Control", "Referrer-Policy", "X-Content-Type-Options", "Content-Type", "Content-Security-Policy"} {
			if res.header.Get(k) != notFound.header.Get(k) {
				t.Fatalf("%s: header %s = %q, want %q", label, k, res.header.Get(k), notFound.header.Get(k))
			}
		}
	}

	// 過期：把連結的存活時間縮到 1 毫秒。
	_, expiredToken := pagePath(t, h.startPayment(t, p, orderID, "atm").PageURL)
	if err := rc.PExpire(ctx, pageKey(expiredToken), time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	assertSame404("expired", h.openPage(t, http.MethodGet, "/pay/ecpay/"+expiredToken))

	// 亂數與格式錯誤的代碼。
	_, randomToken := pagePath(t, "x/pay/ecpay/"+strings.Repeat("A", 43))
	assertSame404("random", h.openPage(t, http.MethodGet, "/pay/ecpay/"+randomToken))
	_, liveToken := pagePath(t, h.startPayment(t, p, orderID, "atm").PageURL)
	for label, path := range map[string]string{
		"short":         "/pay/ecpay/abc",
		"padded":        "/pay/ecpay/" + liveToken + "=",
		"extra segment": "/pay/ecpay/" + liveToken + "/x",
		"root":          "/pay/ecpay/",
	} {
		assertSame404(label, h.openPage(t, http.MethodGet, path))
	}
	// 非 GET 不消耗連結。
	assertSame404("post", h.openPage(t, http.MethodPost, "/pay/ecpay/"+liveToken))
	h.parsePageForm(t, h.openPage(t, http.MethodGet, "//pay/./ecpay/"+liveToken))

	// 付款嘗試已作廢（改用信用卡）：舊方式的連結失效，新方式的連結可用。
	_, atmToken := pagePath(t, h.startPayment(t, p, orderID, "atm").PageURL)
	credit := h.startPayment(t, p, orderID, "credit")
	assertSame404("void payment", h.openPage(t, http.MethodGet, "/pay/ecpay/"+atmToken))
	creditPath, _ := pagePath(t, credit.PageURL)
	if f := h.parsePageForm(t, h.openPage(t, http.MethodGet, creditPath)); f["ChoosePayment"] != "Credit" || f["MerchantTradeNo"] != credit.MerchantTradeNo {
		t.Fatalf("credit page fields = %v", f)
	}

	// 已逾付款時限。
	_, lateToken := pagePath(t, h.startPayment(t, p, orderID, "credit").PageURL)
	if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	assertSame404("past deadline", h.openPage(t, http.MethodGet, "/pay/ecpay/"+lateToken))
	if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() + INTERVAL '10 minutes' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}

	// 訂單已非待付款（買方取消）。
	_, cancelToken := pagePath(t, h.startPayment(t, p, orderID, "credit").PageURL)
	h.want(t, "buyer cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)
	assertSame404("cancelled order", h.openPage(t, http.MethodGet, "/pay/ecpay/"+cancelToken))
	h.assertListingConserved(t, p)
}

// TestPaymentPageOnlyBuyerGetsLink 賣方與第三人建立付款回 404 且回應不含付款頁連結。
func TestPaymentPageOnlyBuyerGetsLink(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	path := fmt.Sprintf("/app/orders/%d/payment", orderID)
	for label, u := range map[string]kycUser{"seller": p.seller, "stranger": p.stranger} {
		res := h.want(t, label, http.StatusNotFound, http.MethodPost, path, u.token, `{"method":"atm"}`)
		if strings.Contains(res.raw, "pageUrl") || strings.Contains(res.raw, "/pay/ecpay/") {
			t.Fatalf("%s response leaks a page link: %s", label, res.raw)
		}
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1`, orderID); n != 0 {
		t.Fatalf("rejected requests created %d payments", n)
	}
}

// TestPaymentPageEscapesFieldValues 欄位值含 HTML 特殊字元時，付款頁以跳脫輸出且解跳脫後簽章仍有效。
func TestPaymentPageEscapesFieldValues(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	const hostile = `https://api.example.test/a"><script>alert(1)</script>&x='y`
	h.cfg.ECPay.PublicBaseURL = hostile
	orderID := h.createOrder(t, p)
	form := h.startPayment(t, p, orderID, "atm")
	path, _ := pagePath(t, form.PageURL)
	res := h.openPage(t, http.MethodGet, path)
	fields := h.parsePageForm(t, res)
	if fields["ReturnURL"] != hostile+"/webhook/ecpay/order-notify" {
		t.Fatalf("ReturnURL = %q", fields["ReturnURL"])
	}
	if !ecpay.VerifyCheckMacValue(fields, payTestHashKey, payTestHashIV) {
		t.Fatal("signature invalid after unescaping")
	}
	if strings.Contains(res.body, `"><script>alert(1)</script>`) || strings.Count(res.body, "<script") != 1 {
		t.Fatalf("field value not escaped:\n%s", res.body)
	}
}

// TestPaymentPageRedisFailure Redis 無法使用時建立付款回 503 且不回付款頁連結；付款頁回 503。
func TestPaymentPageRedisFailure(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)

	broken := rdb.NewFromConfig(rdb.Config{Addr: fmt.Sprintf("127.0.0.1:%d", freePort(t))})
	t.Cleanup(func() { _ = broken.Close() })
	svc := orderpayment_service.New(h.cfg, h.conn, orderrepo.New(h.conn), orderpaymentrepo.New(h.conn), broken)
	api := handlers.NewOrderPaymentHandler(svc)

	rt := router.NewRouter()
	if err := rt.Handle(http.MethodPost, "/app/orders/:id/payment", handler.Authorize(testAppSecret)(http.HandlerFunc(api.Create))); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/app/orders/%d/payment", orderID), strings.NewReader(`{"method":"atm"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.buyer.token)
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "pageUrl") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}

	page := newPaymentPageRoute(handlers.NewPaymentPageHandler(h.cfg, svc, nil), paymentPageTimeout)
	rec = httptest.NewRecorder()
	page.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pay/ecpay/"+strings.Repeat("A", 43), nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != handlers.PaymentPageUnavailableBody {
		t.Fatalf("page got %d %s", rec.Code, rec.Body.String())
	}
}

// fakePageService 付款頁日誌測試用：代碼為 knownToken 時回傳含標記欄位的付款表單，其餘回 404；可延遲或 panic。
type fakePageService struct {
	orderpayment_service.OrderPaymentService
	b          *webhookBehaviour
	knownToken string
}

const pageLogMarker = "PAGELOGMARKERVALUE"

func (f fakePageService) RedeemPaymentPage(ctx context.Context, token string) (*orderpayment_service.PaymentPage, error) {
	if err := f.b.run(ctx); err != nil {
		return nil, err
	}
	if token != f.knownToken {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	return &orderpayment_service.PaymentPage{
		Action: "https://ecpay.example.test/Cashier/AioCheckOut/V5",
		Fields: map[string]string{"MerchantTradeNo": pageLogMarker, "CheckMacValue": pageLogMarker + "MAC"},
		Amount: 300,
		Method: "atm",
	}, nil
}

func getPage(t *testing.T, method, target string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(method, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://evil.example.test")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(body)
}

// TestPaymentPageNeverLogsToken 以正式的 newRestServer 組合（含 go-zero 預設中介層與 CORS）啟動伺服器：
// 付款頁在 200、404、非 GET、逾時與 panic 時，日誌都不含連結代碼與表單內容，回應不含跨來源存取標頭；
// 對照組證明一般 go-zero 路由確實會把路徑寫入日誌。
func TestPaymentPageNeverLogsToken(t *testing.T) {
	const token = "LOGTOKENxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	behaviour := &webhookBehaviour{}
	cfg := &config.Config{}
	cfg.ECPay = config.ECPayConf{BaseURL: "https://ecpay.example.test"}
	page := newPaymentPageRoute(handlers.NewPaymentPageHandler(cfg, fakePageService{b: behaviour, knownToken: token}, nil), 300*time.Millisecond)

	port := freePort(t)
	var c rest.RestConf
	if err := conf.LoadFromJsonBytes([]byte(fmt.Sprintf(`{"Name":"pay-page-log-test","Mode":"test","Host":"127.0.0.1","Port":%d}`, port)), &c); err != nil {
		t.Fatal(err)
	}
	srv := newRestServer(c, http.NotFoundHandler(), nil, page)
	srv.AddRoute(rest.Route{Method: http.MethodGet, Path: "/control/:token", Handler: func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}})
	started := make(chan *http.Server, 1)
	go srv.StartWithOpts(extendNetworkTimeouts, func(s *http.Server) { started <- s })
	httpSrv := <-started
	t.Cleanup(func() { _ = httpSrv.Close() })
	waitForPort(t, port)
	base := fmt.Sprintf("http://127.0.0.1:%d", port)

	logs := captureLogs(t)
	if code, _, _ := getPage(t, http.MethodGet, base+"/control/"+token); code != http.StatusInternalServerError {
		t.Fatalf("control status = %d", code)
	}
	waitForLog(t, logs, "/control/")
	if !strings.Contains(logs.String(), token) {
		t.Fatalf("對照組未記錄路徑，日誌擷取無效：\n%s", logs.String())
	}

	logs = captureLogs(t)
	cases := []struct {
		name, method, path string
		delay              time.Duration
		panic              bool
		wantCode           int
	}{
		{"成功", http.MethodGet, "/pay/ecpay/" + token, 0, false, http.StatusOK},
		{"不存在", http.MethodGet, "/pay/ecpay/" + strings.Replace(token, "LOG", "XYZ", 1), 0, false, http.StatusNotFound},
		{"多一段", http.MethodGet, "/pay/ecpay/" + token + "/extra", 0, false, http.StatusNotFound},
		{"大小寫", http.MethodGet, "/PAY/Ecpay/" + token, 0, false, http.StatusNotFound},
		{"非 GET", http.MethodPost, "/pay/ecpay/" + token, 0, false, http.StatusNotFound},
		{"逾時", http.MethodGet, "/pay/ecpay/" + token, time.Second, false, http.StatusServiceUnavailable},
		{"panic", http.MethodGet, "/pay/ecpay/" + token, 0, true, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		behaviour.set(tc.delay, tc.panic)
		code, header, body := getPage(t, tc.method, base+tc.path)
		if code != tc.wantCode {
			t.Errorf("%s: status %d, want %d (%s)", tc.name, code, tc.wantCode, body)
		}
		if header.Get("Cache-Control") != "no-store" || header.Get("Referrer-Policy") != "no-referrer" ||
			header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: missing page headers %v", tc.name, header)
		}
		if header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: page must not allow cross-origin reads", tc.name)
		}
		if tc.wantCode == http.StatusOK && !strings.Contains(body, pageLogMarker) {
			t.Errorf("%s: page body missing form", tc.name)
		}
	}
	time.Sleep(1200 * time.Millisecond) // 等逾時情境的 handler 結束並寫完日誌
	out := logs.String()
	if !strings.Contains(out, "[payment-page] handler panic") {
		t.Fatalf("panic 情境應有堆疊日誌（確認擷取有效）：\n%s", out)
	}
	for _, secret := range []string{token[3:], pageLogMarker, "/pay/ecpay", "/PAY/"} {
		if strings.Contains(out, secret) {
			t.Fatalf("日誌含付款頁內容 %q：\n%s", secret, out)
		}
	}
}

// TestPaymentPageRouterKeepsOtherRoutes 只有 /pay/ecpay 之下的路徑由 paymentPageRouter 處理，其餘交給原本的 router。
func TestPaymentPageRouterKeepsOtherRoutes(t *testing.T) {
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	inner := http.NewServeMux()
	inner.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := newPaymentPageRouter(routerAdapter{inner}, page)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/pay/ecpay/abc", http.StatusTeapot},
		{http.MethodGet, "/pay/ecpay", http.StatusTeapot},
		{http.MethodPost, "/pay/ecpay/abc/def", http.StatusTeapot},
		{http.MethodGet, "//pay/../pay/ecpay/abc", http.StatusTeapot},
		{http.MethodGet, "/Pay/ECPAY/abc", http.StatusTeapot},
		{http.MethodGet, "/pay/ecpayx", http.StatusNoContent},
		{http.MethodGet, "/pay", http.StatusNoContent},
		{http.MethodGet, "/app/orders/1/payment", http.StatusNoContent},
		{http.MethodPost, ecpayOrderNotifyPath, http.StatusNoContent},
	} {
		req, _ := http.NewRequest(tc.method, "http://x"+tc.path, nil)
		rec := &statusRecorder{header: http.Header{}}
		r.ServeHTTP(rec, req)
		if rec.code != tc.want {
			t.Errorf("%s %s: %d, want %d", tc.method, tc.path, rec.code, tc.want)
		}
	}
}
