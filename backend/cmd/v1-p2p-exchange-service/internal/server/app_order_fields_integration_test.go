package server

// App 訂單查詢補齊欄位的 PostgreSQL 整合測試（拋棄式資料庫，套用全部 migration）：
// 以 App JWT 包裝正式的 App handler，商戶端走正式的 /merchant/* 路由，營運端經由後台訂單服務。
//
// 環境變數 TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v4"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	wallet_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/wallet"
	"p2p-exchange/internal/response"
)

// appFieldsHarness 商家路由與服務（bizHarness）加上以 App JWT 包裝的 App 訂單與錢包 handler。
type appFieldsHarness struct {
	*bizHarness
	app          http.Handler
	listings     listing_service.ListingService
	backendOrder backend_order_service.BackendOrderService
}

func newAppFieldsHarness(t *testing.T) *appFieldsHarness {
	t.Helper()
	biz := newBuyBizHarness(t)
	conn := biz.conn
	listings := listingrepo.New(conn)
	wallets := walletrepo.New(conn, nil)

	orders := handlers.NewOrderHandler(biz.orderSvc)
	walletHandler := handlers.NewWalletHandler(wallet_service.New(wallets))
	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	rt := router.NewRouter()
	for _, r := range []struct {
		method, path string
		h            http.HandlerFunc
	}{
		{http.MethodGet, "/app/orders", orders.List},
		{http.MethodGet, "/app/orders/:id", orders.Get},
		{http.MethodGet, "/app/wallets", walletHandler.List},
		{http.MethodGet, "/app/wallets/:currency/ledgers", walletHandler.ListLedgers},
	} {
		if err := rt.Handle(r.method, r.path, appJWT(r.h)); err != nil {
			t.Fatal(err)
		}
	}
	return &appFieldsHarness{
		bizHarness: biz,
		app:        rt,
		listings:   listing_service.New(conn, listings, wallets, ordersuspensionrepo.New(), paymentrepo.New(conn), systemsettingrepo.New(conn)),
		backendOrder: backend_order_service.New(backend_order_service.Params{
			DB:            conn,
			OrderRepo:     orderrepo.New(conn),
			ListingRepo:   listings,
			WalletRepo:    wallets,
			PaymentRepo:   orderpaymentrepo.New(conn),
			StatusLogRepo: orderstatuslogrepo.New(conn),
		}),
	}
}

// appGet 以 uid 的 App token 送出 GET，回傳狀態碼與原始回應。
func (h *appFieldsHarness) appGet(t *testing.T, uid int64, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, testAppSecret, jwt.MapClaims{"uid": uid}))
	rec := httptest.NewRecorder()
	h.app.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// mustAppGet 以 uid 送出 GET，要求 200 並把 data 解到 out。
func (h *appFieldsHarness) mustAppGet(t *testing.T, uid int64, path string, out any) string {
	t.Helper()
	code, raw := h.appGet(t, uid, path)
	if code != http.StatusOK {
		t.Fatalf("GET %s as %d: got %d %s", path, uid, code, raw)
	}
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if out != nil {
		if err := json.Unmarshal(body.Data, out); err != nil {
			t.Fatalf("decode data %s: %v", body.Data, err)
		}
	}
	return raw
}

// phoneUser 帳號名等於手機號碼的 App 使用者（實名已通過、有收款帳戶與 initial USDT）。
func (h *appFieldsHarness) phoneUser(t *testing.T, initial string) (int64, string) {
	t.Helper()
	uid := h.fundedAppUser(t, initial)
	phone := fmt.Sprintf("09%08d", uid%100000000)
	if _, err := h.conn.ExecCtx(context.Background(), `UPDATE app_users SET username = $2, phone = $2 WHERE id = $1`, uid, phone); err != nil {
		t.Fatal(err)
	}
	return uid, phone
}

// legacySellListing 非商家使用者名下的 sell 掛單與其一筆 matched 訂單（App 建掛單已關閉，屬舊資料）：
// 暫時以商家身分建立掛單並讓 taker 吃單，再移除商家身分。回傳掛單與訂單 id。
func (h *appFieldsHarness) legacySellListing(t *testing.T, owner, taker int64, total, fiat string) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := h.conn.ExecCtx(ctx,
		`INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash,
		   must_change_password, status, totp_secret_enc, totp_confirmed, created_by)
		 VALUES ($1, $2, 'legacy', '00000000', 'legacy', '0900000000', $3, 'x', FALSE, 'active', '\x00'::bytea, TRUE, $4)`,
		owner, bizUnique("暫時商行"), bizUnique("legacy")+"@example.com", h.superID); err != nil {
		t.Fatal(err)
	}
	created, err := h.listings.Create(ctx, owner, listing_service.CreateInput{
		Type:           "sell",
		CryptoCurrency: bizCurrency,
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString(total),
		Terms: listing_service.Terms{
			Price:        decimal.RequireFromString("30"),
			MinOrderFiat: decimal.RequireFromString("1"),
			MaxOrderFiat: decimal.RequireFromString("100000000"),
		},
	}, noListingGuard)
	if err != nil {
		t.Fatalf("create legacy sell listing: %v", err)
	}
	orderID := h.mustTake(t, taker, created.ID, fiat)
	if _, err := h.conn.ExecCtx(ctx, `DELETE FROM merchants WHERE app_user_id = $1`, owner); err != nil {
		t.Fatal(err)
	}
	return created.ID, orderID
}

// merchantNameOf 商家目前的商戶名稱。
func (h *appFieldsHarness) merchantNameOf(t *testing.T, m *activeMerchant) string {
	t.Helper()
	var name string
	if err := h.conn.QueryRowCtx(context.Background(), &name, `SELECT name FROM merchants WHERE id = $1`, m.id); err != nil {
		t.Fatal(err)
	}
	return name
}

// orderNamesByID App 訂單列表依 id 對應的 merchantName。
func orderNamesByID(t *testing.T, raw json.RawMessage) map[int64]string {
	t.Helper()
	var list struct {
		List []struct {
			ID           int64   `json:"id"`
			MerchantName *string `json:"merchantName"`
		} `json:"list"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	for _, item := range list.List {
		if item.MerchantName == nil {
			t.Fatalf("order %d has no merchantName key", item.ID)
		}
		names[item.ID] = *item.MerchantName
	}
	return names
}

// TestAppOrderMerchantName App 訂單列表與詳情的 merchantName：sell 與 buy 訂單都是掛單擁有者（商家）的商戶名稱；
// 擁有者不是商家時為空字串且回應不含任何手機號碼。商戶與營運的訂單回應不含 App 專用欄位。
func TestAppOrderMerchantName(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()

	m := h.newActiveMerchant(t, "100")
	merchantName := h.merchantNameOf(t, m)
	sellListing := h.createListing(t, m, "50")
	buyListing := h.createBuyListing(t, m, "50")

	user, userPhone := h.phoneUser(t, "100")
	sellOrder := h.mustTake(t, user, sellListing, "300")
	buyOrder := h.mustTake(t, user, buyListing, "300")

	legacyOwner, ownerPhone := h.phoneUser(t, "100")
	_, legacyOrder := h.legacySellListing(t, legacyOwner, user, "20", "300")

	var data json.RawMessage
	raw := h.mustAppGet(t, user, "/app/orders", &data)
	names := orderNamesByID(t, data)
	if names[sellOrder] != merchantName || names[buyOrder] != merchantName {
		t.Fatalf("merchantName sell/buy = %q/%q, want %q", names[sellOrder], names[buyOrder], merchantName)
	}
	if got, ok := names[legacyOrder]; !ok || got != "" {
		t.Fatalf("legacy owner merchantName = %q (present %v), want empty", got, ok)
	}
	if strings.Contains(raw, ownerPhone) || strings.Contains(raw, userPhone) {
		t.Fatalf("App order list contains a phone number: %s", raw)
	}

	for _, c := range []struct {
		orderID int64
		want    string
	}{{sellOrder, merchantName}, {buyOrder, merchantName}, {legacyOrder, ""}} {
		var detail struct {
			MerchantName *string `json:"merchantName"`
		}
		raw := h.mustAppGet(t, user, fmt.Sprintf("/app/orders/%d", c.orderID), &detail)
		if detail.MerchantName == nil || *detail.MerchantName != c.want {
			t.Fatalf("order %d detail merchantName = %v, want %q", c.orderID, detail.MerchantName, c.want)
		}
		if strings.Contains(raw, ownerPhone) {
			t.Fatalf("order %d detail contains owner phone: %s", c.orderID, raw)
		}
	}

	// 商戶與營運的訂單回應不含 App 專用欄位。
	for _, path := range []string{"/merchant/orders", fmt.Sprintf("/merchant/orders/%d", sellOrder)} {
		_, resp := h.do(t, http.MethodGet, path, m.token, nil)
		if strings.Contains(string(resp.Data), `"merchantName"`) || strings.Contains(string(resp.Data), `"cancelledToday"`) {
			t.Fatalf("merchant %s has App-only fields: %s", path, resp.Data)
		}
	}
	backendList, err := h.backendOrder.List(ctx, backend_interface.BackendListOrdersRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	backendDetail, err := h.backendOrder.Get(ctx, sellOrder)
	if err != nil {
		t.Fatal(err)
	}
	for label, v := range map[string]any{"backend list": backendList, "backend detail": backendDetail} {
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), `"merchantName"`) || strings.Contains(string(encoded), `"cancelledToday"`) {
			t.Fatalf("%s has App-only fields: %s", label, encoded)
		}
	}
}

// cancelledToday App 訂單列表回應的 cancelledToday（附帶查詢參數）。
func (h *appFieldsHarness) cancelledToday(t *testing.T, uid int64, query string) int64 {
	t.Helper()
	var resp struct {
		CancelledToday *int64 `json:"cancelledToday"`
	}
	h.mustAppGet(t, uid, "/app/orders"+query, &resp)
	if resp.CancelledToday == nil {
		t.Fatalf("GET /app/orders%s has no cancelledToday", query)
	}
	return *resp.CancelledToday
}

// TestAppOrderCancelledToday cancelledToday 只計本人為吃單者且由本人取消的訂單：對方（商家）取消與客服強制取消不計，
// 不受 role、status 參數影響；數值達到每日取消上限時下單被拒，低於上限時可下單。
func TestAppOrderCancelledToday(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "1000")
	listingID := h.createListing(t, m, "500")
	user := h.fundedAppUser(t, "1")

	if n := h.cancelledToday(t, user, ""); n != 0 {
		t.Fatalf("initial cancelledToday = %d", n)
	}

	own := h.mustTake(t, user, listingID, "300")
	if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: own, Reason: "self"}); err != nil {
		t.Fatal(err)
	}
	byMerchant := h.mustTake(t, user, listingID, "300")
	if err := h.orderSvc.Cancel(ctx, m.appUserID, app_interface.CancelOrderRequest{ID: byMerchant, Reason: "merchant"}); err != nil {
		t.Fatal(err)
	}
	forced := h.mustTake(t, user, listingID, "300")
	if err := h.backendOrder.ForceCancel(ctx, h.csID, forced, "客服取消"); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{"", "?role=seller", "?status=completed", "?role=buyer&status=matched&limit=1&offset=5"} {
		if n := h.cancelledToday(t, user, query); n != 1 {
			t.Fatalf("cancelledToday%s = %d, want 1 (only the self-cancelled order)", query, n)
		}
	}
	if n := h.cancelledToday(t, m.appUserID, ""); n != 0 {
		t.Fatalf("merchant cancelledToday = %d, want 0", n)
	}

	// 與下單的每日取消上限一致：上限等於 cancelledToday 時被拒，加一後可下單。
	h.exec(t, `UPDATE system_settings SET max_daily_cancellations = 1 WHERE id = 1`)
	_, err := h.takeListing(user, listingID, "300")
	requireAppStatus(t, "take at daily limit", err, http.StatusBadRequest)
	if !strings.Contains(err.Error(), "今日取消訂單已達") {
		t.Fatalf("take at daily limit: %v, want the daily cancellation limit error", err)
	}
	h.exec(t, `UPDATE system_settings SET max_daily_cancellations = 2 WHERE id = 1`)
	h.mustTake(t, user, listingID, "300")
}

// appOrderIDs App 訂單列表（附帶查詢參數）回傳的訂單 id 集合。
func (h *appFieldsHarness) appOrderIDs(t *testing.T, uid int64, query string) map[int64]string {
	t.Helper()
	var resp struct {
		List []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"list"`
	}
	h.mustAppGet(t, uid, "/app/orders"+query, &resp)
	ids := map[int64]string{}
	for _, item := range resp.List {
		ids[item.ID] = item.Status
	}
	return ids
}

// TestAppOrderStatusFilter status 單值行為不變、逗號分隔多值回聯集、白名單外回 400；商戶訂單列表的 status 行為不變。
func TestAppOrderStatusFilter(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "1000")
	listingID := h.createListing(t, m, "500")
	user := h.fundedAppUser(t, "1")

	matched := h.mustTake(t, user, listingID, "300")
	completed := h.mustTake(t, user, listingID, "300")
	if err := h.orderSvc.Confirm(ctx, m.appUserID, completed); err != nil {
		t.Fatal(err)
	}
	cancelled := h.mustTake(t, user, listingID, "300")
	if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: cancelled, Reason: "x"}); err != nil {
		t.Fatal(err)
	}

	expect := func(query string, want ...int64) {
		t.Helper()
		got := h.appOrderIDs(t, user, query)
		if len(got) != len(want) {
			t.Fatalf("/app/orders%s = %v, want %v", query, got, want)
		}
		for _, id := range want {
			if _, ok := got[id]; !ok {
				t.Fatalf("/app/orders%s = %v, want %v", query, got, want)
			}
		}
	}
	expect("", matched, completed, cancelled)
	expect("?status=matched", matched)
	expect("?status=completed", completed)
	expect("?status=matched,completed", matched, completed)
	expect("?status=cancelled,%20matched,timeout", matched, cancelled)
	expect("?status=paid")

	for _, query := range []string{"?status=refunded", "?status=matched,refunded", "?status=matched,", "?status=matched'%20OR%20'1'='1"} {
		if code, raw := h.appGet(t, user, "/app/orders"+query); code != http.StatusBadRequest {
			t.Fatalf("/app/orders%s: got %d %s, want 400", query, code, raw)
		}
	}

	// 商戶訂單列表：單一 status 照舊篩選。
	var merchantOrders app_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders?status=completed", m.token, nil, &merchantOrders)
	if len(merchantOrders.List) != 1 || merchantOrders.List[0].ID != completed {
		t.Fatalf("merchant completed orders = %+v", merchantOrders.List)
	}
	h.mustDo(t, http.MethodGet, "/merchant/orders", m.token, nil, &merchantOrders)
	if len(merchantOrders.List) != 3 {
		t.Fatalf("merchant orders = %d, want 3", len(merchantOrders.List))
	}
}
