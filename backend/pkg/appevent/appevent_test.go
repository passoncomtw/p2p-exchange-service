package appevent

import (
	"context"
	"encoding/json"
	"testing"

	"p2p-exchange/pkg/notification"
	pkgws "p2p-exchange/pkg/ws"
)

type recordingPublisher struct{ published map[string][]byte }

func (p *recordingPublisher) Publish(context.Context, string, []byte) error { return nil }

func (p *recordingPublisher) PublishAsync(subject string, data []byte) { p.published[subject] = data }

func TestWalletChangedWithPush(t *testing.T) {
	publisher := &recordingPublisher{published: map[string][]byte{}}

	WalletChangedWithPush(publisher, 7, "USDT", "標題", "內容")

	var event pkgws.Message
	if err := json.Unmarshal(publisher.published["notify.user.7"], &event); err != nil {
		t.Fatalf("wallet event: %v", err)
	}
	if event.Type != pkgws.EventWalletBalanceChanged || string(event.Data) != `{"user_id":7,"currency":"USDT"}` {
		t.Fatalf("event = %s %s", event.Type, event.Data)
	}

	var push notification.Message
	if err := json.Unmarshal(publisher.published[notification.SubjectPush], &push); err != nil {
		t.Fatalf("push: %v", err)
	}
	want := notification.Message{RecipientID: 7, Title: "標題", Body: "內容", Channel: notification.ChannelSystem}
	if push != want {
		t.Fatalf("push = %+v", push)
	}
}

func TestNilPublisherIsIgnored(t *testing.T) {
	WalletChangedWithPush(nil, 7, "USDT", "標題", "內容")
}
