package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
	pkgws "p2p-exchange/pkg/ws"
)

// stubTickets 依 ticket 回傳預設結果；Recheck 依 recheckErr 決定。
type stubTickets struct {
	disabled    bool
	redeem      map[string]error
	session     merchant_auth_service.WSSession
	issueErr    error
	issuedFor   string
	recheckErr  atomic.Value // error 包在 struct 中，避免 atomic.Value 存 nil
	rechecks    atomic.Int64
	lastSession merchant_auth_service.Session
}

type errBox struct{ err error }

func (s *stubTickets) Enabled() bool { return !s.disabled }

func (s *stubTickets) Issue(_ context.Context, session merchant_auth_service.Session, token string) (*merchant_auth_service.WSTicket, error) {
	s.issuedFor = token
	s.lastSession = session
	if s.issueErr != nil {
		return nil, s.issueErr
	}
	return &merchant_auth_service.WSTicket{Ticket: "t-123", ExpiresIn: 30}, nil
}

func (s *stubTickets) Redeem(_ context.Context, ticket string) (*merchant_auth_service.WSSession, error) {
	if err, ok := s.redeem[ticket]; ok {
		return nil, err
	}
	session := s.session
	return &session, nil
}

func (s *stubTickets) Recheck(context.Context, merchant_auth_service.WSSession) error {
	s.rechecks.Add(1)
	if v, ok := s.recheckErr.Load().(errBox); ok {
		return v.err
	}
	return nil
}

func TestMerchantWSConnectRejectsBeforeUpgrade(t *testing.T) {
	tickets := &stubTickets{redeem: map[string]error{
		"":        merchant_auth_service.ErrWSTicketInvalid,
		"used":    merchant_auth_service.ErrWSTicketInvalid,
		"noredis": merchant_auth_service.ErrWSUnavailable,
		"dberr":   apierrors.ErrInternal,
	}}
	h := NewMerchantWSHandler(tickets, pkgws.NewHub())
	for ticket, want := range map[string]int{"": 401, "used": 401, "noredis": 503, "dberr": 500} {
		rec := httptest.NewRecorder()
		h.Connect(rec, httptest.NewRequest(http.MethodGet, "/ws/merchant?ticket="+ticket, nil))
		if rec.Code != want {
			t.Errorf("ticket %q: got %d, want %d", ticket, rec.Code, want)
		}
	}

	tickets.disabled = true
	rec := httptest.NewRecorder()
	h.Connect(rec, httptest.NewRequest(http.MethodGet, "/ws/merchant?ticket=any", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled: got %d, want 503", rec.Code)
	}
}

func TestMerchantWSTicketHandler(t *testing.T) {
	tickets := &stubTickets{}
	h := NewMerchantWSHandler(tickets, pkgws.NewHub())

	rec := httptest.NewRecorder()
	h.Ticket(rec, httptest.NewRequest(http.MethodPost, "/merchant/ws-ticket", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without merchant context: got %d", rec.Code)
	}

	session := merchant_auth_service.Session{MerchantID: 7, TokenVersion: 2, Platform: merchant_auth_service.TokenPlatform}
	req := httptest.NewRequest(http.MethodPost, "/merchant/ws-ticket", nil)
	req.Header.Set("Authorization", "Bearer the-token")
	req = req.WithContext(middleware.WithMerchant(req.Context(), middleware.CurrentMerchant{
		Merchant: &entity.Merchant{ID: 7, AppUserID: 70}, Session: session, AppUserID: 70,
	}))
	rec = httptest.NewRecorder()
	h.Ticket(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if tickets.issuedFor != "the-token" || tickets.lastSession != session {
		t.Fatalf("issued for token %q session %+v", tickets.issuedFor, tickets.lastSession)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("ticket response must not be cached")
	}
	var body struct {
		Data struct {
			Ticket    string `json:"ticket"`
			ExpiresIn int64  `json:"expiresIn"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.Ticket != "t-123" || body.Data.ExpiresIn != 30 {
		t.Fatalf("body = %s (%v)", rec.Body.String(), err)
	}

	tickets.issueErr = merchant_auth_service.ErrWSUnavailable
	rec = httptest.NewRecorder()
	h.Ticket(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("redis unavailable: got %d", rec.Code)
	}
}

// TestMerchantWSConnectRegistersByAppUserIDAndRevalidates 連線以 DB 的 app_users.id 登記在商家分區；
// 重查失敗時以 1008 關閉。
func TestMerchantWSConnectRegistersByAppUserIDAndRevalidates(t *testing.T) {
	const merchantID, appUserID int64 = 5, 905
	tickets := &stubTickets{session: merchant_auth_service.WSSession{MerchantID: merchantID, AppUserID: appUserID, TokenVersion: 1}}
	hub := pkgws.NewHub()
	h := NewMerchantWSHandler(tickets, hub)
	h.SetPingPeriod(50 * time.Millisecond)
	server := httptest.NewServer(http.HandlerFunc(h.Connect))
	defer server.Close()

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"?ticket=ok", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	messages := make(chan []byte, 4)
	readErr := make(chan error, 1)
	go func() {
		for {
			_, data, err := client.ReadMessage()
			if err != nil {
				readErr <- err
				return
			}
			messages <- data
		}
	}()

	// 等到至少一次重查（代表連線已登記並開始 ping 週期）。
	deadline := time.Now().Add(2 * time.Second)
	for tickets.rechecks.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	hub.SendToMerchant(merchantID, []byte("by-merchant-id"))
	hub.SendToUser(appUserID, []byte("app-partition"))
	hub.SendToMerchant(appUserID, []byte("by-app-user-id"))
	select {
	case got := <-messages:
		if string(got) != "by-app-user-id" {
			t.Fatalf("first message = %q, want only the message keyed by app_users.id", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("merchant connection did not receive the message")
	}

	tickets.recheckErr.Store(errBox{merchant_auth_service.ErrSessionInvalid})
	select {
	case err := <-readErr:
		closeErr, ok := err.(*websocket.CloseError)
		if !ok || closeErr.Code != websocket.ClosePolicyViolation {
			t.Fatalf("expected 1008 close, got %v", err)
		}
	case got := <-messages:
		t.Fatalf("unexpected message %q", got)
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after recheck failure")
	}
}

func TestMerchantWSRevalidatorClosesOnQueryError(t *testing.T) {
	tickets := &stubTickets{}
	check := merchantWSRevalidator(tickets, merchant_auth_service.WSSession{MerchantID: 1, AppUserID: 2})
	if !check() {
		t.Fatal("valid session must keep the connection")
	}
	tickets.recheckErr.Store(errBox{apierrors.ErrInternal})
	if check() {
		t.Fatal("query error must close the connection")
	}
}
