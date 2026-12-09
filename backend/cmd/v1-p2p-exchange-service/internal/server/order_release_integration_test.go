package server

// 依實付金額放行（issue #42）的整合測試：綠界通知經正式的回調路由、放行經 App 的 PUT /app/orders/:id/confirm，
// 資料庫為 payHarness 的暫存資料庫（TEST_DATABASE_DSN、TEST_REDIS_ADDR 未設定時略過）。
//
// 每個情境建立自己的賣方、買方與掛單（單價 30），斷言只針對該情境的資料。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
)

// 299 元以單價 30 換算的放行數量（18 位小數無條件捨去）與退回數量。
var (
	underReleased = decimal.RequireFromString("9.966666666666666666")
	underReturned = decimal.RequireFromString("0.033333333333333334")
	orderCrypto   = decimal.RequireFromString("10")
)

func noListingGuard(context.Context, sqlx.Session) error { return nil }

var gatewaySeq int64

// payOrder 買方以 ATM 付款，綠界查詢確認的實付金額為 amount；回傳付款的特店交易編號。
func (h *payHarness) payOrder(t *testing.T, p payParties, orderID, amount int64) string {
	t.Helper()
	form := h.startPayment(t, p, orderID, "atm")
	gatewaySeq++
	gatewayTradeNo := fmt.Sprintf("2612092%09d", gatewaySeq)
	h.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: amount, TradeStatus: ecpay.TradeStatusPaid})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(form.MerchantTradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
		t.Fatalf("notify = %q", body)
	}
	return form.MerchantTradeNo
}

// createOrderOn 買方在指定掛單以新台幣 fiat 下單。
func (h *payHarness) createOrderOn(t *testing.T, p payParties, listingID int64, fiat string) int64 {
	t.Helper()
	res := h.want(t, "create order", http.StatusOK, http.MethodPost, "/app/orders", p.buyer.token,
		fmt.Sprintf(`{"listingId":%d,"fiatAmount":%q}`, listingID, fiat))
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil || out.ID == 0 {
		t.Fatalf("decode order %s: %v", res.raw, err)
	}
	return out.ID
}

// listingWithTotal 賣方另建一張單價 30、總量 total 的賣出掛單。
func (h *payHarness) listingWithTotal(t *testing.T, seller kycUser, total string) int64 {
	t.Helper()
	resp, err := h.listings.Create(context.Background(), seller.id, listing_service.CreateInput{
		CryptoCurrency: "USDT",
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString(total),
		Terms: listing_service.Terms{
			Price:        decimal.RequireFromString("30"),
			MinOrderFiat: decimal.RequireFromString("1"),
			MaxOrderFiat: decimal.RequireFromString("100000000"),
		},
	}, noListingGuard)
	if err != nil {
		t.Fatalf("create listing: %v", err)
	}
	return resp.ID
}

func (h *payHarness) confirm(t *testing.T, token string, orderID int64, status int) {
	t.Helper()
	h.want(t, "confirm", status, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), token, "")
}

func (h *payHarness) amount(t *testing.T, query string, args ...any) decimal.Decimal {
	t.Helper()
	var s *string
	if err := h.db.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if s == nil {
		return decimal.Zero
	}
	return decimal.RequireFromString(*s)
}

func (h *payHarness) usdt(t *testing.T, u kycUser) (available, frozen decimal.Decimal) {
	t.Helper()
	var a, f string
	if err := h.db.QueryRow(context.Background(), `SELECT available_balance::text, frozen_balance::text FROM wallets
		WHERE user_id = $1 AND currency = 'USDT'`, u.id).Scan(&a, &f); err != nil {
		t.Fatal(err)
	}
	return decimal.RequireFromString(a), decimal.RequireFromString(f)
}

// orderAmounts App 訂單詳情的三個金額欄位（null 為 nil）。
type orderAmounts struct {
	Status           string  `json:"status"`
	PaidAmount       *string `json:"paidAmount"`
	ReleasableAmount *string `json:"releasableAmount"`
	ReleasedAmount   *string `json:"releasedAmount"`
}

func (h *payHarness) orderAmounts(t *testing.T, p payParties, orderID int64) orderAmounts {
	t.Helper()
	res := h.want(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
	for _, key := range []string{`"paidAmount":`, `"releasableAmount":`, `"releasedAmount":`} {
		if !strings.Contains(string(res.data), key) {
			t.Fatalf("detail lacks %s: %s", key, res.raw)
		}
	}
	var out orderAmounts
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func requireField(t *testing.T, label string, got *string, want string) {
	t.Helper()
	if want == "" {
		if got != nil {
			t.Fatalf("%s = %q, want null", label, *got)
		}
		return
	}
	if got == nil || !decimal.RequireFromString(*got).Equal(decimal.RequireFromString(want)) {
		t.Fatalf("%s = %v, want %s", label, got, want)
	}
}

// assertReleaseInvariants 放行後的帳務不變量（本檔情境的參與者沒有其他鎖定來源）：
//   - 每筆 completed 訂單：released_amount = min(crypto_amount, 實付金額 / 單價 無條件捨去到 18 位)（manual 為 crypto_amount），
//     託管放行紀錄合計 = released，退回紀錄合計 = crypto - released；
//   - 賣方鎖定 = active / paused 掛單剩餘量 + 進行中訂單數量；
//   - active / paused 掛單：剩餘量 + 進行中訂單數量 + 已完成訂單的放行數量 = 總量；
//   - 買方可用 = 初始 1000 + 已放行數量；三人總額不變；錢包餘額與流水一致。
func (h *payHarness) assertReleaseInvariants(t *testing.T, p payParties) {
	t.Helper()
	if n := h.count(t, `SELECT COUNT(*) FROM orders o WHERE o.seller_id = $1 AND o.status = 'completed' AND (
		o.released_amount IS NULL
		OR o.released_amount <> CASE WHEN o.paid_amount IS NULL THEN o.crypto_amount
		     ELSE LEAST(o.crypto_amount, TRUNC(o.paid_amount * 1000000000000000000 / o.price) * 0.000000000000000001) END
		OR o.released_amount <> COALESCE((SELECT SUM(amount) FROM escrow_records e WHERE e.order_id = o.id AND e.action = 'release'), 0)
		OR o.crypto_amount - o.released_amount <> COALESCE((SELECT SUM(amount) FROM escrow_records e WHERE e.order_id = o.id AND e.action = 'refund'), 0))`,
		p.seller.id); n != 0 {
		t.Fatalf("%d completed orders with inconsistent released amount or escrow records", n)
	}
	reserved := h.amount(t, `SELECT (
		  COALESCE((SELECT SUM(remaining_amount) FROM listings WHERE user_id = $1 AND status IN ('active', 'paused')), 0)
		+ COALESCE((SELECT SUM(crypto_amount) FROM orders WHERE seller_id = $1 AND status IN ('matched', 'paid', 'releasing')), 0))::text`, p.seller.id)
	if _, frozen := h.usdt(t, p.seller); !frozen.Equal(reserved) {
		t.Fatalf("seller frozen %s, listings and active orders reserve %s", frozen, reserved)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM listings l WHERE l.user_id = $1 AND l.status IN ('active', 'paused') AND
		l.remaining_amount
		+ COALESCE((SELECT SUM(crypto_amount) FROM orders WHERE listing_id = l.id AND status IN ('matched', 'paid', 'releasing')), 0)
		+ COALESCE((SELECT SUM(released_amount) FROM orders WHERE listing_id = l.id AND status = 'completed'), 0) <> l.total_amount`,
		p.seller.id); n != 0 {
		t.Fatalf("%d open listings not conserved", n)
	}
	released := h.amount(t, `SELECT SUM(released_amount)::text FROM orders WHERE buyer_id = $1 AND status = 'completed'`, p.buyer.id)
	if avail, frozen := h.usdt(t, p.buyer); !avail.Equal(decimal.NewFromInt(1000).Add(released)) || !frozen.IsZero() {
		t.Fatalf("buyer %s/%s, want available 1000 + released %s", avail, frozen, released)
	}
	var total decimal.Decimal
	for _, u := range []kycUser{p.seller, p.buyer, p.stranger} {
		avail, frozen := h.usdt(t, u)
		if avail.IsNegative() || frozen.IsNegative() {
			t.Fatalf("user %d negative balance %s/%s", u.id, avail, frozen)
		}
		total = total.Add(avail).Add(frozen)
		if n := h.count(t, `SELECT COUNT(*) FROM wallets w WHERE w.user_id = $1 AND w.currency = 'USDT' AND (
			w.available_balance <> COALESCE((SELECT SUM(amount) FROM wallet_ledgers WHERE wallet_id = w.id
			                                 AND type IN ('deposit', 'transfer_in', 'freeze', 'unfreeze')), 0)
			OR w.frozen_balance <> COALESCE((SELECT SUM(-amount) FROM wallet_ledgers WHERE wallet_id = w.id AND type IN ('freeze', 'unfreeze')), 0)
			                     + COALESCE((SELECT SUM(amount) FROM wallet_ledgers WHERE wallet_id = w.id AND type = 'transfer_out'), 0))`,
			u.id); n != 0 {
			t.Fatalf("user %d wallet does not match its ledger", u.id)
		}
	}
	if !total.Equal(decimal.NewFromInt(3000)) {
		t.Fatalf("total USDT %s, want 3000", total)
	}
}

// TestUnderpaidOrderPartialRelease 少付：放行實付金額換算的數量，其餘依掛單狀態退回（active / paused 還原剩餘量，
// 已下架則解除賣方鎖定）；released + returned = crypto_amount，帳務與流水一致。
func TestUnderpaidOrderPartialRelease(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()

	for _, listingState := range []string{"active", "paused", "cancelled"} {
		t.Run(listingState, func(t *testing.T) {
			p := h.parties(t)
			orderID := h.createOrder(t, p)
			h.payOrder(t, p, orderID, 299)

			got := h.orderAmounts(t, p, orderID)
			if got.Status != "paid" {
				t.Fatalf("status = %s", got.Status)
			}
			requireField(t, "paidAmount", got.PaidAmount, "299")
			requireField(t, "releasableAmount", got.ReleasableAmount, underReleased.String())
			requireField(t, "releasedAmount", got.ReleasedAmount, "")
			if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'paid'
				AND remark LIKE '%少付%'`, orderID); n != 1 {
				t.Fatal("paid status log must note the underpayment")
			}

			switch listingState {
			case "paused":
				if err := h.listings.Pause(ctx, p.seller.id, p.listingID, noListingGuard); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				if err := h.listings.Cancel(ctx, p.seller.id, p.listingID, noListingGuard); err != nil {
					t.Fatal(err)
				}
			}
			h.assertReleaseInvariants(t, p)
			h.confirm(t, p.buyer.token, orderID, http.StatusForbidden)
			h.confirm(t, p.seller.token, orderID, http.StatusOK)

			got = h.orderAmounts(t, p, orderID)
			if got.Status != "completed" {
				t.Fatalf("status = %s", got.Status)
			}
			requireField(t, "paidAmount", got.PaidAmount, "299")
			requireField(t, "releasableAmount", got.ReleasableAmount, "")
			requireField(t, "releasedAmount", got.ReleasedAmount, underReleased.String())
			if r := h.amount(t, `SELECT (crypto_amount - released_amount)::text FROM orders WHERE id = $1`, orderID); !r.Equal(underReturned) ||
				!underReleased.Add(underReturned).Equal(orderCrypto) {
				t.Fatalf("returned = %s", r)
			}
			if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'completed'
				AND operator_type = 'seller' AND remark LIKE '%部分放行%'`, orderID); n != 1 {
				t.Fatal("completed status log must note the partial release")
			}

			var status string
			var remaining decimal.Decimal
			if err := h.db.QueryRow(ctx, `SELECT status, remaining_amount FROM listings WHERE id = $1`, p.listingID).Scan(&status, &remaining); err != nil {
				t.Fatal(err)
			}
			_, sellerFrozen := h.usdt(t, p.seller)
			switch listingState {
			case "active", "paused":
				if status != listingState || !remaining.Equal(decimal.NewFromInt(490).Add(underReturned)) {
					t.Fatalf("listing %s remaining %s", status, remaining)
				}
			case "cancelled":
				if status != "cancelled" || !sellerFrozen.IsZero() {
					t.Fatalf("cancelled listing %s, seller frozen %s, want 0", status, sellerFrozen)
				}
			}
			h.assertReleaseInvariants(t, p)
		})
	}
}

// TestFullOverAndManualRelease 足額與多付放行訂單數量（多付記一筆異常，重送不重複轉換）；manual 訂單放行訂單數量；
// 已放行的訂單再次放行被拒且不重複轉帳。
func TestFullOverAndManualRelease(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)

	full := h.createOrder(t, p)
	h.payOrder(t, p, full, 300)
	got := h.orderAmounts(t, p, full)
	requireField(t, "full paidAmount", got.PaidAmount, "300")
	requireField(t, "full releasableAmount", got.ReleasableAmount, "10")
	h.confirm(t, p.seller.token, full, http.StatusOK)

	over := h.createOrder(t, p)
	overTradeNo := h.payOrder(t, p, over, 301)
	gatewayTradeNo := fmt.Sprintf("2612092%09d", gatewaySeq)
	for i := 0; i < 3; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(overTradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
			t.Fatalf("resend = %q", body)
		}
	}
	if n := h.anomalyCount(t, overTradeNo, "amount_mismatch"); n != 1 {
		t.Fatalf("overpaid anomalies = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'paid'`, over); n != 1 {
		t.Fatalf("paid transitions = %d", n)
	}
	got = h.orderAmounts(t, p, over)
	requireField(t, "over paidAmount", got.PaidAmount, "301")
	requireField(t, "over releasableAmount", got.ReleasableAmount, "10")
	h.confirm(t, p.seller.token, over, http.StatusOK)

	h.cfg.ECPay.PublicBaseURL = ""
	manual := h.createOrder(t, p)
	h.cfg.ECPay.PublicBaseURL = payTestPublicBase
	h.want(t, "manual pay", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/pay", manual), p.buyer.token, "")
	got = h.orderAmounts(t, p, manual)
	requireField(t, "manual paidAmount", got.PaidAmount, "")
	requireField(t, "manual releasableAmount", got.ReleasableAmount, "10")
	h.confirm(t, p.seller.token, manual, http.StatusOK)

	for _, id := range []int64{full, over, manual} {
		got := h.orderAmounts(t, p, id)
		requireField(t, "releasedAmount", got.ReleasedAmount, "10")
		if n := h.count(t, `SELECT COUNT(*) FROM escrow_records WHERE order_id = $1 AND action = 'refund'`, id); n != 0 {
			t.Fatalf("order %d: full release must not refund", id)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'completed' AND remark IS NULL`, id); n != 1 {
			t.Fatalf("order %d: full release log", id)
		}
		res := h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", id), p.seller.token, "")
		if res.status == http.StatusOK {
			t.Fatalf("order %d: second confirm succeeded", id)
		}
	}
	h.assertReleaseInvariants(t, p)
}

// TestSecondPaymentAfterUnderpaymentIsLate 少付轉為 paid 後，同訂單另一筆付款嘗試的付款記為逾期付款，實付金額不變。
func TestSecondPaymentAfterUnderpaymentIsLate(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	atm := h.startPayment(t, p, orderID, "atm")
	credit := h.startPayment(t, p, orderID, "credit")

	h.gateway.SetTrade(credit.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612093000000001", TradeAmt: 299, TradeStatus: ecpay.TradeStatusPaid})
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(credit.MerchantTradeNo, "2612093000000001", 300), true); body != "1|OK" {
		t.Fatalf("first payment = %q", body)
	}
	h.gateway.SetTrade(atm.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612093000000002", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 2; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(atm.MerchantTradeNo, "2612093000000002", 300), true); body != "1|OK" {
			t.Fatalf("second payment = %q", body)
		}
	}
	if n := h.anomalyCount(t, atm.MerchantTradeNo, "late_payment"); n != 1 {
		t.Fatalf("late anomalies = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'paid' AND paid_amount = 299`, orderID); n != 1 {
		t.Fatal("second payment changed the order")
	}
	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	if r := h.amount(t, `SELECT released_amount::text FROM orders WHERE id = $1`, orderID); !r.Equal(underReleased) {
		t.Fatalf("released = %s", r)
	}
	h.assertReleaseInvariants(t, p)
}

// TestConcurrentConfirmReleasesOnce 同一訂單並發放行只成功一次，只轉帳、退回一次。
func TestConcurrentConfirmReleasesOnce(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	h.payOrder(t, p, orderID, 299)

	statuses := make([]int, 8)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			statuses[i] = h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), p.seller.token, "").status
		}(i)
	}
	close(start)
	wg.Wait()
	ok := 0
	for _, s := range statuses {
		if s == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("successful confirms = %d (%v)", ok, statuses)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM escrow_records WHERE order_id = $1 AND action IN ('release', 'refund')`, orderID); n != 2 {
		t.Fatalf("escrow records = %d, want one release and one refund", n)
	}
	h.assertReleaseInvariants(t, p)
}

// TestConfirmRacesListingCancel 放行與下架掛單的先後與並發：無論順序，訂單放行一次、掛單為 cancelled，
// 賣方鎖定歸零（退回數量在下架前還原到剩餘量後解除，或在下架後直接解除）。
func TestConfirmRacesListingCancel(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()

	settle := func(t *testing.T, p payParties, orderID int64) {
		t.Helper()
		if s := h.orderStatus(t, orderID); s != "completed" {
			t.Fatalf("order status = %s", s)
		}
		var status string
		if err := h.db.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1`, p.listingID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if _, frozen := h.usdt(t, p.seller); status != "cancelled" || !frozen.IsZero() {
			t.Fatalf("listing %s, seller frozen %s", status, frozen)
		}
		if r := h.amount(t, `SELECT released_amount::text FROM orders WHERE id = $1`, orderID); !r.Equal(underReleased) {
			t.Fatalf("released = %s", r)
		}
		h.assertReleaseInvariants(t, p)
	}

	t.Run("confirm then cancel", func(t *testing.T) {
		p := h.parties(t)
		orderID := h.createOrder(t, p)
		h.payOrder(t, p, orderID, 299)
		h.confirm(t, p.seller.token, orderID, http.StatusOK)
		if err := h.listings.Cancel(ctx, p.seller.id, p.listingID, noListingGuard); err != nil {
			t.Fatal(err)
		}
		settle(t, p, orderID)
	})

	t.Run("cancel then confirm", func(t *testing.T) {
		p := h.parties(t)
		orderID := h.createOrder(t, p)
		h.payOrder(t, p, orderID, 299)
		if err := h.listings.Cancel(ctx, p.seller.id, p.listingID, noListingGuard); err != nil {
			t.Fatal(err)
		}
		h.confirm(t, p.seller.token, orderID, http.StatusOK)
		settle(t, p, orderID)
	})

	t.Run("concurrent", func(t *testing.T) {
		for round := 0; round < 4; round++ {
			p := h.parties(t)
			orderID := h.createOrder(t, p)
			h.payOrder(t, p, orderID, 299)
			var wg sync.WaitGroup
			start := make(chan struct{})
			var confirmStatus int
			var cancelErr error
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				confirmStatus = h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), p.seller.token, "").status
			}()
			go func() {
				defer wg.Done()
				<-start
				cancelErr = h.listings.Cancel(ctx, p.seller.id, p.listingID, noListingGuard)
			}()
			close(start)
			wg.Wait()
			if confirmStatus != http.StatusOK || cancelErr != nil {
				t.Fatalf("round %d: confirm %d, cancel %v", round, confirmStatus, cancelErr)
			}
			settle(t, p, orderID)
		}
	})
}

// TestLastUnderpaidOrderKeepsListingOpen 最後一筆訂單少付放行後，退回的數量使掛單仍有剩餘量，掛單不轉為 completed；
// 足額放行最後一筆訂單的掛單照常轉為 completed。
func TestLastUnderpaidOrderKeepsListingOpen(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	ctx := context.Background()

	under := h.listingWithTotal(t, p.seller, "10")
	full := h.listingWithTotal(t, p.seller, "10")
	underOrder := h.createOrderOn(t, p, under, "300")
	fullOrder := h.createOrderOn(t, p, full, "300")
	h.payOrder(t, p, underOrder, 299)
	h.payOrder(t, p, fullOrder, 300)
	h.confirm(t, p.seller.token, underOrder, http.StatusOK)
	h.confirm(t, p.seller.token, fullOrder, http.StatusOK)

	for id, want := range map[int64]struct {
		status    string
		remaining decimal.Decimal
	}{under: {"active", underReturned}, full: {"completed", decimal.Zero}} {
		var status string
		var remaining decimal.Decimal
		if err := h.db.QueryRow(ctx, `SELECT status, remaining_amount FROM listings WHERE id = $1`, id).Scan(&status, &remaining); err != nil {
			t.Fatal(err)
		}
		if status != want.status || !remaining.Equal(want.remaining) {
			t.Fatalf("listing %d: %s %s, want %s %s", id, status, remaining, want.status, want.remaining)
		}
	}
	h.assertReleaseInvariants(t, p)
}

// TestUnreleasableAmountStaysMatched 實付金額不為正（換算放行數量為 0）：訂單維持 matched、不寫實付金額，
// 記一筆金額不符異常（重送不重複），之後照常逾時並還原掛單。
func TestUnreleasableAmountStaysMatched(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	ctx := context.Background()

	for i, amount := range []int64{0, -300} {
		orderID := h.createOrder(t, p)
		form := h.startPayment(t, p, orderID, "atm")
		gatewayTradeNo := fmt.Sprintf("26120940%08d", i)
		h.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: amount, TradeStatus: ecpay.TradeStatusPaid})
		for j := 0; j < 2; j++ {
			if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(form.MerchantTradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
				t.Fatalf("amount %d: notify = %q", amount, body)
			}
		}
		if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched' AND paid_amount IS NULL AND paid_at IS NULL`, orderID); n != 1 {
			t.Fatalf("amount %d: order changed", amount)
		}
		if n := h.anomalyCount(t, form.MerchantTradeNo, "amount_mismatch"); n != 1 {
			t.Fatalf("amount %d: anomalies = %d", amount, n)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE merchant_trade_no = $1 AND status = 'pending'`, form.MerchantTradeNo); n != 1 {
			t.Fatalf("amount %d: payment must stay pending", amount)
		}
		if _, err := h.db.Exec(ctx, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 second' WHERE id = $1`, orderID); err != nil {
			t.Fatal(err)
		}
		if err := order_service.ProcessExpiredOrders(ctx, h.expired); err != nil {
			t.Fatal(err)
		}
		if s := h.orderStatus(t, orderID); s != "timeout" {
			t.Fatalf("amount %d: status = %s", amount, s)
		}
	}
	h.assertListingConserved(t, p)
	h.assertReleaseInvariants(t, p)
}

// TestSimulatedPaymentIgnoredInProMode 服務模式為正式（pro）時，即使設定接受模擬付款，模擬付款通知也不查詢、不轉狀態、不入帳；
// 非正式模式且設定接受時照常處理。
func TestSimulatedPaymentIgnoredInProMode(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	ctx := context.Background()
	h.cfg.ECPay.AllowSimulatedPaid = true

	orderID := h.createOrder(t, p)
	form := h.startPayment(t, p, orderID, "atm")
	h.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: "2612095000000001", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	simulated := func(tradeNo, gatewayTradeNo string, amount int64) map[string]string {
		f := paidNotify(tradeNo, gatewayTradeNo, amount)
		f["SimulatePaid"] = "1"
		return f
	}

	if _, err := h.db.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
		VALUES ($1, 'TWD', 1000, 'P000000000000501', 'pending')`, p.buyer.id); err != nil {
		t.Fatal(err)
	}
	h.gateway.SetTrade("P000000000000501", ecpaytest.Trade{TradeNo: "2612095000000002", TradeAmt: 1000, TradeStatus: ecpay.TradeStatusPaid})

	h.cfg.Mode = "pro"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", simulated(form.MerchantTradeNo, "2612095000000001", 300), true); body != "1|OK" {
		t.Fatalf("pro order notify = %q", body)
	}
	if body := h.postWebhook(t, "/webhook/ecpay/notify", simulated("P000000000000501", "2612095000000002", 1000), true); body != "1|OK" {
		t.Fatalf("pro deposit notify = %q", body)
	}
	if h.gateway.Queries(form.MerchantTradeNo) != 0 || h.gateway.Queries("P000000000000501") != 0 {
		t.Fatal("simulated payments must not be queried in pro mode")
	}
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("pro mode: order status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = 'P000000000000501' AND status = 'pending'`); n != 1 {
		t.Fatal("pro mode: simulated deposit credited")
	}

	h.cfg.Mode = "dev"
	if body := h.postWebhook(t, "/webhook/ecpay/order-notify", simulated(form.MerchantTradeNo, "2612095000000001", 300), true); body != "1|OK" {
		t.Fatalf("dev order notify = %q", body)
	}
	if s := h.orderStatus(t, orderID); s != "paid" {
		t.Fatalf("dev mode with the flag on: order status = %s", s)
	}
}
