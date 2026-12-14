package server

// 匯率同步（issue #36）的 PostgreSQL 整合測試：以正式的後台路由表、授權中介層、handler 與服務接真實資料庫，
// 來源以替身取代幣安（HTTP 層的行為由 pkg/exchangerate 以假 server 測試）。
//
// 環境變數 TEST_DATABASE_DSN（URL 格式）指向拋棄式 PostgreSQL；未設定時略過。每個測試以該連線另建一個暫時資料庫、
// 套用全部 migration（與 cmd/migrate 相同：整檔為單一 simple query），結束時刪除，不動 DSN 指向的資料庫內容。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
	"p2p-exchange/internal/response"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/exchangerate"
)

const (
	sourceA = string(exchangerate.SourceBinanceCurrency)
	sourceB = string(exchangerate.SourceBinanceFiatPrice)
)

// stubProvider 回傳固定匯率或錯誤的來源替身。
type stubProvider struct {
	source exchangerate.Source
	rate   string
	err    error
	panics bool
}

func (p *stubProvider) Source() exchangerate.Source { return p.source }

func (p *stubProvider) Fetch(context.Context) (exchangerate.Quote, error) {
	if p.panics {
		panic("provider exploded")
	}
	if p.err != nil {
		return exchangerate.Quote{}, p.err
	}
	r := decimal.RequireFromString(p.rate)
	return exchangerate.Quote{Rate: r, RawRate: r}, nil
}

type rateHarness struct {
	conn     sqlx.SqlConn
	admin    *pgx.Conn
	a, b     *stubProvider
	rates    exchangerate_service.ExchangeRateService
	routes   map[string]http.Handler
	app      http.Handler
	tokens   map[string]string
	superID  int64
	appToken string
}

func newRateHarness(t *testing.T) *rateHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping exchange rate integration test")
	}
	logx.Disable()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("rate36_%d", time.Now().UnixNano())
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
		sql, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scratch.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
	}

	conn := postgresql.NewConn(scratchDSN)
	t.Cleanup(func() {
		if db, err := conn.RawDB(); err == nil {
			_ = db.Close()
		}
		_ = scratch.Close(ctx)
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	h := &rateHarness{
		conn:   conn,
		admin:  scratch,
		a:      &stubProvider{source: exchangerate.SourceBinanceCurrency, rate: "32.97"},
		b:      &stubProvider{source: exchangerate.SourceBinanceFiatPrice, rate: "36.26042088"},
		tokens: map[string]string{},
	}
	h.rates = exchangerate_service.NewWithProviders(conn, exchangeraterepo.New(conn), []exchangerate.Provider{h.a, h.b})
	settings := systemsetting_service.New(conn, systemsettingrepo.New(conn), h.rates)

	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(conn), nil))
	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)
	h.routes = map[string]http.Handler{}
	for _, r := range wrapBackendRoutes(backendRoutes(handlers.NewBackendHandler(nil, nil, settings, nil, nil, nil), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil), authz) {
		if r.Path == "/backend/settings" {
			h.routes[r.Method] = backendJWT(r.Handler)
		}
	}
	h.app = handler.Authorize(testAppSecret, unauthorized)(http.HandlerFunc(handlers.NewExchangeRateHandler(h.rates).Get))

	for _, role := range []string{"super", "cs", "finance"} {
		var id int64
		if err := scratch.QueryRow(ctx, `INSERT INTO backend_users (username, password_hash, role, status, must_change_password)
			VALUES ($1, 'x', $2, 'active', FALSE) RETURNING id`, "rate36_"+role, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if role == "super" {
			h.superID = id
		}
		h.tokens[role] = signToken(t, testBackendSecret, backendClaims(id, 0))
	}
	h.appToken = signToken(t, testAppSecret, jwt.MapClaims{"uid": 1})
	return h
}

func (h *rateHarness) do(handler http.Handler, method, token, body string) (int, map[string]any) {
	req := httptest.NewRequest(method, "/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (h *rateHarness) settingsBody(rateSource string) string {
	return `{"paymentTimeLimitMinutes":15,"releaseTimeoutMinutes":15,"orderMinFiat":"500","orderMaxFiat":"500000",
		"maxActiveOrders":1,"maxDailyCancellations":3,"withdrawFee":"1","withdrawNetworkFee":"0",
		"withdrawAutoApproveThreshold":"100","cardDepositMinFiat":"100","cardDepositMaxFiat":"50000","rateSource":"` + rateSource + `"}`
}

func (h *rateHarness) putSource(t *testing.T, role, source string) (int, map[string]any) {
	t.Helper()
	return h.do(h.routes[http.MethodPut], http.MethodPut, h.tokens[role], h.settingsBody(source))
}

func (h *rateHarness) scalar(t *testing.T, query string, args ...any) string {
	t.Helper()
	var v *string
	if err := h.admin.QueryRow(context.Background(), query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if v == nil {
		return "<null>"
	}
	return *v
}

func (h *rateHarness) insertSuccess(t *testing.T, source, rate string, age time.Duration) int64 {
	t.Helper()
	var id int64
	if err := h.admin.QueryRow(context.Background(), `INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate, fetched_at)
		VALUES ($1, TRUE, $2::numeric, $2::numeric, NOW() - make_interval(secs => $3)) RETURNING id`,
		source, rate, age.Seconds()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (h *rateHarness) appRate(t *testing.T) map[string]any {
	t.Helper()
	code, body := h.do(h.app, http.MethodGet, h.appToken, "")
	if code != http.StatusOK {
		t.Fatalf("GET /app/exchange-rate = %d %v", code, body)
	}
	return body["data"].(map[string]any)
}

func sourceStatus(t *testing.T, data map[string]any, source string) map[string]any {
	t.Helper()
	for _, item := range data["exchangeRates"].([]any) {
		m := item.(map[string]any)
		if m["source"] == source {
			return m
		}
	}
	t.Fatalf("status for %s missing: %v", source, data["exchangeRates"])
	return nil
}

// TestExchangeRateSyncRecordsEachSource 每次同步每個來源各寫一筆；單一來源失敗不影響另一個；後台可看到最後同步時間與失敗。
func TestExchangeRateSyncRecordsEachSource(t *testing.T) {
	h := newRateHarness(t)
	h.b.rate, h.b.err = "", &exchangerate.FetchError{Kind: exchangerate.KindHTTPStatus, Detail: "503"}
	h.rates.SyncAll(context.Background())

	if got := h.scalar(t, `SELECT string_agg(source || ':' || success || ':' || COALESCE(trim_scale(rate)::text, '-') || ':' ||
		COALESCE(error_message, '-'), ' ' ORDER BY source) FROM exchange_rate_syncs`); got !=
		"binance_currency:true:32.97:- binance_fiat_price:false:-:http_status: 503" {
		t.Fatalf("records = %s", got)
	}

	code, body := h.do(h.routes[http.MethodGet], http.MethodGet, h.tokens["super"], "")
	if code != http.StatusOK {
		t.Fatalf("GET settings = %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["rateSource"] != sourceB || data["rateAvailable"] != false {
		t.Fatalf("default source must be %s and unavailable without a success: %v", sourceB, data)
	}
	a, b := sourceStatus(t, data, sourceA), sourceStatus(t, data, sourceB)
	if a["lastSyncSuccess"] != true || a["lastSuccessRate"] != "32.97" || a["lastSyncAt"] == nil || a["lastError"] != nil {
		t.Fatalf("source A status %v", a)
	}
	if b["lastSyncSuccess"] != false || b["lastError"] != "http_status: 503" || b["lastSyncAt"] == nil || b["lastSuccessAt"] != nil {
		t.Fatalf("source B status %v", b)
	}

	app := h.appRate(t)
	if _, hasRate := app["rate"]; app["available"] != false || hasRate || app["source"] != sourceB {
		t.Fatalf("unavailable app rate must not include a rate: %v", app)
	}

	// 下一輪：A 的來源 panic 只記為 A 失敗，B 照常成功。
	h.a.panics = true
	h.b.rate, h.b.err = "36.26042088", nil
	h.rates.SyncAll(context.Background())
	if got := h.scalar(t, `SELECT count(*)::text FROM exchange_rate_syncs`); got != "4" {
		t.Fatalf("expected 4 records, got %s", got)
	}
	if got := h.scalar(t, `SELECT error_message FROM exchange_rate_syncs WHERE source = $1 ORDER BY id DESC LIMIT 1`, sourceA); got != "internal: provider panic" {
		t.Fatalf("A failure summary %s", got)
	}
	app = h.appRate(t)
	if app["available"] != true || app["rate"] != "36.26042088" || app["source"] != sourceB || app["updatedAt"] == nil {
		t.Fatalf("app rate %v", app)
	}
	// 已取消的 ctx 不寫入。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.rates.SyncAll(ctx)
	if got := h.scalar(t, `SELECT count(*)::text FROM exchange_rate_syncs`); got != "4" {
		t.Fatalf("cancelled sync must not write, got %s records", got)
	}
}

// TestExchangeRateSourceSwitch super 可切換來源並寫入變更紀錄；切換即時生效；cs、finance 403；非法值 400 不寫入。
func TestExchangeRateSourceSwitch(t *testing.T) {
	h := newRateHarness(t)
	h.rates.SyncAll(context.Background())
	idA := h.scalar(t, `SELECT id::text FROM exchange_rate_syncs WHERE source = $1`, sourceA)

	for _, role := range []string{"cs", "finance"} {
		if code, body := h.putSource(t, role, sourceA); code != http.StatusForbidden {
			t.Fatalf("%s PUT = %d %v", role, code, body)
		}
		if code, _ := h.do(h.routes[http.MethodGet], http.MethodGet, h.tokens[role], ""); code != http.StatusForbidden {
			t.Fatalf("%s GET = %d", role, code)
		}
	}
	for _, bad := range []string{"https://evil.example/price", "", "BINANCE_CURRENCY"} {
		if code, body := h.putSource(t, "super", bad); code != http.StatusBadRequest {
			t.Fatalf("invalid %q = %d %v", bad, code, body)
		}
	}
	if got := h.scalar(t, `SELECT rate_source || ':' || (SELECT count(*) FROM system_setting_changes) FROM system_settings`); got != sourceB+":0" {
		t.Fatalf("rejected requests must not write: %s", got)
	}
	if _, err := h.admin.Exec(context.Background(), `UPDATE system_settings SET rate_source = 'https://evil.example'`); err == nil {
		t.Fatalf("database must reject an unknown rate source")
	}

	code, body := h.putSource(t, "super", sourceA)
	if code != http.StatusOK {
		t.Fatalf("super PUT = %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["rateSource"] != sourceA || data["rateAvailable"] != true || len(data["exchangeRates"].([]any)) != 2 {
		t.Fatalf("PUT response %v", data)
	}
	if got := h.scalar(t, `SELECT operator_id || ':' || (old_values->>'rateSource') || '->' || (new_values->>'rateSource')
		FROM system_setting_changes ORDER BY id DESC LIMIT 1`); got != fmt.Sprintf("%d:%s->%s", h.superID, sourceB, sourceA) {
		t.Fatalf("change log %s", got)
	}

	current, err := h.rates.Current(context.Background())
	if err != nil || current.Source != exchangerate.SourceBinanceCurrency || fmt.Sprint(current.RecordID) != idA ||
		current.Rate.String() != "32.97" || current.FetchedAt.IsZero() {
		t.Fatalf("current after switch %+v %v", current, err)
	}
	if app := h.appRate(t); app["source"] != sourceA || app["rate"] != "32.97" {
		t.Fatalf("app rate after switch %v", app)
	}
}

// TestExchangeRateFailsClosed 只看使用中來源最近一筆成功紀錄：超過 180 分鐘即不可用，即使另一來源有新值也不退回。
func TestExchangeRateFailsClosed(t *testing.T) {
	h := newRateHarness(t)
	h.insertSuccess(t, sourceA, "32.97", time.Minute)
	h.insertSuccess(t, sourceB, "36", 181*time.Minute)

	if _, err := h.rates.Current(context.Background()); !errors.Is(err, exchangerate_service.ErrRateUnavailable) {
		t.Fatalf("stale active source must be unavailable even when the other source is fresh, got %v", err)
	}
	if app := h.appRate(t); app["available"] != false || app["source"] != sourceB {
		t.Fatalf("app rate %v", app)
	}

	fresh := h.insertSuccess(t, sourceB, "35.5", 179*time.Minute+50*time.Second)
	current, err := h.rates.Current(context.Background())
	if err != nil || current.RecordID != fresh || current.Rate.String() != "35.5" {
		t.Fatalf("success within 180 minutes must be used: %+v %v", current, err)
	}

	// 較新的失敗紀錄不影響最近一筆成功；但不會改用更舊的成功紀錄。
	if _, err := h.admin.Exec(context.Background(), `INSERT INTO exchange_rate_syncs (source, success, error_message) VALUES ($1, FALSE, 'timeout')`, sourceB); err != nil {
		t.Fatal(err)
	}
	if current, err := h.rates.Current(context.Background()); err != nil || current.RecordID != fresh {
		t.Fatalf("latest success must still be used after a failure: %+v %v", current, err)
	}
	if _, err := h.admin.Exec(context.Background(), `UPDATE exchange_rate_syncs SET fetched_at = NOW() - INTERVAL '180 minutes 10 seconds' WHERE id = $1`, fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := h.rates.Current(context.Background()); !errors.Is(err, exchangerate_service.ErrRateUnavailable) {
		t.Fatalf("success older than 180 minutes must be unavailable, got %v", err)
	}
}

// TestExchangeRateDatabaseConstraints 資料庫為最後防線：成功列必須有 10 至 100 的匯率，失敗列不可有匯率且必須有摘要。
func TestExchangeRateDatabaseConstraints(t *testing.T) {
	h := newRateHarness(t)
	bad := []string{
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate) VALUES ('binance_currency', TRUE, 9.99999999, 9.99999999)`,
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate) VALUES ('binance_currency', TRUE, 100.00000001, 100.00000001)`,
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate) VALUES ('binance_currency', TRUE, NULL, NULL)`,
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate, error_message) VALUES ('binance_currency', TRUE, 32, 32, 'x')`,
		`INSERT INTO exchange_rate_syncs (source, success, rate, error_message) VALUES ('binance_currency', FALSE, 32, 'x')`,
		`INSERT INTO exchange_rate_syncs (source, success) VALUES ('binance_currency', FALSE)`,
		`INSERT INTO exchange_rate_syncs (source, success, error_message) VALUES ('binance_currency', FALSE, '')`,
		`INSERT INTO exchange_rate_syncs (source, success, error_message) VALUES ('https://evil.example', FALSE, 'x')`,
		`INSERT INTO exchange_rate_syncs (source, success, error_message) VALUES ('binance_currency', FALSE, repeat('x', 201))`,
	}
	for _, q := range bad {
		if _, err := h.admin.Exec(context.Background(), q); err == nil {
			t.Fatalf("expected constraint violation: %s", q)
		}
	}
	good := []string{
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate) VALUES ('binance_currency', TRUE, 10, 10)`,
		`INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate) VALUES ('binance_fiat_price', TRUE, 100, 100)`,
		`INSERT INTO exchange_rate_syncs (source, success, error_message) VALUES ('binance_fiat_price', FALSE, repeat('x', 200))`,
	}
	for _, q := range good {
		if _, err := h.admin.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// TestAppExchangeRateRequiresAppToken App 匯率端點只接受 App JWT。
func TestAppExchangeRateRequiresAppToken(t *testing.T) {
	h := newRateHarness(t)
	for name, token := range map[string]string{"none": "", "backend": h.tokens["super"]} {
		if code, _ := h.do(h.app, http.MethodGet, token, ""); code != http.StatusUnauthorized {
			t.Fatalf("%s token: expected 401, got %d", name, code)
		}
	}
}
