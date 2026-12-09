package ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestRevalidatorClosesRevokedConnection 連線期間重查失敗（例如後台帳號被停用）時，伺服器主動關閉連線並從 Hub 移除。
func TestRevalidatorClosesRevokedConnection(t *testing.T) {
	original := pingPeriod
	pingPeriod = 50 * time.Millisecond
	t.Cleanup(func() { pingPeriod = original })

	hub := NewHub()
	var valid atomic.Bool
	valid.Store(true)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsConn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conn := NewConn(1, "backend", wsConn, hub)
		conn.SetRevalidator(valid.Load)
		hub.Serve(conn)
	}))
	defer server.Close()

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// 讀取端持續處理 ping（預設 ping handler 會回 pong），直到連線被關閉。
	readErr := make(chan error, 1)
	go func() {
		for {
			if _, _, err := client.ReadMessage(); err != nil {
				readErr <- err
				return
			}
		}
	}()

	select {
	case err := <-readErr:
		t.Fatalf("connection should stay open while valid, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	valid.Store(false)
	select {
	case err := <-readErr:
		closeErr, ok := err.(*websocket.CloseError)
		if !ok || closeErr.Code != websocket.ClosePolicyViolation {
			t.Fatalf("expected policy-violation close after revocation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after revocation")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		hub.mu.RLock()
		remaining := len(hub.backendConns)
		hub.mu.RUnlock()
		if remaining == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("revoked connection must be removed from the hub")
}
