// USDT 提幣 App 路由與後台下發審核路由的整合測試：暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/jackc/pgx/v5"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	dashboardrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/dashboard"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_admin"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddashboard_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_dashboard"
	backenddeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_deposit"
	backendledger_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_ledger"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	"p2p-exchange/internal/response"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
)

type cwHarness struct {
	conn    sqlx.SqlConn
	handler http.Handler
	admins  map[string]int64
	tokens  map[string]string
}

var cwSeq atomic.Int64

func newCWHarness(t *testing.T) *cwHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping crypto withdraw integration test")
	}
	logx.Disable()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("cw27s_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		t.Fatalf("TEST_DATABASE_DSN must be a URL: %v", err)
	}
	u.Path = "/" + name
	scratchDSN := u.String()
	scratch, err := pgx.Connect(ctx, scratchDSN)
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, f := range files {
		body, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scratch.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
	}
	_ = scratch.Close(ctx)
	conn := postgresql.NewConn(scratchDSN)
	t.Cleanup(func() {
		if db, err := conn.RawDB(); err == nil {
			_ = db.Close()
		}
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	cfg.App.AccessSecret = testAppSecret

	wallets := walletrepo.New(conn, nil)
	repo := cryptowithdrawrepo.New(conn)
	kycSvc := kyc_service.New(config.KYCSettings{DisabledReason: "test: key unset"}, kycrepo.New(conn), nil)
	appHandler := handlers.NewCryptoWithdrawHandler(cryptowithdraw_service.New(conn, wallets, repo, systemsettingrepo.New(conn), nil), kycSvc)
	backendHandler := handlers.NewBackendCryptoWithdrawHandler(cryptowithdraw_service.NewReviewService(conn, wallets, repo, nil))
	fiatDepositSvc := fiatdeposit_service.New(fiatdeposit_service.Params{
		Config:      cfg,
		DB:          conn,
		Repo:        fiatdepositrepo.New(conn),
		WalletRepo:  wallets,
		SettingRepo: systemsettingrepo.New(conn),
		Rates:       exchangerate_service.New(conn, exchangeraterepo.New(conn)),
	})
	depositHandler := handlers.NewBackendDepositHandler(backenddeposit_service.New(cryptodepositrepo.New(conn), fiatdepositrepo.New(conn)), fiatDepositSvc)
	ledgerHandler := handlers.NewBackendLedgerHandler(backendledger_service.New(wallets))
	orderRepo := orderrepo.New(conn)
	backendOrders := backend_order_service.New(backend_order_service.Params{
		DB: conn, OrderRepo: orderRepo, ListingRepo: listingrepo.New(conn), WalletRepo: wallets,
		PaymentRepo: orderpaymentrepo.New(conn), StatusLogRepo: orderstatuslogrepo.New(conn),
	})
	adminSvc := backend_admin_service.New(conn, cfg, listingrepo.New(conn), orderRepo, wallets, userrepo.New(conn),
		fiatwithdrawrepo.New(conn), ordersuspensionrepo.New(), nil)
	dashboardHandler := handlers.NewBackendHandler(nil, adminSvc, nil, kycSvc, backendOrders,
		backenddashboard_service.New(dashboardrepo.New(conn)))
	orderHandler := handlers.NewBackendOrderHandler(backendOrders)
	anomalyHandler := handlers.NewBackendPaymentAnomalyHandler(paymentanomaly_service.New(paymentanomalyrepo.New(conn), nil))

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)

	rt := router.NewRouter()
	for _, r := range []struct {
		method, path string
		h            http.HandlerFunc
	}{
		{http.MethodGet, "/app/wallets/crypto/withdraw-info", appHandler.Info},
		{http.MethodPost, "/app/wallets/crypto/withdraw", appHandler.Create},
		{http.MethodGet, "/app/wallets/crypto/withdrawals", appHandler.List},
	} {
		if err := rt.Handle(r.method, r.path, appJWT(r.h)); err != nil {
			t.Fatal(err)
		}
	}
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(conn), nil))
	for _, r := range wrapBackendRoutes(backendRoutes(dashboardHandler, nil, nil, nil, anomalyHandler, orderHandler, backendHandler, depositHandler, ledgerHandler, nil, nil), authz) {
		if !strings.HasPrefix(r.Path, "/backend/crypto-withdrawals") && !strings.HasSuffix(r.Path, "-deposits") &&
			!strings.HasPrefix(r.Path, "/backend/members") && !strings.HasPrefix(r.Path, "/backend/orders") &&
			!strings.HasPrefix(r.Path, "/backend/payment-anomalies") &&
			r.Path != "/backend/ledgers" && r.Path != "/backend/dashboard" {
			continue
		}
		if err := rt.Handle(r.Method, r.Path, backendJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}

	h := &cwHarness{conn: conn, handler: rt, admins: map[string]int64{}, tokens: map[string]string{}}
	for _, role := range []string{"super", "cs", "finance"} {
		var id int64
		if err := conn.QueryRowCtx(ctx, &id, `INSERT INTO backend_users (username, name, password_hash, role, status, must_change_password)
			VALUES ($1, $2, 'x', $3, 'active', FALSE) RETURNING id`, "cw27_"+role, "審核"+role, role); err != nil {
			t.Fatal(err)
		}
		h.admins[role] = id
		h.tokens[role] = signToken(t, testBackendSecret, backendClaims(id, 0))
	}
	return h
}

type cwUser struct {
	id    int64
	token string
}

// newUser 建立 App 使用者與 USDT 錢包；verified 為 true 時寫入已通過的實名資料。
func (h *cwHarness) newUser(t *testing.T, available string, verified bool) cwUser {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := h.conn.QueryRowCtx(ctx, &id, `INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("cw27_u%d", cwSeq.Add(1))); err != nil {
		t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(ctx, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', $2, 0)`,
		id, available); err != nil {
		t.Fatal(err)
	}
	if verified {
		if _, err := h.conn.ExecCtx(ctx, `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc, front_photo_enc, front_photo_mime,
			back_photo_enc, back_photo_mime, reviewed_at, reviewed_by)
			VALUES ($1, 'approved', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png', NOW(), $2)`, id, h.admins["super"]); err != nil {
			t.Fatal(err)
		}
	}
	return cwUser{id: id, token: signToken(t, testAppSecret, jwt.MapClaims{"uid": id})}
}

type cwResult struct {
	status int
	raw    string
	data   json.RawMessage
}

func (h *cwHarness) do(t *testing.T, method, path, token, body string) cwResult {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	var out struct {
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return cwResult{status: rec.Code, raw: rec.Body.String(), data: out.Data}
}

func (h *cwHarness) expect(t *testing.T, label string, want int, method, path, token, body string) cwResult {
	t.Helper()
	res := h.do(t, method, path, token, body)
	if res.status != want {
		t.Fatalf("%s: %s %s got %d (%s), want %d", label, method, path, res.status, res.raw, want)
	}
	return res
}

func (h *cwHarness) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// requireKeys JSON 物件的鍵必須恰好是 want（白名單）。
func requireKeys(t *testing.T, label string, raw json.RawMessage, want ...string) {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("%s: %v (%s)", label, err, raw)
	}
	got := make([]string, 0, len(obj))
	for k := range obj {
		got = append(got, k)
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s keys = %v, want %v", label, got, want)
	}
}

var appWithdrawalKeys = []string{"id", "orderNo", "amount", "fee", "networkFee", "receiveAmount", "toAddress", "status", "rejectReason", "txHash",
	"createdAt", "confirmedAt"}

func withdrawBody(amount string) string {
	return `{"toAddress":"` + bizTronAddress + `","amount":"` + amount + `","expectedNetworkFee":"0"}`
}

// TestCryptoWithdrawAppRoutes App：費用資訊不含門檻；未實名 403；超過 6 位小數 400；建立與列表的回應鍵為白名單。
func TestCryptoWithdrawAppRoutes(t *testing.T) {
	h := newCWHarness(t)
	u := h.newUser(t, "1000", true)

	info := h.expect(t, "info", http.StatusOK, http.MethodGet, "/app/wallets/crypto/withdraw-info", u.token, "")
	requireKeys(t, "info", info.data, "currency", "network", "fee", "networkFee", "minAmount")
	var infoResp struct{ Fee, NetworkFee, MinAmount string }
	_ = json.Unmarshal(info.data, &infoResp)
	if infoResp.Fee != "1" || infoResp.NetworkFee != "0" || infoResp.MinAmount != "10" {
		t.Fatalf("info = %s", info.data)
	}

	unverified := h.newUser(t, "1000", false)
	h.expect(t, "unverified", http.StatusForbidden, http.MethodPost, "/app/wallets/crypto/withdraw", unverified.token, withdrawBody("50"))
	h.expect(t, "7 decimals", http.StatusBadRequest, http.MethodPost, "/app/wallets/crypto/withdraw", u.token, withdrawBody("10.0000001"))
	h.expect(t, "stale fee", http.StatusConflict, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"50","expectedFee":"2","expectedNetworkFee":"0"}`)
	// expectedNetworkFee 必填：缺欄位、空白、負數回 400；與目前網路費（0）不同回 409。
	h.expect(t, "missing network fee", http.StatusBadRequest, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"50"}`)
	h.expect(t, "blank network fee", http.StatusBadRequest, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"50","expectedNetworkFee":" "}`)
	h.expect(t, "negative network fee", http.StatusBadRequest, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"50","expectedNetworkFee":"-0.5"}`)
	h.expect(t, "stale network fee", http.StatusConflict, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"50","expectedNetworkFee":"0.5"}`)
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals`); n != 0 {
		t.Fatalf("rejected requests created %d withdrawals", n)
	}

	created := h.expect(t, "create", http.StatusOK, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"150.5","expectedFee":"1","expectedNetworkFee":"0"}`)
	requireKeys(t, "create", created.data, appWithdrawalKeys...)
	var item struct{ Status, Amount, Fee, NetworkFee, ReceiveAmount string }
	_ = json.Unmarshal(created.data, &item)
	if item.Status != "reviewing" || item.Amount != "150.5" || item.Fee != "1" || item.NetworkFee != "0" || item.ReceiveAmount != "149.5" {
		t.Fatalf("create = %s", created.data)
	}

	// 網路費 0.5：費用資訊回傳網路費（仍不含門檻），建立的單保存網路費，預估到帳 = 數量 - 手續費 - 網路費。
	h.exec(t, `UPDATE system_settings SET withdraw_network_fee = 0.5 WHERE id = 1`)
	info = h.expect(t, "info with network fee", http.StatusOK, http.MethodGet, "/app/wallets/crypto/withdraw-info", u.token, "")
	requireKeys(t, "info with network fee", info.data, "currency", "network", "fee", "networkFee", "minAmount")
	_ = json.Unmarshal(info.data, &infoResp)
	if infoResp.NetworkFee != "0.5" {
		t.Fatalf("info with network fee = %s", info.data)
	}
	created = h.expect(t, "create with network fee", http.StatusOK, http.MethodPost, "/app/wallets/crypto/withdraw", u.token,
		`{"toAddress":"`+bizTronAddress+`","amount":"20","expectedFee":"1","expectedNetworkFee":"0.5"}`)
	item = struct{ Status, Amount, Fee, NetworkFee, ReceiveAmount string }{}
	_ = json.Unmarshal(created.data, &item)
	if item.Amount != "20" || item.Fee != "1" || item.NetworkFee != "0.5" || item.ReceiveAmount != "18.5" {
		t.Fatalf("create with network fee = %s", created.data)
	}

	list := h.expect(t, "list", http.StatusOK, http.MethodGet, "/app/wallets/crypto/withdrawals", u.token, "")
	var listResp struct {
		List  []json.RawMessage `json:"list"`
		Total int64             `json:"total"`
	}
	if err := json.Unmarshal(list.data, &listResp); err != nil || listResp.Total != 2 || len(listResp.List) != 2 {
		t.Fatalf("list = %s", list.data)
	}
	for _, raw := range listResp.List {
		requireKeys(t, "list item", raw, appWithdrawalKeys...)
	}
}

// TestCryptoWithdrawBackendReview 後台：客服 403；財務與超級管理員可查詢與審核；審核人取自登入身分；
// 原因空白 400；重複審核 409；分頁籤與 total；列表含使用者、通過方式與審核人。
func TestCryptoWithdrawBackendReview(t *testing.T) {
	h := newCWHarness(t)
	u := h.newUser(t, "1000", true)
	for _, amount := range []string{"50", "150", "200"} {
		h.expect(t, "create "+amount, http.StatusOK, http.MethodPost, "/app/wallets/crypto/withdraw", u.token, withdrawBody(amount))
	}
	ids := map[string]int64{}
	for _, amount := range []string{"50", "150", "200"} {
		ids[amount] = h.count(t, `SELECT id FROM crypto_withdrawals WHERE amount = $1`, amount)
	}

	h.expect(t, "cs list", http.StatusForbidden, http.MethodGet, "/backend/crypto-withdrawals", h.tokens["cs"], "")
	h.expect(t, "cs approve", http.StatusForbidden, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/approve", ids["150"]), h.tokens["cs"], "")
	h.expect(t, "cs reject", http.StatusForbidden, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/reject", ids["150"]), h.tokens["cs"], `{"reason":"x"}`)
	h.expect(t, "bad tab", http.StatusBadRequest, http.MethodGet, "/backend/crypto-withdrawals?tab=bogus", h.tokens["finance"], "")

	type page struct {
		List []struct {
			ID           int64   `json:"id"`
			Status       string  `json:"status"`
			ApprovalMode *string `json:"approvalMode"`
			ReviewerName *string `json:"reviewerName"`
			RejectReason *string `json:"rejectReason"`
			Username     string  `json:"username"`
		} `json:"list"`
		Total int64 `json:"total"`
	}
	listTab := func(token, tab string) page {
		t.Helper()
		res := h.expect(t, "list "+tab, http.StatusOK, http.MethodGet, "/backend/crypto-withdrawals?tab="+tab, token, "")
		var p page
		if err := json.Unmarshal(res.data, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := listTab(h.tokens["finance"], "pending_review"); p.Total != 2 || len(p.List) != 2 {
		t.Fatalf("pending_review = %+v", p)
	}
	if p := listTab(h.tokens["super"], "auto"); p.Total != 1 || p.List[0].ID != ids["50"] || *p.List[0].ApprovalMode != "auto" || p.List[0].ReviewerName != nil {
		t.Fatalf("auto = %+v", p)
	}
	res := h.expect(t, "list all", http.StatusOK, http.MethodGet, "/backend/crypto-withdrawals?limit=1", h.tokens["finance"], "")
	var all struct {
		List  []json.RawMessage `json:"list"`
		Total int64             `json:"total"`
	}
	if err := json.Unmarshal(res.data, &all); err != nil || all.Total != 3 || len(all.List) != 1 {
		t.Fatalf("all = %s", res.data)
	}
	requireKeys(t, "backend item", all.List[0], "id", "orderNo", "userId", "username", "amount", "fee", "networkFee", "receiveAmount", "toAddress",
		"status", "approvalMode", "reviewerName", "reviewedAt", "rejectReason", "txHash", "createdAt", "confirmedAt")

	h.expect(t, "blank reason", http.StatusBadRequest, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/reject", ids["200"]),
		h.tokens["finance"], `{"reason":"   "}`)
	h.expect(t, "finance approve", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/approve", ids["150"]), h.tokens["finance"], "")
	h.expect(t, "approve again", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/approve", ids["150"]), h.tokens["super"], "")
	h.expect(t, "approve auto", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/approve", ids["50"]), h.tokens["super"], "")
	h.expect(t, "approve missing", http.StatusNotFound, http.MethodPost, "/backend/crypto-withdrawals/999999/approve", h.tokens["super"], "")
	h.expect(t, "super reject", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/reject", ids["200"]),
		h.tokens["super"], `{"reason":"收款地址有誤"}`)

	if by := h.count(t, `SELECT reviewed_by FROM crypto_withdrawals WHERE id = $1`, ids["150"]); by != h.admins["finance"] {
		t.Fatalf("approve reviewed_by = %d, want finance %d", by, h.admins["finance"])
	}
	if by := h.count(t, `SELECT reviewed_by FROM crypto_withdrawals WHERE id = $1`, ids["200"]); by != h.admins["super"] {
		t.Fatalf("reject reviewed_by = %d, want super %d", by, h.admins["super"])
	}
	p := listTab(h.tokens["finance"], "processed")
	if p.Total != 2 {
		t.Fatalf("processed = %+v", p)
	}
	for _, item := range p.List {
		switch item.ID {
		case ids["150"]:
			if item.Status != "approved" || *item.ApprovalMode != "manual" || *item.ReviewerName != "審核finance" {
				t.Fatalf("approved item = %+v", item)
			}
		case ids["200"]:
			if item.Status != "rejected" || *item.RejectReason != "收款地址有誤" || *item.ReviewerName != "審核super" {
				t.Fatalf("rejected item = %+v", item)
			}
		default:
			t.Fatalf("unexpected processed item %+v", item)
		}
	}
	if p := listTab(h.tokens["finance"], "pending_review"); p.Total != 0 {
		t.Fatalf("pending_review after review = %+v", p)
	}

	// App 看到駁回原因，看不到審核人。
	list := h.expect(t, "app list", http.StatusOK, http.MethodGet, "/app/wallets/crypto/withdrawals", u.token, "")
	if strings.Contains(list.raw, "審核") || strings.Contains(list.raw, "reviewer") || strings.Contains(list.raw, "approvalMode") ||
		!strings.Contains(list.raw, "收款地址有誤") {
		t.Fatalf("app list = %s", list.raw)
	}
	// 錢包：50 與 150 仍鎖定，200 已退回。
	if n := h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND available_balance = 800 AND frozen_balance = 200`, u.id); n != 1 {
		t.Fatalf("wallet not as expected")
	}
}
