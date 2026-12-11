package server

// 訂單改為待放行（v1.0.0 B1）的整合測試：資料庫為 payHarness 的暫存資料庫（TEST_DATABASE_DSN、TEST_REDIS_ADDR 未設定時略過）。
// 每個情境建立自己的賣方、買方與掛單（單價 30），斷言只針對該情境的資料。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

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

// TestCreateOrderWithoutPaymentMethod 掛單未指定收款帳戶時照常建單：訂單 payment_method_id 為 NULL，
// 掛單商家可放行，可用加凍結守恆。
func TestCreateOrderWithoutPaymentMethod(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	if _, err := h.db.Exec(context.Background(), `UPDATE listings SET payment_method_id = NULL WHERE id = $1`, p.listingID); err != nil {
		t.Fatal(err)
	}
	orderID := h.createOrder(t, p)
	_, _, sellerBefore := h.usdtTotal(t, p.seller)
	_, _, buyerBefore := h.usdtTotal(t, p.buyer)
	before := sellerBefore.Add(buyerBefore)
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched' AND payment_method_id IS NULL
		AND release_deadline IS NOT NULL`, orderID); n != 1 {
		t.Fatal("order without a payment method must be matched with a NULL payment_method_id")
	}

	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	_, _, sellerAfter := h.usdtTotal(t, p.seller)
	_, _, buyerAfter := h.usdtTotal(t, p.buyer)
	if !sellerAfter.Add(buyerAfter).Equal(before) {
		t.Fatalf("seller %s + buyer %s != %s", sellerAfter, buyerAfter, before)
	}
	h.assertReleaseInvariants(t, p)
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

// usdtTotal 使用者 USDT 錢包的可用、凍結與兩者合計。
func (h *payHarness) usdtTotal(t *testing.T, u kycUser) (available, frozen, total decimal.Decimal) {
	t.Helper()
	var a, f string
	if err := h.db.QueryRow(context.Background(), `SELECT available_balance::text, frozen_balance::text FROM wallets
		WHERE user_id = $1 AND currency = 'USDT'`, u.id).Scan(&a, &f); err != nil {
		t.Fatal(err)
	}
	available, frozen = decimal.RequireFromString(a), decimal.RequireFromString(f)
	return available, frozen, available.Add(frozen)
}

func (h *payHarness) orderStatusOf(t *testing.T, orderID int64) string {
	t.Helper()
	var status string
	if err := h.db.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func (h *payHarness) execSQL(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := h.db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// pendingReleaseOrder 買方以 300 元（10 USDT）下單；訂單建立時即寫入放行期限（下單時間 + 系統設定的放行逾時分鐘數）。
func (h *payHarness) pendingReleaseOrder(t *testing.T, p payParties) int64 {
	t.Helper()
	orderID := h.createOrder(t, p)
	// 期限以應用程式的下單時間起算，created_at 為資料庫交易時間，兩者相差不超過 1 分鐘。
	var matchesSetting bool
	if err := h.db.QueryRow(context.Background(), `SELECT COALESCE(ABS(EXTRACT(EPOCH FROM
		o.release_deadline - (o.created_at + make_interval(mins => s.release_timeout_minutes)))) < 60, FALSE)
		FROM orders o, system_settings s WHERE o.id = $1 AND s.id = 1`, orderID).Scan(&matchesSetting); err != nil {
		t.Fatal(err)
	}
	if !matchesSetting {
		t.Fatalf("order %d: release_deadline must be set at creation from release_timeout_minutes", orderID)
	}
	return orderID
}

// TestNewOrderHasReleaseDeadline 新訂單建立時寫入放行期限，App 詳情回傳期限且未逾時。
func TestNewOrderHasReleaseDeadline(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.pendingReleaseOrder(t, p)
	res := h.want(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
	var item struct {
		Status          string  `json:"status"`
		ReleaseDeadline *string `json:"releaseDeadline"`
		ReleaseOverdue  bool    `json:"releaseOverdue"`
	}
	if err := json.Unmarshal(res.data, &item); err != nil {
		t.Fatal(err)
	}
	if item.Status != "matched" || item.ReleaseDeadline == nil || item.ReleaseOverdue {
		t.Fatalf("new order detail = %s", res.raw)
	}
}

// backendTabIDs 後台訂單列表指定分頁的訂單 ID 與總筆數。
func (h *payHarness) backendTabIDs(t *testing.T, tab string) (map[int64]bool, int64) {
	t.Helper()
	res := h.want(t, "backend tab "+tab, http.StatusOK, http.MethodGet, "/backend/orders?limit=100&offset=0&tab="+tab, h.tokens["super"], "")
	var out struct {
		List []struct {
			ID             int64 `json:"id"`
			ReleaseOverdue bool  `json:"releaseOverdue"`
		} `json:"list"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	ids := map[int64]bool{}
	for _, row := range out.List {
		ids[row.ID] = row.ReleaseOverdue
	}
	return ids, out.Total
}

func (h *payHarness) dashboardOverdue(t *testing.T) int64 {
	t.Helper()
	res := h.want(t, "dashboard", http.StatusOK, http.MethodGet, "/backend/dashboard", h.tokens["super"], "")
	var out struct {
		OverdueRelease int64 `json:"overdueReleaseCount"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	return out.OverdueRelease
}

// TestPendingOrderReleaseOverdue 待放行（matched）訂單的放行期限改到過去：放行逾時計數加 1、
// 從 matched 分頁移到 overdue 分頁，後台催辦成功並寫入 reminded_at；放行逾時不影響放行。
func TestPendingOrderReleaseOverdue(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.pendingReleaseOrder(t, p)

	before := h.dashboardOverdue(t)
	if matched, _ := h.backendTabIDs(t, "matched"); !hasOrder(matched, orderID) {
		t.Fatalf("order %d must be in matched tab before its deadline", orderID)
	}
	h.want(t, "remind before deadline", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/orders/%d/remind", orderID), h.tokens["cs"], "")

	h.execSQL(t, `UPDATE orders SET release_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, orderID)

	if after := h.dashboardOverdue(t); after != before+1 {
		t.Fatalf("overdue count = %d, want %d", after, before+1)
	}
	if matched, _ := h.backendTabIDs(t, "matched"); hasOrder(matched, orderID) {
		t.Fatalf("overdue order %d must leave the matched tab", orderID)
	}
	overdue, _ := h.backendTabIDs(t, "overdue")
	if flag, ok := overdue[orderID]; !ok || !flag {
		t.Fatalf("order %d must be in overdue tab with releaseOverdue=true: %v", orderID, overdue)
	}

	h.want(t, "remind", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/orders/%d/remind", orderID), h.tokens["cs"], "")
	var reminded bool
	if err := h.db.QueryRow(context.Background(), `SELECT reminded_at IS NOT NULL FROM orders WHERE id = $1`, orderID).Scan(&reminded); err != nil || !reminded {
		t.Fatalf("reminded_at must be written: %v", err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_reminders WHERE order_id = $1`, orderID); n != 1 {
		t.Fatalf("reminders = %d, want 1", n)
	}

	h.want(t, "confirm overdue", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), p.seller.token, "")
}

// TestMerchantReleasesPendingOrder 掛單商家可直接放行待放行（matched）訂單：吃單者放行回 403 且錢包不變；
// 商家放行後訂單完成，賣方凍結減少、買方可用增加，雙方可用加凍結的總額守恆。
func TestMerchantReleasesPendingOrder(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.pendingReleaseOrder(t, p)
	path := fmt.Sprintf("/app/orders/%d/confirm", orderID)

	sellerAvail, sellerFrozen, sellerTotal := h.usdtTotal(t, p.seller)
	buyerAvail, buyerFrozen, buyerTotal := h.usdtTotal(t, p.buyer)

	h.want(t, "taker confirm", http.StatusForbidden, http.MethodPut, path, p.buyer.token, "")
	if a, f, _ := h.usdtTotal(t, p.seller); !a.Equal(sellerAvail) || !f.Equal(sellerFrozen) {
		t.Fatalf("seller wallet changed after taker confirm: %s/%s", a, f)
	}
	if a, f, _ := h.usdtTotal(t, p.buyer); !a.Equal(buyerAvail) || !f.Equal(buyerFrozen) {
		t.Fatalf("buyer wallet changed after taker confirm: %s/%s", a, f)
	}
	if status := h.orderStatusOf(t, orderID); status != "matched" {
		t.Fatalf("status after taker confirm = %s", status)
	}

	h.want(t, "merchant confirm", http.StatusOK, http.MethodPut, path, p.seller.token, "")
	if status := h.orderStatusOf(t, orderID); status != "completed" {
		t.Fatalf("status after merchant confirm = %s", status)
	}
	ten := decimal.NewFromInt(10)
	sa, sf, st := h.usdtTotal(t, p.seller)
	ba, bf, bt := h.usdtTotal(t, p.buyer)
	if !sa.Equal(sellerAvail) || !sf.Equal(sellerFrozen.Sub(ten)) || !ba.Equal(buyerAvail.Add(ten)) || !bf.Equal(buyerFrozen) {
		t.Fatalf("wallets after release: seller %s/%s buyer %s/%s", sa, sf, ba, bf)
	}
	if !st.Add(bt).Equal(sellerTotal.Add(buyerTotal)) {
		t.Fatalf("available+frozen not conserved: before %s, after %s", sellerTotal.Add(buyerTotal), st.Add(bt))
	}
}

// TestLegacyMatchedOrderCannotBeReleased 部署前遺留的 matched 訂單（release_deadline 為 NULL）放行回 400，狀態與錢包不變。
func TestLegacyMatchedOrderCannotBeReleased(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	h.execSQL(t, `UPDATE orders SET release_deadline = NULL WHERE id = $1`, orderID)
	_, _, sellerTotal := h.usdtTotal(t, p.seller)
	sellerAvail, sellerFrozen, _ := h.usdtTotal(t, p.seller)
	buyerAvail, buyerFrozen, _ := h.usdtTotal(t, p.buyer)

	h.want(t, "legacy confirm", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), p.seller.token, "")

	if status := h.orderStatusOf(t, orderID); status != "matched" {
		t.Fatalf("legacy order status = %s", status)
	}
	sa, sf, st := h.usdtTotal(t, p.seller)
	ba, bf, _ := h.usdtTotal(t, p.buyer)
	if !sa.Equal(sellerAvail) || !sf.Equal(sellerFrozen) || !ba.Equal(buyerAvail) || !bf.Equal(buyerFrozen) || !st.Equal(sellerTotal) {
		t.Fatalf("wallets changed: seller %s/%s buyer %s/%s", sa, sf, ba, bf)
	}
}

// TestConfirmAndCancelRace 放行與取消同時送出：每筆訂單只有一個成功，終態與錢包一致且總額守恆。
func TestConfirmAndCancelRace(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	p := h.parties(t)
	ten := decimal.NewFromInt(10)
	for i := 0; i < 5; i++ {
		orderID := h.pendingReleaseOrder(t, p)
		_, sellerFrozen, sellerTotal := h.usdtTotal(t, p.seller)
		buyerAvail, _, buyerTotal := h.usdtTotal(t, p.buyer)

		var wg sync.WaitGroup
		var confirmErr, cancelErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-start; confirmErr = h.orders.Confirm(ctx, p.seller.id, orderID) }()
		go func() {
			defer wg.Done()
			<-start
			cancelErr = h.orders.Cancel(ctx, p.buyer.id, app_interface.CancelOrderRequest{ID: orderID, Reason: "race"})
		}()
		close(start)
		wg.Wait()

		if (confirmErr == nil) == (cancelErr == nil) {
			t.Fatalf("round %d: confirm=%v cancel=%v, want exactly one success", i, confirmErr, cancelErr)
		}
		_, sf, st := h.usdtTotal(t, p.seller)
		ba, _, bt := h.usdtTotal(t, p.buyer)
		status := h.orderStatusOf(t, orderID)
		switch {
		case confirmErr == nil:
			if status != "completed" || !sf.Equal(sellerFrozen.Sub(ten)) || !ba.Equal(buyerAvail.Add(ten)) {
				t.Fatalf("round %d confirm won: status=%s seller frozen=%s buyer available=%s", i, status, sf, ba)
			}
		default:
			if status != "cancelled" || !sf.Equal(sellerFrozen) || !ba.Equal(buyerAvail) {
				t.Fatalf("round %d cancel won: status=%s seller frozen=%s buyer available=%s", i, status, sf, ba)
			}
		}
		if !st.Add(bt).Equal(sellerTotal.Add(buyerTotal)) {
			t.Fatalf("round %d: available+frozen not conserved", i)
		}
	}
}

func hasOrder(ids map[int64]bool, orderID int64) bool {
	_, ok := ids[orderID]
	return ok
}
