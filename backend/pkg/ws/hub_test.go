package ws

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func makeConn(hub *Hub, userID int64, platform string) *Conn {
	return &Conn{
		UserID:   userID,
		Platform: platform,
		conn:     nil,
		send:     make(chan []byte, 64),
		hub:      hub,
	}
}

func TestHubRegisterAndConnect(t *testing.T) {
	hub := NewHub()
	c := makeConn(hub, 42, "app")
	hub.Register(c)

	hub.mu.RLock()
	conns := hub.userConns[42]
	hub.mu.RUnlock()

	if len(conns) != 1 {
		t.Fatalf("expected 1 conn for userID 42, got %d", len(conns))
	}
}

func TestHubMultiDeviceConnect(t *testing.T) {
	hub := NewHub()
	c1 := makeConn(hub, 7, "app")
	c2 := makeConn(hub, 7, "app")
	hub.Register(c1)
	hub.Register(c2)

	hub.mu.RLock()
	conns := hub.userConns[7]
	hub.mu.RUnlock()

	if len(conns) != 2 {
		t.Fatalf("expected 2 conns for userID 7 (multi-device), got %d", len(conns))
	}
}

func TestHubSendToUser(t *testing.T) {
	hub := NewHub()
	c := makeConn(hub, 1, "app")
	hub.Register(c)

	msg := []byte(`{"type":"order.status.changed"}`)
	hub.SendToUser(1, msg)

	select {
	case received := <-c.send:
		if string(received) != string(msg) {
			t.Fatalf("expected %q, got %q", msg, received)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for message")
	}
}

func TestHubBroadcastToBackend(t *testing.T) {
	hub := NewHub()
	b1 := makeConn(hub, 100, "backend")
	b2 := makeConn(hub, 101, "backend")
	hub.Register(b1)
	hub.Register(b2)

	msg := []byte(`{"type":"order.status.changed"}`)
	hub.BroadcastToBackend(msg)

	for i, c := range []*Conn{b1, b2} {
		select {
		case received := <-c.send:
			if string(received) != string(msg) {
				t.Fatalf("backend conn %d: expected %q, got %q", i, msg, received)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("timed out waiting for broadcast on backend conn %d", i)
		}
	}
}

func TestHubDisconnectReleasesResources(t *testing.T) {
	hub := NewHub()
	c := makeConn(hub, 9, "app")
	hub.Register(c)
	hub.Unregister(c)

	hub.mu.RLock()
	_, exists := hub.userConns[9]
	hub.mu.RUnlock()

	if exists {
		t.Fatal("expected userID 9 to be removed from hub after disconnect")
	}

	// send channel should be closed
	_, open := <-c.send
	if open {
		t.Fatal("expected send channel to be closed after Unregister")
	}
}

func TestHubDisconnectOneOfMultiDevice(t *testing.T) {
	hub := NewHub()
	c1 := makeConn(hub, 5, "app")
	c2 := makeConn(hub, 5, "app")
	hub.Register(c1)
	hub.Register(c2)

	hub.Unregister(c1)

	hub.mu.RLock()
	conns := hub.userConns[5]
	hub.mu.RUnlock()

	if len(conns) != 1 {
		t.Fatalf("expected 1 remaining conn for userID 5 after one disconnect, got %d", len(conns))
	}
	if conns[0] != c2 {
		t.Fatal("expected remaining conn to be c2")
	}
}

func TestNewMessage(t *testing.T) {
	payload := OrderStatusChangedData{
		OrderID:  123,
		Status:   "completed",
		BuyerID:  1,
		SellerID: 2,
	}
	raw, err := NewMessage(EventOrderStatusChanged, payload)
	if err != nil {
		t.Fatalf("NewMessage error: %v", err)
	}
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if msg.Type != EventOrderStatusChanged {
		t.Fatalf("expected type %q, got %q", EventOrderStatusChanged, msg.Type)
	}
}

// Ensure websocket import is available (compile-time).
var _ = websocket.CloseMessage

func TestHubSendToMerchantUsesSeparatePartition(t *testing.T) {
	hub := NewHub()
	merchant := makeConn(hub, 30, PlatformMerchant)
	app := makeConn(hub, 30, PlatformApp)
	other := makeConn(hub, 31, PlatformMerchant)
	hub.Register(merchant)
	hub.Register(app)
	hub.Register(other)

	msg := []byte(`{"type":"order.status.changed"}`)
	hub.SendToMerchant(30, msg)

	select {
	case received := <-merchant.send:
		if string(received) != string(msg) {
			t.Fatalf("expected %q, got %q", msg, received)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("merchant conn did not receive the message")
	}
	for name, c := range map[string]*Conn{"app conn with the same id": app, "other merchant": other} {
		select {
		case received := <-c.send:
			t.Fatalf("%s must not receive merchant message, got %q", name, received)
		default:
		}
	}

	hub.SendToUser(30, msg)
	select {
	case received := <-merchant.send:
		t.Fatalf("SendToUser must not reach merchant conns, got %q", received)
	default:
	}
}

func TestHubUnregisterMerchantReleasesResources(t *testing.T) {
	hub := NewHub()
	c := makeConn(hub, 40, PlatformMerchant)
	hub.Register(c)
	hub.Unregister(c)
	// 重複移除不可 panic（不重複關閉 send）。
	hub.Unregister(c)

	hub.mu.RLock()
	_, exists := hub.merchantConns[40]
	hub.mu.RUnlock()
	if exists {
		t.Fatal("expected merchant 40 to be removed from hub")
	}
	if _, open := <-c.send; open {
		t.Fatal("expected send channel to be closed after Unregister")
	}
	// 移除後再送訊息不可 panic（send on closed channel）。
	hub.SendToMerchant(40, []byte("x"))
}

// TestHubConcurrentSendAndUnregister 送訊息與移除連線同時進行時不可 panic，並須通過 -race。
func TestHubConcurrentSendAndUnregister(t *testing.T) {
	hub := NewHub()
	const rounds = 200
	var wg sync.WaitGroup
	for i := 0; i < rounds; i++ {
		conns := []*Conn{
			makeConn(hub, 1, PlatformApp),
			makeConn(hub, 1, PlatformMerchant),
			makeConn(hub, 2, PlatformBackend),
		}
		for _, c := range conns {
			hub.Register(c)
		}
		wg.Add(4)
		go func() {
			defer wg.Done()
			hub.SendToUser(1, []byte("u"))
		}()
		go func() {
			defer wg.Done()
			hub.SendToMerchant(1, []byte("m"))
		}()
		go func() {
			defer wg.Done()
			hub.BroadcastToBackend([]byte("b"))
		}()
		go func() {
			defer wg.Done()
			for _, c := range conns {
				hub.Unregister(c)
			}
		}()
	}
	wg.Wait()
}
