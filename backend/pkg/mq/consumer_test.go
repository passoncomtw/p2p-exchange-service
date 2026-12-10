package mq

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	nats "github.com/nats-io/nats.go"
	"go.uber.org/fx/fxtest"
)

const testNATSEnv = "TEST_NATS_URL"

func TestSubscribeBroadcastWithoutClientIsNoop(t *testing.T) {
	if err := NewConsumer(nil).SubscribeBroadcast("notify.seller.*", func(context.Context, []byte) error { return nil }); err != nil {
		t.Fatalf("expected nil error without NATS, got %v", err)
	}
}

// ensureNotifyStream 確保 notify.> 有 stream（JetStream 發布需要）；由本測試建立的 stream 於結束時刪除。
func ensureNotifyStream(t *testing.T, url string) string {
	t.Helper()
	admin, err := nats.Connect(url)
	if err != nil {
		t.Fatalf("connect %s: %v", url, err)
	}
	js, err := admin.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := js.StreamNameBySubject("notify.seller.0")
	created := false
	if err != nil {
		stream = fmt.Sprintf("MQTEST_NOTIFY_%d", time.Now().UnixNano())
		if _, err := js.AddStream(&nats.StreamConfig{Name: stream, Subjects: []string{"notify.>"}}); err != nil {
			t.Fatalf("add stream: %v", err)
		}
		created = true
	}
	t.Cleanup(func() {
		if created {
			_ = js.DeleteStream(stream)
		}
		admin.Close()
	})
	return stream
}

// TestSubscribeBroadcastReachesEveryReplica 模擬兩個服務副本（同一個 stream 與 consumer 名稱設定）：
// JetStream 發布到 notify.seller.<id> 的訊息，兩個副本的 SubscribeBroadcast 都要收到。
func TestSubscribeBroadcastReachesEveryReplica(t *testing.T) {
	url := os.Getenv(testNATSEnv)
	if url == "" {
		t.Skipf("%s not set; skipping NATS broadcast subscription test", testNATSEnv)
	}
	stream := ensureNotifyStream(t, url)
	consumerName := fmt.Sprintf("mqtest-%d", time.Now().UnixNano())

	type delivery struct {
		replica int
		data    string
	}
	received := make(chan delivery, 16)
	clients := make([]*Client, 2)
	for i := range clients {
		lc := fxtest.NewLifecycle(t)
		client := NewNats(Config{URL: url, StreamName: stream, ConsumerName: consumerName}, lc)
		if client == nil {
			t.Fatalf("NewNats returned nil for %s", url)
		}
		t.Cleanup(lc.RequireStop)
		replica := i
		if err := NewConsumer(client).SubscribeBroadcast("notify.seller.*", func(_ context.Context, data []byte) error {
			received <- delivery{replica: replica, data: string(data)}
			return nil
		}); err != nil {
			t.Fatalf("replica %d subscribe: %v", i, err)
		}
		if err := client.nc.Flush(); err != nil {
			t.Fatal(err)
		}
		clients[i] = client
	}

	payload := fmt.Sprintf(`{"order_id":%d}`, time.Now().UnixNano())
	subject := fmt.Sprintf("notify.seller.%d", time.Now().UnixNano())
	if err := NewProducer(clients[0]).Publish(context.Background(), subject, []byte(payload)); err != nil {
		t.Fatalf("publish: %v", err)
	}

	got := map[int]bool{}
	deadline := time.After(3 * time.Second)
	for len(got) < len(clients) {
		select {
		case d := <-received:
			if d.data != payload {
				continue // 同一個 NATS 上其他測試的訊息
			}
			got[d.replica] = true
		case <-deadline:
			t.Fatalf("replicas that received the message: %v, want all %d", got, len(clients))
		}
	}

	// 一般訂閱不建立 durable consumer。
	js, err := clients[0].nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	for name := range js.ConsumerNames(stream) {
		if strings.HasPrefix(name, consumerName) {
			t.Fatalf("broadcast subscription must not create durable consumer %s", name)
		}
	}
}
