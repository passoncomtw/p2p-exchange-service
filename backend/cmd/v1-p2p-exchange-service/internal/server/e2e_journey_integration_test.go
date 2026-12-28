package server

// 端對端整合旅程（issue #50）：在同一個暫存資料庫上，以正式的路由、服務與 repository 依序走完
// 註冊登入、實名審核、商家開通與掛單、下單與綠界付款、放行與取消與逾時催辦、信用卡充值、鏈上充值、提幣審核與鏈上確認，
// 並在每個步驟後檢查資金守恆。不連任何真實外部服務：綠界為 ecpaytest 假伺服器，Tron 為 trontest 假節點。
//
// 環境變數：
//   - TEST_DATABASE_DSN、TEST_REDIS_ADDR：與其他整合測試相同，未設定時整個旅程略過。
//   - TEST_NATS_URL：指向啟用 JetStream 的拋棄式 NATS；設定時額外驗證訂單狀態變更的 /ws/app、/ws/backend 與
//     /ws/merchant（以票券連線）推播，
//     未設定時只有「即時推播」這個步驟明確略過，其餘步驟照常執行。
//
// 旅程以子測試分步，任一步失敗即停止（後續步驟依賴前一步的資料）。

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/websocket"
	nats "github.com/nats-io/nats.go"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"
	"go.uber.org/fx/fxtest"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/auth"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_deposit"
	backendledger_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_ledger"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	notification_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/notification"
	"p2p-exchange/internal/response"
	"p2p-exchange/pkg/ecpay/ecpaytest"
	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	e2eNATSEnv  = "TEST_NATS_URL"
	e2ePassword = "E2ePass1234"
	e2eWait     = 20 * time.Second
)

// 假鏈上節點使用的地址：熱錢包、USDT 合約、外部寄件者與提幣收款地址。
var (
	_, e2eHotAddr             = trontest.Address(0x01)
	_, e2eRecipient           = trontest.Address(0x02)
	e2eSenderBytes, e2eSender = trontest.Address(0x03)
	e2eUSDTBytes, e2eUSDTAddr = trontest.Address(0xc0)
)

// e2eEnv 旅程的整體環境：payHarness（訂單、綠界、信用卡充值、實名、後台訂單）加上
// 商家路由、註冊登入、提幣與帳務後台、鏈上充值與提幣程序，全部在 payHarness 的同一個暫存資料庫。
type e2eEnv struct {
	*payHarness
	biz       *bizHarness
	extra     http.Handler
	node      *trontest.Node
	tronCfg   *config.Config
	allocator *cryptodeposit_service.DepositAddressAllocator
	realtime  *e2eRealtime
}

type e2eUser struct {
	kycUser
	phone string
}

func newE2EEnv(t *testing.T) *e2eEnv {
	t.Helper()
	var publisher mq.Publisher
	var hub *pkgws.Hub
	if url := os.Getenv(e2eNATSEnv); url != "" {
		publisher, hub = newE2ERealtimeBus(t, url)
	}
	ph := newPayHarnessWith(t, publisher)
	conn := ph.conn
	e := &e2eEnv{payHarness: ph, biz: newBizHarnessOn(t, conn, publisher)}

	e.node = trontest.NewNode()
	t.Cleanup(e.node.Close)
	e.tronCfg = &config.Config{Tron: config.TronConf{
		Network:                 "nile",
		TronGridURL:             e.node.URL,
		HotWalletAddress:        e2eHotAddr,
		HotWalletPrivateKey:     "0101010101010101010101010101010101010101010101010101010101010101",
		USDTContractAddress:     e2eUSDTAddr,
		DepositXPub:             trontest.BIP32V1AccountXPub,
		ScanIntervalSeconds:     1,
		WithdrawIntervalSeconds: 1,
	}}
	allocator, err := cryptodeposit_service.NewDepositAddressAllocator(e.tronCfg, cryptodepositaddressrepo.New(conn))
	if err != nil {
		t.Fatal(err)
	}
	e.allocator = allocator

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	appJWT := handler.Authorize(testAppSecret, unauthorized)
	backendJWT := handler.Authorize(testBackendSecret, unauthorized)

	ph.cfg.App.AccessExpire = 3600
	authSvc := auth_service.New(ph.cfg, userrepo.New(conn), ph.wallets, merchantrepo.New(conn), ph.rdb)
	withdrawRepo := cryptowithdrawrepo.New(conn)
	appWithdraw := handlers.NewCryptoWithdrawHandler(cryptowithdraw_service.New(conn, ph.wallets, withdrawRepo, systemsettingrepo.New(conn), nil), ph.svc)
	backendWithdraw := handlers.NewBackendCryptoWithdrawHandler(cryptowithdraw_service.NewReviewService(conn, ph.wallets, withdrawRepo, nil))
	depositSvc := cryptodeposit_service.New(e.tronCfg, cryptodepositrepo.New(conn), allocator, ph.svc)
	appDeposit := handlers.NewCryptoDepositHandler(depositSvc, ph.svc)
	backendDeposit := handlers.NewBackendDepositHandler(backenddeposit_service.New(cryptodepositrepo.New(conn), fiatdepositrepo.New(conn)), ph.deposits)
	backendLedger := handlers.NewBackendLedgerHandler(backendledger_service.New(ph.wallets))

	rt := router.NewRouter()
	handle := func(method, path string, h http.Handler) {
		t.Helper()
		if err := rt.Handle(method, path, h); err != nil {
			t.Fatal(err)
		}
	}
	handle(http.MethodPost, "/app/auth/register", http.HandlerFunc(handlers.NewRegisterHandler(authSvc).Handle))
	handle(http.MethodPost, "/app/auth/login", http.HandlerFunc(handlers.NewLoginHandler(authSvc).Handle))
	for _, r := range []struct {
		method, path string
		h            http.HandlerFunc
	}{
		{http.MethodGet, "/app/wallets/crypto/deposit-info", appDeposit.GetInfo},
		{http.MethodPost, "/app/wallets/crypto/withdraw", appWithdraw.Create},
		{http.MethodGet, "/app/wallets/crypto/withdrawals", appWithdraw.List},
	} {
		handle(r.method, r.path, appJWT(r.h))
	}
	authz := middleware.NewBackendAuthz(backend_auth_service.New(ph.cfg, backenduserrepo.New(conn), nil))
	for _, r := range wrapBackendRoutes(backendRoutes(nil, nil, nil, nil, nil, nil, backendWithdraw, backendDeposit, backendLedger, nil), authz) {
		if !strings.HasPrefix(r.Path, "/backend/crypto-withdrawals") && !strings.HasSuffix(r.Path, "-deposits") && r.Path != "/backend/ledgers" {
			continue
		}
		handle(r.Method, r.Path, backendJWT(r.Handler))
	}
	e.extra = rt

	if hub != nil {
		e.realtime = newE2ERealtime(t, ph, hub, e.biz.wsTickets)
	}
	return e
}

// serve 對指定路由送出請求並解出 { code, data }。
func e2eServe(t *testing.T, h http.Handler, method, path, token, body string) kycResult {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return kycResult{status: rec.Code, header: rec.Header(), raw: rec.Body.String(), code: out.Code, data: out.Data}
}

func (e *e2eEnv) extraWant(t *testing.T, label string, status int, method, path, token, body string) kycResult {
	t.Helper()
	res := e2eServe(t, e.extra, method, path, token, body)
	if res.status != status {
		t.Fatalf("%s: %s %s got %d (%s), want %d", label, method, path, res.status, res.raw, status)
	}
	return res
}

// ---------------------------------------------------------------------------------------------------------------------
// 資金守恆
// ---------------------------------------------------------------------------------------------------------------------

// assertConserved 整個暫存資料庫的 USDT 資金守恆：
//   - 每個錢包：可用 = 加項流水合計；鎖定 = 鎖定類流水合計（freeze 與 unfreeze 的符號相反）；
//   - 全站：可用 + 鎖定 + 已扣除（提幣、手續費與網路費離開平台的合計）= 入帳類流水合計（充值、信用卡入帳與鎖定、手動入金），
//     且 transfer_in 與 transfer_out 互相抵銷；
//   - 已扣除的合計 = 已確認提幣的申請額合計。
func (e *e2eEnv) assertConserved(t *testing.T, label string) {
	t.Helper()
	if n := e.count(t, `SELECT COUNT(*) FROM wallets w WHERE w.currency = 'USDT' AND (
		w.available_balance <> COALESCE((SELECT SUM(amount) FROM wallet_ledgers l WHERE l.wallet_id = w.id
			AND l.type IN ('deposit', 'crypto_deposit', 'fiat_dep_credit', 'freeze', 'unfreeze', 'transfer_in')), 0)
		OR w.frozen_balance <> COALESCE((SELECT SUM(CASE WHEN l.type IN ('freeze', 'unfreeze') THEN -l.amount ELSE l.amount END)
			FROM wallet_ledgers l WHERE l.wallet_id = w.id
			AND l.type IN ('freeze', 'unfreeze', 'fiat_dep_lock', 'fiat_dep_release', 'transfer_out', 'crypto_withdraw', 'fee_deduct',
				'network_fee_deduct', 'withdraw')), 0)
		OR w.available_balance < 0 OR w.frozen_balance < 0)`); n != 0 {
		t.Fatalf("%s: %d USDT wallets do not match their ledgers", label, n)
	}
	total := e.amount(t, `SELECT SUM(available_balance + frozen_balance)::text FROM wallets WHERE currency = 'USDT'`)
	inflow := e.amount(t, `SELECT SUM(l.amount)::text FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.currency = 'USDT' AND l.type IN ('deposit', 'crypto_deposit', 'fiat_dep_credit', 'fiat_dep_lock', 'fiat_dep_release')`)
	deducted := e.amount(t, `SELECT (-SUM(l.amount))::text FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.currency = 'USDT' AND l.type IN ('crypto_withdraw', 'fee_deduct', 'network_fee_deduct', 'withdraw')`)
	transfers := e.amount(t, `SELECT SUM(l.amount)::text FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.currency = 'USDT' AND l.type IN ('transfer_in', 'transfer_out')`)
	if !transfers.IsZero() {
		t.Fatalf("%s: transfer_in and transfer_out do not cancel out: %s", label, transfers)
	}
	if !total.Add(deducted).Equal(inflow) {
		t.Fatalf("%s: available + frozen %s + deducted %s != ledger inflow %s", label, total, deducted, inflow)
	}
	confirmed := e.amount(t, `SELECT SUM(amount)::text FROM crypto_withdrawals WHERE status = 'confirmed'`)
	if !deducted.Equal(confirmed) {
		t.Fatalf("%s: deducted %s != confirmed withdrawals %s", label, deducted, confirmed)
	}
}

// assertUSDTWallet 檢查使用者的 USDT 可用與鎖定額度。
func (e *e2eEnv) assertUSDTWallet(t *testing.T, label string, id int64, avail, frozen string) {
	t.Helper()
	e.assertUSDT(t, label, kycUser{id: id}, avail, frozen)
}

// ---------------------------------------------------------------------------------------------------------------------
// 即時推播（需要 NATS）
// ---------------------------------------------------------------------------------------------------------------------

// e2eRealtime 在 App、後台與商家後台各連一條 WebSocket，收集 order.status.changed 事件，依「角色/訂單」記錄收到的狀態。
type e2eRealtime struct {
	mu     sync.Mutex
	events map[string]map[string]bool
	server *httptest.Server
	wsURL  string
	ph     *payHarness
}

// newE2ERealtimeBus 連到 NATS、確保 notify.* 有 stream，註冊與正式服務相同的 ws 事件消費者；回傳發布器與 hub。
func newE2ERealtimeBus(t *testing.T, url string) (mq.Publisher, *pkgws.Hub) {
	t.Helper()
	admin, err := nats.Connect(url)
	if err != nil {
		t.Fatalf("connect %s=%s: %v", e2eNATSEnv, url, err)
	}
	js, err := admin.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := js.StreamNameBySubject(pkgws.SubjectNotifyAdmin)
	created := false
	if err != nil {
		stream = fmt.Sprintf("E2E50_NOTIFY_%d", time.Now().UnixNano())
		if _, err := js.AddStream(&nats.StreamConfig{Name: stream, Subjects: []string{"notify.>"}}); err != nil {
			t.Fatalf("add stream: %v", err)
		}
		created = true
	}
	consumerBase := fmt.Sprintf("e2e50-%d", time.Now().UnixNano())

	lc := fxtest.NewLifecycle(t)
	client := mq.NewNats(mq.Config{URL: url, StreamName: stream, ConsumerName: consumerBase}, lc)
	if client == nil {
		t.Fatalf("mq.NewNats returned nil for %s", url)
	}
	t.Cleanup(func() {
		lc.RequireStop()
		for name := range js.ConsumerNames(stream) {
			if strings.HasPrefix(name, consumerBase) {
				_ = js.DeleteConsumer(stream, name)
			}
		}
		if created {
			_ = js.DeleteStream(stream)
		}
		admin.Close()
	})
	hub := pkgws.NewHub()
	notification_service.RegisterWsEventConsumer(notification_service.WsEventDeps{Subscriber: mq.NewConsumer(client), Hub: hub})
	return mq.NewProducer(client), hub
}

func newE2ERealtime(t *testing.T, ph *payHarness, hub *pkgws.Hub, merchantTickets merchant_auth_service.WSTicketService) *e2eRealtime {
	t.Helper()
	backendAuth := backend_auth_service.New(ph.cfg, backenduserrepo.New(ph.conn), nil)
	wsHandler := handlers.NewWSHandler(ph.cfg, hub, backendAuth)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/app", wsHandler.AppWS)
	mux.HandleFunc("/ws/backend", wsHandler.BackendWS)
	mux.HandleFunc("/ws/merchant", handlers.NewMerchantWSHandler(merchantTickets, hub).Connect)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &e2eRealtime{
		events: map[string]map[string]bool{},
		server: server,
		wsURL:  "ws" + strings.TrimPrefix(server.URL, "http"),
		ph:     ph,
	}
}

// listen 以 role 為標籤連上指定路徑（含 query）並持續收集訂單狀態事件；連線掛在 owner（整個旅程的測試）上，旅程結束才關閉。
func (r *e2eRealtime) listen(t, owner *testing.T, role, pathAndQuery string) {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(r.wsURL+pathAndQuery, nil)
	if err != nil {
		t.Fatalf("dial %s as %s: %v (%v)", strings.SplitN(pathAndQuery, "?", 2)[0], role, err, resp)
	}
	owner.Cleanup(func() { _ = conn.Close() })
	go func() {
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg pkgws.Message
			if json.Unmarshal(raw, &msg) != nil || msg.Type != pkgws.EventOrderStatusChanged {
				continue
			}
			var data pkgws.OrderStatusChangedData
			if json.Unmarshal(msg.Data, &data) != nil {
				continue
			}
			r.record(role, data.OrderID, data.Status)
		}
	}()
}

func (r *e2eRealtime) record(role string, orderID int64, status string) {
	key := fmt.Sprintf("%s/%d", role, orderID)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.events[key] == nil {
		r.events[key] = map[string]bool{}
	}
	r.events[key][status] = true
}

func (r *e2eRealtime) has(role string, orderID int64, status string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.events[fmt.Sprintf("%s/%d", role, orderID)][status]
}

// await 等到 role 收到該訂單的所有 statuses，逾時回傳缺少的狀態。
func (r *e2eRealtime) await(role string, orderID int64, statuses ...string) []string {
	deadline := time.Now().Add(e2eWait)
	for {
		var missing []string
		for _, s := range statuses {
			if !r.has(role, orderID, s) {
				missing = append(missing, s)
			}
		}
		if len(missing) == 0 || time.Now().After(deadline) {
			return missing
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ---------------------------------------------------------------------------------------------------------------------
// 旅程用的小工具
// ---------------------------------------------------------------------------------------------------------------------

func e2ePhone() string {
	return fmt.Sprintf("09%08d", (time.Now().UnixNano()/1000+kycSeq.Add(1))%100000000)
}

// register 經由 /app/auth/register 註冊，回傳使用者（含 JWT）。
func (e *e2eEnv) register(t *testing.T) e2eUser {
	t.Helper()
	phone := e2ePhone()
	res := e.extraWant(t, "register", http.StatusOK, http.MethodPost, "/app/auth/register", "",
		fmt.Sprintf(`{"phone":%q,"password":%q,"agreedTerms":true}`, phone, e2ePassword))
	return e.decodeLogin(t, res, phone)
}

func (e *e2eEnv) decodeLogin(t *testing.T, res kycResult, phone string) e2eUser {
	t.Helper()
	var out struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil || out.AccessToken == "" || out.User.ID == 0 {
		t.Fatalf("decode login %s: %v", res.raw, err)
	}
	return e2eUser{kycUser: kycUser{id: out.User.ID, token: out.AccessToken}, phone: phone}
}

// pay 買方以綠界 ATM 付款（付款嘗試以付款服務建立，App 端點已移除）：假綠界回報實付 paid 元，付款通知重送 repeats 次；
// 回傳特店交易編號。
func (e *e2eEnv) pay(t *testing.T, p payParties, orderID, paid int64, repeats int) string {
	t.Helper()
	form := e.startPayment(t, p, orderID, "atm")
	gatewaySeq++
	gatewayTradeNo := fmt.Sprintf("2612093%09d", gatewaySeq)
	e.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: paid, TradeStatus: "1"})
	for i := 0; i < repeats; i++ {
		if body := e.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(form.MerchantTradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
			t.Fatalf("notify #%d = %q", i, body)
		}
	}
	return form.MerchantTradeNo
}

// merchantConfirm 商家端放行訂單。
func (e *e2eEnv) merchantConfirm(t *testing.T, m *activeMerchant, orderID int64, want int) {
	t.Helper()
	e.biz.expectStatus(t, "merchant confirm", want, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", orderID), m.token, nil)
}

func e2eSun(usdt int64) *big.Int { return new(big.Int).Mul(big.NewInt(usdt), big.NewInt(1_000_000)) }

// runUntil 以背景程序執行 run（鏈上充值或提幣程序，間隔 1 秒），直到 cond 成立，再多跑 linger 驗證重複輪詢不會重複入帳。
func e2eRunUntil(t *testing.T, what string, run func(ctx context.Context), cond func() bool, linger time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); run(ctx) }()
	deadline := time.Now().Add(e2eWait)
	for !cond() && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	ok := cond()
	if ok {
		time.Sleep(linger)
	}
	cancel()
	<-done
	if !ok {
		t.Fatalf("%s: condition not met within %s", what, e2eWait)
	}
}

func (e *e2eEnv) setTronTrigger() {
	e.node.SetTRC20Account(e2eHotAddr, trontest.JSON(trontest.TRC20AccountJSON(e2eUSDTAddr, "1000000000")))
	e.node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		spec := trontest.LegitSpec(req, time.Now())
		return trontest.TriggerReply(spec, spec)
	})
}

// ---------------------------------------------------------------------------------------------------------------------
// 旅程
// ---------------------------------------------------------------------------------------------------------------------

func TestE2EJourney(t *testing.T) {
	journey := t
	e := newE2EEnv(t)
	ctx := context.Background()
	cs, finance := e.tokens["cs"], e.tokens["finance"]
	front, back := kycPNG(t), kycJPEG(t)

	var (
		buyer, rejected    e2eUser
		merchant           *activeMerchant
		merchantAsUser     kycUser
		listingID          int64
		fullOrder          int64
		underOrder         int64
		cancelledOrder     int64
		lateOrder          int64
		parties            payParties
		withdrawApprovedID int64
	)
	step := func(name string, fn func(t *testing.T)) {
		t.Helper()
		if !t.Run(name, fn) {
			t.FailNow()
		}
	}

	step("01 註冊與登入", func(t *testing.T) {
		buyer = e.register(t)
		rejected = e.register(t)
		e.extraWant(t, "duplicate phone", http.StatusConflict, http.MethodPost, "/app/auth/register", "",
			fmt.Sprintf(`{"phone":%q,"password":%q,"agreedTerms":true}`, buyer.phone, e2ePassword))
		e.extraWant(t, "terms not agreed", http.StatusBadRequest, http.MethodPost, "/app/auth/register", "",
			fmt.Sprintf(`{"phone":%q,"password":%q,"agreedTerms":false}`, e2ePhone(), e2ePassword))
		e.extraWant(t, "wrong password", http.StatusUnauthorized, http.MethodPost, "/app/auth/login", "",
			fmt.Sprintf(`{"username":%q,"password":"Wrong1234x"}`, buyer.phone))
		login := e.extraWant(t, "login", http.StatusOK, http.MethodPost, "/app/auth/login", "",
			fmt.Sprintf(`{"username":%q,"password":%q}`, buyer.phone, e2ePassword))
		if again := e.decodeLogin(t, login, buyer.phone); again.id != buyer.id {
			t.Fatalf("login uid %d, registered uid %d", again.id, buyer.id)
		}
		// 註冊的 JWT 可直接呼叫 App API；新帳號尚未實名。
		if st := e.status(t, buyer.kycUser); st["status"] != entity.KYCStatusNone {
			t.Fatalf("new account kyc = %v", st)
		}
		e.assertUSDTWallet(t, "new wallet", buyer.id, "0", "0")
		e.assertConserved(t, "after register")
	})

	step("02 商家開通與掛單", func(t *testing.T) {
		merchant = e.biz.newActiveMerchant(t, "1000")
		merchantAsUser = kycUser{id: merchant.appUserID, token: signToken(t, testAppSecret, jwt.MapClaims{"uid": merchant.appUserID})}
		listingID = e.biz.createListing(t, merchant, "100")
		parties = payParties{seller: merchantAsUser, buyer: buyer.kycUser, listingID: listingID}
		if st := e.biz.listingState(t, listingID); st.Status != "active" || !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(100)) {
			t.Fatalf("listing = %+v", st)
		}
		e.assertUSDTWallet(t, "merchant after listing", merchant.appUserID, "900", "100")
		e.assertFrozenAccounted(t, merchantAsUser)
		e.assertConserved(t, "after listing")
		if e.realtime != nil {
			e.realtime.listen(t, journey, "buyer", "/ws/app?token="+buyer.token)
			e.realtime.listen(t, journey, "seller", "/ws/app?token="+merchantAsUser.token)
			e.realtime.listen(t, journey, "backend", "/ws/backend?token="+cs)
			// 商家後台先以商家 token 取得一次性票券，再以票券連線（不把商家 token 放進網址）。
			var ticket merchant_interface.WSTicketResponse
			e.biz.mustDo(t, http.MethodPost, "/merchant/ws-ticket", merchant.token, nil, &ticket)
			e.realtime.listen(t, journey, "merchant", "/ws/merchant?ticket="+ticket.Ticket)
		}
	})

	step("03 實名送審、後台駁回與通過", func(t *testing.T) {
		assertDenied := func(label string, u e2eUser) {
			t.Helper()
			for _, r := range restricted(listingID) {
				res := e.expect(t, label+" "+r.path, http.StatusForbidden, r.method, r.path, u.token, r.body)
				if res.code != kyc_service.CodeVerificationRequired {
					t.Fatalf("%s %s body code = %d", label, r.path, res.code)
				}
			}
			for _, table := range []string{"orders", "fiat_deposits", "crypto_withdrawals"} {
				col := map[string]string{"orders": "buyer_id"}[table]
				if col == "" {
					col = "user_id"
				}
				if n := e.count(t, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, table, col), u.id); n != 0 {
					t.Fatalf("%s: %d rows in %s despite being denied", label, n, table)
				}
			}
			e.assertUSDTWallet(t, label+" wallet", u.id, "0", "0")
		}
		assertDenied("unsubmitted", buyer)
		for _, u := range []e2eUser{buyer, rejected} {
			e.expect(t, "submit kyc", http.StatusOK, http.MethodPost, "/app/kyc", u.token, submitBody("測試實名", "A123456789", front, back))
		}
		assertDenied("pending", buyer)

		e.expect(t, "reject without reason", http.StatusBadRequest, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", rejected.id), cs, `{"reason":" "}`)
		e.expect(t, "reject", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/reject", rejected.id), cs, `{"reason":"照片模糊"}`)
		if st := e.status(t, rejected.kycUser); st["status"] != entity.KYCStatusRejected || st["rejectReason"] != "照片模糊" {
			t.Fatalf("rejected status = %v", st)
		}
		assertDenied("rejected", rejected)

		e.expect(t, "approve", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/kyc/%d/approve", buyer.id), cs, "")
		if st := e.status(t, buyer.kycUser); st["status"] != entity.KYCStatusApproved {
			t.Fatalf("approved status = %v", st)
		}
		e.assertConserved(t, "after kyc")
	})

	step("04 足額訂單：建立即待放行、綠界付款只記異常、重複回調、商家放行", func(t *testing.T) {
		fullOrder = e.createOrderOn(t, parties, listingID, "300")
		e.assertUSDTWallet(t, "merchant with matched order", merchant.appUserID, "900", "100")
		if st := e.biz.listingState(t, listingID); !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(90)) {
			t.Fatalf("remaining after order = %s", st.Remaining)
		}
		tradeNo := e.pay(t, parties, fullOrder, 300, 3)
		if s := e.orderStatus(t, fullOrder); s != "matched" {
			t.Fatalf("status = %s", s)
		}
		if n := e.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'paid'`, fullOrder); n != 0 {
			t.Fatalf("paid transitions after callbacks = %d", n)
		}
		if n := e.anomalyCount(t, tradeNo, "late_payment"); n != 1 {
			t.Fatalf("anomalies for repeated callbacks = %d", n)
		}
		got := e.orderAmounts(t, parties, fullOrder)
		requireField(t, "paidAmount", got.PaidAmount, "")
		requireField(t, "releasableAmount", got.ReleasableAmount, "10")
		e.assertConserved(t, "full order pending release")

		e.merchantConfirm(t, merchant, fullOrder, http.StatusOK)
		e.merchantConfirm(t, merchant, fullOrder, http.StatusBadRequest)
		got = e.orderAmounts(t, parties, fullOrder)
		if got.Status != "completed" {
			t.Fatalf("status = %s", got.Status)
		}
		requireField(t, "releasedAmount", got.ReleasedAmount, "10")
		if n := e.count(t, `SELECT COUNT(*) FROM escrow_records WHERE order_id = $1 AND action = 'release'`, fullOrder); n != 1 {
			t.Fatalf("release records = %d", n)
		}
		e.assertUSDTWallet(t, "buyer after release", buyer.id, "10", "0")
		e.assertUSDTWallet(t, "merchant after release", merchant.appUserID, "900", "90")
		e.assertFrozenAccounted(t, merchantAsUser, buyer.kycUser)
		e.assertConserved(t, "full order released")
	})

	step("05 舊資料的少付 paid 訂單：依實付換算放行、餘額退回掛單", func(t *testing.T) {
		underOrder = e.createOrderOn(t, parties, listingID, "300")
		e.seedLegacyPaid(t, parties, underOrder, 299)
		got := e.orderAmounts(t, parties, underOrder)
		if got.Status != "paid" {
			t.Fatalf("status = %s", got.Status)
		}
		requireField(t, "paidAmount", got.PaidAmount, "299")
		requireField(t, "releasableAmount", got.ReleasableAmount, underReleased.String())
		e.assertConserved(t, "underpaid order paid")

		e.merchantConfirm(t, merchant, underOrder, http.StatusOK)
		got = e.orderAmounts(t, parties, underOrder)
		requireField(t, "releasedAmount", got.ReleasedAmount, underReleased.String())
		if r := e.amount(t, `SELECT (crypto_amount - released_amount)::text FROM orders WHERE id = $1`, underOrder); !r.Equal(underReturned) {
			t.Fatalf("returned = %s", r)
		}
		wantRemaining := decimal.NewFromInt(80).Add(underReturned)
		if st := e.biz.listingState(t, listingID); st.Status != "active" || !decimal.RequireFromString(st.Remaining).Equal(wantRemaining) {
			t.Fatalf("listing after partial release = %+v, want remaining %s", st, wantRemaining)
		}
		e.assertUSDTWallet(t, "buyer after partial release", buyer.id, decimal.NewFromInt(10).Add(underReleased).String(), "0")
		e.assertUSDTWallet(t, "merchant after partial release", merchant.appUserID, "900", wantRemaining.String())
		e.assertFrozenAccounted(t, merchantAsUser, buyer.kycUser)
		e.assertConserved(t, "underpaid order released")
	})

	step("06 買方取消", func(t *testing.T) {
		before := e.biz.listingState(t, listingID).Remaining
		cancelledOrder = e.createOrderOn(t, parties, listingID, "300")
		e.assertConserved(t, "order matched")
		e.want(t, "cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", cancelledOrder), buyer.token, `{"reason":"不想買了"}`)
		if s := e.orderStatus(t, cancelledOrder); s != "cancelled" {
			t.Fatalf("status = %s", s)
		}
		if after := e.biz.listingState(t, listingID).Remaining; !decimal.RequireFromString(after).Equal(decimal.RequireFromString(before)) {
			t.Fatalf("remaining after cancel = %s, want %s", after, before)
		}
		e.assertFrozenAccounted(t, merchantAsUser)
		e.assertConserved(t, "order cancelled")
	})

	step("07 付款期限已過仍待放行，取消後付款記異常", func(t *testing.T) {
		before := e.biz.listingState(t, listingID).Remaining
		orderID := e.createOrderOn(t, parties, listingID, "300")
		lateOrder = orderID
		form := e.startPayment(t, parties, orderID, "atm")
		if _, err := e.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, orderID); err != nil {
			t.Fatal(err)
		}
		// 付款期限已無作用：訂單仍為 matched。
		if s := e.orderStatus(t, orderID); s != "matched" {
			t.Fatalf("status after payment deadline = %s", s)
		}
		e.want(t, "cancel", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), parties.buyer.token, `{"reason":"x"}`)
		if after := e.biz.listingState(t, listingID).Remaining; !decimal.RequireFromString(after).Equal(decimal.RequireFromString(before)) {
			t.Fatalf("remaining after cancel = %s, want %s", after, before)
		}
		e.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612093999999999", TradeAmt: 300, TradeStatus: "1"})
		for i := 0; i < 2; i++ {
			e.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(form.MerchantTradeNo, "2612093999999999", 300), true)
		}
		if s := e.orderStatus(t, orderID); s != "cancelled" {
			t.Fatalf("late payment changed status to %s", s)
		}
		if n := e.anomalyCount(t, form.MerchantTradeNo, "late_payment"); n != 1 {
			t.Fatalf("late payment anomalies = %d", n)
		}
		e.assertFrozenAccounted(t, merchantAsUser)
		e.assertConserved(t, "order cancelled before payment")
	})

	step("08 放行逾時：總覽、催辦與放行", func(t *testing.T) {
		orderID := e.createOrderOn(t, parties, listingID, "300")
		if res := e.remind(t, "cs", orderID); res.status != http.StatusConflict {
			t.Fatalf("remind before deadline = %d", res.status)
		}
		if _, err := e.db.Exec(ctx, `UPDATE orders SET release_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, orderID); err != nil {
			t.Fatal(err)
		}
		if overdue := e.backendList(t, "tab=overdue"); !listed(overdue.List, orderID) {
			t.Fatalf("overdue tab = %+v", overdue)
		}
		if n := e.overdueCount(t); n != 1 {
			t.Fatalf("dashboard overdue count = %d", n)
		}
		if res := e.remind(t, "finance", orderID); res.status != http.StatusForbidden {
			t.Fatalf("finance remind = %d", res.status)
		}
		if res := e.remind(t, "cs", orderID); res.status != http.StatusOK {
			t.Fatalf("remind = %d (%s)", res.status, res.raw)
		}
		if res := e.remind(t, "cs", orderID); res.status != http.StatusConflict {
			t.Fatalf("remind in cooldown = %d", res.status)
		}
		if n := e.count(t, `SELECT COUNT(*) FROM order_reminders WHERE order_id = $1`, orderID); n != 1 {
			t.Fatalf("reminders = %d", n)
		}
		e.assertConserved(t, "order overdue")
		e.merchantConfirm(t, merchant, orderID, http.StatusOK)
		if s := e.orderStatus(t, orderID); s != "completed" {
			t.Fatalf("status = %s", s)
		}
		if n := e.overdueCount(t); n != 0 {
			t.Fatalf("overdue count after release = %d", n)
		}
		e.assertFrozenAccounted(t, merchantAsUser, buyer.kycUser)
		e.assertConserved(t, "overdue order released")
	})

	step("09 信用卡充值：建單鎖定、回調轉可用、重複回調", func(t *testing.T) {
		availBefore, frozenBefore := e.usdt(t, buyer.kycUser)
		d := e.createDeposit(t, buyer.kycUser, "1000")
		if d.Status != "pending" || d.ExpectedUSDT != depositLocked {
			t.Fatalf("deposit = %+v", d)
		}
		e.assertUSDTWallet(t, "locked", buyer.id, availBefore.String(), frozenBefore.Add(decimal.RequireFromString(depositLocked)).String())
		e.assertLedgers(t, "after create", d.MerchantTradeNo, 1, 0, 0)
		e.assertFrozenAccounted(t, buyer.kycUser)
		e.assertConserved(t, "deposit locked")

		e.setPaid(d.MerchantTradeNo, "2612093000000001", 1000, "Credit_CreditCard")
		for i := 0; i < 3; i++ {
			if body := e.notifyDeposit(t, creditNotify(d.MerchantTradeNo, "2612093000000001", 1000)); body != "1|OK" {
				t.Fatalf("notify #%d = %q", i, body)
			}
		}
		if s := e.depositStatus(t, d.MerchantTradeNo); s != "paid" {
			t.Fatalf("deposit status = %s", s)
		}
		e.assertUSDTWallet(t, "credited", buyer.id, availBefore.Add(decimal.RequireFromString(depositLocked)).String(), frozenBefore.String())
		e.assertLedgers(t, "after callbacks", d.MerchantTradeNo, 1, 1, 1)
		e.assertFrozenAccounted(t, buyer.kycUser)
		e.assertConserved(t, "deposit credited")
	})

	step("10 鏈上充值：專屬地址、假 Tron 節點、入帳可追溯", func(t *testing.T) {
		e.extraWant(t, "unverified deposit-info", http.StatusForbidden, http.MethodGet, "/app/wallets/crypto/deposit-info", rejected.token, "")
		res := e.extraWant(t, "deposit-info", http.StatusOK, http.MethodGet, "/app/wallets/crypto/deposit-info", buyer.token, "")
		info := decodeDepositInfo(t, res)
		if info.Address == "" || info.MemoRequired {
			t.Fatalf("deposit info = %+v", info)
		}
		raw, err := tron.ParseAddress(info.Address)
		if err != nil {
			t.Fatal(err)
		}
		txID := trontest.TxID("e2e50/deposit-200")
		e.node.SetTxInfo(txID, trontest.JSON(trontest.SuccessInfoJSON(txID, trontest.TransferLog(e2eUSDTBytes, e2eSenderBytes, raw, e2eSun(200)))))
		base := time.Now().Add(time.Minute).UnixMilli()
		e.node.SetAddressTransferPages(info.Address, []tron.TRC20Transfer{{
			TransactionID: txID, From: e2eSender, To: info.Address, Type: "Transfer", Value: "0", BlockTimestamp: base + 1000,
		}})
		availBefore, _ := e.usdt(t, buyer.kycUser)

		runner := cryptodeposit_service.NewTronScannerRunner(e.conn, nil, cryptodepositrepo.New(e.conn), cryptodepositaddressrepo.New(e.conn),
			e.wallets, userrepo.New(e.conn), e.allocator, e.tronCfg, nil)
		e2eRunUntil(t, "crypto deposit credited", runner.Run, func() bool {
			return e.count(t, `SELECT COUNT(*) FROM crypto_deposits WHERE tx_hash = $1 AND status = 'confirmed'`, txID) == 1
		}, 2500*time.Millisecond)

		e.assertUSDTWallet(t, "after chain deposit", buyer.id, availBefore.Add(decimal.NewFromInt(200)).String(), "0")
		var trace struct {
			OrderNo   string `db:"order_no"`
			Address   string `db:"deposit_address"`
			LedgerRef string `db:"ref_order_no"`
			LedgerTx  string `db:"ledger_tx"`
			Amount    string `db:"amount"`
		}
		if err := e.conn.QueryRowCtx(ctx, &trace, `SELECT d.order_no, d.deposit_address, l.ref_order_no, l.tx_hash AS ledger_tx, l.amount::text AS amount
			FROM crypto_deposits d JOIN wallet_ledgers l ON l.ref_order_no = d.order_no AND l.type = 'crypto_deposit'
			WHERE d.tx_hash = $1 AND d.user_id = $2`, txID, buyer.id); err != nil {
			t.Fatalf("ledger of the deposit is not traceable to its chain transaction: %v", err)
		}
		if trace.LedgerTx != txID || trace.Address != info.Address || !decimal.RequireFromString(trace.Amount).Equal(decimal.NewFromInt(200)) {
			t.Fatalf("trace = %+v", trace)
		}
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE tx_hash = $1`, txID); n != 1 {
			t.Fatalf("ledgers for the chain transaction after repeated scans = %d", n)
		}
		list := e2eServe(t, e.extra, http.MethodGet, "/backend/crypto-deposits", finance, "")
		if list.status != http.StatusOK || !strings.Contains(list.raw, txID) {
			t.Fatalf("backend crypto deposits = %d %s", list.status, list.raw)
		}
		e.assertConserved(t, "chain deposit credited")
	})

	step("11 提幣：審核通過與駁回、廣播、鏈上確認、失敗與逾時、帳本可追溯（手續費 1、網路費 0.5）", func(t *testing.T) {
		e.exec(t, `UPDATE system_settings SET withdraw_fee = 1, withdraw_network_fee = 0.5, withdraw_auto_approve_threshold = 100 WHERE id = 1`)
		e.extraWant(t, "unverified withdraw", http.StatusForbidden, http.MethodPost, "/app/wallets/crypto/withdraw", rejected.token, withdrawBody("120"))

		availBefore, _ := e.usdt(t, buyer.kycUser)
		create := func(amount string) int64 {
			t.Helper()
			e.extraWant(t, "withdraw "+amount, http.StatusOK, http.MethodPost, "/app/wallets/crypto/withdraw", buyer.token,
				fmt.Sprintf(`{"toAddress":%q,"amount":%q,"expectedNetworkFee":"0.5"}`, e2eRecipient, amount))
			return int64(e.count(t, `SELECT id FROM crypto_withdrawals WHERE user_id = $1 AND amount = $2`, buyer.id, amount))
		}
		withdrawApprovedID = create("120")
		rejectedID := create("110")
		for _, id := range []int64{withdrawApprovedID, rejectedID} {
			if s := e.withdrawalStatus(t, id); s != entity.CryptoWithdrawStatusPendingReview {
				t.Fatalf("withdrawal %d status = %s, want pending_review", id, s)
			}
		}
		e.assertUSDTWallet(t, "frozen by withdrawals", buyer.id, availBefore.Sub(decimal.NewFromInt(230)).String(), "230")
		e.assertFrozenAccounted(t, buyer.kycUser)
		e.assertConserved(t, "withdrawals pending review")

		approve := fmt.Sprintf("/backend/crypto-withdrawals/%d/approve", withdrawApprovedID)
		e.extraWant(t, "cs cannot approve", http.StatusForbidden, http.MethodPost, approve, cs, "")
		e.extraWant(t, "finance approve", http.StatusOK, http.MethodPost, approve, finance, "")
		e.extraWant(t, "reject", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/crypto-withdrawals/%d/reject", rejectedID), finance, `{"reason":"收款地址有誤"}`)
		if s := e.withdrawalStatus(t, rejectedID); s != entity.CryptoWithdrawStatusRejected {
			t.Fatalf("rejected withdrawal status = %s", s)
		}
		e.assertUSDTWallet(t, "after reject", buyer.id, availBefore.Sub(decimal.NewFromInt(120)).String(), "120")
		e.assertConserved(t, "withdrawal rejected")

		e.setTronTrigger()
		runner := cryptowithdraw_service.NewTronWithdrawRunner(e.conn, nil, cryptowithdrawrepo.New(e.conn), e.wallets, e.tronCfg, nil)
		ctxRun, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); runner.Run(ctxRun) }()
		defer func() { cancel(); <-done }()

		var txHash string
		waitFor(t, "withdrawal broadcast", func() bool {
			var row struct {
				Status string  `db:"status"`
				TxHash *string `db:"tx_hash"`
			}
			if err := e.conn.QueryRowCtx(ctx, &row, `SELECT status, tx_hash FROM crypto_withdrawals WHERE id = $1`, withdrawApprovedID); err != nil {
				t.Fatal(err)
			}
			if row.Status != entity.CryptoWithdrawStatusSending || row.TxHash == nil {
				return false
			}
			txHash = *row.TxHash
			return true
		})
		if n := e.node.CallCount(trontest.PathBroadcast); n != 1 {
			t.Fatalf("broadcasts = %d", n)
		}
		e.assertConserved(t, "withdrawal broadcast")
		e.node.SetTxInfo(txHash, trontest.JSON(trontest.SuccessInfoJSON(txHash)))
		waitFor(t, "withdrawal confirmed", func() bool { return e.withdrawalStatus(t, withdrawApprovedID) == entity.CryptoWithdrawStatusConfirmed })
		time.Sleep(2500 * time.Millisecond)
		cancel()
		<-done

		e.assertUSDTWallet(t, "after confirmed withdrawal", buyer.id, availBefore.Sub(decimal.NewFromInt(120)).String(), "0")
		var orderNo string
		if err := e.conn.QueryRowCtx(ctx, &orderNo, `SELECT order_no FROM crypto_withdrawals WHERE id = $1`, withdrawApprovedID); err != nil {
			t.Fatal(err)
		}
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND tx_hash = $2
			AND type IN ('crypto_withdraw', 'fee_deduct', 'network_fee_deduct')`, orderNo, txHash); n != 3 {
			t.Fatalf("ledgers carrying the chain tx hash = %d, want 3 (transfer, fee and network fee)", n)
		}
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND type = 'crypto_withdraw' AND amount = -118.5`, orderNo); n != 1 {
			t.Fatal("chain transfer ledger must be amount - fee - network fee")
		}
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND type = 'network_fee_deduct' AND amount = -0.5`, orderNo); n != 1 {
			t.Fatal("network fee ledger must be -0.5")
		}
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND type = 'unfreeze'`, orderNo); n != 0 {
			t.Fatalf("confirmed withdrawal unfroze %d times", n)
		}
		list := e2eServe(t, e.extra, http.MethodGet, "/backend/crypto-withdrawals?tab=processed", finance, "")
		if list.status != http.StatusOK || !strings.Contains(list.raw, txHash) || !strings.Contains(list.raw, orderNo) {
			t.Fatalf("backend withdrawal list = %d %s", list.status, list.raw)
		}
		ledgers := e2eServe(t, e.extra, http.MethodGet, "/backend/ledgers?type=crypto_withdraw&ref="+orderNo, finance, "")
		if ledgers.status != http.StatusOK || !strings.Contains(ledgers.raw, orderNo) {
			t.Fatalf("backend ledgers = %d %s", ledgers.status, ledgers.raw)
		}
		networkFeeLedgers := e2eServe(t, e.extra, http.MethodGet, "/backend/ledgers?type=network_fee_deduct&ref="+orderNo, finance, "")
		if networkFeeLedgers.status != http.StatusOK || !strings.Contains(networkFeeLedgers.raw, orderNo) ||
			!strings.Contains(networkFeeLedgers.raw, `"balanceKind":"locked"`) {
			t.Fatalf("backend network fee ledgers = %d %s", networkFeeLedgers.status, networkFeeLedgers.raw)
		}
		e.assertFrozenAccounted(t, buyer.kycUser, merchantAsUser)
		e.assertConserved(t, "withdrawal confirmed")

		// 失敗與逾時：鏈上 REVERT 與交易過期未上鏈都全額退回，不寫手續費與網路費流水。
		availBeforeRefunds, _ := e.usdt(t, buyer.kycUser)
		failedID, expiredID := create("15"), create("12")
		e.assertConserved(t, "withdrawals to fail and expire created")
		ctxRefund, cancelRefund := context.WithCancel(ctx)
		refundDone := make(chan struct{})
		go func() { defer close(refundDone); runner.Run(ctxRefund) }()
		defer func() { cancelRefund(); <-refundDone }()
		sentHash := func(id int64) string {
			var row struct {
				Status string  `db:"status"`
				TxHash *string `db:"tx_hash"`
			}
			if err := e.conn.QueryRowCtx(ctx, &row, `SELECT status, tx_hash FROM crypto_withdrawals WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
			if row.Status != entity.CryptoWithdrawStatusSending || row.TxHash == nil {
				return ""
			}
			return *row.TxHash
		}
		waitFor(t, "refund withdrawals broadcast", func() bool { return sentHash(failedID) != "" && sentHash(expiredID) != "" })
		e.assertConserved(t, "refund withdrawals broadcast")
		failedHash := sentHash(failedID)
		e.node.SetTxInfo(failedHash, trontest.JSON(trontest.FailedInfoJSON(failedHash, "REVERT")))
		waitFor(t, "withdrawal failed", func() bool { return e.withdrawalStatus(t, failedID) == entity.CryptoWithdrawStatusFailed })
		e.assertConserved(t, "withdrawal failed on chain")
		e.exec(t, `UPDATE crypto_withdrawals SET tx_expiration = NOW() - INTERVAL '10 minutes' WHERE id = $1`, expiredID)
		e.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now())))
		waitFor(t, "withdrawal expired", func() bool { return e.withdrawalStatus(t, expiredID) == entity.CryptoWithdrawStatusFailed })
		cancelRefund()
		<-refundDone

		e.assertUSDTWallet(t, "after refunds", buyer.id, availBeforeRefunds.String(), "0")
		if n := e.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN crypto_withdrawals c ON c.order_no = l.ref_order_no
			WHERE c.id IN ($1, $2) AND l.type IN ('crypto_withdraw', 'fee_deduct', 'network_fee_deduct')`, failedID, expiredID); n != 0 {
			t.Fatalf("refunded withdrawals wrote %d deduction ledgers", n)
		}
		e.assertFrozenAccounted(t, buyer.kycUser, merchantAsUser)
		e.assertConserved(t, "withdrawal expired")
	})

	step("12 即時推播：訂單狀態變更送達 /ws/app、/ws/backend 與 /ws/merchant", func(t *testing.T) {
		if e.realtime == nil {
			t.Skipf("%s not set; skipping realtime notification check", e2eNATSEnv)
		}
		for _, c := range []struct {
			orderID  int64
			statuses []string
		}{
			{fullOrder, []string{"matched", "completed"}},
			{underOrder, []string{"matched", "completed"}},
			{cancelledOrder, []string{"matched", "cancelled"}},
			{lateOrder, []string{"matched", "cancelled"}},
		} {
			for _, role := range []string{"buyer", "seller", "backend", "merchant"} {
				if missing := e.realtime.await(role, c.orderID, c.statuses...); len(missing) != 0 {
					t.Fatalf("%s did not receive %v for order %d", role, missing, c.orderID)
				}
			}
		}
	})

	e.assertConserved(t, "end of journey")
}

func (e *e2eEnv) withdrawalStatus(t *testing.T, id int64) string {
	t.Helper()
	var s string
	if err := e.conn.QueryRowCtx(context.Background(), &s, `SELECT status FROM crypto_withdrawals WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *e2eEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.db.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(e2eWait)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s: not reached within %s", what, e2eWait)
}
