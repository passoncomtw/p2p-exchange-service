package order_service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/pkg/notification"
)

// recordingPublisher 記錄推播的收件人（只看 notification.SubjectPush）。
type recordingPublisher struct {
	recipients []int64
}

func (p *recordingPublisher) Publish(_ context.Context, subject string, data []byte) error {
	p.PublishAsync(subject, data)
	return nil
}

func (p *recordingPublisher) PublishAsync(subject string, data []byte) {
	if subject != notification.SubjectPush {
		return
	}
	var m notification.Message
	if err := json.Unmarshal(data, &m); err == nil {
		p.recipients = append(p.recipients, m.RecipientID)
	}
}

// TestPushOrderStatusRecipients 新訂單推播給掛單擁有者、完成推播給吃單者；sell 與 buy 掛單的訂單各自依角色決定。
func TestPushOrderStatusRecipients(t *testing.T) {
	const seller, buyer int64 = 21, 31
	for _, tc := range []struct {
		listingType string
		status      string
		want        []int64
	}{
		{entity.ListingTypeSell, "matched", []int64{seller}},
		{entity.ListingTypeSell, "completed", []int64{buyer}},
		{entity.ListingTypeBuy, "matched", []int64{buyer}},
		{entity.ListingTypeBuy, "completed", []int64{seller}},
		{entity.ListingTypeBuy, "cancelled", []int64{buyer, seller}},
	} {
		p := &recordingPublisher{}
		pushOrderStatus(p, &entity.Order{ID: 1, OrderNo: "O1", ListingType: tc.listingType, SellerID: seller, BuyerID: buyer}, tc.status)
		if !reflect.DeepEqual(p.recipients, tc.want) {
			t.Fatalf("%s %s: recipients = %v, want %v", tc.listingType, tc.status, p.recipients, tc.want)
		}
	}
}
