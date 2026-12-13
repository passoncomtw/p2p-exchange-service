package notification_service

import (
	"context"
	"encoding/json"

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

// RegisterWsEventConsumer 以一般訂閱（每個服務副本都收到）訂閱 notify.*，將事件推送至本副本上對應的 WebSocket 連線。
// 連線只存在於建立它的副本，因此不可使用多副本共用進度的 durable consumer，否則只有一個副本收到事件。
func RegisterWsEventConsumer(deps WsEventDeps) {
	subjects := []struct {
		subject string
		handler func([]byte) error
	}{
		{"notify.admin.*", func(data []byte) error { return pushToBackend(data, deps.Hub) }},
		{"notify.buyer.*", func(data []byte) error { return pushToBuyer(data, deps.Hub) }},
		{"notify.seller.*", func(data []byte) error { return pushToSeller(data, deps.Hub) }},
		{pkgws.SubjectNotifyUserPrefix + "*", func(data []byte) error { return forwardToUser(data, deps.Hub) }},
	}

	for _, s := range subjects {
		subject := s.subject
		handler := s.handler
		if err := deps.Subscriber.SubscribeBroadcast(subject, func(_ context.Context, data []byte) error {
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

// pushToBuyer 推給買方的 App 連線與商家後台連線；兩者都以買方的 app_users.id 識別
// （買幣掛單的訂單中商家為買方，商家為其專屬的 app_users 列）。
func pushToBuyer(data []byte, hub *pkgws.Hub) error {
	payload, msg, ok := orderStatusMessage(data, "buyer")
	if !ok {
		return nil
	}
	if payload.BuyerID <= 0 {
		logx.Errorf("ws-event: invalid userID for role buyer")
		return nil
	}
	hub.SendToUser(payload.BuyerID, msg)
	hub.SendToMerchant(payload.BuyerID, msg)
	return nil
}

// pushToSeller 推給賣方的 App 連線與商家後台連線；兩者都以賣方的 app_users.id 識別（商家為其專屬的 app_users 列）。
func pushToSeller(data []byte, hub *pkgws.Hub) error {
	payload, msg, ok := orderStatusMessage(data, "seller")
	if !ok {
		return nil
	}
	if payload.SellerID <= 0 {
		logx.Errorf("ws-event: invalid userID for role seller")
		return nil
	}
	hub.SendToUser(payload.SellerID, msg)
	hub.SendToMerchant(payload.SellerID, msg)
	return nil
}

// orderStatusMessage 解析訂單狀態事件並包成 order.status.changed；格式錯誤時回傳 false（只記錄，不重送）。
func orderStatusMessage(data []byte, role string) (pkgws.OrderStatusChangedData, []byte, bool) {
	var payload pkgws.OrderStatusChangedData
	if err := json.Unmarshal(data, &payload); err != nil {
		logx.Errorf("ws-event: unmarshal %s notify error: %v", role, err)
		return payload, nil, false
	}
	msg, err := pkgws.NewMessage(pkgws.EventOrderStatusChanged, payload)
	if err != nil {
		return payload, nil, false
	}
	return payload, msg, true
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
