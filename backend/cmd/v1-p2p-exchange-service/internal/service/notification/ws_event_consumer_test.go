package notification_service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	buyerID  int64 = 11
	sellerID int64 = 22
	adminID  int64 = 1
)

// fakeSubscriber 只記錄一般訂閱（SubscribeBroadcast）；notify.* 若改用 durable 訂閱，deliver 會找不到 handler。
type fakeSubscriber map[string]mq.MsgHandler

func (f fakeSubscriber) Subscribe(string, mq.MsgHandler) error {
	return nil
}

func (f fakeSubscriber) SubscribeBroadcast(subject string, handler mq.MsgHandler) error {
	f[subject] = handler
	return nil
}

// connectClient 建立一條已註冊到 hub 的 WebSocket 連線，回傳收到的訊息。
func connectClient(t *testing.T, hub *pkgws.Hub, userID int64, platform string) <-chan []byte {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		hub.Serve(pkgws.NewConn(userID, platform, conn, hub))
	}))
	t.Cleanup(server.Close)

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	// 伺服器在註冊完成後才開始讀取，收到 pong 即代表連線已在 hub 中。
	registered := make(chan struct{})
	client.SetPongHandler(func(string) error {
		close(registered)
		return nil
	})
	received := make(chan []byte, 8)
	go func() {
		for {
			_, data, err := client.ReadMessage()
			if err != nil {
				return
			}
			received <- data
		}
	}()
	if err := client.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
		t.Fatalf("ping: %v", err)
	}
	select {
	case <-registered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for registration")
	}
	return received
}

func deliver(t *testing.T, subscriber fakeSubscriber, subject string, data []byte) {
	t.Helper()
	handler, ok := subscriber[subject]
	if !ok {
		t.Fatalf("no handler subscribed on %s", subject)
	}
	if err := handler(t.Context(), data); err != nil {
		t.Fatalf("handler %s: %v", subject, err)
	}
}

func expectMessage[T comparable](t *testing.T, received <-chan []byte, wantType string, want T) {
	t.Helper()
	select {
	case raw := <-received:
		var message pkgws.Message
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("unmarshal message %s: %v", raw, err)
		}
		if message.Type != wantType {
			t.Fatalf("type = %q, want %q (message %s)", message.Type, wantType, raw)
		}
		var got T
		if err := json.Unmarshal(message.Data, &got); err != nil {
			t.Fatalf("unmarshal data %s: %v", message.Data, err)
		}
		if got != want {
			t.Fatalf("data = %+v, want %+v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", wantType)
	}
}

func newConsumer() (fakeSubscriber, *pkgws.Hub) {
	subscriber := fakeSubscriber{}
	hub := pkgws.NewHub()
	RegisterWsEventConsumer(WsEventDeps{Subscriber: subscriber, Hub: hub})
	return subscriber, hub
}

func TestFiatWithdrawalCreatedReachesBackend(t *testing.T) {
	subscriber, hub := newConsumer()
	backend := connectClient(t, hub, adminID, "backend")

	want := pkgws.FiatWithdrawalCreatedData{WithdrawalID: 42, UserID: sellerID, Amount: "100.00", Currency: "TWD"}
	data, err := pkgws.NewMessage(pkgws.EventFiatWithdrawalCreated, want)
	if err != nil {
		t.Fatalf("build message: %v", err)
	}
	deliver(t, subscriber, "notify.admin.*", data)

	expectMessage(t, backend, pkgws.EventFiatWithdrawalCreated, want)
}

func TestOrderStatusChangedReachesBackendBuyerAndSeller(t *testing.T) {
	subscriber, hub := newConsumer()
	clients := map[string]<-chan []byte{
		"notify.admin.*":  connectClient(t, hub, adminID, "backend"),
		"notify.buyer.*":  connectClient(t, hub, buyerID, "app"),
		"notify.seller.*": connectClient(t, hub, sellerID, "app"),
	}

	want := pkgws.OrderStatusChangedData{OrderID: 7, Status: "paid", BuyerID: buyerID, SellerID: sellerID}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal order data: %v", err)
	}

	for subject, received := range clients {
		deliver(t, subscriber, subject, data)
		expectMessage(t, received, pkgws.EventOrderStatusChanged, want)
	}
}

// TestSellerEventReachesMerchantConsole 賣方事件同時送達賣方的 App 與商家後台連線（以 app_users.id 識別）；
// 其他商家與買方的商家後台連線收不到賣方事件。
func TestSellerEventReachesMerchantConsole(t *testing.T) {
	subscriber, hub := newConsumer()
	merchant := connectClient(t, hub, sellerID, pkgws.PlatformMerchant)
	sellerApp := connectClient(t, hub, sellerID, pkgws.PlatformApp)
	otherMerchant := connectClient(t, hub, sellerID+1, pkgws.PlatformMerchant)
	buyerAsMerchant := connectClient(t, hub, buyerID, pkgws.PlatformMerchant)

	want := pkgws.OrderStatusChangedData{OrderID: 8, Status: "matched", BuyerID: buyerID, SellerID: sellerID}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal order data: %v", err)
	}
	deliver(t, subscriber, "notify.seller.*", data)

	expectMessage(t, merchant, pkgws.EventOrderStatusChanged, want)
	expectMessage(t, sellerApp, pkgws.EventOrderStatusChanged, want)
	expectSilence(t, map[string]<-chan []byte{"other merchant": otherMerchant, "buyer id on merchant partition": buyerAsMerchant})
}

// TestBuyerEventReachesMerchantConsole 買方事件同時送達買方的 App 與商家後台連線（買幣掛單的商家為買方）；
// 其他商家與賣方的商家後台連線收不到買方事件。
func TestBuyerEventReachesMerchantConsole(t *testing.T) {
	subscriber, hub := newConsumer()
	merchant := connectClient(t, hub, buyerID, pkgws.PlatformMerchant)
	buyerApp := connectClient(t, hub, buyerID, pkgws.PlatformApp)
	otherMerchant := connectClient(t, hub, buyerID+1, pkgws.PlatformMerchant)
	sellerAsMerchant := connectClient(t, hub, sellerID, pkgws.PlatformMerchant)

	want := pkgws.OrderStatusChangedData{OrderID: 9, Status: "matched", BuyerID: buyerID, SellerID: sellerID}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal order data: %v", err)
	}
	deliver(t, subscriber, "notify.buyer.*", data)

	expectMessage(t, merchant, pkgws.EventOrderStatusChanged, want)
	expectMessage(t, buyerApp, pkgws.EventOrderStatusChanged, want)
	expectSilence(t, map[string]<-chan []byte{"other merchant": otherMerchant, "seller id on merchant partition": sellerAsMerchant})
}

// expectSilence 指定的連線在短時間內都沒有收到任何訊息。
func expectSilence(t *testing.T, clients map[string]<-chan []byte) {
	t.Helper()
	for name, received := range clients {
		select {
		case raw := <-received:
			t.Fatalf("%s must not receive the event, got %s", name, raw)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestUserEventReachesOnlyThatUser(t *testing.T) {
	subscriber, hub := newConsumer()
	buyer := connectClient(t, hub, buyerID, "app")

	want := pkgws.WalletBalanceChangedData{UserID: buyerID, Currency: "USDT"}
	data, err := pkgws.NewMessage(pkgws.EventWalletBalanceChanged, want)
	if err != nil {
		t.Fatalf("build message: %v", err)
	}
	deliver(t, subscriber, "notify.user.*", data)

	expectMessage(t, buyer, pkgws.EventWalletBalanceChanged, want)
}
