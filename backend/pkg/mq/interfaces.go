package mq

import "context"

// MsgHandler 是 NATS consumer 的訊息處理函式。
// 回傳 nil → Ack；回傳 error → Nak（JetStream 自動重試）。
type MsgHandler func(ctx context.Context, data []byte) error

// Publisher 定義非同步/同步發布訊息到 NATS JetStream 的能力。
type Publisher interface {
	Publish(ctx context.Context, subject string, data []byte) error
	PublishAsync(subject string, data []byte)
}

// Subscriber 定義訂閱 NATS subject 的能力。
type Subscriber interface {
	// Subscribe 以 JetStream durable consumer 訂閱：同名 consumer 的多個副本共用進度，每則訊息只由其中一個副本處理，
	// handler 回 error 時重送。適用須恰好處理一次的工作（例如訂單逾時、推播通知）。
	Subscribe(subject string, handler MsgHandler) error
	// SubscribeBroadcast 以 core NATS 一般訂閱（非 durable、非 queue group）：每個服務副本都會收到每一則訊息。
	// 不重送也不補送斷線期間的訊息，handler 回 error 只記錄。適用只推給本副本 WebSocket 連線的即時通知。
	SubscribeBroadcast(subject string, handler MsgHandler) error
}
