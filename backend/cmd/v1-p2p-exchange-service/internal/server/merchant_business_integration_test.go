package server

// 商家業務 API（issue #37 第二階段）的 PostgreSQL 整合測試：以正式的 /merchant/* 路由表、商家授權中介層、
// handler 與服務接真實資料庫，從 HTTP 層驗證。營運操作經由 merchant_admin 與 backend_admin 服務。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL；未設定時略過。
// 每個情境建立自己的商家、使用者與管理員，不清除資料；斷言只針對該情境建立的資料。Redis 一律為 nil。

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/router"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_admin"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	merchant_trade_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_trade"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	payment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_method"
	wallet_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
	"p2p-exchange/migrations"
)

const (
	bizDSNEnv          = "TEST_DATABASE_DSN"
	bizCurrency        = "USDT"
	bizTronAddress     = "TLa2f6VPqDgRE67v1736s7bJ8Ray5wYjU7"
	merchantWalletFile = "013_merchant_wallets.sql"
)

type bizClock struct{ now atomic.Int64 }

func (c *bizClock) Now() time.Time { return time.Unix(c.now.Load(), 0) }

// nextStep 推進到下一個時間步，讓下一組驗證碼不會被視為重複使用。
func (c *bizClock) nextStep() { c.now.Add(30) }

type bizHarness struct {
	conn         sqlx.SqlConn
	clock        *bizClock
	settings     config.MerchantSettings
	merchants    merchantrepo.MerchantRepository
	wallets      walletrepo.WalletRepository
	auth         merchant_auth_service.MerchantAuthService
	admin        merchant_admin_service.MerchantAdminService
	backendAdmin backend_admin_service.BackendAdminService
	trade        merchant_trade_service.MerchantTradeService
	orderSvc     order_service.OrderService
	expired      order_service.ExpiredOrderConsumerDeps
	router       http.Handler
	superID      int64
	csID         int64
}

// activeMerchant 已完成首次設定的商家與其目前的 token、二次驗證秘密。
type activeMerchant struct {
	id, appUserID int64
	email         string
	password      string
	secret        string
	token         string
}

var bizSeq atomic.Int64

func bizUnique(prefix string) string {
	return fmt.Sprintf("%s%d%d", prefix, time.Now().UnixNano(), bizSeq.Add(1))
}

func newBizHarness(t *testing.T) *bizHarness {
	t.Helper()
	dsn := os.Getenv(bizDSNEnv)
	if dsn == "" {
		t.Skipf("%s not set; skipping PostgreSQL merchant business integration test", bizDSNEnv)
	}
	logx.Disable()
	conn := sqlx.NewSqlConn("pgx", dsn)
	if _, err := conn.ExecCtx(context.Background(), `UPDATE system_settings SET
		payment_time_limit_minutes = 15, release_timeout_minutes = 15, order_min_fiat = 1, order_max_fiat = 100000000,
		max_active_orders = 100, max_daily_cancellations = 100 WHERE id = 1`); err != nil {
		t.Fatalf("reset system settings: %v", err)
	}

	clock := &bizClock{}
	// 從 30 分鐘前開始並對齊到時間步起點：推進時間後簽發的 token 仍不晚於真實時間（iat）且尚未過期（exp）。
	clock.now.Store((time.Now().Unix() - 1800) / 30 * 30)
	settings := config.MerchantSettings{
		Enabled:      true,
		AccessSecret: "integration-merchant-business-secret-0123",
		AccessExpire: 3600,
		TOTPKey:      bytes.Repeat([]byte{9}, 32),
	}
	cfg := &config.Config{}

	merchants := merchantrepo.New(conn)
	wallets := walletrepo.New(conn, nil)
	listings := listingrepo.New(conn)
	orders := orderrepo.New(conn)
	payments := paymentrepo.New(conn)
	suspensions := ordersuspensionrepo.New()
	statusLogs := orderstatuslogrepo.New(conn)

	auth := merchant_auth_service.NewWithClock(settings, merchants, clock.Now)
	depositSvc := cryptodeposit_service.New(cfg, cryptodepositrepo.New(conn))
	withdrawSvc := cryptowithdraw_service.New(conn, wallets, cryptowithdrawrepo.New(conn))
	listingSvc := listing_service.New(conn, nil, listings, orders, wallets, suspensions, payments)
	orderSvc := order_service.New(order_service.Params{
		DB:             conn,
		OrderRepo:      orders,
		ListingRepo:    listings,
		PaymentRepo:    payments,
		WalletRepo:     wallets,
		EscrowRepo:     escrowrepo.New(conn),
		StatusLogRepo:  statusLogs,
		SuspensionRepo: suspensions,
		SettingRepo:    systemsettingrepo.New(conn),
	})
	trade := merchant_trade_service.New(merchants, auth, listingSvc, withdrawSvc)
	business := handlers.NewMerchantBusinessHandler(wallet_service.New(wallets), depositSvc, withdrawSvc,
		payment_service.New(payments), listingSvc, orderSvc, trade)

	rt := router.NewRouter()
	for _, r := range wrapMerchantRoutes(merchantRoutes(handlers.NewMerchantHandler(auth), business), settings, middleware.NewMerchantAuthz(auth)) {
		if err := rt.Handle(r.Method, r.Path, r.Handler); err != nil {
			t.Fatal(err)
		}
	}

	h := &bizHarness{
		conn:      conn,
		clock:     clock,
		settings:  settings,
		merchants: merchants,
		wallets:   wallets,
		auth:      auth,
		admin:     merchant_admin_service.New(settings, merchants, listings, wallets, depositSvc, withdrawSvc),
		backendAdmin: backend_admin_service.New(conn, cfg, listings, orders, wallets, userrepo.New(conn),
			fiatwithdrawrepo.New(conn), suspensions),
		trade:    trade,
		orderSvc: orderSvc,
		expired: order_service.ExpiredOrderConsumerDeps{
			DB: conn, OrderRepo: orders, ListingRepo: listings, WalletRepo: wallets, StatusLogRepo: statusLogs,
		},
		router: rt,
	}
	h.superID = h.newBackendUser(t, "super")
	h.csID = h.newBackendUser(t, "cs")
	return h
}

func (h *bizHarness) newBackendUser(t *testing.T, role string) int64 {
	t.Helper()
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO backend_users (username, name, password_hash, role, status) VALUES ($1, $1, 'x', $2, 'active') RETURNING id`,
		bizUnique("it_biz_"+role+"_"), role); err != nil {
		t.Fatal(err)
	}
	return id
}

// totpAt 以獨立實作的 RFC 6238 算出指定時間的驗證碼。
func totpAt(t *testing.T, base32Secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(base32Secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", v%1000000)
}

// freshCode 推進一個時間步後回傳新的驗證碼。
func (h *bizHarness) freshCode(t *testing.T, m *activeMerchant) string {
	t.Helper()
	h.clock.nextStep()
	return totpAt(t, m.secret, h.clock.Now())
}

type bizResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// do 經由正式路由送出請求；body 為 nil 時不帶內容。
func (h *bizHarness) do(t *testing.T, method, path, token string, body any) (int, bizResponse) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	var resp bizResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

func (h *bizHarness) mustDo(t *testing.T, method, path, token string, body, out any) {
	t.Helper()
	code, resp := h.do(t, method, path, token, body)
	if code != http.StatusOK {
		t.Fatalf("%s %s: got %d %s", method, path, code, resp.Message)
	}
	if out != nil {
		if err := json.Unmarshal(resp.Data, out); err != nil {
			t.Fatalf("%s %s: decode %s: %v", method, path, resp.Data, err)
		}
	}
}

func (h *bizHarness) expectStatus(t *testing.T, label string, want int, method, path, token string, body any) bizResponse {
	t.Helper()
	code, resp := h.do(t, method, path, token, body)
	if code != want {
		t.Fatalf("%s: %s %s got %d (%s), want %d", label, method, path, code, resp.Message, want)
	}
	return resp
}

// newActiveMerchant 營運開通後經由 HTTP 走完首次設定（登入、改密碼、產生並確認二次驗證），
// 再新增一筆收款方式並以測試資料入帳 initial USDT。
func (h *bizHarness) newActiveMerchant(t *testing.T, initial string) *activeMerchant {
	t.Helper()
	ctx := context.Background()
	created, err := h.admin.Create(ctx, h.superID, backend_interface.CreateMerchantRequest{
		Name: bizUnique("業務商行"), LegalEntity: "測試有限公司", TaxID: "00000000",
		ContactName: "王小明", ContactPhone: "0912345678", LoginEmail: bizUnique("biz") + "@example.com",
	})
	if err != nil {
		t.Fatalf("create merchant: %v", err)
	}
	row, err := h.merchants.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	m := &activeMerchant{id: created.ID, appUserID: row.AppUserID, email: created.LoginEmail}

	var tok merchant_interface.TokenResponse
	h.mustDo(t, http.MethodPost, "/merchant/auth/login", "", merchant_interface.LoginRequest{Email: m.email, Password: created.TemporaryPassword}, &tok)
	m.password = "n3w-" + bizUnique("pw")
	h.mustDo(t, http.MethodPut, "/merchant/me/password", tok.Token,
		merchant_interface.ChangePasswordRequest{CurrentPassword: created.TemporaryPassword, NewPassword: m.password}, &tok)
	var setup merchant_interface.TOTPSetupResponse
	h.mustDo(t, http.MethodPost, "/merchant/me/totp", tok.Token, nil, &setup)
	m.secret = setup.Secret
	h.mustDo(t, http.MethodPost, "/merchant/me/totp/confirm", tok.Token,
		merchant_interface.ConfirmTOTPRequest{Code: h.freshCode(t, m)}, &tok)
	if tok.Status != "active" {
		t.Fatalf("merchant status after setup = %s", tok.Status)
	}
	m.token = tok.Token

	h.mustDo(t, http.MethodPost, "/merchant/payment-methods", m.token, app_interface.CreatePaymentMethodRequest{
		Type: "bank_transfer", BankName: "測試銀行", AccountName: "測試商行", AccountNumber: "000123456789",
	}, nil)
	if d := decimal.RequireFromString(initial); d.IsPositive() {
		if _, _, err := h.wallets.Deposit(ctx, m.appUserID, bizCurrency, initial); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func (h *bizHarness) paymentMethodOf(t *testing.T, m *activeMerchant) int64 {
	t.Helper()
	var list app_interface.ListPaymentMethodsResponse
	h.mustDo(t, http.MethodGet, "/merchant/payment-methods", m.token, nil, &list)
	if len(list.List) == 0 {
		t.Fatalf("merchant %d has no payment method", m.id)
	}
	return list.List[0].ID
}

func listingBody(paymentMethodID int64, total string) map[string]any {
	return map[string]any{
		"type": "sell", "cryptoCurrency": bizCurrency, "fiatCurrency": "TWD",
		"totalAmount": total, "price": "30", "minOrderFiat": "0", "maxOrderFiat": "100000000",
		"paymentTimeLimit": 15, "paymentMethodId": paymentMethodID,
	}
}

func (h *bizHarness) createListing(t *testing.T, m *activeMerchant, total string) int64 {
	t.Helper()
	var resp app_interface.CreateListingResponse
	h.mustDo(t, http.MethodPost, "/merchant/listings", m.token, listingBody(h.paymentMethodOf(t, m), total), &resp)
	return resp.ID
}

// newAppUser 一般 App 使用者（含收款帳戶與 USDT 錢包）。
func (h *bizHarness) newAppUser(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := h.conn.QueryRowCtx(ctx, &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`, bizUnique("biz_user_")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(ctx,
		`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, 'b', 'a', '000')`, id); err != nil {
		t.Fatal(err)
	}
	if err := h.wallets.CreateEmpty(ctx, id, bizCurrency); err != nil {
		t.Fatal(err)
	}
	return id
}

func bizAmt(s string) money.Amount {
	return money.Amount{Decimal: decimal.RequireFromString(s)}
}

func (h *bizHarness) takeListing(uid, listingID int64, amount string) (*app_interface.CreateOrderResponse, error) {
	return h.orderSvc.Create(context.Background(), uid, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: bizAmt(amount)})
}

type bizListing struct {
	Status    string `db:"status"`
	Remaining string `db:"remaining_amount"`
}

func (h *bizHarness) listingState(t *testing.T, id int64) bizListing {
	t.Helper()
	var l bizListing
	if err := h.conn.QueryRowCtx(context.Background(), &l,
		`SELECT status, remaining_amount::text FROM listings WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return l
}

func (h *bizHarness) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func (h *bizHarness) requireBalance(t *testing.T, label string, uid int64, wantAvailable, wantFrozen string) {
	t.Helper()
	var b struct {
		Available string `db:"available_balance"`
		Frozen    string `db:"frozen_balance"`
	}
	if err := h.conn.QueryRowCtx(context.Background(), &b,
		`SELECT available_balance::text, frozen_balance::text FROM wallets WHERE user_id = $1 AND currency = $2`, uid, bizCurrency); err != nil {
		t.Fatalf("%s: read wallet of %d: %v", label, uid, err)
	}
	if !decimal.RequireFromString(b.Available).Equal(decimal.RequireFromString(wantAvailable)) ||
		!decimal.RequireFromString(b.Frozen).Equal(decimal.RequireFromString(wantFrozen)) {
		t.Fatalf("%s: user %d available/frozen = %s/%s, want %s/%s", label, uid, b.Available, b.Frozen, wantAvailable, wantFrozen)
	}
}

// TestMerchantBusinessIsolation 兩個商家互不可見、不可操作對方的掛單與訂單；
// 只能掛賣單，且只能使用本人啟用中的收款方式；本人可放行自己的訂單。
func TestMerchantBusinessIsolation(t *testing.T) {
	h := newBizHarness(t)
	a, b := h.newActiveMerchant(t, "1000"), h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)

	listingA := h.createListing(t, a, "100")
	listingB := h.createListing(t, b, "50")
	h.requireBalance(t, "after listing", a.appUserID, "900", "100")

	// 列表只含本人的掛單。
	for _, c := range []struct {
		m    *activeMerchant
		own  int64
		peer int64
	}{{a, listingA, listingB}, {b, listingB, listingA}} {
		var list app_interface.ListListingsResponse
		h.mustDo(t, http.MethodGet, "/merchant/listings", c.m.token, nil, &list)
		if len(list.List) != 1 || list.List[0].ID != c.own || list.List[0].UserID != c.m.appUserID {
			t.Fatalf("merchant %d listings = %+v, want only %d", c.m.id, list.List, c.own)
		}
	}

	// 無法下架對方的掛單。
	h.expectStatus(t, "cancel peer listing", http.StatusForbidden, http.MethodPut, fmt.Sprintf("/merchant/listings/%d/cancel", listingA), b.token, nil)
	if st := h.listingState(t, listingA); st.Status != "active" {
		t.Fatalf("peer cancel changed listing to %s", st.Status)
	}

	// 只能掛賣單；他人或不存在的收款方式被拒，且不留下掛單或鎖定。
	buy := listingBody(h.paymentMethodOf(t, a), "10")
	buy["type"] = "buy"
	h.expectStatus(t, "buy listing", http.StatusBadRequest, http.MethodPost, "/merchant/listings", a.token, buy)
	h.expectStatus(t, "peer payment method", http.StatusBadRequest, http.MethodPost, "/merchant/listings", b.token, listingBody(h.paymentMethodOf(t, a), "10"))
	h.expectStatus(t, "missing payment method", http.StatusBadRequest, http.MethodPost, "/merchant/listings", a.token, listingBody(0, "10"))
	if n := h.count(t, `SELECT COUNT(*) FROM listings WHERE user_id = $1`, b.appUserID); n != 1 {
		t.Fatalf("merchant b listings = %d, want 1", n)
	}
	h.requireBalance(t, "rejected listings", b.appUserID, "950", "50")

	// App 使用者吃 A 的掛單並付款：B 看不到也無法放行，A 可以放行。
	order, err := h.takeListing(buyer, listingA, "10")
	if err != nil {
		t.Fatalf("take listing: %v", err)
	}
	if err := h.orderSvc.Pay(context.Background(), buyer, order.ID); err != nil {
		t.Fatalf("pay: %v", err)
	}
	var ordersB app_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders", b.token, nil, &ordersB)
	if len(ordersB.List) != 0 {
		t.Fatalf("merchant b sees orders %+v", ordersB.List)
	}
	h.expectStatus(t, "confirm peer order", http.StatusForbidden, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", order.ID), b.token, nil)

	var ordersA app_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders?status=paid", a.token, nil, &ordersA)
	if len(ordersA.List) != 1 || ordersA.List[0].ID != order.ID || ordersA.List[0].SellerID != a.appUserID {
		t.Fatalf("merchant a orders = %+v", ordersA.List)
	}
	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", order.ID), a.token, nil, nil)
	h.requireBalance(t, "after release", a.appUserID, "900", "90")
	h.requireBalance(t, "buyer after release", buyer, "10", "0")

	// 錢包與流水只回本人。
	var wallets app_interface.ListWalletsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets", b.token, nil, &wallets)
	if len(wallets.List) != 1 || !decimal.RequireFromString(wallets.List[0].AvailableBalance).Equal(decimal.RequireFromString("950")) {
		t.Fatalf("merchant b wallets = %+v", wallets.List)
	}
	var ledgers app_interface.ListWalletLedgersResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/USDT/ledgers", a.token, nil, &ledgers)
	if ledgers.Total == 0 {
		t.Fatal("merchant a has no ledgers")
	}
}

// TestMerchantSuspensionPausesListings 停權：同一交易內 active 掛單改為 paused（鎖定額度不變）、App 使用者吃單被拒、
// 商家 token 401；停權前成立的 matched 訂單仍可逾時並還原掛單剩餘量；復權不自動恢復掛單。詳情統計反映上述狀態。
func TestMerchantSuspensionPausesListings(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)
	listingID := h.createListing(t, m, "100")
	matched, err := h.takeListing(buyer, listingID, "10")
	if err != nil {
		t.Fatalf("take listing: %v", err)
	}

	detail, err := h.admin.Get(ctx, m.id)
	if err != nil {
		t.Fatal(err)
	}
	if s := detail.Stats; s.ActiveListings != 1 || s.PausedListings != 0 || s.MatchedOrders != 1 || s.PaidOrders != 0 ||
		!decimal.RequireFromString(s.LockedAmount).Equal(decimal.RequireFromString("100")) {
		t.Fatalf("stats before suspend = %+v", s)
	}

	if err := h.admin.Suspend(ctx, h.superID, m.id); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if st := h.listingState(t, listingID); st.Status != "paused" || !decimal.RequireFromString(st.Remaining).Equal(decimal.RequireFromString("90")) {
		t.Fatalf("listing after suspend = %+v", st)
	}
	h.requireBalance(t, "after suspend", m.appUserID, "900", "100")

	if _, err := h.takeListing(h.newAppUser(t), listingID, "10"); err == nil {
		t.Fatal("app user took a paused listing")
	} else if appErr := new(apierrors.AppError); !errors.As(err, &appErr) || appErr.Code != http.StatusBadRequest {
		t.Fatalf("take paused listing: %v", err)
	}
	for key := range expectedMerchantRoutes {
		method, path, _ := strings.Cut(key, " ")
		path = strings.ReplaceAll(path, ":id", fmt.Sprint(listingID))
		h.expectStatus(t, "suspended token on "+key, http.StatusUnauthorized, method, path, m.token, map[string]any{})
	}

	// 停權前成立的訂單照常逾時：訂單轉 timeout，剩餘量還原到 paused 掛單，鎖定額度不變。
	h.exec(t, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, matched.ID)
	if err := order_service.ProcessExpiredOrders(ctx, h.expired); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'timeout'`, matched.ID); n != 1 {
		t.Fatal("matched order did not time out")
	}
	if st := h.listingState(t, listingID); st.Status != "paused" || !decimal.RequireFromString(st.Remaining).Equal(decimal.RequireFromString("100")) {
		t.Fatalf("listing after timeout = %+v", st)
	}
	h.requireBalance(t, "after timeout", m.appUserID, "900", "100")

	if err := h.admin.Resume(ctx, h.superID, m.id); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if st := h.listingState(t, listingID); st.Status != "paused" {
		t.Fatalf("resume changed listing to %s", st.Status)
	}
	detail, err = h.admin.Get(ctx, m.id)
	if err != nil {
		t.Fatal(err)
	}
	if s := detail.Stats; s.ActiveListings != 0 || s.PausedListings != 1 || s.MatchedOrders != 0 {
		t.Fatalf("stats after resume = %+v", s)
	}
}

func (h *bizHarness) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// TestSuspendRacesMerchantListingCreate 停權與商家建立掛單並發：不論誰先取得商家列的鎖，停權完成後都不會留下 active 掛單，
// 失敗的建單不留下掛單或鎖定（鎖定額度恆等於該商家全部 paused 掛單的總量）。
func TestSuspendRacesMerchantListingCreate(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	const rounds, creators = 4, 4
	for round := 0; round < rounds; round++ {
		m := h.newActiveMerchant(t, "1000")
		pm := h.paymentMethodOf(t, m)
		session, err := h.auth.ParseToken(m.token)
		if err != nil {
			t.Fatal(err)
		}
		who := merchant_trade_service.Merchant{MerchantID: m.id, AppUserID: m.appUserID, Session: session}
		req := merchant_interface.CreateListingRequest{
			CryptoCurrency: bizCurrency, FiatCurrency: "TWD", TotalAmount: bizAmt("10"), Price: bizAmt("30"),
			MinOrderFiat: bizAmt("0"), MaxOrderFiat: bizAmt("100000000"), PaymentTimeLimit: 15, PaymentMethodID: pm,
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		var created atomic.Int64
		for i := 0; i < creators; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if _, err := h.trade.CreateListing(ctx, who, req); err == nil {
					created.Add(1)
				} else if appErr := new(apierrors.AppError); !errors.As(err, &appErr) || appErr.Code != http.StatusUnauthorized {
					t.Errorf("round %d create: unexpected error %v", round, err)
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := h.admin.Suspend(ctx, h.superID, m.id); err != nil {
				t.Errorf("round %d suspend: %v", round, err)
			}
		}()
		close(start)
		wg.Wait()

		if n := h.count(t, `SELECT COUNT(*) FROM listings WHERE user_id = $1 AND status = 'active'`, m.appUserID); n != 0 {
			t.Fatalf("round %d: %d active listings left after suspend", round, n)
		}
		paused := h.count(t, `SELECT COUNT(*) FROM listings WHERE user_id = $1 AND status = 'paused'`, m.appUserID)
		if paused != created.Load() {
			t.Fatalf("round %d: paused=%d created=%d", round, paused, created.Load())
		}
		frozen := decimal.NewFromInt(paused * 10)
		h.requireBalance(t, fmt.Sprintf("round %d", round), m.appUserID, decimal.NewFromInt(1000).Sub(frozen).String(), frozen.String())
	}
}

// TestMerchantWithdrawRequiresTOTP 提領前再驗二次驗證碼：缺碼、錯碼、重複使用皆回 400 且不建立提領、不凍結；
// 與登入共用失敗計數，連續失敗達上限後鎖定（429，正確驗證碼與登入也被拒）。
func TestMerchantWithdrawRequiresTOTP(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "100")
	withdraw := func(code string) map[string]any {
		return map[string]any{"toAddress": bizTronAddress, "amount": "10", "totpCode": code}
	}
	withdrawals := func() int64 {
		return h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`, m.appUserID)
	}

	h.expectStatus(t, "missing code", http.StatusBadRequest, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token,
		map[string]any{"toAddress": bizTronAddress, "amount": "10"})
	h.expectStatus(t, "blank code", http.StatusBadRequest, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw("  "))
	valid := h.freshCode(t, m)
	wrong := "000000"
	if wrong == valid {
		wrong = "111111"
	}
	h.expectStatus(t, "wrong code", http.StatusBadRequest, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw(wrong))
	if withdrawals() != 0 {
		t.Fatal("rejected code created a withdrawal")
	}
	h.requireBalance(t, "rejected codes", m.appUserID, "100", "0")

	var resp app_interface.CryptoWithdrawResponse
	h.mustDo(t, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw(valid), &resp)
	if resp.Status != "pending" || withdrawals() != 1 {
		t.Fatalf("withdraw resp=%+v count=%d", resp, withdrawals())
	}
	h.requireBalance(t, "after withdraw", m.appUserID, "90", "10")

	h.expectStatus(t, "replayed code", http.StatusBadRequest, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw(valid))
	for i := 0; i < merchant_auth_service.MaxFailedAttempts-1; i++ {
		h.expectStatus(t, fmt.Sprintf("wrong code %d", i), http.StatusBadRequest, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw(wrong))
	}
	h.expectStatus(t, "locked with valid code", http.StatusTooManyRequests, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token, withdraw(h.freshCode(t, m)))
	h.expectStatus(t, "locked login", http.StatusTooManyRequests, http.MethodPost, "/merchant/auth/login", "",
		merchant_interface.LoginRequest{Email: m.email, Password: m.password, Code: h.freshCode(t, m)})
	if withdrawals() != 1 {
		t.Fatalf("withdrawals = %d, want 1", withdrawals())
	}
	h.requireBalance(t, "after lock", m.appUserID, "90", "10")

	var list app_interface.AppListCryptoWithdrawalsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/withdrawals", m.token, nil, &list)
	if list.Total != 1 || list.List[0].ID != resp.ID {
		t.Fatalf("withdrawals list = %+v", list)
	}
	detail, err := h.admin.Get(context.Background(), m.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.RecentWithdrawals) != 1 || detail.RecentWithdrawals[0].ID != resp.ID || len(detail.RecentDeposits) != 0 {
		t.Fatalf("detail records = %+v / %+v", detail.RecentWithdrawals, detail.RecentDeposits)
	}
}

// TestMemberOperationsExcludeMerchants 營運的會員列表不含商家；對商家專屬帳號的暫停、恢復下單與手動入金一律 404 且不留下紀錄。
func TestMemberOperationsExcludeMerchants(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "0")
	member := h.newAppUser(t)

	var merchantUsername, memberUsername string
	if err := h.conn.QueryRowCtx(ctx, &merchantUsername, `SELECT username FROM app_users WHERE id = $1`, m.appUserID); err != nil {
		t.Fatal(err)
	}
	if err := h.conn.QueryRowCtx(ctx, &memberUsername, `SELECT username FROM app_users WHERE id = $1`, member); err != nil {
		t.Fatal(err)
	}
	if list, err := h.backendAdmin.ListMembers(ctx, merchantUsername, 10, 0); err != nil || list.Total != 0 || len(list.List) != 0 {
		t.Fatalf("merchant listed as member: %+v %v", list, err)
	}
	if list, err := h.backendAdmin.ListMembers(ctx, memberUsername, 10, 0); err != nil || list.Total != 1 || list.List[0].ID != member {
		t.Fatalf("member not listed: %+v %v", list, err)
	}

	notFound := func(label string, err error) {
		t.Helper()
		if !errors.Is(err, apierrors.ErrNotFound) {
			t.Fatalf("%s: got %v, want 404", label, err)
		}
	}
	notFound("suspend merchant", h.backendAdmin.SuspendMemberOrdering(ctx, h.csID, m.appUserID, "測試"))
	notFound("resume merchant", h.backendAdmin.ResumeMemberOrdering(ctx, h.csID, m.appUserID))
	_, err := h.backendAdmin.DepositToMember(ctx, h.superID, m.appUserID, bizCurrency, "10")
	notFound("deposit merchant", err)
	if n := h.count(t, `SELECT COUNT(*) FROM user_order_suspension_logs WHERE user_id = $1`, m.appUserID); n != 0 {
		t.Fatalf("suspension logs for merchant = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM app_users WHERE id = $1 AND order_suspended_at IS NOT NULL`, m.appUserID); n != 0 {
		t.Fatal("merchant app user was suspended")
	}
	h.requireBalance(t, "merchant after deposit attempt", m.appUserID, "0", "0")

	// 一般會員不受影響。
	if err := h.backendAdmin.SuspendMemberOrdering(ctx, h.csID, member, "測試"); err != nil {
		t.Fatalf("suspend member: %v", err)
	}
	if err := h.backendAdmin.ResumeMemberOrdering(ctx, h.csID, member); err != nil {
		t.Fatalf("resume member: %v", err)
	}
}

// TestMerchantWalletCreatedAndBackfilled 開通後恰有一個餘額為零的 USDT 錢包；
// migration 013 對缺錢包的既有商家補齊，重複套用結果不變，也不影響已有錢包的商家。
func TestMerchantWalletCreatedAndBackfilled(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	walletCount := func(uid int64) int64 {
		return h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1`, uid)
	}

	created, err := h.admin.Create(ctx, h.superID, backend_interface.CreateMerchantRequest{
		Name: bizUnique("錢包商行"), LegalEntity: "測試有限公司", TaxID: "00000000",
		ContactName: "王小明", ContactPhone: "0912345678", LoginEmail: bizUnique("wallet") + "@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := h.merchants.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if walletCount(legacy.AppUserID) != 1 {
		t.Fatalf("wallets after create = %d, want 1", walletCount(legacy.AppUserID))
	}
	h.requireBalance(t, "new merchant", legacy.AppUserID, "0", "0")

	funded := h.newActiveMerchant(t, "25")
	// 模擬 013 之前開通的商家：移除剛建立且沒有任何流水的空錢包。
	h.exec(t, `DELETE FROM wallets w WHERE w.user_id = $1 AND NOT EXISTS (SELECT 1 FROM wallet_ledgers l WHERE l.wallet_id = w.id)`, legacy.AppUserID)
	if walletCount(legacy.AppUserID) != 0 {
		t.Fatal("legacy wallet not removed")
	}

	sqlBytes, err := fs.ReadFile(migrations.FS, merchantWalletFile)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		h.exec(t, string(sqlBytes))
	}
	if walletCount(legacy.AppUserID) != 1 {
		t.Fatalf("wallets after backfill = %d, want 1", walletCount(legacy.AppUserID))
	}
	h.requireBalance(t, "backfilled", legacy.AppUserID, "0", "0")
	h.requireBalance(t, "funded merchant untouched", funded.appUserID, "25", "0")
	if n := h.count(t, `SELECT COUNT(*) FROM merchants m WHERE NOT EXISTS (SELECT 1 FROM wallets w WHERE w.user_id = m.app_user_id AND w.currency = 'USDT')`); n != 0 {
		t.Fatalf("%d merchants still without a USDT wallet", n)
	}
}
