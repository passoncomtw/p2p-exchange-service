package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/shopspring/decimal"
)

// TestOrderDetailOnlyForParties 經由 App 路由以新台幣金額下單後查詢訂單詳情：
// 買方與賣方回 200；第三人與不存在的訂單回相同的 404；未帶 token 回 401。
func TestOrderDetailOnlyForParties(t *testing.T) {
	h := newKYCHarness(t, true)
	seller, buyer, stranger := h.newUser(t), h.newUser(t), h.newUser(t)
	h.promoteToMerchant(t, seller)
	for _, u := range []kycUser{buyer, stranger} {
		if _, err := h.db.Exec(context.Background(), approvedKYCFixture, u.id); err != nil {
			t.Fatal(err)
		}
	}
	listingID := h.newListing(t, seller)

	created := h.expect(t, "create order", http.StatusOK, http.MethodPost, "/app/orders", buyer.token,
		fmt.Sprintf(`{"listingId":%d,"fiatAmount":"300"}`, listingID))
	var order struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.data, &order); err != nil || order.ID == 0 {
		t.Fatalf("decode created order %s: %v", created.raw, err)
	}
	path := fmt.Sprintf("/app/orders/%d", order.ID)

	for label, u := range map[string]kycUser{"buyer": buyer, "seller": seller} {
		res := h.expect(t, label, http.StatusOK, http.MethodGet, path, u.token, "")
		var item struct {
			ID           int64           `json:"id"`
			BuyerID      int64           `json:"buyerId"`
			SellerID     int64           `json:"sellerId"`
			FiatAmount   decimal.Decimal `json:"fiatAmount"`
			CryptoAmount decimal.Decimal `json:"cryptoAmount"`
			TotalFee     decimal.Decimal `json:"totalFee"`
			TotalAmount  decimal.Decimal `json:"totalAmount"`
		}
		if err := json.Unmarshal(res.data, &item); err != nil {
			t.Fatalf("%s: decode %s: %v", label, res.raw, err)
		}
		// 單價 30：300 TWD 換算 10 USDT，手續費 0，應付總額等於法幣金額。
		if item.ID != order.ID || item.BuyerID != buyer.id || item.SellerID != seller.id ||
			!item.FiatAmount.Equal(decimal.NewFromInt(300)) || !item.CryptoAmount.Equal(decimal.NewFromInt(10)) ||
			!item.TotalFee.IsZero() || !item.TotalAmount.Equal(decimal.NewFromInt(300)) {
			t.Fatalf("%s: unexpected order %s", label, res.raw)
		}
	}

	strangerRes := h.expect(t, "stranger", http.StatusNotFound, http.MethodGet, path, stranger.token, "")
	missingRes := h.expect(t, "missing order", http.StatusNotFound, http.MethodGet, "/app/orders/999999999", stranger.token, "")
	if strangerRes.raw != missingRes.raw {
		t.Fatalf("stranger body %s must equal missing-order body %s", strangerRes.raw, missingRes.raw)
	}
	h.expect(t, "no token", http.StatusUnauthorized, http.MethodGet, path, "", "")
}
