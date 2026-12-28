package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	dashboardrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/dashboard"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddashboard_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_dashboard"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	fiatwithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_withdraw"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/response"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
)

// kycHarness 以獨立的暫存資料庫組出與 NewServer 相同的 App 路由（送審路由經 kycSubmitRouter 攔截）
// 與後台路由（Backend JWT + BackendAuthz），驗證實名限制、審核與個資保護。
type kycHarness struct {
	conn     sqlx.SqlConn
	db       *pgx.Conn
	svc      kyc_service.KYCService
	wallets  walletrepo.WalletRepository
	listings listing_service.ListingService
	handler  http.Handler
	admins   map[string]int64
	tokens   map[string]string
	// fiatDepositReady 有 TEST_REDIS_ADDR 時信用卡充值可產生付款頁連結（通過實名後回 200）；否則回 503（仍非 403）。
	fiatDepositReady bool
}

type kycUser struct {
	id    int64
	token string
}

var kycSeq atomic.Int64

func newKYCHarness(t *testing.T, keyEnabled bool) *kycHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping KYC integration test")
	}
	logx.Disable()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("kyc35_%d", time.Now().UnixNano())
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
	if _, err := scratch.Exec(ctx, `UPDATE system_settings SET order_min_fiat = 1, order_max_fiat = 100000000,
		max_active_orders = 100, max_daily_cancellations = 100 WHERE id = 1`); err != nil {
		t.Fatal(err)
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

	settings := config.KYCSettings{DisabledReason: "test: key unset"}
	if keyEnabled {
		settings = config.KYCSettings{Enabled: true, Key: bytes.Repeat([]byte{0x35}, 32)}
	}
	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	cfg.App.AccessSecret = testAppSecret
	// 測試用佔位設定（非真實憑證）：讓充值地址與法幣充值在通過實名後回 200，不連線任何外部服務。
	cfg.Tron.HotWalletAddress = bizTronAddress
	cfg.Tron.HotWalletPrivateKey = "test-placeholder-not-a-key"
	cfg.Tron.Network = "nile"
	cfg.ECPay.MerchantID = "2000132"
	cfg.ECPay.HashKey = "testplaceholder1"
	cfg.ECPay.HashIV = "testplaceholder2"
	cfg.ECPay.BaseURL = "https://payment-stage.ecpay.com.tw"
	cfg.ECPay.PublicBaseURL = "https://api.example.test"
	// 信用卡充值需要使用中匯率：寫入一筆使用中來源的成功同步紀錄。
	if _, err := scratch.Exec(ctx, `INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate)
		SELECT rate_source, TRUE, 32, 32 FROM system_settings WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var depositRedis *rdb.Client
	if addr := os.Getenv("TEST_REDIS_ADDR"); addr != "" {
		depositRedis = rdb.NewFromConfig(rdb.Config{Addr: addr})
		t.Cleanup(func() { _ = depositRedis.Close() })
	}

	wallets := walletrepo.New(conn, nil)
	listings := listingrepo.New(conn)
	payments := paymentrepo.New(conn)
	suspensions := ordersuspensionrepo.New()
	kycSvc := kyc_service.New(settings, kycrepo.New(conn), nil)
	orderSvc := order_service.New(order_service.Params{
		DB:                conn,
		OrderRepo:         orderrepo.New(conn),
		ListingRepo:       listings,
		WalletRepo:        wallets,
		EscrowRepo:        escrowrepo.New(conn),
		StatusLogRepo:     orderstatuslogrepo.New(conn),
		SuspensionRepo:    suspensions,
		SettingRepo:       systemsettingrepo.New(conn),
		KYCRepo:           kycrepo.New(conn),
		PaymentMethodRepo: payments,
	})

	kycHandler := handlers.NewKYCHandler(kycSvc)
	cryptoDeposit := handlers.NewCryptoDepositHandler(cryptodeposit_service.New(cfg, cryptodepositrepo.New(conn), nil, kycSvc), kycSvc)
	cryptoWithdraw := handlers.NewCryptoWithdrawHandler(cryptowithdraw_service.New(conn, wallets, cryptowithdrawrepo.New(conn), systemsettingrepo.New(conn), nil), kycSvc)
	fiatDeposit := handlers.NewFiatDepositHandler(fiatdeposit_service.New(fiatdeposit_service.Params{
		Config:      cfg,
		DB:          conn,
		Repo:        fiatdepositrepo.New(conn),
		WalletRepo:  wallets,
		SettingRepo: systemsettingrepo.New(conn),
		Rates:       exchangerate_service.New(conn, exchangeraterepo.New(conn)),
		RDB:         depositRedis,
	}), kycSvc)
	fiatWithdraw := handlers.NewFiatWithdrawHandler(fiatwithdraw_service.New(conn, wallets, fiatwithdrawrepo.New(conn), nil), kycSvc)
	orders := handlers.NewOrderHandler(orderSvc)

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)

	rt := router.NewRouter()
	appRoutes := []rest.Route{
		{Method: http.MethodGet, Path: "/app/kyc", Handler: kycHandler.Get},
		{Method: http.MethodGet, Path: "/app/wallets/crypto/deposit-info", Handler: cryptoDeposit.GetInfo},
		{Method: http.MethodPost, Path: "/app/wallets/crypto/withdraw", Handler: cryptoWithdraw.Create},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/deposit", Handler: fiatDeposit.Create},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/withdraw", Handler: fiatWithdraw.Create},
		{Method: http.MethodPost, Path: "/app/orders", Handler: orders.Create},
		{Method: http.MethodGet, Path: "/app/orders/:id", Handler: orders.Get},
	}
	for _, r := range appRoutes {
		if err := rt.Handle(r.Method, r.Path, appJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(conn), nil))
	backendOrders := backend_order_service.New(backend_order_service.Params{
		DB:            conn,
		OrderRepo:     orderrepo.New(conn),
		ListingRepo:   listings,
		WalletRepo:    wallets,
		PaymentRepo:   orderpaymentrepo.New(conn),
		StatusLogRepo: orderstatuslogrepo.New(conn),
	})
	for _, r := range wrapBackendRoutes(backendRoutes(handlers.NewBackendHandler(nil, nil, nil, kycSvc, backendOrders, backenddashboard_service.New(dashboardrepo.New(conn))), nil, nil,
		handlers.NewBackendKYCHandler(kycSvc), nil, nil, nil, nil, nil, nil), authz) {
		if r.Path != "/backend/dashboard" && !strings.HasPrefix(r.Path, "/backend/kyc") {
			continue
		}
		if err := rt.Handle(r.Method, r.Path, backendJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}

	h := &kycHarness{
		conn:     conn,
		db:       scratch,
		svc:      kycSvc,
		wallets:  wallets,
		listings: listing_service.New(conn, listings, wallets, suspensions, payments, systemsettingrepo.New(conn)),
		handler:  newKYCSubmitRouter(rt, newKYCSubmitHandler(testAppSecret, kycSubmitTimeout, kycHandler.Submit)),
		admins:   map[string]int64{},
		tokens:   map[string]string{},

		fiatDepositReady: depositRedis != nil,
	}
	for _, role := range []string{"super", "cs", "finance"} {
		var id int64
		if err := scratch.QueryRow(ctx, `INSERT INTO backend_users (username, name, password_hash, role, status, must_change_password)
			VALUES ($1, $1, 'x', $2, 'active', FALSE) RETURNING id`, "kyc35_"+role, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		h.admins[role] = id
		h.tokens[role] = signToken(t, testBackendSecret, backendClaims(id, 0))
	}
	return h
}

// newUser 建立 App 使用者、收款方式，並入帳 1000 USDT 與 1000 TWD。
func (h *kycHarness) newUser(t *testing.T) kycUser {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := h.db.QueryRow(ctx, `INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("kyc35_u%d", kycSeq.Add(1))).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(ctx, `INSERT INTO payment_methods (user_id, bank_name, account_name, account_number)
		VALUES ($1, 'b', 'a', '000')`, id); err != nil {
		t.Fatal(err)
	}
	for _, currency := range []string{"USDT", "TWD"} {
		if _, _, err := h.wallets.Deposit(ctx, id, currency, "1000"); err != nil {
			t.Fatal(err)
		}
	}
	return kycUser{id: id, token: signToken(t, testAppSecret, jwt.MapClaims{"uid": id})}
}

func (h *kycHarness) promoteToMerchant(t *testing.T, u kycUser) {
	t.Helper()
	n := kycSeq.Add(1)
	if _, err := h.db.Exec(context.Background(),
		`INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash,
		   must_change_password, status, totp_secret_enc, totp_confirmed, created_by)
		 VALUES ($1, $2, 'kyc', '00000000', 'kyc', '0900000000', $3, 'x', FALSE, 'active', '\x00'::bytea, TRUE, $4)`,
		u.id, fmt.Sprintf("kyc35_m%d", n), fmt.Sprintf("kyc35_m%d@example.com", n), h.admins["super"]); err != nil {
		t.Fatal(err)
	}
}

// newListing 由商家建立單價 30 的 USDT 賣出掛單。
func (h *kycHarness) newListing(t *testing.T, seller kycUser) int64 {
	t.Helper()
	resp, err := h.listings.Create(context.Background(), seller.id, listing_service.CreateInput{
		CryptoCurrency: "USDT",
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString("500"),
		Terms: listing_service.Terms{
			Price:        decimal.RequireFromString("30"),
			MinOrderFiat: decimal.RequireFromString("1"),
			MaxOrderFiat: decimal.RequireFromString("100000000"),
		},
	}, func(context.Context, sqlx.Session) error { return nil })
	if err != nil {
		t.Fatalf("create listing: %v", err)
	}
	return resp.ID
}

type kycResult struct {
	status int
	header http.Header
	raw    string
	code   int
	data   json.RawMessage
}

func (h *kycHarness) do(t *testing.T, method, path, token, body string) kycResult {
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
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return kycResult{status: rec.Code, header: rec.Header(), raw: rec.Body.String(), code: out.Code, data: out.Data}
}

func (h *kycHarness) expect(t *testing.T, label string, want int, method, path, token, body string) kycResult {
	t.Helper()
	res := h.do(t, method, path, token, body)
	if res.status != want {
		t.Fatalf("%s: %s %s got %d (%s), want %d", label, method, path, res.status, res.raw, want)
	}
	return res
}

func (h *kycHarness) status(t *testing.T, u kycUser) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(h.expect(t, "status", http.StatusOK, http.MethodGet, "/app/kyc", u.token, "").data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func kycImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for x := 0; x < 8; x++ {
		img.Set(x, x%6, color.RGBA{R: uint8(30 * x), G: 90, B: 200, A: 255})
	}
	return img
}

func kycPNG(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, kycImage()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func kycJPEG(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, kycImage(), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func submitBody(name, id string, front, back []byte) string {
	raw, _ := json.Marshal(map[string]string{
		"name":       name,
		"idNumber":   id,
		"frontPhoto": base64.StdEncoding.EncodeToString(front),
		"backPhoto":  base64.StdEncoding.EncodeToString(back),
	})
	return string(raw)
}

// restricted 五個受限入口（吃單、充值地址、法幣充值、法幣提領、USDT 提領）。
func restricted(listingID int64) []struct{ method, path, body string } {
	return []struct{ method, path, body string }{
		{http.MethodPost, "/app/orders", fmt.Sprintf(`{"listingId":%d,"fiatAmount":"300"}`, listingID)},
		{http.MethodGet, "/app/wallets/crypto/deposit-info", ""},
		{http.MethodPost, "/app/wallets/fiat/deposit", `{"amount":"1000"}`},
		{http.MethodPost, "/app/wallets/fiat/withdraw", `{"amount":"100","bankCode":"004","bankAccount":"123456789012","accountName":"測試"}`},
		{http.MethodPost, "/app/wallets/crypto/withdraw", `{"toAddress":"` + bizTronAddress + `","amount":"10","expectedNetworkFee":"0"}`},
	}
}

func (h *kycHarness) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := h.db.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestKYCIntegrationRestrictionsAndReview(t *testing.T) {
	h := newKYCHarness(t, true)
	const name, idNumber = "測試實名甲", "A123456789"
	front, back := kycPNG(t), kycJPEG(t)

	seller := h.newUser(t)
	h.promoteToMerchant(t, seller)
	listingID := h.newListing(t, seller)
	u := h.newUser(t)

	// 未送審：五個入口皆 403（body code 40303），且沒有任何副作用。
	if st := h.status(t, u); st["status"] != entity.KYCStatusNone {
		t.Fatalf("initial status = %v", st)
	}
	for _, e := range restricted(listingID) {
		res := h.expect(t, "unverified "+e.path, http.StatusForbidden, e.method, e.path, u.token, e.body)
		if res.code != kyc_service.CodeVerificationRequired {
			t.Fatalf("%s body code = %d", e.path, res.code)
		}
	}
	if n := h.count(t, `SELECT (SELECT COUNT(*) FROM orders) + (SELECT COUNT(*) FROM fiat_deposits)
		+ (SELECT COUNT(*) FROM fiat_withdrawals) + (SELECT COUNT(*) FROM crypto_withdrawals)`); n != 0 {
		t.Fatalf("未通過實名卻產生 %d 筆資料", n)
	}

	// 商家專屬帳號視為已通過：App 受限入口不受影響，不可送審。
	if st := h.status(t, seller); st["status"] != entity.KYCStatusApproved {
		t.Fatalf("merchant status = %v", st)
	}
	h.expect(t, "merchant deposit-info", http.StatusOK, http.MethodGet, "/app/wallets/crypto/deposit-info", seller.token, "")
	h.expect(t, "merchant submit", http.StatusConflict, http.MethodPost, "/app/kyc", seller.token, submitBody(name, idNumber, front, back))

	// 非 JPEG/PNG 與過大請求不寫入。
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, kycImage(), nil); err != nil {
		t.Fatal(err)
	}
	h.expect(t, "gif", http.StatusBadRequest, http.MethodPost, "/app/kyc", u.token, submitBody(name, idNumber, gifBuf.Bytes(), back))
	h.expect(t, "oversized", http.StatusRequestEntityTooLarge, http.MethodPost, "/app/kyc", u.token,
		submitBody(name, idNumber, bytes.Repeat([]byte{1}, 5<<20), back))
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc`); n != 0 {
		t.Fatalf("驗證失敗卻寫入 %d 筆", n)
	}

	// 送審成功，重複送審 409；資料庫只有密文。
	res := h.expect(t, "submit", http.StatusOK, http.MethodPost, "/app/kyc", u.token, submitBody(" "+name+" ", "a123456789", front, back))
	if res.header.Get("Cache-Control") != "no-store" || !strings.Contains(string(res.data), `"maskedIdNumber":"A******789"`) {
		t.Fatalf("submit response: %v %s", res.header, res.raw)
	}
	h.expect(t, "resubmit while pending", http.StatusConflict, http.MethodPost, "/app/kyc", u.token, submitBody(name, idNumber, front, back))
	for label, plain := range map[string][]byte{"name": []byte(name), "id": []byte(idNumber), "front": front, "back": back} {
		if n := h.count(t, `SELECT COUNT(*) FROM user_kyc WHERE position($1::bytea IN name_enc) > 0
			OR position($1::bytea IN id_number_enc) > 0 OR position($1::bytea IN front_photo_enc) > 0
			OR position($1::bytea IN back_photo_enc) > 0`, plain); n != 0 {
			t.Fatalf("資料庫含明文 %s", label)
		}
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc WHERE user_id = $1 AND status = 'pending'
		AND front_photo_mime = 'image/png' AND back_photo_mime = 'image/jpeg'`, u.id); n != 1 {
		t.Fatalf("pending row = %d", n)
	}
	if st := h.status(t, u); st["status"] != entity.KYCStatusPending || st["maskedIdNumber"] != "A******789" {
		t.Fatalf("pending status = %v", st)
	}
	h.expect(t, "pending deposit-info", http.StatusForbidden, http.MethodGet, "/app/wallets/crypto/deposit-info", u.token, "")

	// 送審後才轉為商家的帳號不出現在列表與待審數。
	other := h.newUser(t)
	h.expect(t, "other submit", http.StatusOK, http.MethodPost, "/app/kyc", other.token, submitBody("測試乙", "B234567894", front, back))
	h.promoteToMerchant(t, other)

	list := h.expect(t, "list", http.StatusOK, http.MethodGet, "/backend/kyc?status=pending", h.tokens["cs"], "")
	var listed struct {
		List []struct {
			UserID int64  `json:"userId"`
			Status string `json:"status"`
		} `json:"list"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(list.data, &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Total != 1 || len(listed.List) != 1 || listed.List[0].UserID != u.id {
		t.Fatalf("list = %s", list.raw)
	}
	if strings.Contains(list.raw, idNumber) || strings.Contains(list.raw, name) {
		t.Fatalf("列表含個資: %s", list.raw)
	}
	dash := h.expect(t, "dashboard", http.StatusOK, http.MethodGet, "/backend/dashboard", h.tokens["finance"], "")
	if !strings.Contains(string(dash.data), `"pendingKycCount":1`) {
		t.Fatalf("dashboard = %s", dash.raw)
	}
	h.expect(t, "merchant detail", http.StatusNotFound, http.MethodGet, fmt.Sprintf("/backend/kyc/%d", other.id), h.tokens["cs"], "")

	// 財務角色不可使用實名審核。
	for _, p := range []struct{ method, path string }{
		{http.MethodGet, "/backend/kyc"},
		{http.MethodGet, fmt.Sprintf("/backend/kyc/%d", u.id)},
		{http.MethodGet, fmt.Sprintf("/backend/kyc/%d/photos/front", u.id)},
		{http.MethodPost, fmt.Sprintf("/backend/kyc/%d/approve", u.id)},
		{http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", u.id)},
	} {
		h.expect(t, "finance "+p.path, http.StatusForbidden, p.method, p.path, h.tokens["finance"], `{"reason":"x"}`)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_access_logs`); n != 0 {
		t.Fatalf("拒絕的請求寫了 %d 筆查看紀錄", n)
	}

	// 詳情與照片：不快取、先寫查看紀錄。
	detail := h.expect(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/kyc/%d", u.id), h.tokens["cs"], "")
	if detail.header.Get("Cache-Control") != "no-store" || !strings.Contains(detail.raw, idNumber) || !strings.Contains(detail.raw, name) {
		t.Fatalf("detail = %v %s", detail.header, detail.raw)
	}
	for side, want := range map[string]struct {
		mime string
		data []byte
	}{"front": {"image/png", front}, "back": {"image/jpeg", back}} {
		res := h.expect(t, "photo "+side, http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/kyc/%d/photos/%s", u.id, side), h.tokens["super"], "")
		var photo struct {
			Mime   string `json:"mime"`
			Base64 string `json:"base64"`
		}
		if err := json.Unmarshal(res.data, &photo); err != nil {
			t.Fatal(err)
		}
		got, _ := base64.StdEncoding.DecodeString(photo.Base64)
		if res.header.Get("Cache-Control") != "no-store" || photo.Mime != want.mime || !bytes.Equal(got, want.data) {
			t.Fatalf("photo %s: header=%v mime=%s equal=%v", side, res.header, photo.Mime, bytes.Equal(got, want.data))
		}
	}
	h.expect(t, "photo side", http.StatusBadRequest, http.MethodGet, fmt.Sprintf("/backend/kyc/%d/photos/selfie", u.id), h.tokens["super"], "")
	h.expect(t, "missing detail", http.StatusNotFound, http.MethodGet, "/backend/kyc/999999", h.tokens["super"], "")
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_access_logs WHERE user_id = $1`, u.id); n != 3 {
		t.Fatalf("access logs = %d, want 3", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_access_logs WHERE user_id = $1 AND
		((resource = 'detail' AND operator_id = $2) OR (resource IN ('photo_front', 'photo_back') AND operator_id = $3))`,
		u.id, h.admins["cs"], h.admins["super"]); n != 3 {
		t.Fatalf("access log operators/resources mismatch: %d", n)
	}
	// 查看紀錄寫入失敗（操作人不存在）時不回資料。
	if resp, err := h.svc.Get(context.Background(), 999999, u.id); resp != nil || err != apierrors.ErrInternal {
		t.Fatalf("detail with failing access log = %v, %v", resp, err)
	}
	if resp, err := h.svc.GetPhoto(context.Background(), 999999, u.id, "front"); resp != nil || err != apierrors.ErrInternal {
		t.Fatalf("photo with failing access log = %v, %v", resp, err)
	}

	// 駁回（原因必填）→ App 看得到原因 → 重新送審。
	h.expect(t, "reject without reason", http.StatusBadRequest, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", u.id), h.tokens["cs"], `{"reason":"  "}`)
	h.expect(t, "reject", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", u.id), h.tokens["cs"], `{"reason":"照片模糊"}`)
	h.expect(t, "reject twice", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", u.id), h.tokens["cs"], `{"reason":"照片模糊"}`)
	h.expect(t, "approve rejected", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/approve", u.id), h.tokens["cs"], "")
	if st := h.status(t, u); st["status"] != entity.KYCStatusRejected || st["rejectReason"] != "照片模糊" || st["maskedIdNumber"] != "A******789" {
		t.Fatalf("rejected status = %v", st)
	}
	h.expect(t, "rejected deposit-info", http.StatusForbidden, http.MethodGet, "/app/wallets/crypto/deposit-info", u.token, "")
	h.expect(t, "resubmit after reject", http.StatusOK, http.MethodPost, "/app/kyc", u.token, submitBody(name, idNumber, front, back))
	if st := h.status(t, u); st["status"] != entity.KYCStatusPending || st["rejectReason"] != "" {
		t.Fatalf("resubmitted status = %v", st)
	}

	// 並發通過與駁回只有一筆生效，且只多一筆審核紀錄。
	var wg sync.WaitGroup
	var okCount, conflictCount atomic.Int64
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		for _, op := range []struct{ path, role, body string }{
			{fmt.Sprintf("/backend/kyc/%d/approve", u.id), "super", ""},
			{fmt.Sprintf("/backend/kyc/%d/reject", u.id), "cs", `{"reason":"並發駁回"}`},
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				switch h.do(t, http.MethodPost, op.path, h.tokens[op.role], op.body).status {
				case http.StatusOK:
					okCount.Add(1)
				case http.StatusConflict:
					conflictCount.Add(1)
				}
			}()
		}
	}
	close(start)
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 19 {
		t.Fatalf("concurrent review: ok=%d conflict=%d", okCount.Load(), conflictCount.Load())
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_review_logs WHERE user_id = $1`, u.id); n != 2 {
		t.Fatalf("review logs = %d, want 2", n)
	}
	if st := h.status(t, u); st["status"] == entity.KYCStatusRejected {
		h.expect(t, "resubmit after concurrent reject", http.StatusOK, http.MethodPost, "/app/kyc", u.token, submitBody(name, idNumber, front, back))
		h.expect(t, "approve", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/approve", u.id), h.tokens["super"], "")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc k JOIN user_kyc_review_logs l ON l.user_id = k.user_id
		WHERE k.user_id = $1 AND k.status = 'approved' AND l.action = 'approve' AND l.operator_id = k.reviewed_by`, u.id); n < 1 {
		t.Fatal("approved row has no matching review log")
	}

	// 通過後：五個入口正常；不可再送審。
	if st := h.status(t, u); st["status"] != entity.KYCStatusApproved {
		t.Fatalf("approved status = %v", st)
	}
	for _, e := range restricted(listingID) {
		want := http.StatusOK
		if e.path == "/app/wallets/fiat/deposit" && !h.fiatDepositReady {
			want = http.StatusServiceUnavailable
		}
		h.expect(t, "approved "+e.path, want, e.method, e.path, u.token, e.body)
	}
	h.expect(t, "resubmit after approve", http.StatusConflict, http.MethodPost, "/app/kyc", u.token, submitBody(name, idNumber, front, back))
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE buyer_id = $1`, u.id); n != 1 {
		t.Fatalf("orders for approved taker = %d", n)
	}
}

func TestKYCIntegrationKeyUnset(t *testing.T) {
	h := newKYCHarness(t, false)
	seller := h.newUser(t)
	h.promoteToMerchant(t, seller)
	listingID := h.newListing(t, seller)
	u := h.newUser(t)
	pending := h.newUser(t)
	if _, err := h.db.Exec(context.Background(), `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc,
		front_photo_enc, front_photo_mime, back_photo_enc, back_photo_mime) VALUES ($1, 'pending', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png')`, pending.id); err != nil {
		t.Fatal(err)
	}

	h.expect(t, "submit", http.StatusServiceUnavailable, http.MethodPost, "/app/kyc", u.token, submitBody("測試", "A123456789", kycPNG(t), kycPNG(t)))
	if st := h.status(t, u); st["status"] != entity.KYCStatusNone {
		t.Fatalf("status = %v", st)
	}
	if st := h.status(t, pending); st["status"] != entity.KYCStatusPending || st["maskedIdNumber"] != "" {
		t.Fatalf("pending status = %v", st)
	}
	for _, e := range restricted(listingID) {
		res := h.expect(t, "key unset "+e.path, http.StatusForbidden, e.method, e.path, u.token, e.body)
		if res.code != kyc_service.CodeVerificationRequired {
			t.Fatalf("%s body code = %d", e.path, res.code)
		}
	}
	h.expect(t, "list", http.StatusOK, http.MethodGet, "/backend/kyc", h.tokens["cs"], "")
	h.expect(t, "dashboard", http.StatusOK, http.MethodGet, "/backend/dashboard", h.tokens["cs"], "")
	for _, p := range []struct{ method, path, body string }{
		{http.MethodGet, fmt.Sprintf("/backend/kyc/%d", pending.id), ""},
		{http.MethodGet, fmt.Sprintf("/backend/kyc/%d/photos/front", pending.id), ""},
		{http.MethodPost, fmt.Sprintf("/backend/kyc/%d/approve", pending.id), ""},
		{http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", pending.id), `{"reason":"x"}`},
	} {
		h.expect(t, "key unset "+p.path, http.StatusServiceUnavailable, p.method, p.path, h.tokens["super"], p.body)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_access_logs`); n != 0 {
		t.Fatalf("access logs = %d", n)
	}
}
