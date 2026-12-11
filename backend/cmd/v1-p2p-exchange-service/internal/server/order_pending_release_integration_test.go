package server

// 訂單改為待放行（v1.0.0 B1）的整合測試：資料庫為 payHarness 的暫存資料庫（TEST_DATABASE_DSN、TEST_REDIS_ADDR 未設定時略過）。
// 每個情境建立自己的賣方、買方與掛單（單價 30），斷言只針對該情境的資料。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	merchant_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_order"
)

// TestOrderWithoutPaymentMethodIsReadable migration 027 後 payment_method_id 為 NULL 的訂單：
// App 列表與詳情、後台列表與詳情、商家列表與詳情皆可讀取，paymentMethodId 為 null，商家詳情沒有收款帳戶。
func TestOrderWithoutPaymentMethodIsReadable(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_method_id = NULL, payment_channel = 'manual' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}

	detail := h.want(t, "app detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
	requireNullPaymentMethod(t, "app detail", detail.data)

	list, err := h.orders.List(ctx, p.buyer.id, app_interface.ListOrdersRequest{Limit: 10})
	if err != nil || len(list.List) != 1 || list.List[0].ID != orderID || list.List[0].PaymentMethodID != nil {
		t.Fatalf("app list = %+v, %v", list, err)
	}

	backendList := h.want(t, "backend list", http.StatusOK, http.MethodGet, "/backend/orders?limit=100&offset=0", h.tokens["super"], "")
	var backendRows struct {
		List []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(backendList.data, &backendRows); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range backendRows.List {
		var item struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(row, &item); err != nil {
			t.Fatal(err)
		}
		if item.ID == orderID {
			found = true
			requireNullPaymentMethod(t, "backend list", row)
		}
	}
	if !found {
		t.Fatalf("backend list lacks order %d: %s", orderID, backendList.raw)
	}
	backendDetail := h.want(t, "backend detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/orders/%d", orderID), h.tokens["super"], "")
	requireNullPaymentMethod(t, "backend detail", backendDetail.data)

	merchants := merchant_order_service.New(orderrepo.New(h.conn), orderpaymentrepo.New(h.conn), orderstatuslogrepo.New(h.conn), paymentrepo.New(h.conn))
	merchantList, err := merchants.List(ctx, p.seller.id, "", 10, 0)
	if err != nil || len(merchantList.List) != 1 || merchantList.List[0].PaymentMethodID != nil {
		t.Fatalf("merchant list = %+v, %v", merchantList, err)
	}
	merchantDetail, err := merchants.Get(ctx, p.seller.id, orderID)
	if err != nil || merchantDetail.PaymentMethodID != nil || merchantDetail.ReceivingAccount != nil {
		t.Fatalf("merchant detail = %+v, %v", merchantDetail, err)
	}
}

func requireNullPaymentMethod(t *testing.T, label string, data json.RawMessage) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	if v, ok := fields["paymentMethodId"]; !ok || string(v) != "null" {
		t.Fatalf("%s: paymentMethodId = %s (present=%v), want null", label, v, ok)
	}
}
