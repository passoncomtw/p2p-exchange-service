package server

// 商家後台即時通知（issue #79）的整合測試：以正式的 /merchant/* 路由表、商家授權中介層、票券服務與 /ws/merchant
// 接真實 PostgreSQL 與 Redis，從 HTTP / WebSocket 層驗證票券、連線條件、連線期間的撤銷與事件隔離。
//
// 環境變數 TEST_DATABASE_DSN、TEST_REDIS_ADDR 指向拋棄式環境；任一未設定時略過（商家功能停用的情境不需要）。
// 事件以記憶體內的匯流排傳遞（訂閱與正式服務相同的 notify.* 消費者）；經 NATS 的多副本傳遞見 pkg/mq 與端對端旅程。

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	notification_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/notification"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	wsRedisEnv = "TEST_REDIS_ADDR"
	// wsTestPingPeriod 測試中縮短的 ping 與重查週期（正式為 50 秒）。
	wsTestPingPeriod = 100 * time.Millisecond
	wsWait           = 3 * time.Second
	// wsTicketKeyPrefix 與票券服務相同的 Redis 鍵前綴；測試直接檢查儲存格式（只存雜湊）。
	wsTicketKeyPrefix = "merchant:ws_ticket:"
)

// memoryBus 記憶體內的訊息匯流排：同時作為發布器與訂閱器，發布時同步呼叫 subject 相符的一般訂閱 handler。
type memoryBus struct {
	mu   sync.Mutex
	subs map[string]mq.MsgHandler
}

func newMemoryBus() *memoryBus { return &memoryBus{subs: map[string]mq.MsgHandler{}} }

func (b *memoryBus) Subscribe(string, mq.MsgHandler) error { return nil }

func (b *memoryBus) SubscribeBroadcast(subject string, handler mq.MsgHandler) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[subject] = handler
	return nil
}

func (b *memoryBus) Publish(ctx context.Context, subject string, data []byte) error {
	b.mu.Lock()
	handlers := make([]mq.MsgHandler, 0, len(b.subs))
	for pattern, h := range b.subs {
		if subjectMatches(pattern, subject) {
			handlers = append(handlers, h)
		}
	}
	b.mu.Unlock()
	for _, h := range handlers {
		_ = h(ctx, data)
	}
	return nil
}

func (b *memoryBus) PublishAsync(subject string, data []byte) {
	_ = b.Publish(context.Background(), subject, data)
}

// subjectMatches NATS 單層萬用字元（*）比對。
func subjectMatches(pattern, subject string) bool {
	p, s := strings.Split(pattern, "."), strings.Split(subject, ".")
	if len(p) != len(s) {
		return false
	}
	for i := range p {
		if p[i] != "*" && p[i] != s[i] {
			return false
		}
	}
	return true
}

type wsEnv struct {
	*bizHarness
	server *httptest.Server
	wsURL  string
	redis  *redis.Client
}

// newMerchantWSEnv 組出商家路由（含 /ws/merchant）並以 httptest 伺服器提供；事件經記憶體匯流排送達 hub。
func newMerchantWSEnv(t *testing.T) *wsEnv {
	t.Helper()
	dsn := os.Getenv(bizDSNEnv)
	addr := os.Getenv(wsRedisEnv)
	if dsn == "" || addr == "" {
		t.Skipf("%s or %s not set; skipping merchant WebSocket integration test", bizDSNEnv, wsRedisEnv)
	}
	logx.Disable()
	bus := newMemoryBus()
	h := newBizHarnessOn(t, postgresql.NewConn(dsn), bus)
	h.wsHandler.SetPingPeriod(wsTestPingPeriod)
	notification_service.RegisterWsEventConsumer(notification_service.WsEventDeps{Subscriber: bus, Hub: h.hub})

	server := httptest.NewServer(h.router)
	t.Cleanup(server.Close)
	redisClient := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = redisClient.Close() })
	return &wsEnv{bizHarness: h, server: server, wsURL: "ws" + strings.TrimPrefix(server.URL, "http"), redis: redisClient}
}

func (e *wsEnv) ticket(t *testing.T, token string) string {
	t.Helper()
	var out merchant_interface.WSTicketResponse
	e.mustDo(t, http.MethodPost, "/merchant/ws-ticket", token, nil, &out)
	if out.Ticket == "" || out.ExpiresIn != 30 {
		t.Fatalf("ticket response = %+v", out)
	}
	return out.Ticket
}

// wsClient 已連線的商家後台；持續讀取訊息直到連線關閉。
type wsClient struct {
	conn     *websocket.Conn
	messages chan pkgws.Message
	closed   chan error
}

// dial 以票券連線；失敗時回傳握手的 HTTP 狀態碼。
func (e *wsEnv) dial(t *testing.T, query string) (*wsClient, int) {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(e.wsURL+"/ws/merchant"+query, nil)
	if err != nil {
		if resp == nil {
			t.Fatalf("dial: %v", err)
		}
		return nil, resp.StatusCode
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := &wsClient{conn: conn, messages: make(chan pkgws.Message, 32), closed: make(chan error, 1)}
	go func() {
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				c.closed <- err
				return
			}
			var msg pkgws.Message
			if json.Unmarshal(raw, &msg) == nil {
				c.messages <- msg
			}
		}
	}()
	return c, http.StatusSwitchingProtocols
}

func (e *wsEnv) connect(t *testing.T, token string) *wsClient {
	t.Helper()
	c, status := e.dial(t, "?ticket="+e.ticket(t, token))
	if c == nil {
		t.Fatalf("connect: got %d", status)
	}
	return c
}

func (e *wsEnv) expectRejected(t *testing.T, label, query string, want int) {
	t.Helper()
	if c, status := e.dial(t, query); c != nil || status != want {
		t.Fatalf("%s: got %d, want %d", label, status, want)
	}
}

// expectPolicyClose 等待伺服器以 1008 關閉連線。
func (c *wsClient) expectPolicyClose(t *testing.T, label string) {
	t.Helper()
	select {
	case err := <-c.closed:
		var closeErr *websocket.CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != websocket.ClosePolicyViolation {
			t.Fatalf("%s: expected 1008 close, got %v", label, err)
		}
	case <-time.After(wsWait):
		t.Fatalf("%s: connection was not closed", label)
	}
}

// expectOpen 確認連線在數個重查週期內仍保持開啟。
func (c *wsClient) expectOpen(t *testing.T, label string) {
	t.Helper()
	select {
	case err := <-c.closed:
		t.Fatalf("%s: connection closed unexpectedly: %v", label, err)
	case <-time.After(5 * wsTestPingPeriod):
	}
}

// awaitStatuses 收集指定訂單在等待時間內收到的狀態，直到收齊 want。
func (c *wsClient) awaitStatuses(t *testing.T, orderID int64, want ...string) {
	t.Helper()
	got := map[string]bool{}
	deadline := time.After(wsWait)
	for {
		missing := 0
		for _, s := range want {
			if !got[s] {
				missing++
			}
		}
		if missing == 0 {
			return
		}
		select {
		case msg := <-c.messages:
			var data pkgws.OrderStatusChangedData
			if msg.Type == pkgws.EventOrderStatusChanged && json.Unmarshal(msg.Data, &data) == nil && data.OrderID == orderID {
				got[data.Status] = true
			}
		case <-deadline:
			t.Fatalf("order %d: received %v, want %v", orderID, got, want)
		}
	}
}

func (c *wsClient) expectNoMessage(t *testing.T, label string) {
	t.Helper()
	select {
	case msg := <-c.messages:
		t.Fatalf("%s: unexpected message %s %s", label, msg.Type, msg.Data)
	case <-time.After(300 * time.Millisecond):
	}
}

func randomTicket(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func ticketKey(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return wsTicketKeyPrefix + hex.EncodeToString(sum[:])
}

// TestMerchantWSTicketRejections 票券只能使用一次；重用、過期、偽造、格式錯誤或缺少一律 401；
// Redis 只存票券雜湊且 TTL 不超過 30 秒；商家 token 已過期時兌換失敗；Redis 不可用時 503。
func TestMerchantWSTicketRejections(t *testing.T) {
	e := newMerchantWSEnv(t)
	ctx := context.Background()
	m := e.newActiveMerchantWithoutPaymentMethod(t)

	ticket := e.ticket(t, m.token)
	ttl, err := e.redis.TTL(ctx, ticketKey(ticket)).Result()
	if err != nil || ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("ticket ttl = %v (%v)", ttl, err)
	}
	if n, err := e.redis.Exists(ctx, ticket, wsTicketKeyPrefix+ticket).Result(); err != nil || n != 0 {
		t.Fatalf("raw ticket must not be stored as a key: exists=%d err=%v", n, err)
	}
	if c, status := e.dial(t, "?ticket="+ticket); c == nil {
		t.Fatalf("first use: got %d", status)
	}
	e.expectRejected(t, "reused ticket", "?ticket="+ticket, http.StatusUnauthorized)
	e.expectRejected(t, "forged ticket", "?ticket="+randomTicket(t), http.StatusUnauthorized)
	e.expectRejected(t, "malformed ticket", "?ticket=abc", http.StatusUnauthorized)
	e.expectRejected(t, "missing ticket", "", http.StatusUnauthorized)
	e.expectRejected(t, "merchant token as ticket", "?ticket="+m.token, http.StatusUnauthorized)

	expired := e.ticket(t, m.token)
	if err := e.redis.PExpire(ctx, ticketKey(expired), time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	e.expectRejected(t, "expired ticket", "?ticket="+expired, http.StatusUnauthorized)

	broken := merchant_auth_service.NewWSTicketService(e.settings, e.merchants,
		rdb.NewFromConfig(rdb.Config{Addr: fmt.Sprintf("127.0.0.1:%d", freePort(t))}))
	session, err := e.auth.ParseToken(m.token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := broken.Issue(ctx, session, m.token); !errors.Is(err, merchant_auth_service.ErrWSUnavailable) {
		t.Fatalf("issue with redis down: %v", err)
	}

	// 商家 token 依服務時鐘已過期：票券在 Redis 中仍有效，但兌換時拒絕。
	late := e.ticket(t, m.token)
	e.clock.now.Add(e.settings.AccessExpire + 60)
	e.expectRejected(t, "merchant token expired", "?ticket="+late, http.StatusUnauthorized)
}

// TestMerchantWSRejectsIneligibleMerchant 待啟用商家不能取票券（403、code 40302）；
// 已取得的票券在兌換時以 DB 現況驗證：停權、轉為待啟用、token_version 不符一律 401。
func TestMerchantWSRejectsIneligibleMerchant(t *testing.T) {
	e := newMerchantWSEnv(t)
	ctx := context.Background()

	created, err := e.admin.Create(ctx, e.superID, backend_interface.CreateMerchantRequest{
		Name: bizUnique("待啟用商行"), LegalEntity: "測試有限公司", TaxID: "00000000",
		ContactName: "王小明", ContactPhone: "0912345678", LoginEmail: bizUnique("pending") + "@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	var pending merchant_interface.TokenResponse
	e.mustDo(t, http.MethodPost, "/merchant/auth/login", "",
		merchant_interface.LoginRequest{Email: created.LoginEmail, Password: created.TemporaryPassword}, &pending)
	resp := e.expectStatus(t, "pending merchant ticket", http.StatusForbidden, http.MethodPost, "/merchant/ws-ticket", pending.Token, nil)
	if resp.Code != middleware.CodeMerchantSetupRequired {
		t.Fatalf("pending merchant code = %d", resp.Code)
	}
	e.expectStatus(t, "ticket without token", http.StatusUnauthorized, http.MethodPost, "/merchant/ws-ticket", "", nil)

	for label, update := range map[string]string{
		"suspended":              `UPDATE merchants SET status = 'suspended', status_before_suspend = 'active' WHERE id = $1`,
		"pending":                `UPDATE merchants SET status = 'pending' WHERE id = $1`,
		"token version mismatch": `UPDATE merchants SET token_version = token_version + 1 WHERE id = $1`,
	} {
		m := e.newActiveMerchantWithoutPaymentMethod(t)
		ticket := e.ticket(t, m.token)
		if _, err := e.conn.ExecCtx(ctx, update, m.id); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		e.expectRejected(t, label, "?ticket="+ticket, http.StatusUnauthorized)
	}
}

// TestMerchantWSClosesWhenSessionRevoked 連線期間停權、重設密碼、重設二次驗證或商家 token 到期，
// 在下一個重查週期以 1008 關閉。
func TestMerchantWSClosesWhenSessionRevoked(t *testing.T) {
	cases := map[string]func(e *wsEnv, m *activeMerchant) error{
		"suspend": func(e *wsEnv, m *activeMerchant) error {
			return e.admin.Suspend(context.Background(), e.superID, m.id)
		},
		"reset password": func(e *wsEnv, m *activeMerchant) error {
			_, err := e.admin.ResetPassword(context.Background(), e.superID, m.id)
			return err
		},
		"reset totp": func(e *wsEnv, m *activeMerchant) error {
			return e.admin.ResetTOTP(context.Background(), e.superID, m.id)
		},
		"token expired": func(e *wsEnv, _ *activeMerchant) error {
			e.clock.now.Add(e.settings.AccessExpire + 60)
			return nil
		},
	}
	for name, revoke := range cases {
		t.Run(name, func(t *testing.T) {
			e := newMerchantWSEnv(t)
			m := e.newActiveMerchantWithoutPaymentMethod(t)
			c := e.connect(t, m.token)
			c.expectOpen(t, "before "+name)
			if err := revoke(e, m); err != nil {
				t.Fatal(err)
			}
			c.expectPolicyClose(t, name)
		})
	}
}

// TestMerchantWSDisabled 商家設定停用時，連線與取票券都回 503。
func TestMerchantWSDisabled(t *testing.T) {
	disabled := config.MerchantSettings{}
	tickets := merchant_auth_service.NewWSTicketService(disabled, nil, nil)
	wsHandler := handlers.NewMerchantWSHandler(tickets, pkgws.NewHub())

	rec := httptest.NewRecorder()
	wsHandler.Connect(rec, httptest.NewRequest(http.MethodGet, "/ws/merchant?ticket="+randomTicket(t), nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /ws/merchant: got %d, want 503", rec.Code)
	}

	authz := middleware.NewMerchantAuthz(merchant_auth_service.New(disabled, nil))
	for _, r := range wrapMerchantRoutes(merchantRoutes(nil, nil, wsHandler), disabled, authz) {
		if r.Path != "/merchant/ws-ticket" {
			continue
		}
		rec := httptest.NewRecorder()
		r.Handler(rec, httptest.NewRequest(r.Method, r.Path, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("POST /merchant/ws-ticket: got %d, want 503", rec.Code)
		}
		return
	}
	t.Fatal("POST /merchant/ws-ticket is not registered")
}

// TestMerchantWSEventIsolation 建單、付款、放行、取消、逾時的事件只送到該訂單賣方商家的連線；
// 另一商家即使 merchants.id 等於賣方商家的 app_users.id 也收不到（連線以 DB 的 app_users.id 登記）。
func TestMerchantWSEventIsolation(t *testing.T) {
	e := newMerchantWSEnv(t)
	ctx := context.Background()

	seller := e.newActiveMerchant(t, "1000")
	listingID := e.createListing(t, seller, "100")
	other := e.merchantWithID(t, seller.appUserID)
	if other.id != seller.appUserID || other.appUserID == seller.appUserID {
		t.Fatalf("fixture: other merchant id=%d app_user_id=%d, seller app_user_id=%d", other.id, other.appUserID, seller.appUserID)
	}

	sellerConn := e.connect(t, seller.token)
	otherConn := e.connect(t, other.token)

	buyer := e.newAppUser(t)
	completed, err := e.takeListing(buyer, listingID, "300")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.orderSvc.Pay(ctx, buyer, completed.ID); err != nil {
		t.Fatal(err)
	}
	e.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", completed.ID), seller.token, nil, nil)
	sellerConn.awaitStatuses(t, completed.ID, "matched", "paid", "completed")

	cancelled, err := e.takeListing(buyer, listingID, "300")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.orderSvc.Cancel(ctx, buyer, app_interface.CancelOrderRequest{ID: cancelled.ID, Reason: "test"}); err != nil {
		t.Fatal(err)
	}
	sellerConn.awaitStatuses(t, cancelled.ID, "matched", "cancelled")

	timedOut, err := e.takeListing(buyer, listingID, "300")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecCtx(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, timedOut.ID); err != nil {
		t.Fatal(err)
	}
	if err := order_service.ProcessExpiredOrders(ctx, e.expired); err != nil {
		t.Fatal(err)
	}
	sellerConn.awaitStatuses(t, timedOut.ID, "matched", "timeout")

	otherConn.expectNoMessage(t, "merchant whose merchants.id equals the seller's app_users.id")
}

// merchantWithID 取得 merchants.id 為 id 的正常商家與其 token：不存在時新增（另配一個 app_users 列），
// 已存在時改為已完成設定的正常狀態並遞增 token_version。新增後把序列推進到目前最大值之後，避免之後自動編號衝突。
func (e *wsEnv) merchantWithID(t *testing.T, id int64) *activeMerchant {
	t.Helper()
	ctx := context.Background()
	appUserID := e.newAppUser(t)
	var row struct {
		AppUserID    int64 `db:"app_user_id"`
		TokenVersion int64 `db:"token_version"`
	}
	err := e.conn.QueryRowCtx(ctx, &row, `UPDATE merchants SET status = 'active', status_before_suspend = NULL,
		must_change_password = FALSE, totp_confirmed = TRUE, totp_secret_enc = COALESCE(totp_secret_enc, '\x00'::bytea),
		token_version = token_version + 1
		WHERE id = $1 RETURNING app_user_id, token_version`, id)
	if errors.Is(err, sqlx.ErrNotFound) {
		err = e.conn.QueryRowCtx(ctx, &row, `INSERT INTO merchants (id, app_user_id, name, legal_entity, tax_id,
			contact_name, contact_phone, login_email, password_hash, must_change_password, status, totp_confirmed,
			totp_secret_enc, created_by)
			VALUES ($1, $2, $3, '測試有限公司', '00000000', '王小明', '0912345678', $4, 'x', FALSE, 'active', TRUE, '\x00', $5)
			RETURNING app_user_id, token_version`,
			id, appUserID, bizUnique("同號商行"), bizUnique("same-id")+"@example.com", e.superID)
		if err == nil {
			_, err = e.conn.ExecCtx(ctx, `SELECT setval(pg_get_serial_sequence('merchants', 'id'),
				GREATEST((SELECT MAX(id) FROM merchants), (SELECT last_value FROM merchants_id_seq)))`)
		}
	}
	if err != nil {
		t.Fatalf("merchant with id %d: %v", id, err)
	}
	token := signToken(t, e.settings.AccessSecret, jwt.MapClaims{
		"mid": id, "platform": merchant_auth_service.TokenPlatform, "tv": row.TokenVersion,
		"iat": e.clock.Now().Unix(), "exp": e.clock.Now().Unix() + e.settings.AccessExpire,
	})
	return &activeMerchant{id: id, appUserID: row.AppUserID, token: token}
}
