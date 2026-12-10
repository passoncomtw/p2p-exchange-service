package merchant_auth_service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	apierrors "p2p-exchange/internal/errors"
)

const wsTestSecret = "ws-ticket-test-secret-at-least-32-chars"

// memoryTicketStore 以 map 模擬 Redis 的 SET 與 GETDEL；err 不為 nil 時兩者都失敗。
type memoryTicketStore struct {
	values map[string]string
	ttls   map[string]time.Duration
	err    error
}

func newMemoryTicketStore() *memoryTicketStore {
	return &memoryTicketStore{values: map[string]string{}, ttls: map[string]time.Duration{}}
}

func (m *memoryTicketStore) Set(_ context.Context, key, val string, ttl time.Duration) error {
	if m.err != nil {
		return m.err
	}
	m.values[key] = val
	m.ttls[key] = ttl
	return nil
}

func (m *memoryTicketStore) GetDel(_ context.Context, key string) (string, bool, error) {
	if m.err != nil {
		return "", false, m.err
	}
	v, ok := m.values[key]
	delete(m.values, key)
	return v, ok, nil
}

// wsMerchants 只實作 FindByID；err 不為 nil 時查詢失敗。
type wsMerchants struct {
	merchantrepo.MerchantRepository
	merchants map[int64]*entity.Merchant
	err       error
}

func (f *wsMerchants) FindByID(_ context.Context, id int64) (*entity.Merchant, error) {
	if f.err != nil {
		return nil, f.err
	}
	m, ok := f.merchants[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *m
	return &copied, nil
}

type wsFixture struct {
	svc       *wsTicketService
	store     *memoryTicketStore
	merchants *wsMerchants
	now       time.Time
}

func newWSFixture() *wsFixture {
	f := &wsFixture{
		store: newMemoryTicketStore(),
		merchants: &wsMerchants{merchants: map[int64]*entity.Merchant{
			1: {ID: 1, AppUserID: 501, Status: entity.MerchantStatusActive, TokenVersion: 3},
		}},
		now: time.Now(),
	}
	settings := config.MerchantSettings{Enabled: true, AccessSecret: wsTestSecret, AccessExpire: 3600}
	f.svc = newWSTicketService(settings, f.merchants, f.store, func() time.Time { return f.now })
	return f
}

func (f *wsFixture) token(t *testing.T, mid, tv int64, exp time.Time) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		ClaimMerchantID: mid, ClaimPlatform: TokenPlatform, ClaimTokenVersion: tv, "exp": exp.Unix(),
	}).SignedString([]byte(wsTestSecret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func activeSession() Session {
	return Session{MerchantID: 1, TokenVersion: 3, Platform: TokenPlatform}
}

// exp 須晚於真實時間，jwt 套件才會驗證通過；到期判斷另以注入的時鐘進行。
func farFuture() time.Time { return time.Now().Add(24 * time.Hour) }

func TestWSTicketIssueStoresOnlyHashWithTTL(t *testing.T) {
	f := newWSFixture()
	exp := farFuture()
	out, err := f.svc.Issue(t.Context(), activeSession(), f.token(t, 1, 3, exp))
	if err != nil {
		t.Fatal(err)
	}
	if out.ExpiresIn != 30 || !validWSTicket(out.Ticket) {
		t.Fatalf("ticket = %+v", out)
	}
	if len(f.store.values) != 1 {
		t.Fatalf("stored %d keys", len(f.store.values))
	}
	for key, value := range f.store.values {
		if strings.Contains(key, out.Ticket) || strings.Contains(value, out.Ticket) {
			t.Fatal("raw ticket must not be stored")
		}
		if key != wsTicketKey(out.Ticket) {
			t.Fatalf("key = %s", key)
		}
		if f.store.ttls[key] != 30*time.Second {
			t.Fatalf("ttl = %v", f.store.ttls[key])
		}
	}

	session, err := f.svc.Redeem(t.Context(), out.Ticket)
	if err != nil {
		t.Fatal(err)
	}
	want := WSSession{MerchantID: 1, AppUserID: 501, TokenVersion: 3, ExpiresAt: time.Unix(exp.Unix(), 0)}
	if *session != want {
		t.Fatalf("session = %+v, want %+v", *session, want)
	}
	if _, err := f.svc.Redeem(t.Context(), out.Ticket); !errors.Is(err, ErrWSTicketInvalid) {
		t.Fatalf("reused ticket: %v", err)
	}
}

func TestWSTicketIssueRejectsMismatchedToken(t *testing.T) {
	f := newWSFixture()
	cases := map[string]string{
		"empty":          "",
		"other version":  f.token(t, 1, 2, farFuture()),
		"other merchant": f.token(t, 2, 3, farFuture()),
		"wrong secret": func() string {
			s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
				ClaimMerchantID: 1, ClaimPlatform: TokenPlatform, ClaimTokenVersion: 3, "exp": farFuture().Unix(),
			}).SignedString([]byte("another-secret-another-secret-0000"))
			return s
		}(),
	}
	for name, token := range cases {
		if _, err := f.svc.Issue(t.Context(), activeSession(), token); !errors.Is(err, ErrSessionInvalid) {
			t.Errorf("%s: got %v, want ErrSessionInvalid", name, err)
		}
	}
	// JWT 依注入的時鐘已過期。
	f.now = farFuture().Add(time.Hour)
	if _, err := f.svc.Issue(t.Context(), activeSession(), f.token(t, 1, 3, farFuture())); !errors.Is(err, ErrSessionInvalid) {
		t.Errorf("expired token: got %v", err)
	}
	if len(f.store.values) != 0 {
		t.Fatalf("rejected requests must not store tickets, got %d", len(f.store.values))
	}
}

func TestWSTicketUnavailableStore(t *testing.T) {
	f := newWSFixture()
	f.svc.store = nil
	token := f.token(t, 1, 3, farFuture())
	if _, err := f.svc.Issue(t.Context(), activeSession(), token); !errors.Is(err, ErrWSUnavailable) {
		t.Fatalf("issue without redis: %v", err)
	}
	if _, err := f.svc.Redeem(t.Context(), strings.Repeat("A", 43)); !errors.Is(err, ErrWSUnavailable) {
		t.Fatalf("redeem without redis: %v", err)
	}

	f = newWSFixture()
	f.store.err = errors.New("connection refused")
	if _, err := f.svc.Issue(t.Context(), activeSession(), token); !errors.Is(err, ErrWSUnavailable) {
		t.Fatalf("issue with failing redis: %v", err)
	}
	if _, err := f.svc.Redeem(t.Context(), strings.Repeat("A", 43)); !errors.Is(err, ErrWSUnavailable) {
		t.Fatalf("redeem with failing redis: %v", err)
	}
}

func TestWSTicketRedeemRejectsMalformed(t *testing.T) {
	f := newWSFixture()
	for _, ticket := range []string{"", "short", strings.Repeat("A", 44), strings.Repeat("*", 43), strings.Repeat("A", 43)} {
		if _, err := f.svc.Redeem(t.Context(), ticket); !errors.Is(err, ErrWSTicketInvalid) {
			t.Errorf("ticket %q: got %v", ticket, err)
		}
	}
}

func TestWSTicketRedeemChecksMerchantState(t *testing.T) {
	cases := map[string]func(m *entity.Merchant){
		"suspended":        func(m *entity.Merchant) { m.Status = entity.MerchantStatusSuspended },
		"pending":          func(m *entity.Merchant) { m.Status = entity.MerchantStatusPending },
		"token version":    func(m *entity.Merchant) { m.TokenVersion++ },
		"missing app user": func(m *entity.Merchant) { m.AppUserID = 0 },
	}
	for name, mutate := range cases {
		f := newWSFixture()
		out, err := f.svc.Issue(t.Context(), activeSession(), f.token(t, 1, 3, farFuture()))
		if err != nil {
			t.Fatal(err)
		}
		mutate(f.merchants.merchants[1])
		if _, err := f.svc.Redeem(t.Context(), out.Ticket); !errors.Is(err, ErrWSTicketInvalid) {
			t.Errorf("%s: got %v, want ErrWSTicketInvalid", name, err)
		}
	}

	f := newWSFixture()
	out, err := f.svc.Issue(t.Context(), activeSession(), f.token(t, 1, 3, farFuture()))
	if err != nil {
		t.Fatal(err)
	}
	delete(f.merchants.merchants, 1)
	if _, err := f.svc.Redeem(t.Context(), out.Ticket); !errors.Is(err, ErrWSTicketInvalid) {
		t.Errorf("deleted merchant: got %v", err)
	}
}

func TestWSTicketRecheck(t *testing.T) {
	f := newWSFixture()
	exp := farFuture()
	session := WSSession{MerchantID: 1, AppUserID: 501, TokenVersion: 3, ExpiresAt: exp}
	if err := f.svc.Recheck(t.Context(), session); err != nil {
		t.Fatalf("valid session: %v", err)
	}

	f.merchants.err = errors.New("db down")
	if err := f.svc.Recheck(t.Context(), session); !errors.Is(err, apierrors.ErrInternal) {
		t.Fatalf("db error: %v", err)
	}
	f.merchants.err = nil

	other := session
	other.AppUserID = 502
	if err := f.svc.Recheck(t.Context(), other); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("different app user: %v", err)
	}

	f.merchants.merchants[1].TokenVersion = 4
	if err := f.svc.Recheck(t.Context(), session); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("token version bumped: %v", err)
	}
	f.merchants.merchants[1].TokenVersion = 3

	f.now = exp
	if err := f.svc.Recheck(t.Context(), session); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expired: %v", err)
	}
}

func TestWSTicketDisabled(t *testing.T) {
	svc := newWSTicketService(config.MerchantSettings{}, &wsMerchants{}, newMemoryTicketStore(), time.Now)
	if svc.Enabled() {
		t.Fatal("disabled settings must report disabled")
	}
	if _, err := svc.Issue(t.Context(), activeSession(), "x"); !errors.Is(err, ErrMerchantUnavailable) {
		t.Fatalf("issue: %v", err)
	}
	if _, err := svc.Redeem(t.Context(), strings.Repeat("A", 43)); !errors.Is(err, ErrMerchantUnavailable) {
		t.Fatalf("redeem: %v", err)
	}
	if err := svc.Recheck(t.Context(), WSSession{}); !errors.Is(err, ErrMerchantUnavailable) {
		t.Fatalf("recheck: %v", err)
	}
}
