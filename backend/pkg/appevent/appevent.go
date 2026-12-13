// Package appevent 發布即時事件（WebSocket）：App 使用者的事件與手機推播，以及後台的清單變動訊號。
// 事件只是輔助訊息，不是資金異動：一律在交易提交後呼叫，發布失敗不影響已完成的操作。
package appevent

import (
	"encoding/json"
	"strconv"

	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/notification"
	pkgws "p2p-exchange/pkg/ws"
)

// Push 發布一則手機推播；publisher 為 nil 時不發布。
func Push(publisher mq.Publisher, message notification.Message) {
	if publisher == nil {
		return
	}
	data, err := json.Marshal(message)
	if err != nil {
		logx.Errorf("app-event: marshal push for user %d: %v", message.RecipientID, err)
		return
	}
	publisher.PublishAsync(notification.SubjectPush, data)
}

// BackendChanged 通知後台某類清單有變動；事件不帶任何資料。
func BackendChanged(publisher mq.Publisher, eventType string) {
	if publisher == nil {
		return
	}
	data, err := pkgws.NewMessage(eventType, struct{}{})
	if err != nil {
		logx.Errorf("app-event: build backend message %s: %v", eventType, err)
		return
	}
	publisher.PublishAsync(pkgws.SubjectNotifyAdmin, data)
}

// WalletChanged 通知使用者的錢包或充值、提幣紀錄有變動。
func WalletChanged(publisher mq.Publisher, userID int64, currency string) {
	if publisher == nil {
		return
	}
	data, err := pkgws.NewMessage(pkgws.EventWalletBalanceChanged, pkgws.WalletBalanceChangedData{
		UserID:   userID,
		Currency: currency,
	})
	if err != nil {
		logx.Errorf("app-event: build wallet message for user %d: %v", userID, err)
		return
	}
	publisher.PublishAsync(pkgws.SubjectNotifyUserPrefix+strconv.FormatInt(userID, 10), data)
}

// WalletChangedWithPush 發布錢包變動事件，並推播給使用者。
func WalletChangedWithPush(publisher mq.Publisher, userID int64, currency, title, body string) {
	WalletChanged(publisher, userID, currency)
	Push(publisher, notification.Message{
		RecipientID: userID,
		Title:       title,
		Body:        body,
		Channel:     notification.ChannelSystem,
	})
}
