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

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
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
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	ecpaywebhook_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/response"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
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
	expired order_service.ExpiredOrderConsumerDeps
	orders  order_service.OrderService
}

func newPayHarness(t *testing.T) *payHarness {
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
		DB:             conn,
		OrderRepo:      orders,
		ListingRepo:    listings,
		PaymentRepo:    paymentrepo.New(conn),
		WalletRepo:     k.wallets,
		EscrowRepo:     escrowrepo.New(conn),
		StatusLogRepo:  statusLogs,
		SuspensionRepo: ordersuspensionrepo.New(),
		SettingRepo:    systemsettingrepo.New(conn),
		KYCRepo:        kycrepo.New(conn),
		Config:         cfg,
	})
	webhook := ecpaywebhook_service.New(ecpaywebhook_service.Params{
		Config:        cfg,
		DB:            conn,
		DepositRepo:   fiatdepositrepo.New(conn),
		WalletRepo:    k.wallets,
		OrderRepo:     orders,
		PaymentRepo:   payments,
		AnomalyRepo:   anomalies,
		StatusLogRepo: statusLogs,
		SettingRepo:   systemsettingrepo.New(conn),
		Querier:       gateway.Client(t),
	})

	orderHandler := handlers.NewOrderHandler(orderSvc)
	paymentSvc := orderpayment_service.New(cfg, conn, orders, payments, redisClient)
	paymentHandler := handlers.NewOrderPaymentHandler(paymentSvc)
	webhookHandler := handlers.NewECPayWebhookHandler(webhook)

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)

	rt := router.NewRouter()
	for _, r := range []rest.Route{
		{Method: http.MethodPost, Path: "/app/orders", Handler: orderHandler.Create},
		{Method: http.MethodGet, Path: "/app/orders/:id", Handler: orderHandler.Get},
		{Method: http.MethodPut, Path: "/app/orders/:id/pay", Handler: orderHandler.Pay},
		{Method: http.MethodPut, Path: "/app/orders/:id/cancel", Handler: orderHandler.Cancel},
		{Method: http.MethodPut, Path: "/app/orders/:id/confirm", Handler: orderHandler.Confirm},
		{Method: http.MethodPost, Path: "/app/orders/:id/payment", Handler: paymentHandler.Create},
		{Method: http.MethodGet, Path: "/app/orders/:id/payment", Handler: paymentHandler.Get},
	} {
		if err := rt.Handle(r.Method, r.Path, appJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(conn), nil))
	anomalyHandler := handlers.NewBackendPaymentAnomalyHandler(paymentanomaly_service.New(anomalies))
	backendOrders := backend_order_service.New(backend_order_service.Params{
		DB:            conn,
		OrderRepo:     orders,
		ListingRepo:   listings,
		WalletRepo:    k.wallets,
		PaymentRepo:   payments,
		StatusLogRepo: statusLogs,
	})
	backendHandler := handlers.NewBackendHandler(nil, nil, nil, k.svc, backendOrders)
	for _, r := range wrapBackendRoutes(backendRoutes(backendHandler, nil, nil, nil, anomalyHandler,
		handlers.NewBackendOrderHandler(backendOrders), nil), authz) {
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
			newPaymentPageRoute(handlers.NewPaymentPageHandler(cfg, paymentSvc), paymentPageTimeout)),
		expired: order_service.ExpiredOrderConsumerDeps{
			DB:            conn,
			OrderRepo:     orders,
			ListingRepo:   listings,
			WalletRepo:    k.wallets,
			StatusLogRepo: statusLogs,
		},
		orders: orderSvc,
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

func (h *payHarness) startPayment(t *testing.T, p payParties, orderID int64, method string) paymentForm {
	t.Helper()
	res := h.want(t, "payment "+method, http.StatusOK, http.MethodPost, fmt.Sprintf("/app/orders/%d/payment", orderID), p.buyer.token,
		fmt.Sprintf(`{"method":%q}`, method))
	var form paymentForm
	if err := json.Unmarshal(res.data, &form); err != nil {
		t.Fatal(err)
	}
	return form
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

// TestOrderPaymentAccessAndChannel 付款端點只限買方；綠界訂單不可手動付款、賣方不可取消；manual 訂單行為不變。
func TestOrderPaymentAccessAndChannel(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	path := fmt.Sprintf("/app/orders/%d/payment", orderID)

	detail := h.want(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
	if !strings.Contains(string(detail.data), `"paymentChannel":"ecpay"`) {
		t.Fatalf("detail = %s", detail.raw)
	}

	// 第三人、賣方與不存在的訂單：建立與查詢付款皆回相同的 404。
	missing := h.want(t, "missing", http.StatusNotFound, http.MethodPost, "/app/orders/999999999/payment", p.stranger.token, `{"method":"atm"}`)
	for label, u := range map[string]kycUser{"stranger": p.stranger, "seller": p.seller} {
		res := h.want(t, label+" create", http.StatusNotFound, http.MethodPost, path, u.token, `{"method":"atm"}`)
		if res.raw != missing.raw {
			t.Fatalf("%s body %s != missing body %s", label, res.raw, missing.raw)
		}
		h.want(t, label+" get", http.StatusNotFound, http.MethodGet, path, u.token, "")
	}
	h.want(t, "no token", http.StatusUnauthorized, http.MethodPost, path, "", `{"method":"atm"}`)
	h.want(t, "bad method", http.StatusBadRequest, http.MethodPost, path, p.buyer.token, `{"method":"cvs"}`)
	h.want(t, "no payment yet", http.StatusNotFound, http.MethodGet, path, p.buyer.token, "")
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments`); n != 0 {
		t.Fatalf("rejected requests created %d payments", n)
	}

	atm := h.startPayment(t, p, orderID, "atm")
	fp := atm.FormParams
	if len(atm.MerchantTradeNo) != 20 || !strings.HasPrefix(atm.MerchantTradeNo, "O") || atm.Amount != 300 || atm.Status != "pending" ||
		fp["MerchantTradeNo"] != atm.MerchantTradeNo || fp["ChoosePayment"] != "ATM" || fp["ExpireDate"] != "1" || fp["TotalAmount"] != "300" ||
		fp["ReturnURL"] != payTestPublicBase+"/webhook/ecpay/order-notify" ||
		fp["PaymentInfoURL"] != payTestPublicBase+"/webhook/ecpay/order-payment-info" ||
		atm.PaymentURL != h.gateway.URL+"/Cashier/AioCheckOut/V5" ||
		!ecpay.VerifyCheckMacValue(fp, payTestHashKey, payTestHashIV) {
		t.Fatalf("atm form = %+v", atm)
	}
	if again := h.startPayment(t, p, orderID, "atm"); again.MerchantTradeNo != atm.MerchantTradeNo {
		t.Fatalf("same method must reuse the pending payment: %s vs %s", again.MerchantTradeNo, atm.MerchantTradeNo)
	}
	credit := h.startPayment(t, p, orderID, "credit")
	if credit.MerchantTradeNo == atm.MerchantTradeNo || credit.FormParams["ChoosePayment"] != "Credit" {
		t.Fatalf("credit form = %+v", credit)
	}
	if _, ok := credit.FormParams["ExpireDate"]; ok {
		t.Fatal("credit form must not carry ATM fields")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1 AND status = 'pending'`, orderID); n != 1 {
		t.Fatalf("pending payments = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'void'`, atm.MerchantTradeNo); n != 1 {
		t.Fatal("switching method must void the previous payment")
	}
	got := h.want(t, "get payment", http.StatusOK, http.MethodGet, path, p.buyer.token, "")
	if !strings.Contains(string(got.data), credit.MerchantTradeNo) || !strings.Contains(string(got.data), `"method":"credit"`) {
		t.Fatalf("get payment = %s", got.raw)
	}

	// 綠界訂單：買方不可手動付款、賣方不可取消；訂單仍待付款。
	h.want(t, "manual pay", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/pay", orderID), p.buyer.token, "")
	h.want(t, "seller cancel", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.seller.token, `{"reason":"x"}`)
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("status = %s", s)
	}

	// 已逾付款時限不可建立付款。
	if _, err := h.db.Exec(context.Background(), `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	h.want(t, "past deadline", http.StatusBadRequest, http.MethodPost, path, p.buyer.token, `{"method":"atm"}`)

	// 買方仍可取消綠界訂單。
	h.want(t, "buyer cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)

	// 未設定對外網址時新訂單為 manual：手動付款與賣方取消照舊，不可建立綠界付款。
	h.cfg.ECPay.PublicBaseURL = ""
	manualPay := h.createOrder(t, p)
	h.want(t, "manual order payment endpoint disabled", http.StatusServiceUnavailable, http.MethodPost,
		fmt.Sprintf("/app/orders/%d/payment", manualPay), p.buyer.token, `{"method":"atm"}`)
	h.cfg.ECPay.PublicBaseURL = payTestPublicBase
	h.want(t, "manual order not ecpay", http.StatusBadRequest, http.MethodPost,
		fmt.Sprintf("/app/orders/%d/payment", manualPay), p.buyer.token, `{"method":"atm"}`)
	h.want(t, "manual pay", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/pay", manualPay), p.buyer.token, "")
	h.cfg.ECPay.PublicBaseURL = ""
	manualCancel := h.createOrder(t, p)
	h.cfg.ECPay.PublicBaseURL = payTestPublicBase
	h.want(t, "manual seller cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", manualCancel), p.seller.token, `{"reason":"x"}`)
	if h.orderStatus(t, manualPay) != "paid" || h.orderStatus(t, manualCancel) != "cancelled" {
		t.Fatal("manual order behaviour changed")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id IN ($1, $2) AND payment_channel = 'manual'`, manualPay, manualCancel); n != 2 {
		t.Fatalf("manual orders = %d", n)
	}
	h.assertListingConserved(t, p)
}

// TestOrderNotifyRequiresVerifiedConfirmedPayment 只有驗章通過、商店代號相符且綠界查詢確認的付款能把訂單轉為 paid；
// 同一付款的並發通知只轉換一次；ATM 取號結果只寫帳號資訊。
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

	// 確認付款：並發 10 次通知只轉換一次。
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
	if s := h.orderStatus(t, orderID); s != "paid" {
		t.Fatalf("status = %s, want paid", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'paid'
		AND from_status = 'matched' AND operator_type = 'system'`, orderID); n != 1 {
		t.Fatalf("paid status logs = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'paid'
		AND gateway_trade_no = $2 AND paid_at IS NOT NULL`, tradeNo, gatewayTradeNo); n != 1 {
		t.Fatal("payment not marked paid")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND paid_at IS NOT NULL`, orderID); n != 1 {
		t.Fatal("paid_at not set")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies`); n != 0 {
		t.Fatalf("idempotent resend recorded %d anomalies", n)
	}
	// 已付款後不可取消，ATM 取號結果不再寫入。
	h.want(t, "cancel after paid", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)
	info["vAccount"] = "1111111111111111"
	if body := h.postWebhook(t, "/webhook/ecpay/order-payment-info", info, true); body != "1|OK" {
		t.Fatalf("late payment info = %q", body)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE virtual_account = '1111111111111111'`); n != 0 {
		t.Fatal("payment info overwrote a paid payment")
	}
	h.assertListingConserved(t, p)
}

// TestOrderNotifyRacesWithTimeoutAndCancel 付款確認與逾時、與買方取消並發時只有一種終態；
// 未轉為 paid 的付款留下一筆逾期付款異常；掛單量與賣方鎖定額度守恆。
func TestOrderNotifyRacesWithTimeoutAndCancel(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	ctx := context.Background()

	for i := 0; i < 6; i++ {
		withTimeout := i%2 == 0
		orderID := h.createOrder(t, p)
		pay := h.startPayment(t, p, orderID, "credit")
		gatewayTradeNo := fmt.Sprintf("26120910%08d", i)
		h.gateway.SetTrade(pay.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
		if withTimeout {
			if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, orderID); err != nil {
				t.Fatal(err)
			}
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		var body string
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			body = h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(pay.MerchantTradeNo, gatewayTradeNo, 300), true)
		}()
		go func() {
			defer wg.Done()
			<-start
			if withTimeout {
				if err := order_service.ProcessExpiredOrders(ctx, h.expired); err != nil {
					t.Error(err)
				}
				return
			}
			h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"race"}`)
		}()
		close(start)
		wg.Wait()

		if body != "1|OK" {
			t.Fatalf("round %d: notify = %q", i, body)
		}
		status := h.orderStatus(t, orderID)
		lost := "cancelled"
		if withTimeout {
			lost = "timeout"
		}
		late := h.anomalyCount(t, pay.MerchantTradeNo, "late_payment")
		switch status {
		case "paid":
			if late != 0 {
				t.Fatalf("round %d: paid order has %d late anomalies", i, late)
			}
		case lost:
			if late != 1 {
				t.Fatalf("round %d: %s order has %d late anomalies", i, status, late)
			}
		default:
			t.Fatalf("round %d: status = %s", i, status)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'matched'`, orderID); n != 1 {
			t.Fatalf("round %d: %d transitions out of matched", i, n)
		}
		h.assertListingConserved(t, p)
		// 已轉為 paid 的訂單由賣方放行，避免進行中訂單數影響下一輪。
		if status == "paid" {
			if _, err := h.db.Exec(ctx, `UPDATE orders SET status = 'completed' WHERE id = $1`, orderID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestOrderPaymentAnomalies 逾時後才付款與多付各留一筆異常（重送不重複）；少付照常轉 paid、不記異常；
// 作廢的付款嘗試在訂單仍待付款時照常轉 paid；後台付款異常列表權限同訂單查詢。
func TestOrderPaymentAnomalies(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	ctx := context.Background()

	// 逾時後才付款。
	late := h.createOrder(t, p)
	latePay := h.startPayment(t, p, late, "atm")
	if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, late); err != nil {
		t.Fatal(err)
	}
	if err := order_service.ProcessExpiredOrders(ctx, h.expired); err != nil {
		t.Fatal(err)
	}
	h.gateway.SetTrade(latePay.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612091100000001", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 3; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(latePay.MerchantTradeNo, "2612091100000001", 300), true); body != "1|OK" {
			t.Fatalf("late notify = %q", body)
		}
	}
	if s := h.orderStatus(t, late); s != "timeout" {
		t.Fatalf("late order status = %s", s)
	}
	if n := h.anomalyCount(t, latePay.MerchantTradeNo, "late_payment"); n != 1 {
		t.Fatalf("late anomalies = %d", n)
	}

	// 少付：照常轉 paid 並記錄實付金額，不記異常；重送不重複轉換。
	under := h.createOrder(t, p)
	underPay := h.startPayment(t, p, under, "atm")
	h.gateway.SetTrade(underPay.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612091100000002", TradeAmt: 299, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 3; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(underPay.MerchantTradeNo, "2612091100000002", 300), true); body != "1|OK" {
			t.Fatalf("underpaid notify = %q", body)
		}
	}
	if s := h.orderStatus(t, under); s != "paid" {
		t.Fatalf("underpaid order status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND paid_amount = 299`, under); n != 1 {
		t.Fatal("underpaid order paid_amount")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1`, underPay.MerchantTradeNo); n != 0 {
		t.Fatalf("underpayment recorded %d anomalies", n)
	}

	// 多付：照常轉 paid，記一筆金額不符異常（重送不重複）。
	over := h.createOrder(t, p)
	overPay := h.startPayment(t, p, over, "atm")
	h.gateway.SetTrade(overPay.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612091100000005", TradeAmt: 301, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 3; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(overPay.MerchantTradeNo, "2612091100000005", 300), true); body != "1|OK" {
			t.Fatalf("overpaid notify = %q", body)
		}
	}
	if s := h.orderStatus(t, over); s != "paid" {
		t.Fatalf("overpaid order status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND order_id = $2 AND amount = 301
		AND type = 'amount_mismatch'`, overPay.MerchantTradeNo, over); n != 1 {
		t.Fatalf("overpaid anomalies = %d", n)
	}

	// 作廢的 ATM 嘗試收到付款且訂單仍待付款：照常轉 paid，另一筆待付款嘗試作廢；之後該筆付款為逾期付款。
	voided := h.createOrder(t, p)
	atm := h.startPayment(t, p, voided, "atm")
	credit := h.startPayment(t, p, voided, "credit")
	h.gateway.SetTrade(atm.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612091100000003", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(atm.MerchantTradeNo, "2612091100000003", 300), true); body != "1|OK" {
		t.Fatalf("void notify = %q", body)
	}
	if s := h.orderStatus(t, voided); s != "paid" {
		t.Fatalf("voided payment order status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1 AND status = 'pending'`, voided); n != 0 {
		t.Fatalf("pending payments after paid = %d", n)
	}
	h.gateway.SetTrade(credit.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612091100000004", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(credit.MerchantTradeNo, "2612091100000004", 300), true); body != "1|OK" {
		t.Fatalf("second payment notify = %q", body)
	}
	if n := h.anomalyCount(t, credit.MerchantTradeNo, "late_payment"); n != 1 {
		t.Fatalf("second payment anomalies = %d", n)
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
	if out.Total != 3 || len(out.List) != 2 { // 逾期付款、多付、作廢嘗試的逾期付款
		t.Fatalf("anomaly list = %s", list.raw)
	}
	h.want(t, "finance list", http.StatusForbidden, http.MethodGet, "/backend/payment-anomalies", h.tokens["finance"], "")
	h.want(t, "app token", http.StatusUnauthorized, http.MethodGet, "/backend/payment-anomalies", p.buyer.token, "")
	h.assertListingConserved(t, p)
}

// TestFiatDepositNotifyRequiresConfirmation 法幣入金回調：商店代號、綠界查詢確認與金額相符才入帳；
// 金額不符不入帳並記 order_id 為空的異常；模擬付款規則相同；重送與並發只入帳一次。
func TestFiatDepositNotifyRequiresConfirmation(t *testing.T) {
	h := newPayHarness(t)
	u := h.newUser(t)
	ctx := context.Background()
	newDeposit := func(tradeNo string) {
		if _, err := h.db.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
			VALUES ($1, 'TWD', 1000, $2, 'pending')`, u.id, tradeNo); err != nil {
			t.Fatal(err)
		}
	}
	balance := func() decimal.Decimal {
		var b decimal.Decimal
		if err := h.db.QueryRow(ctx, `SELECT available_balance FROM wallets WHERE user_id = $1 AND currency = 'TWD'`, u.id).Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	initial := balance()

	newDeposit("P000000000000001")
	other := paidNotify("P000000000000001", "2612091200000001", 1000)
	other["MerchantID"] = "3002607"
	if body := h.postWebhook(t, "/webhook/ecpay/notify", other, true); body != "0|merchant mismatch" {
		t.Fatalf("merchant mismatch = %q", body)
	}
	if body := h.postWebhook(t, "/webhook/ecpay/notify", paidNotify("P000000000000001", "2612091200000001", 1000), true); body != "0|payment not confirmed" {
		t.Fatalf("unconfirmed = %q", body)
	}
	simulated := paidNotify("P000000000000001", "2612091200000001", 1000)
	simulated["SimulatePaid"] = "1"
	if body := h.postWebhook(t, "/webhook/ecpay/notify", simulated, true); body != "1|OK" {
		t.Fatalf("simulated = %q", body)
	}
	h.gateway.SetTrade("P000000000000001", ecpaytest.Trade{TradeNo: "2612091200000001", TradeAmt: 999, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 2; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/notify", paidNotify("P000000000000001", "2612091200000001", 1000), true); body != "1|OK" {
			t.Fatalf("mismatch = %q", body)
		}
	}
	if !balance().Equal(initial) {
		t.Fatalf("balance changed to %s", balance())
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = 'P000000000000001'
		AND type = 'amount_mismatch' AND order_id IS NULL AND amount = 999`); n != 1 {
		t.Fatalf("deposit mismatch anomalies = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = 'P000000000000001' AND status = 'pending'`); n != 1 {
		t.Fatal("mismatched deposit must stay pending")
	}

	newDeposit("P000000000000002")
	h.gateway.SetTrade("P000000000000002", ecpaytest.Trade{TradeNo: "2612091200000002", TradeAmt: 1000, TradeStatus: ecpay.TradeStatusPaid, PaymentType: "Credit_CreditCard"})
	var wg sync.WaitGroup
	bodies := make([]string, 5)
	for i := range bodies {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bodies[i] = h.postWebhook(t, "/webhook/ecpay/notify", paidNotify("P000000000000002", "2612091200000002", 1000), true)
		}(i)
	}
	wg.Wait()
	for _, b := range bodies {
		if b != "1|OK" {
			t.Fatalf("deposit notify = %q", b)
		}
	}
	if want := initial.Add(decimal.NewFromInt(1000)); !balance().Equal(want) {
		t.Fatalf("balance = %s, want %s", balance(), want)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = 'P000000000000002' AND status = 'paid'
		AND ecpay_order_no = '2612091200000002'`); n != 1 {
		t.Fatal("deposit not marked paid with gateway trade no")
	}
}
