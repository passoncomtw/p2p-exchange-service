package server

import (
	"fmt"
	"net/http"
	"testing"

	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
)

// insertSellerOrder 直接寫入一筆指定狀態的賣方訂單；released 為 nil 代表沒有放行數量。
func (h *bizHarness) insertSellerOrder(t *testing.T, sellerID, buyerID, listingID int64, status, crypto string, released any) {
	t.Helper()
	h.exec(t, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_currency, fiat_currency,
		crypto_amount, price, fiat_amount, total_amount, payment_method_id, status, payment_deadline, released_amount)
		SELECT $1, $2, 'sell', $3, $4, 'USDT', 'TWD', $5::numeric, 30, 300, 300, payment_method_id, $6, NOW(), $7::numeric
		FROM listings WHERE id = $2`,
		bizUnique("SUM"), listingID, sellerID, buyerID, crypto, status, released)
}

func TestMerchantOrderSummary(t *testing.T) {
	h := newBizHarness(t)
	owner := h.newActiveMerchant(t, "1000")
	other := h.newActiveMerchant(t, "1000")
	first := h.createListing(t, owner, "300")
	second := h.createListing(t, owner, "300")
	otherListing := h.createListing(t, other, "300")
	buyer := h.newAppUser(t)

	var empty merchant_interface.OrderSummaryResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders/summary", owner.token, nil, &empty)
	if empty.StatusCounts != (merchant_interface.OrderStatusCounts{}) || len(empty.Listings) != 0 {
		t.Fatalf("summary without orders = %+v", empty)
	}

	for i := 0; i < 21; i++ {
		h.insertSellerOrder(t, owner.appUserID, buyer, first, "completed", "2", "1.5")
	}
	h.insertSellerOrder(t, owner.appUserID, buyer, first, "completed", "4", nil)
	h.insertSellerOrder(t, owner.appUserID, buyer, first, "matched", "1.25", nil)
	h.insertSellerOrder(t, owner.appUserID, buyer, first, "paid", "2", nil)
	h.insertSellerOrder(t, owner.appUserID, buyer, first, "releasing", "3", nil)
	h.insertSellerOrder(t, owner.appUserID, buyer, second, "cancelled", "5", nil)
	h.insertSellerOrder(t, owner.appUserID, buyer, second, "timeout", "6", nil)
	h.insertSellerOrder(t, other.appUserID, buyer, otherListing, "paid", "7", nil)

	var summary merchant_interface.OrderSummaryResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders/summary", owner.token, nil, &summary)
	wantCounts := merchant_interface.OrderStatusCounts{Matched: 1, Paid: 1, Releasing: 1, Completed: 22, Cancelled: 1, Timeout: 1}
	if summary.StatusCounts != wantCounts {
		t.Fatalf("status counts = %+v, want %+v", summary.StatusCounts, wantCounts)
	}
	want := []merchant_interface.ListingOrderAmounts{
		{ListingID: first, SoldAmount: "35.5", ReservedAmount: "6.25"},
		{ListingID: second, SoldAmount: "0", ReservedAmount: "0"},
	}
	if fmt.Sprint(summary.Listings) != fmt.Sprint(want) {
		t.Fatalf("listing amounts = %+v, want %+v", summary.Listings, want)
	}

	seen := map[int64]bool{}
	for offset := 0; offset < 40; offset += 10 {
		var page merchant_interface.ListOrdersResponse
		h.mustDo(t, http.MethodGet, fmt.Sprintf("/merchant/orders?status=completed&limit=10&offset=%d", offset), owner.token, nil, &page)
		for _, o := range page.List {
			if seen[o.ID] {
				t.Fatalf("order %d appears on two pages", o.ID)
			}
			seen[o.ID] = true
		}
	}
	if len(seen) != 22 {
		t.Fatalf("paged completed orders = %d, want 22", len(seen))
	}

	h.expectStatus(t, "summary without token", http.StatusUnauthorized, http.MethodGet, "/merchant/orders/summary", "", nil)
}
