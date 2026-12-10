package notification_service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"go.uber.org/fx"

	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

type WsEventDeps struct {
	fx.In

	Subscriber mq.Subscriber
	Hub        *pkgws.Hub
}

// RegisterWsEventConsumer 訂閱 P2P_NOTIFY stream，將事件推送至對應的 WebSocket 連線。
func RegisterWsEventConsumer(deps WsEventDeps) {
	subjects := []struct {
		subject string
		handler func([]byte) error
	}{
		{"notify.admin.*", func(data []byte) error { return pushToBackend(data, deps.Hub) }},
		{"notify.buyer.*", func(data []byte) error { return pushToUser(data, deps.Hub, "buyer") }},
		{"notify.seller.*", func(data []byte) error { return pushToUser(data, deps.Hub, "seller") }},
		{pkgws.SubjectNotifyUserPrefix + "*", func(data []byte) error { return forwardToUser(data, deps.Hub) }},
	}

	for _, s := range subjects {
		subject := s.subject
		handler := s.handler
		if err := deps.Subscriber.Subscribe(subject, func(_ context.Context, data []byte) error {
			return handler(data)
		}); err != nil {
			logx.Errorf("ws-event: subscribe %s error: %v", subject, err)
		}
	}
}

func pushToBackend(data []byte, hub *pkgws.Hub) error {
	msg, err := toBackendMessage(data)
	if err != nil {
		logx.Errorf("ws-event: unmarshal admin notify error: %v", err)
		return nil
	}
	hub.BroadcastToBackend(msg)
	return nil
}

// toBackendMessage 處理 notify.admin.* 的兩種 payload：
// 已帶事件類型的訊息原樣轉送，未包裝的訂單狀態資料則包成 order.status.changed。
func toBackendMessage(data []byte) ([]byte, error) {
	var message pkgws.Message
	if err := json.Unmarshal(data, &message); err != nil {
		return nil, err
	}
	if message.Type != "" {
		return data, nil
	}
	var order pkgws.OrderStatusChangedData
	if err := json.Unmarshal(data, &order); err != nil {
		return nil, err
	}
	return pkgws.NewMessage(pkgws.EventOrderStatusChanged, order)
}

func pushToUser(data []byte, hub *pkgws.Hub, role string) error {
	var payload pkgws.OrderStatusChangedData
	if err := json.Unmarshal(data, &payload); err != nil {
		logx.Errorf("ws-event: unmarshal %s notify error: %v", role, err)
		return nil
	}
	msg, err := pkgws.NewMessage(pkgws.EventOrderStatusChanged, payload)
	if err != nil {
		return nil
	}
	var userID int64
	switch strings.ToLower(role) {
	case "buyer":
		userID = payload.BuyerID
	case "seller":
		userID = payload.SellerID
	}
	if userID <= 0 {
		logx.Errorf("ws-event: invalid userID for role %s", role)
		return nil
	}
	logx.Infof("ws-event: sending to user %s", strconv.FormatInt(userID, 10))
	hub.SendToUser(userID, msg)
	return nil
}

// forwardToUser 把 notify.user.* 的訊息原樣推送給 payload 指定的使用者。
func forwardToUser(data []byte, hub *pkgws.Hub) error {
	var message pkgws.Message
	var target struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		logx.Errorf("ws-event: unmarshal user notify error: %v", err)
		return nil
	}
	if err := json.Unmarshal(message.Data, &target); err != nil || target.UserID <= 0 {
		logx.Errorf("ws-event: invalid user notify payload: type=%s", message.Type)
		return nil
	}
	hub.SendToUser(target.UserID, data)
	return nil
}
