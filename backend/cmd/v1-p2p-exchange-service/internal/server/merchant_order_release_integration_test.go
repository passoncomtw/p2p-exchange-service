package server

// 手動標記付款寫入放行期限，以及商家訂單列表與詳情的放行期限、放行逾時與催辦時間（issue #43；bizHarness，TEST_DATABASE_DSN 未設定時略過）。

import (
	"fmt"
	"net/http"
	"testing"

	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
)

func findMerchantOrder(list []merchant_interface.OrderListItem, orderID int64) *merchant_interface.OrderListItem {
	for i := range list {
		if list[i].ID == orderID {
			return &list[i]
		}
	}
	return nil
}

// TestManualPayReleaseDeadlineAndMerchantFields 手動標記付款寫入放行期限 = 付款時間 + 當下的放行逾時分鐘數；
// 商家列表與詳情回傳放行期限、是否放行逾時與最近一次催辦時間。
func TestManualPayReleaseDeadlineAndMerchantFields(t *testing.T) {
	h := newBizHarness(t)
	a := h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)
	listingA := h.createListing(t, a, "100")

	h.exec(t, `UPDATE system_settings SET release_timeout_minutes = 20 WHERE id = 1`)
	orderID, _ := h.paidECPayOrder(t, buyer, listingA)
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'paid'
		AND release_deadline = paid_at + make_interval(mins => 20)`, orderID); n != 1 {
		t.Fatal("manual pay must write release_deadline = paid_at + 20 minutes")
	}

	var list merchant_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders?status=paid", a.token, nil, &list)
	item := findMerchantOrder(list.List, orderID)
	if item == nil || item.ReleaseDeadline == nil || item.ReleaseOverdue || item.RemindedAt != nil {
		t.Fatalf("list item before deadline = %+v", item)
	}

	h.exec(t, `UPDATE orders SET release_deadline = NOW() - INTERVAL '1 minute', reminded_at = NOW() WHERE id = $1`, orderID)
	h.mustDo(t, http.MethodGet, "/merchant/orders", a.token, nil, &list)
	item = findMerchantOrder(list.List, orderID)
	if item == nil || item.ReleaseDeadline == nil || !item.ReleaseOverdue || item.RemindedAt == nil {
		t.Fatalf("list item after deadline = %+v", item)
	}
	var detail merchant_interface.OrderDetailResponse
	h.mustDo(t, http.MethodGet, fmt.Sprintf("/merchant/orders/%d", orderID), a.token, nil, &detail)
	if detail.ID != orderID || detail.ReleaseDeadline == nil || !detail.ReleaseOverdue || detail.RemindedAt == nil {
		t.Fatalf("detail = %+v", detail)
	}
}
