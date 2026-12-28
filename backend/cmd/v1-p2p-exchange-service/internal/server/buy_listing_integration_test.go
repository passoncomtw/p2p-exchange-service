package server

// 買幣掛單（商家買入 USDT、使用者出售）的 PostgreSQL 整合測試，每個情境都在套用全部 migration 的拋棄式資料庫執行
// （買幣訂單沒有收款帳戶，需要 027 的 orders.payment_method_id 可為 NULL）：
//   - bizHarness：正式的 /merchant/* 路由、manual 管道訂單，吃單與使用者操作經由訂單服務。
//   - payHarness：App 訂單路由與後台強制取消、綠界管道訂單。
//
// 環境變數 TEST_DATABASE_DSN 未設定時略過；WebSocket 情境另需 TEST_REDIS_ADDR。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
)

// newBuyBizHarness 在拋棄式資料庫上組出商家路由與服務。
func newBuyBizHarness(t *testing.T) *bizHarness {
	t.Helper()
	return newBizHarnessOn(t, newKYCHarness(t, false).conn, nil)
}

func buyListingBody(total string) map[string]any {
	body := listingBody(total)
	body["type"] = "buy"
	return body
}

func (h *bizHarness) createBuyListing(t *testing.T, m *activeMerchant, total string) int64 {
	t.Helper()
	var resp app_interface.CreateListingResponse
	h.mustDo(t, http.MethodPost, "/merchant/listings", m.token, buyListingBody(total), &resp)
	return resp.ID
}

// fundedAppUser 已通過實名、可用 initial USDT 的 App 使用者。
func (h *bizHarness) fundedAppUser(t *testing.T, initial string) int64 {
	t.Helper()
	uid := h.newAppUser(t)
	if _, _, err := h.wallets.Deposit(context.Background(), uid, bizCurrency, initial); err != nil {
		t.Fatal(err)
	}
	return uid
}

// usdtTotal 使用者 USDT 錢包的可用加鎖定；沒有錢包時為 0。
func (h *bizHarness) usdtTotal(t *testing.T, uid int64) decimal.Decimal {
	t.Helper()
	var total string
	if err := h.conn.QueryRowCtx(context.Background(), &total,
		`SELECT COALESCE(SUM(available_balance + frozen_balance), 0)::text FROM wallets WHERE user_id = $1 AND currency = $2`,
		uid, bizCurrency); err != nil {
		t.Fatal(err)
	}
	return decimal.RequireFromString(total)
}

// orderLedgers 訂單編號為 ref 的指定類型流水筆數。
func (h *bizHarness) orderLedgers(t *testing.T, orderID int64, ledgerType string) int64 {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE type = $2
		AND ref_order_no = (SELECT order_no FROM orders WHERE id = $1)`, orderID, ledgerType)
}

func (h *bizHarness) orderStatus(t *testing.T, orderID int64) string {
	t.Helper()
	var status string
	if err := h.conn.QueryRowCtx(context.Background(), &status, `SELECT status FROM orders WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	return status
}

func (h *bizHarness) mustTake(t *testing.T, uid, listingID int64, fiat string) int64 {
	t.Helper()
	order, err := h.takeListing(uid, listingID, fiat)
	if err != nil {
		t.Fatalf("take listing %d: %v", listingID, err)
	}
	return order.ID
}

// TestMerchantCreatesBuyListing 商家建立買幣掛單：不需要收款方式、不鎖定也不寫流水（沒有錢包時不建立錢包），
// 總量可超過目前餘額；掛單的收款帳戶為 NULL，出現在本人的掛單列表。
func TestMerchantCreatesBuyListing(t *testing.T) {
	h := newBuyBizHarness(t)

	empty := h.newActiveMerchantWithoutPaymentMethod(t)
	walletsBefore := h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1`, empty.appUserID)
	id := h.createBuyListing(t, empty, "100")
	if n := h.count(t, `SELECT COUNT(*) FROM listings WHERE id = $1 AND user_id = $2 AND type = 'buy' AND status = 'active'
		AND payment_method_id IS NULL AND total_amount = 100 AND remaining_amount = 100`, id, empty.appUserID); n != 1 {
		t.Fatal("buy listing row mismatch")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1`, empty.appUserID); n != walletsBefore {
		t.Fatalf("wallets of merchant changed from %d to %d", walletsBefore, n)
	}

	funded := h.newActiveMerchant(t, "50")
	ledgersBefore := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id WHERE w.user_id = $1`, funded.appUserID)
	h.createBuyListing(t, funded, "1000")
	h.requireBalance(t, "after buy listing", funded.appUserID, "50", "0")
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id WHERE w.user_id = $1`, funded.appUserID); n != ledgersBefore {
		t.Fatalf("ledgers changed from %d to %d", ledgersBefore, n)
	}

	var list app_interface.ListListingsResponse
	h.mustDo(t, http.MethodGet, "/merchant/listings", empty.token, nil, &list)
	if len(list.List) != 1 || list.List[0].ID != id || list.List[0].Type != "buy" {
		t.Fatalf("merchant listings = %+v", list.List)
	}
}

// TestTakeBuyListing 使用者吃買幣掛單：本人可用轉鎖定（流水 ref 為訂單編號），訂單為 matched、listing_type=buy，
// 使用者為賣方、商家為買方；可用額度不足時回 400，訂單、掛單剩餘量與錢包都不變。
func TestTakeBuyListing(t *testing.T) {
	h := newBuyBizHarness(t)
	m := h.newActiveMerchant(t, "100")
	listingID := h.createBuyListing(t, m, "100")

	user := h.fundedAppUser(t, "50")
	orderID := h.mustTake(t, user, listingID, "300")
	h.requireBalance(t, "user after take", user, "40", "10")
	h.requireBalance(t, "merchant after take", m.appUserID, "100", "0")
	if st := h.listingState(t, listingID); !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(90)) {
		t.Fatalf("remaining = %s, want 90", st.Remaining)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched' AND listing_type = 'buy'
		AND seller_id = $2 AND buyer_id = $3 AND release_deadline IS NOT NULL AND payment_method_id IS NULL`,
		orderID, user, m.appUserID); n != 1 {
		t.Fatal("buy order row mismatch")
	}
	if n := h.orderLedgers(t, orderID, "freeze"); n != 1 {
		t.Fatalf("freeze ledgers for order = %d, want 1", n)
	}

	poor := h.fundedAppUser(t, "5")
	_, err := h.takeListing(poor, listingID, "300")
	requireAppStatus(t, "take with insufficient balance", err, http.StatusBadRequest)
	h.requireBalance(t, "poor user", poor, "5", "0")
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE seller_id = $1 OR buyer_id = $1`, poor); n != 0 {
		t.Fatalf("orders of rejected taker = %d", n)
	}
	if st := h.listingState(t, listingID); !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(90)) {
		t.Fatalf("remaining after rejected take = %s, want 90", st.Remaining)
	}

	// 擁有者不可吃自己的買幣掛單。
	_, err = h.takeListing(m.appUserID, listingID, "300")
	requireAppStatus(t, "owner takes own buy listing", err, http.StatusBadRequest)
}

// TestBuyOrderReleaseByOwner 只有掛單擁有者（商家）可放行買幣訂單：吃單的使用者、第三人與其他商家一律 403 且餘額不變；
// 放行後使用者鎖定轉入商家可用，雙方合計守恆。賣幣訂單維持原行為（吃單者 403、商家可放行）。
// 商家訂單列表、詳情、處理紀錄與彙總包含買幣訂單，其他商家看不到。
func TestBuyOrderReleaseByOwner(t *testing.T) {
	h := newBuyBizHarness(t)
	ctx := context.Background()
	m, other := h.newActiveMerchantWithoutPaymentMethod(t), h.newActiveMerchant(t, "100")
	listingID := h.createBuyListing(t, m, "100")
	user, stranger := h.fundedAppUser(t, "50"), h.fundedAppUser(t, "50")

	orderID := h.mustTake(t, user, listingID, "300")
	totalBefore := h.usdtTotal(t, user).Add(h.usdtTotal(t, m.appUserID))

	requireAppStatus(t, "taker confirms", h.orderSvc.Confirm(ctx, user, orderID), http.StatusForbidden)
	requireAppStatus(t, "stranger confirms", h.orderSvc.Confirm(ctx, stranger, orderID), http.StatusForbidden)
	h.expectStatus(t, "other merchant confirms", http.StatusForbidden, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", orderID), other.token, nil)
	h.requireBalance(t, "user after rejected confirms", user, "40", "10")
	h.requireBalance(t, "stranger", stranger, "50", "0")
	if st := h.orderStatus(t, orderID); st != "matched" {
		t.Fatalf("order status after rejected confirms = %s", st)
	}

	// 其他商家看不到這筆訂單；擁有者的列表、詳情包含它。
	var otherOrders app_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders", other.token, nil, &otherOrders)
	if len(otherOrders.List) != 0 {
		t.Fatalf("other merchant sees %+v", otherOrders.List)
	}
	h.expectStatus(t, "other merchant detail", http.StatusNotFound, http.MethodGet, fmt.Sprintf("/merchant/orders/%d", orderID), other.token, nil)
	h.expectStatus(t, "other merchant logs", http.StatusNotFound, http.MethodGet, fmt.Sprintf("/merchant/orders/%d/logs", orderID), other.token, nil)
	var ownOrders app_interface.ListOrdersResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders?status=matched", m.token, nil, &ownOrders)
	if len(ownOrders.List) != 1 || ownOrders.List[0].ID != orderID || ownOrders.List[0].ListingType != "buy" || ownOrders.List[0].BuyerID != m.appUserID {
		t.Fatalf("owner orders = %+v", ownOrders.List)
	}

	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", orderID), m.token, nil, nil)
	h.requireBalance(t, "user after release", user, "40", "0")
	h.requireBalance(t, "merchant after release", m.appUserID, "10", "0")
	if got := h.usdtTotal(t, user).Add(h.usdtTotal(t, m.appUserID)); !got.Equal(totalBefore) {
		t.Fatalf("total changed from %s to %s", totalBefore, got)
	}
	if h.orderLedgers(t, orderID, "transfer_out") != 1 || h.orderLedgers(t, orderID, "transfer_in") != 1 {
		t.Fatal("release must write exactly one transfer pair")
	}

	var detail merchant_interface.OrderDetailResponse
	h.mustDo(t, http.MethodGet, fmt.Sprintf("/merchant/orders/%d", orderID), m.token, nil, &detail)
	if detail.ID != orderID || detail.Status != "completed" || detail.ListingType != "buy" || detail.ReceivingAccount != nil {
		t.Fatalf("owner detail = %+v", detail)
	}
	var logs merchant_interface.OrderLogsResponse
	h.mustDo(t, http.MethodGet, fmt.Sprintf("/merchant/orders/%d/logs", orderID), m.token, nil, &logs)
	if last := logs.List[len(logs.List)-1]; last.ToStatus != "completed" || last.OperatorType != "buyer" {
		t.Fatalf("release log = %+v, want completed by buyer", last)
	}
	var summary merchant_interface.OrderSummaryResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders/summary", m.token, nil, &summary)
	if summary.StatusCounts.Completed != 1 || len(summary.Listings) != 1 || summary.Listings[0].ListingID != listingID ||
		!decimal.RequireFromString(summary.Listings[0].SoldAmount).Equal(decimal.NewFromInt(10)) {
		t.Fatalf("owner summary = %+v", summary)
	}
	var otherSummary merchant_interface.OrderSummaryResponse
	h.mustDo(t, http.MethodGet, "/merchant/orders/summary", other.token, nil, &otherSummary)
	if otherSummary.StatusCounts.Completed != 0 || len(otherSummary.Listings) != 0 {
		t.Fatalf("other merchant summary = %+v", otherSummary)
	}

	// 賣幣訂單不受影響：吃單的買方 403，商家可放行。
	sellID := h.createListing(t, other, "50")
	sellOrder := h.mustTake(t, user, sellID, "300")
	requireAppStatus(t, "sell taker confirms", h.orderSvc.Confirm(ctx, user, sellOrder), http.StatusForbidden)
	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", sellOrder), other.token, nil, nil)
	h.requireBalance(t, "user after sell release", user, "50", "0")
}

// TestBuyOrderCancelReturnsFrozenOnce manual 管道的買幣訂單：使用者取消與商家取消都把使用者的鎖定退回可用一次、
// 還原掛單剩餘量；重複取消被拒且餘額不變。
func TestBuyOrderCancelReturnsFrozenOnce(t *testing.T) {
	h := newBuyBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "0")
	listingID := h.createBuyListing(t, m, "100")
	user := h.fundedAppUser(t, "50")

	for _, canceller := range []struct {
		name string
		uid  int64
	}{{"user", user}, {"merchant", m.appUserID}} {
		orderID := h.mustTake(t, user, listingID, "300")
		h.requireBalance(t, canceller.name+" before cancel", user, "40", "10")
		if err := h.orderSvc.Cancel(ctx, canceller.uid, app_interface.CancelOrderRequest{ID: orderID, Reason: "test"}); err != nil {
			t.Fatalf("%s cancel: %v", canceller.name, err)
		}
		requireAppStatus(t, canceller.name+" cancels again", h.orderSvc.Cancel(ctx, canceller.uid, app_interface.CancelOrderRequest{ID: orderID, Reason: "test"}), http.StatusBadRequest)
		h.requireBalance(t, canceller.name+" after cancel", user, "50", "0")
		if n := h.orderLedgers(t, orderID, "unfreeze"); n != 1 {
			t.Fatalf("%s: unfreeze ledgers = %d, want 1", canceller.name, n)
		}
		if st := h.listingState(t, listingID); !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(100)) {
			t.Fatalf("%s: remaining = %s, want 100", canceller.name, st.Remaining)
		}
	}
}

// TestBuyOrderConfirmCancelRace 同一筆買幣訂單的放行與取消並發：只有一方成功，使用者的鎖定只被轉出或退回一次，
// 雙方合計守恆。
func TestBuyOrderConfirmCancelRace(t *testing.T) {
	h := newBuyBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "0")
	listingID := h.createBuyListing(t, m, "1000")
	user := h.fundedAppUser(t, "100")
	total := h.usdtTotal(t, user).Add(h.usdtTotal(t, m.appUserID))

	for round := 0; round < 5; round++ {
		orderID := h.mustTake(t, user, listingID, "300")
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() { defer wg.Done(); errs[0] = h.orderSvc.Confirm(ctx, m.appUserID, orderID) }()
		go func() {
			defer wg.Done()
			errs[1] = h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: orderID, Reason: "race"})
		}()
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("round %d: confirm=%v cancel=%v, want exactly one success", round, errs[0], errs[1])
		}
		moved := h.orderLedgers(t, orderID, "transfer_out") + h.orderLedgers(t, orderID, "unfreeze")
		if moved != 1 {
			t.Fatalf("round %d: frozen moved %d times", round, moved)
		}
		if got := h.usdtTotal(t, user).Add(h.usdtTotal(t, m.appUserID)); !got.Equal(total) {
			t.Fatalf("round %d: total changed from %s to %s", round, total, got)
		}
	}
	if n := h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND currency = $2 AND frozen_balance = 0`, user, bizCurrency); n != 1 {
		t.Fatal("user still has frozen USDT after all races")
	}
}

// TestBuyOrderAfterDelistOrSuspension 買幣掛單下架或商家停權後，既有訂單仍可取消（還原已結束掛單的剩餘量不報錯）
// 與放行；下架與停權都不動商家錢包。
func TestBuyOrderAfterDelistOrSuspension(t *testing.T) {
	h := newBuyBizHarness(t)
	ctx := context.Background()

	t.Run("delisted", func(t *testing.T) {
		m := h.newActiveMerchant(t, "100")
		listingID := h.createBuyListing(t, m, "100")
		user := h.fundedAppUser(t, "50")
		cancelled, released := h.mustTake(t, user, listingID, "300"), h.mustTake(t, user, listingID, "300")

		h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/listings/%d/cancel", listingID), m.token, nil, nil)
		h.requireBalance(t, "merchant after delist", m.appUserID, "100", "0")
		if st := h.listingState(t, listingID); st.Status != "cancelled" {
			t.Fatalf("listing status = %s", st.Status)
		}

		if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: cancelled, Reason: "test"}); err != nil {
			t.Fatalf("cancel after delist: %v", err)
		}
		h.requireBalance(t, "user after cancel", user, "40", "10")
		h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", released), m.token, nil, nil)
		h.requireBalance(t, "user after release", user, "40", "0")
		h.requireBalance(t, "merchant after release", m.appUserID, "110", "0")
	})

	t.Run("suspended", func(t *testing.T) {
		m := h.newActiveMerchant(t, "100")
		listingID := h.createBuyListing(t, m, "100")
		user := h.fundedAppUser(t, "50")
		cancelled, released := h.mustTake(t, user, listingID, "300"), h.mustTake(t, user, listingID, "300")

		if err := h.admin.Suspend(ctx, h.superID, m.id); err != nil {
			t.Fatalf("suspend: %v", err)
		}
		h.requireBalance(t, "merchant after suspension", m.appUserID, "100", "0")
		if st := h.listingState(t, listingID); st.Status != "cancelled" {
			t.Fatalf("listing status = %s", st.Status)
		}

		if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: cancelled, Reason: "test"}); err != nil {
			t.Fatalf("cancel after suspension: %v", err)
		}
		h.requireBalance(t, "user after cancel", user, "40", "10")
		if err := h.orderSvc.Confirm(ctx, m.appUserID, released); err != nil {
			t.Fatalf("release after suspension: %v", err)
		}
		h.requireBalance(t, "user after release", user, "40", "0")
		h.requireBalance(t, "merchant after release", m.appUserID, "110", "0")
	})
}

// newBuyListing 由 payHarness 的商家賣方建立單價 30、總量 500 的買幣掛單。
func (h *payHarness) newBuyListing(t *testing.T, owner kycUser) int64 {
	t.Helper()
	resp, err := h.listings.Create(context.Background(), owner.id, listing_service.CreateInput{
		Type:           "buy",
		CryptoCurrency: "USDT",
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString("500"),
		Terms: listing_service.Terms{
			Price:        decimal.RequireFromString("30"),
			MinOrderFiat: decimal.RequireFromString("1"),
			MaxOrderFiat: decimal.RequireFromString("100000000"),
		},
	}, noListingGuard)
	if err != nil {
		t.Fatalf("create buy listing: %v", err)
	}
	return resp.ID
}

// takeBuy 使用者（p.buyer，以 App 路由）以 300 元出售 10 USDT 給買幣掛單。
func (h *payHarness) takeBuy(t *testing.T, p payParties, listingID int64) int64 {
	t.Helper()
	return h.createOrderOn(t, p, listingID, "300")
}

func (h *payHarness) requireUSDT(t *testing.T, label string, u kycUser, available, frozen string) {
	t.Helper()
	a, f := h.usdt(t, u)
	if !a.Equal(decimal.RequireFromString(available)) || !f.Equal(decimal.RequireFromString(frozen)) {
		t.Fatalf("%s: available/frozen = %s/%s, want %s/%s", label, a, f, available, frozen)
	}
}

func (h *payHarness) orderLedgerCount(t *testing.T, orderID int64, ledgerType string) int64 {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE type = $2
		AND ref_order_no = (SELECT order_no FROM orders WHERE id = $1)`, orderID, ledgerType)
}

// TestBuyOrderAppRelease 經 App 路由：掛單擁有者（商家）可放行買幣訂單，吃單的使用者與第三人 403 且餘額不變；
// 本版之前留下的 paid 買幣訂單擁有者與使用者都不可放行，錢包不變。
func TestBuyOrderAppRelease(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	listingID := h.newBuyListing(t, p.seller)

	orderID := h.takeBuy(t, p, listingID)
	h.requireUSDT(t, "user after take", p.buyer, "990", "10")
	h.requireUSDT(t, "merchant after take", p.seller, "500", "500")

	h.confirm(t, p.buyer.token, orderID, http.StatusForbidden)
	h.confirm(t, p.stranger.token, orderID, http.StatusForbidden)
	h.requireUSDT(t, "user after rejected confirms", p.buyer, "990", "10")
	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	h.requireUSDT(t, "user after release", p.buyer, "990", "0")
	h.requireUSDT(t, "merchant after release", p.seller, "510", "500")

	legacy := h.takeBuy(t, p, listingID)
	h.execSQL(t, `UPDATE orders SET status = 'paid', release_deadline = NULL WHERE id = $1`, legacy)
	h.confirm(t, p.seller.token, legacy, http.StatusBadRequest)
	h.confirm(t, p.buyer.token, legacy, http.StatusForbidden)
	h.requireUSDT(t, "user with legacy paid order", p.buyer, "980", "10")
	h.requireUSDT(t, "merchant with legacy paid order", p.seller, "510", "500")
	if st := h.orderStatusOf(t, legacy); st != "paid" {
		t.Fatalf("legacy order status = %s", st)
	}
}

// TestBuyOrderECPayCancellation 舊的綠界管道買幣訂單：掛單擁有者（商家）取消回既有的 400，使用者可取消；
// 營運強制取消把使用者鎖定退回一次，重複取消被拒且餘額不變。
func TestBuyOrderECPayCancellation(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	listingID := h.newBuyListing(t, p.seller)

	orderID := h.takeBuy(t, p, listingID)
	h.markLegacyECPay(t, orderID)
	h.want(t, "owner cancels ecpay order", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.seller.token, `{"reason":"x"}`)
	h.requireUSDT(t, "user after owner cancel", p.buyer, "990", "10")
	h.want(t, "user cancels", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)
	h.want(t, "user cancels again", http.StatusBadRequest, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)
	h.requireUSDT(t, "user after cancel", p.buyer, "1000", "0")
	if n := h.orderLedgerCount(t, orderID, "unfreeze"); n != 1 {
		t.Fatalf("unfreeze ledgers after user cancel = %d", n)
	}

	forced := h.takeBuy(t, p, listingID)
	if res := h.forceCancel(t, "cs", forced, forceCancelReason); res.status != http.StatusOK {
		t.Fatalf("force cancel: %d %s", res.status, res.raw)
	}
	if res := h.forceCancel(t, "cs", forced, forceCancelReason); res.status == http.StatusOK {
		t.Fatal("second force cancel must be rejected")
	}
	h.requireUSDT(t, "user after force cancel", p.buyer, "1000", "0")
	h.requireUSDT(t, "merchant after force cancel", p.seller, "500", "500")
	if n := h.orderLedgerCount(t, forced, "unfreeze"); n != 1 {
		t.Fatalf("unfreeze ledgers after force cancel = %d", n)
	}
}

// TestMarketListByType 市場列表：type 空值只回賣幣掛單、buy 只回買幣掛單、其他值 400；
// 商家完成單數以掛單擁有者計算（含買幣訂單）。
func TestMarketListByType(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	buyID := h.newBuyListing(t, p.seller)
	handler := handlers.NewListingHandler(h.listings)

	list := func(query string, want int) []app_interface.MarketListingItem {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.List(rec, httptest.NewRequest(http.MethodGet, "/app/listings"+query, nil))
		if rec.Code != want {
			t.Fatalf("GET /app/listings%s: got %d %s, want %d", query, rec.Code, rec.Body.String(), want)
		}
		var body struct {
			Data app_interface.ListMarketListingsResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data.List
	}
	ids := func(items []app_interface.MarketListingItem) []int64 {
		out := make([]int64, 0, len(items))
		for _, item := range items {
			out = append(out, item.ID)
		}
		return out
	}

	for _, query := range []string{"", "?type=sell"} {
		if got := ids(list(query, http.StatusOK)); len(got) != 1 || got[0] != p.listingID {
			t.Fatalf("market%s = %v, want only sell %d", query, got, p.listingID)
		}
	}
	if got := ids(list("?type=buy", http.StatusOK)); len(got) != 1 || got[0] != buyID {
		t.Fatalf("buy market = %v, want only %d", got, buyID)
	}
	list("?type=swap", http.StatusBadRequest)

	h.confirm(t, p.seller.token, h.takeBuy(t, p, buyID), http.StatusOK)
	if items := list("?type=buy", http.StatusOK); len(items) != 1 || items[0].CompletedOrders != 1 {
		t.Fatalf("buy market after completion = %+v", items)
	}
}

// TestMerchantWSReceivesBuyOrderEvents 買幣訂單的建立、放行與取消事件送到擁有者商家的連線，其他商家收不到。
func TestMerchantWSReceivesBuyOrderEvents(t *testing.T) {
	addr := os.Getenv(wsRedisEnv)
	if addr == "" {
		t.Skipf("%s not set; skipping merchant WebSocket integration test", wsRedisEnv)
	}
	e := newMerchantWSEnvOn(t, newKYCHarness(t, false).conn, addr)
	ctx := context.Background()

	owner, other := e.newActiveMerchant(t, "0"), e.newActiveMerchant(t, "0")
	listingID := e.createBuyListing(t, owner, "100")
	ownerConn, otherConn := e.connect(t, owner.token), e.connect(t, other.token)

	user := e.fundedAppUser(t, "50")
	completed := e.mustTake(t, user, listingID, "300")
	e.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", completed), owner.token, nil, nil)
	ownerConn.awaitStatuses(t, completed, "matched", "completed")

	cancelled := e.mustTake(t, user, listingID, "300")
	if err := e.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: cancelled, Reason: "test"}); err != nil {
		t.Fatal(err)
	}
	ownerConn.awaitStatuses(t, cancelled, "matched", "cancelled")

	otherConn.expectNoMessage(t, "merchant that does not own the buy listing")
}
