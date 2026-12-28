package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	dashboardrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/dashboard"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddashboard_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_dashboard"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	ecpaywebhook_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/response"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
	"p2p-exchange/pkg/mq"
)

// 測試用佔位設定（非真實憑證），與 newKYCHarness 相同。
const (
	payTestMerchantID = "2000132"
	payTestHashKey    = "testplaceholder1"
	payTestHashIV     = "testplaceholder2"
	payTestPublicBase = "https://api.example.test"
)

// payHarness 在 kycHarness 的暫存資料庫上，以綠界設定組出訂單、付款、回調（與正式環境相同的 ecpayWebhookRouter）、
// 付款頁（與正式環境相同的 paymentPageRouter）與後台付款異常路由；
// 綠界查詢由 ecpaytest 假伺服器回應，不連線外部服務。付款頁連結存於 TEST_REDIS_ADDR 指向的 Redis。
type payHarness struct {
	*kycHarness
	cfg     *config.Config
	gateway *ecpaytest.Server
	rdb     *rdb.Client
	router  http.Handler
	orders  order_service.OrderService
	// paymentSvc 建立綠界付款嘗試。App 的建立付款端點已移除，測試以它重現本版之前建立的付款嘗試。
	paymentSvc orderpayment_service.OrderPaymentService
	// deposits 信用卡充值；settler 為充值結案元件（付款確認與逾期共用）。
	deposits fiatdeposit_service.FiatDepositService
	settler  fiatdeposit_service.Settler
}

func newPayHarness(t *testing.T) *payHarness {
	t.Helper()
	return newPayHarnessWith(t, nil)
}

// newPayHarnessWith 同 newPayHarness，另可注入訂單狀態推播用的 publisher（nil 為不發布）。
func newPayHarnessWith(t *testing.T, publisher mq.Publisher) *payHarness {
	t.Helper()
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		t.Skip("TEST_REDIS_ADDR not set; skipping order payment integration test")
	}
	redisClient := rdb.NewFromConfig(rdb.Config{Addr: redisAddr})
	t.Cleanup(func() { _ = redisClient.Close() })
	k := newKYCHarness(t, true)
	gateway := ecpaytest.NewServer(t, payTestMerchantID, payTestHashKey, payTestHashIV)

	cfg := &config.Config{}
	cfg.App.AccessSecret = testAppSecret
	cfg.Backend.AccessSecret = testBackendSecret
	cfg.ECPay = config.ECPayConf{
		MerchantID:    payTestMerchantID,
		HashKey:       payTestHashKey,
		HashIV:        payTestHashIV,
		BaseURL:       gateway.URL,
		PublicBaseURL: payTestPublicBase,
	}

	conn := k.conn
	orders := orderrepo.New(conn)
	listings := listingrepo.New(conn)
	statusLogs := orderstatuslogrepo.New(conn)
	payments := orderpaymentrepo.New(conn)
	anomalies := paymentanomalyrepo.New(conn)

	orderSvc := order_service.New(order_service.Params{
		DB:                conn,
		MQPublisher:       publisher,
		OrderRepo:         orders,
		ListingRepo:       listings,
		WalletRepo:        k.wallets,
		EscrowRepo:        escrowrepo.New(conn),
		StatusLogRepo:     statusLogs,
		SuspensionRepo:    ordersuspensionrepo.New(),
		SettingRepo:       systemsettingrepo.New(conn),
		KYCRepo:           kycrepo.New(conn),
		PaymentMethodRepo: paymentrepo.New(conn),
	})
	depositRepo := fiatdepositrepo.New(conn)
	settler := fiatdeposit_service.NewSettler(conn, depositRepo, k.wallets, anomalies, publisher)
	depositSvc := fiatdeposit_service.New(fiatdeposit_service.Params{
		Config:      cfg,
		DB:          conn,
		Repo:        depositRepo,
		WalletRepo:  k.wallets,
		SettingRepo: systemsettingrepo.New(conn),
		Rates:       exchangerate_service.New(conn, exchangeraterepo.New(conn)),
		RDB:         redisClient,
	})
	webhook := ecpaywebhook_service.New(ecpaywebhook_service.Params{
		Config:         cfg,
		DB:             conn,
		MQPublisher:    publisher,
		DepositRepo:    depositRepo,
		WalletRepo:     k.wallets,
		PaymentRepo:    payments,
		AnomalyRepo:    anomalies,
		DepositSettler: settler,
		Querier:        gateway.Client(t),
	})

	orderHandler := handlers.NewOrderHandler(orderSvc)
	paymentSvc := orderpayment_service.New(cfg, conn, orders, payments, redisClient)
	paymentHandler := handlers.NewOrderPaymentHandler(paymentSvc)
	webhookHandler := handlers.NewECPayWebhookHandler(webhook)
	depositHandler := handlers.NewFiatDepositHandler(depositSvc, k.svc)

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)

	rt := router.NewRouter()
	for _, r := range []rest.Route{
		{Method: http.MethodPost, Path: "/app/orders", Handler: orderHandler.Create},
		{Method: http.MethodGet, Path: "/app/orders/:id", Handler: orderHandler.Get},
		{Method: http.MethodPut, Path: "/app/orders/:id/cancel", Handler: orderHandler.Cancel},
		{Method: http.MethodPut, Path: "/app/orders/:id/confirm", Handler: orderHandler.Confirm},
		{Method: http.MethodGet, Path: "/app/orders/:id/payment", Handler: paymentHandler.Get},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/deposit", Handler: depositHandler.Create},
		{Method: http.MethodGet, Path: "/app/wallets/fiat/deposits", Handler: depositHandler.List},
		{Method: http.MethodGet, Path: "/app/wallets/fiat/deposits/:id", Handler: depositHandler.Get},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/deposits/:id/payment-url", Handler: depositHandler.RefreshPaymentURL},
	} {
		if err := rt.Handle(r.Method, r.Path, appJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(conn), nil))
	anomalyHandler := handlers.NewBackendPaymentAnomalyHandler(paymentanomaly_service.New(anomalies, publisher))
	backendOrders := backend_order_service.New(backend_order_service.Params{
		DB:            conn,
		OrderRepo:     orders,
		ListingRepo:   listings,
		WalletRepo:    k.wallets,
		PaymentRepo:   payments,
		StatusLogRepo: statusLogs,
	})
	backendHandler := handlers.NewBackendHandler(nil, nil, nil, k.svc, backendOrders, backenddashboard_service.New(dashboardrepo.New(conn)))
	for _, r := range wrapBackendRoutes(backendRoutes(backendHandler, nil, nil, nil, anomalyHandler,
		handlers.NewBackendOrderHandler(backendOrders), nil, nil, nil, nil), authz) {
		if r.Path != "/backend/payment-anomalies" && r.Path != "/backend/dashboard" && !strings.HasPrefix(r.Path, "/backend/orders") {
			continue
		}
		if err := rt.Handle(r.Method, r.Path, backendJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}

	return &payHarness{
		kycHarness: k,
		cfg:        cfg,
		gateway:    gateway,
		rdb:        redisClient,
		router: newPaymentPageRouter(
			newECPayWebhookRouter(rt, newECPayWebhookRoutes(webhookHandler, 1<<20, ecpayWebhookTimeout)),
			newPaymentPageRoute(handlers.NewPaymentPageHandler(cfg, paymentSvc, depositSvc), paymentPageTimeout)),
		orders:     orderSvc,
		paymentSvc: paymentSvc,
		deposits:   depositSvc,
		settler:    settler,
	}
}

func (h *payHarness) call(t *testing.T, method, path, token, body string) kycResult {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	var out struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return kycResult{status: rec.Code, header: rec.Header(), raw: rec.Body.String(), code: out.Code, data: out.Data}
}

func (h *payHarness) want(t *testing.T, label string, status int, method, path, token, body string) kycResult {
	t.Helper()
	res := h.call(t, method, path, token, body)
	if res.status != status {
		t.Fatalf("%s: %s %s got %d (%s), want %d", label, method, path, res.status, res.raw, status)
	}
	return res
}

// payParties 商家賣方、已通過實名的買方與第三人，以及賣方的一張單價 30、總量 500 的賣出掛單。
type payParties struct {
	seller, buyer, stranger kycUser
	listingID               int64
}

func (h *payHarness) parties(t *testing.T) payParties {
	t.Helper()
	p := payParties{seller: h.newUser(t), buyer: h.newUser(t), stranger: h.newUser(t)}
	h.promoteToMerchant(t, p.seller)
	for _, u := range []kycUser{p.buyer, p.stranger} {
		if _, err := h.db.Exec(context.Background(), approvedKYCFixture, u.id); err != nil {
			t.Fatal(err)
		}
	}
	p.listingID = h.newListing(t, p.seller)
	return p
}

// createOrder 買方以 300 元（10 USDT）下單，回傳訂單 ID。
func (h *payHarness) createOrder(t *testing.T, p payParties) int64 {
	t.Helper()
	res := h.want(t, "create order", http.StatusOK, http.MethodPost, "/app/orders", p.buyer.token,
		fmt.Sprintf(`{"listingId":%d,"fiatAmount":"300"}`, p.listingID))
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil || out.ID == 0 {
		t.Fatalf("decode order %s: %v", res.raw, err)
	}
	return out.ID
}

type paymentForm struct {
	MerchantTradeNo string            `json:"merchantTradeNo"`
	Method          string            `json:"method"`
	Status          string            `json:"status"`
	Amount          int64             `json:"amount"`
	PaymentURL      string            `json:"paymentUrl"`
	FormParams      map[string]string `json:"formParams"`
	PageURL         string            `json:"pageUrl"`
}

// markLegacyECPay 把待放行訂單改為 ecpay 管道，重現新訂單固定為 manual 之前建立的舊訂單。
func (h *payHarness) markLegacyECPay(t *testing.T, orderID int64) {
	t.Helper()
	tag, err := h.db.Exec(context.Background(), `UPDATE orders SET payment_channel = 'ecpay' WHERE id = $1`, orderID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("mark order %d as legacy ecpay: %v (rows %d)", orderID, err, tag.RowsAffected())
	}
}

// startPayment 以付款服務替買方建立綠界付款嘗試，重現本版之前經已移除的 POST /app/orders/:id/payment 建立的付款嘗試（訂單一併改為舊的 ecpay 管道）。
func (h *payHarness) startPayment(t *testing.T, p payParties, orderID int64, method string) paymentForm {
	t.Helper()
	h.markLegacyECPay(t, orderID)
	resp, err := h.paymentSvc.CreatePayment(context.Background(), p.buyer.id, orderID, method)
	if err != nil {
		t.Fatalf("create payment %s: %v", method, err)
	}
	return paymentForm{
		MerchantTradeNo: resp.MerchantTradeNo,
		Method:          resp.Method,
		Status:          resp.Status,
		Amount:          resp.Amount,
		PaymentURL:      resp.PaymentURL,
		FormParams:      resp.FormParams,
		PageURL:         resp.PageURL,
	}
}

// postWebhook 以綠界簽章送出 form 通知，回傳純文字回應。
func (h *payHarness) postWebhook(t *testing.T, path string, fields map[string]string, sign bool) string {
	t.Helper()
	if sign {
		fields["CheckMacValue"] = ecpay.CheckMacValue(fields, payTestHashKey, payTestHashIV)
	}
	form := url.Values{}
	for k, v := range fields {
		form.Set(k, v)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: HTTP %d", path, rec.Code)
	}
	return rec.Body.String()
}

func paidNotify(tradeNo, gatewayTradeNo string, amount int64) map[string]string {
	return map[string]string{
		"MerchantID":           payTestMerchantID,
		"MerchantTradeNo":      tradeNo,
		"RtnCode":              "1",
		"RtnMsg":               "交易成功",
		"TradeNo":              gatewayTradeNo,
		"TradeAmt":             fmt.Sprintf("%d", amount),
		"PaymentDate":          "2026/12/09 10:00:00",
		"PaymentType":          "ATM_TAISHIN",
		"PaymentTypeChargeFee": "0",
		"TradeDate":            "2026/12/09 09:59:00",
		"SimulatePaid":         "0",
		"StoreID":              "",
		"CustomField1":         "",
	}
}

func (h *payHarness) orderStatus(t *testing.T, orderID int64) string {
	t.Helper()
	var s string
	if err := h.db.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// assertListingConserved 掛單剩餘量加上進行中與已完成訂單的數量等於掛單總量，且賣方鎖定額度等於總量
// （訂單付款確認、逾時、取消都不動錢包）。
func (h *payHarness) assertListingConserved(t *testing.T, p payParties) {
	t.Helper()
	var ok bool
	if err := h.db.QueryRow(context.Background(), `SELECT l.remaining_amount + COALESCE((SELECT SUM(o.crypto_amount) FROM orders o
		WHERE o.listing_id = l.id AND o.status IN ('matched', 'paid', 'releasing', 'completed')), 0) = l.total_amount
		AND (SELECT frozen_balance FROM wallets WHERE user_id = l.user_id AND currency = 'USDT') = l.total_amount
		FROM listings l WHERE l.id = $1`, p.listingID).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("listing amount or seller frozen balance not conserved")
	}
}

func (h *payHarness) anomalyCount(t *testing.T, tradeNo, kind string) int64 {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND type = $2`, tradeNo, kind)
}

// TestOrderPaymentAccessAndChannel 查詢付款只限買方；綠界已設定且有對外網址時新訂單仍為 manual，賣方可取消；
// 舊的 ecpay 訂單賣方不可取消；兩種付款管道的訂單都待放行，商家可直接放行。
func TestOrderPaymentAccessAndChannel(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	path := fmt.Sprintf("/app/orders/%d/payment", orderID)

	detail := h.want(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
	if !strings.Contains(string(detail.data), `"paymentChannel":"manual"`) {
		t.Fatalf("detail = %s", detail.raw)
	}

	// 第三人、賣方查詢付款皆回 404；沒有付款嘗試時買方也回 404。
	for label, u := range map[string]kycUser{"stranger": p.stranger, "seller": p.seller} {
		h.want(t, label+" get", http.StatusNotFound, http.MethodGet, path, u.token, "")
	}
	h.want(t, "no token", http.StatusUnauthorized, http.MethodGet, path, "", "")
	h.want(t, "no payment yet", http.StatusNotFound, http.MethodGet, path, p.buyer.token, "")

	credit := h.startPayment(t, p, orderID, "credit")
	got := h.want(t, "get payment", http.StatusOK, http.MethodGet, path, p.buyer.token, "")
	if !strings.Contains(string(got.data), credit.MerchantTradeNo) || !strings.Contains(string(got.data), `"method":"credit"`) {
		t.Fatalf("get payment = %s", got.raw)
	}

	// 舊的綠界訂單：賣方不可取消；訂單待放行，商家可放行全部數量。
	h.want(t, "seller cancel", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.seller.token, `{"reason":"x"}`)
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("status = %s", s)
	}
	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'completed' AND paid_amount IS NULL
		AND released_amount = crypto_amount`, orderID); n != 1 {
		t.Fatal("ecpay order must release its full amount without a paid amount")
	}

	// 新訂單為 manual：賣方可取消，商家可放行。
	manualRelease := h.createOrder(t, p)
	manualCancel := h.createOrder(t, p)
	h.want(t, "manual seller cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", manualCancel), p.seller.token, `{"reason":"x"}`)
	h.confirm(t, p.seller.token, manualRelease, http.StatusOK)
	if h.orderStatus(t, manualRelease) != "completed" || h.orderStatus(t, manualCancel) != "cancelled" {
		t.Fatal("manual order behaviour changed")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id IN ($1, $2) AND payment_channel = 'manual'`, manualRelease, manualCancel); n != 2 {
		t.Fatalf("manual orders = %d", n)
	}
	h.assertReleaseInvariants(t, p)
}

// TestOrderNotifyRequiresVerifiedConfirmedPayment 只有驗章通過、商店代號相符且綠界查詢確認的付款才記為付款異常；
// 確認的付款不改變訂單、實付金額與付款嘗試，並發重送只記一筆逾期付款異常；ATM 取號結果只寫帳號資訊。
// 訂單之後照常由商家放行全部數量。
func TestOrderNotifyRequiresVerifiedConfirmedPayment(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	atm := h.startPayment(t, p, orderID, "atm")
	tradeNo := atm.MerchantTradeNo
	const gatewayTradeNo = "2612091000000001"

	// ATM 取號結果：只寫帳號與期限，不改訂單。
	info := map[string]string{
		"MerchantID": payTestMerchantID, "MerchantTradeNo": tradeNo, "RtnCode": "2", "RtnMsg": "Get VirtualAccount Succeeded",
		"TradeNo": gatewayTradeNo, "TradeAmt": "300", "PaymentType": "ATM_TAISHIN", "TradeDate": "2026/12/09 09:59:00",
		"BankCode": "812", "vAccount": "9103522175887271", "ExpireDate": "2026/12/10", "StoreID": "", "CustomField1": "",
	}
	tampered := map[string]string{}
	for k, v := range info {
		tampered[k] = v
	}
	tampered["CheckMacValue"] = ecpay.CheckMacValue(tampered, payTestHashKey, payTestHashIV)
	tampered["vAccount"] = "0000000000000000"
	if body := h.postWebhook(t, "/webhook/ecpay/order-payment-info", tampered, false); body != "0|signature mismatch" {
		t.Fatalf("tampered payment info = %q", body)
	}
	if body := h.postWebhook(t, "/webhook/ecpay/order-payment-info", info, true); body != "1|OK" {
		t.Fatalf("payment info = %q", body)
	}
	got := h.want(t, "get payment", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d/payment", orderID), p.buyer.token, "")
	if !strings.Contains(string(got.data), `"bankCode":"812"`) || !strings.Contains(string(got.data), `"virtualAccount":"9103522175887271"`) ||
		!strings.Contains(string(got.data), `"expireAt":"2026-12-10T15:59:59Z"`) {
		t.Fatalf("payment after info = %s", got.raw)
	}
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("payment info changed order to %s", s)
	}

	// 竄改、商店代號不符、查詢未確認、付款未成功、模擬付款：狀態皆不變。
	forged := paidNotify(tradeNo, gatewayTradeNo, 300)
	forged["CheckMacValue"] = ecpay.CheckMacValue(forged, payTestHashKey, payTestHashIV)
	forged["TradeAmt"] = "1"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", forged, false); body != "0|signature mismatch" {
		t.Fatalf("tampered notify = %q", body)
	}
	otherMerchant := paidNotify(tradeNo, gatewayTradeNo, 300)
	otherMerchant["MerchantID"] = "3002607"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", otherMerchant, true); body != "0|merchant mismatch" {
		t.Fatalf("merchant mismatch notify = %q", body)
	}
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true); body != "0|payment not confirmed" {
		t.Fatalf("unconfirmed notify = %q", body)
	}
	h.gateway.SetTrade(tradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: "0"})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true); body != "0|payment not confirmed" {
		t.Fatalf("unpaid notify = %q", body)
	}
	h.gateway.SetTrade(tradeNo, ecpaytest.Trade{MerchantID: "3002607", TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true); body != "0|payment not confirmed" {
		t.Fatalf("query merchant mismatch notify = %q", body)
	}
	h.gateway.SetTrade(tradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	h.gateway.TamperSignature(true)
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true); body != "0|payment not confirmed" {
		t.Fatalf("tampered query response notify = %q", body)
	}
	h.gateway.TamperSignature(false)
	failed := paidNotify(tradeNo, gatewayTradeNo, 300)
	failed["RtnCode"] = "10100058"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", failed, true); body != "1|OK" {
		t.Fatalf("failed payment notify = %q", body)
	}
	queriesBefore := h.gateway.Queries(tradeNo)
	simulated := paidNotify(tradeNo, gatewayTradeNo, 300)
	simulated["SimulatePaid"] = "1"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", simulated, true); body != "1|OK" {
		t.Fatalf("simulated notify = %q", body)
	}
	if h.gateway.Queries(tradeNo) != queriesBefore {
		t.Fatal("simulated payment must not be confirmed while the flag is off")
	}
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("status after rejected notifies = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies`); n != 0 {
		t.Fatalf("anomalies = %d", n)
	}

	// 確認付款：並發 10 次通知，訂單不變，只記一筆逾期付款異常。
	var wg sync.WaitGroup
	bodies := make([]string, 10)
	start := make(chan struct{})
	for i := range bodies {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			bodies[i] = h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true)
		}(i)
	}
	close(start)
	wg.Wait()
	for i, b := range bodies {
		if b != "1|OK" {
			t.Fatalf("concurrent notify %d = %q", i, b)
		}
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched' AND paid_amount IS NULL AND paid_at IS NULL`, orderID); n != 1 {
		t.Fatal("confirmed payment changed the order")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status <> 'matched'`, orderID); n != 0 {
		t.Fatalf("status transitions = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'pending' AND paid_at IS NULL`, tradeNo); n != 1 {
		t.Fatal("confirmed payment changed the payment attempt")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND gateway_trade_no = $2 AND type = 'late_payment'
		AND amount = 300 AND order_id = $3`, tradeNo, gatewayTradeNo, orderID); n != 1 {
		t.Fatalf("late payment anomalies = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies`); n != 1 {
		t.Fatalf("anomalies = %d", n)
	}
	h.assertListingConserved(t, p)

	// 訂單照常待放行：商家放行全部數量。
	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'completed' AND released_amount = crypto_amount`, orderID); n != 1 {
		t.Fatal("order not fully released")
	}
	h.assertReleaseInvariants(t, p)
}

// TestOrderNotifyRacesWithCancel 付款確認與買方取消並發：取消一定成功，付款只記一筆逾期付款異常；
// 掛單量與賣方鎖定額度守恆。
func TestOrderNotifyRacesWithCancel(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)

	for i := 0; i < 6; i++ {
		orderID := h.createOrder(t, p)
		pay := h.startPayment(t, p, orderID, "credit")
		gatewayTradeNo := fmt.Sprintf("26120910%08d", i)
		h.gateway.SetTrade(pay.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})

		var wg sync.WaitGroup
		start := make(chan struct{})
		var body string
		var cancel kycResult
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			body = h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(pay.MerchantTradeNo, gatewayTradeNo, 300), true)
		}()
		go func() {
			defer wg.Done()
			<-start
			cancel = h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"race"}`)
		}()
		close(start)
		wg.Wait()

		if body != "1|OK" || cancel.status != http.StatusOK {
			t.Fatalf("round %d: notify = %q, cancel = %d (%s)", i, body, cancel.status, cancel.raw)
		}
		if s := h.orderStatus(t, orderID); s != "cancelled" {
			t.Fatalf("round %d: status = %s", i, s)
		}
		if late := h.anomalyCount(t, pay.MerchantTradeNo, "late_payment"); late != 1 {
			t.Fatalf("round %d: %d late anomalies", i, late)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'matched'`, orderID); n != 1 {
			t.Fatalf("round %d: %d transitions out of matched", i, n)
		}
		h.assertListingConserved(t, p)
	}
}

// TestOrderPaymentAnomalies 取消後才付款、少付、多付、作廢付款嘗試收到付款都只記一筆逾期付款異常（重送不重複），
// 訂單、實付金額與付款嘗試不變；後台付款異常列表權限同訂單查詢。
func TestOrderPaymentAnomalies(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)

	notify := func(label, tradeNo, gatewayTradeNo string, amount int64) {
		t.Helper()
		h.gateway.SetTrade(tradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: amount, TradeStatus: ecpay.TradeStatusPaid})
		for i := 0; i < 3; i++ {
			if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(tradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
				t.Fatalf("%s notify = %q", label, body)
			}
		}
		if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND type = 'late_payment' AND amount = $2`,
			tradeNo, amount); n != 1 {
			t.Fatalf("%s anomalies = %d", label, n)
		}
	}

	// 取消後才付款。
	late := h.createOrder(t, p)
	latePay := h.startPayment(t, p, late, "atm")
	h.want(t, "cancel before late payment", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", late), p.buyer.token, `{"reason":"x"}`)
	notify("late", latePay.MerchantTradeNo, "2612091100000001", 300)
	if s := h.orderStatus(t, late); s != "cancelled" {
		t.Fatalf("late order status = %s", s)
	}

	// 少付與多付：訂單維持待放行，不寫實付金額，付款嘗試仍為 pending。
	for i, amount := range []int64{299, 301} {
		orderID := h.createOrder(t, p)
		pay := h.startPayment(t, p, orderID, "atm")
		notify(fmt.Sprintf("amount %d", amount), pay.MerchantTradeNo, fmt.Sprintf("261209110000001%d", i), amount)
		if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched' AND paid_amount IS NULL`, orderID); n != 1 {
			t.Fatalf("amount %d: order changed", amount)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'pending'`, pay.MerchantTradeNo); n != 1 {
			t.Fatalf("amount %d: payment attempt changed", amount)
		}
	}

	// 作廢的 ATM 嘗試收到付款：付款嘗試仍為作廢，另一筆待付款嘗試不變。
	voided := h.createOrder(t, p)
	atm := h.startPayment(t, p, voided, "atm")
	credit := h.startPayment(t, p, voided, "credit")
	notify("void", atm.MerchantTradeNo, "2612091100000003", 300)
	if s := h.orderStatus(t, voided); s != "matched" {
		t.Fatalf("voided payment order status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'void'`, atm.MerchantTradeNo); n != 1 {
		t.Fatal("void payment changed")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'pending'`, credit.MerchantTradeNo); n != 1 {
		t.Fatal("pending payment changed")
	}

	list := h.want(t, "cs list", http.StatusOK, http.MethodGet, "/backend/payment-anomalies?limit=2", h.tokens["cs"], "")
	var out struct {
		List []struct {
			OrderID *int64 `json:"orderId"`
			Type    string `json:"type"`
		} `json:"list"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(list.data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 4 || len(out.List) != 2 { // 取消後付款、少付、多付、作廢嘗試的付款
		t.Fatalf("anomaly list = %s", list.raw)
	}
	h.want(t, "finance list", http.StatusForbidden, http.MethodGet, "/backend/payment-anomalies", h.tokens["finance"], "")
	h.want(t, "app token", http.StatusUnauthorized, http.MethodGet, "/backend/payment-anomalies", p.buyer.token, "")
	h.assertListingConserved(t, p)
}
