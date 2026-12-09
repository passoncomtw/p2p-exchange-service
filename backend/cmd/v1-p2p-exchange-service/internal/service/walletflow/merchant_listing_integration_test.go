package walletflow

// 商家掛單與營運掛單管理（issue #40）的 PostgreSQL 整合測試，沿用 flow_integration_test.go 的 harness 與 TEST_DATABASE_DSN。
// 每個情境都檢查額度守恆、流水與不變量（I1：鎖定 = 有效掛單剩餘量 + 進行中訂單數量；I2：0 <= 剩餘量 <= 總量）。

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	apierrors "p2p-exchange/internal/errors"
)

const listingNotAvailable = "listing is not available"

func (h *harness) merchantAdmin() merchant_admin_service.MerchantAdminService {
	return merchant_admin_service.New(config.MerchantSettings{Enabled: true}, merchantrepo.New(h.conn), listingrepo.New(h.conn), h.wallets, nil, nil)
}

func (h *harness) merchantIDOf(t *testing.T, u user) int64 {
	t.Helper()
	return h.count(t, `SELECT id FROM merchants WHERE app_user_id = $1`, u.id)
}

func terms(price string) listing_service.Terms {
	return listing_service.Terms{
		Price:        decimal.RequireFromString(price),
		MinOrderFiat: decimal.RequireFromString("1"),
		MaxOrderFiat: decimal.RequireFromString("100000000"),
	}
}

// requireNoServerError 並發情境中允許的失敗只有 4xx 的業務拒絕；5xx 或非 AppError（例如資料庫死結）一律視為失敗。
func requireNoServerError(t *testing.T, label string, err error) {
	t.Helper()
	if err == nil {
		return
	}
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code >= 500 {
		t.Fatalf("%s: unexpected error (possible deadlock): %v", label, err)
	}
}

// unfreezesOf 使用者的解除鎖定流水：ref -> 金額；同一 ref 出現兩次代表重複解除，直接失敗。
func (h *harness) unfreezesOf(t *testing.T, label string, u user) map[string]decimal.Decimal {
	t.Helper()
	out := map[string]decimal.Decimal{}
	for _, l := range h.ledgers(t, u) {
		if l.Type != "unfreeze" {
			continue
		}
		if _, dup := out[l.Ref]; dup {
			t.Fatalf("%s: ref %s unfrozen twice for user %d", label, l.Ref, u.id)
		}
		out[l.Ref] = decimal.RequireFromString(l.Amount)
	}
	return out
}

func sum(m map[string]decimal.Decimal) decimal.Decimal {
	total := decimal.Zero
	for _, v := range m {
		total = total.Add(v)
	}
	return total
}

func runConcurrently(fns ...func()) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, fn := range fns {
		wg.Add(1)
		go func(fn func()) {
			defer wg.Done()
			<-start
			fn()
		}(fn)
	}
	close(start)
	wg.Wait()
}

// TestTakeRequiresTradableListing 可成交條件由吃單交易強制：一般使用者的掛單、本版之前的 buy 掛單、暫停中的掛單、
// 停權或待開通商家的掛單一律回 400 且不留下任何資料；市場列表也不含這些掛單。恢復上架後可再吃單。
func TestTakeRequiresTradableListing(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	merchant, taker := h.newUser(t, "1000"), h.newUser(t, "0")
	nonMerchant, legacyBuyer := h.newUser(t, "0"), h.newUser(t, "0")
	suspendedOwner, pendingOwner := h.newUser(t, "100"), h.newUser(t, "100")

	tradable := h.createSellListing(t, merchant, "100")
	paused := h.createSellListing(t, merchant, "100")
	if err := h.listingSvc.Pause(ctx, merchant.id, paused, h.merchantGuard(merchant.id)); err != nil {
		t.Fatalf("pause: %v", err)
	}
	suspendedListing := h.createSellListing(t, suspendedOwner, "100")
	h.exec(t, `UPDATE merchants SET status = 'suspended', status_before_suspend = 'active' WHERE app_user_id = $1`, suspendedOwner.id)
	pendingListing := h.createSellListing(t, pendingOwner, "100")
	h.exec(t, `UPDATE merchants SET status = 'pending', must_change_password = TRUE WHERE app_user_id = $1`, pendingOwner.id)

	rejected := map[string]int64{
		"non-merchant listing": h.insertLegacyListing(t, nonMerchant, "sell", "TWD", "100"),
		"legacy buy listing":   h.insertLegacyListing(t, legacyBuyer, "buy", "TWD", "100"),
		"paused listing":       paused,
		"suspended merchant":   suspendedListing,
		"pending merchant":     pendingListing,
	}
	for name, id := range rejected {
		before := h.snapshotOf(t, taker)
		requireAppError(t, "take "+name, h.tryOrder(taker, id, "300"), 400, listingNotAvailable)
		h.requireUnchanged(t, name, taker, before)
		if l := h.listing(t, id); !decimal.RequireFromString(l.Remaining).Equal(decimal.NewFromInt(100)) {
			t.Fatalf("%s: remaining changed to %s", name, l.Remaining)
		}
	}

	market, err := h.listingSvc.ListMarket(ctx, app_interface.ListListingsRequest{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	inMarket := map[int64]app_interface.MarketListingItem{}
	for _, item := range market.List {
		inMarket[item.ID] = item
	}
	if item, ok := inMarket[tradable]; !ok || item.MerchantName == "" {
		t.Fatalf("tradable listing missing from market or without merchant name: %+v", item)
	}
	for name, id := range rejected {
		if _, ok := inMarket[id]; ok {
			t.Fatalf("%s %d is listed in the market", name, id)
		}
	}

	// 恢復上架後可吃單；成交後市場列表的商家完成單數增加。
	if err := h.listingSvc.Resume(ctx, merchant.id, paused, h.merchantGuard(merchant.id)); err != nil {
		t.Fatalf("resume: %v", err)
	}
	o := h.placeOrder(t, taker, paused, "300")
	h.mustPay(t, taker, o)
	if err := h.orderSvc.Confirm(ctx, merchant.id, o.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	item, err := h.listingSvc.Get(ctx, tradable)
	if err != nil {
		t.Fatal(err)
	}
	if item.CompletedOrders != 1 {
		t.Fatalf("completedOrders = %d, want 1", item.CompletedOrders)
	}
	h.requireConsistent(t, "after tradable checks", merchant, taker, suspendedOwner, pendingOwner)
}

// TestPriceChangeKeepsExistingOrders 修改單價只影響之後的訂單；既有訂單的單價與法幣金額不變，放行數量不變。
// 修改條件同樣受系統單筆上下限限制，非本人或已下架的掛單不可修改。
func TestPriceChangeKeepsExistingOrders(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer, other := h.newUser(t, "1000"), h.newUser(t, "0"), h.newUser(t, "0")
	id := h.createSellListing(t, seller, "100")

	type priced struct {
		Price string `db:"price"`
		Fiat  string `db:"fiat_amount"`
	}
	priceOf := func(o placedOrder) (decimal.Decimal, decimal.Decimal) {
		var p priced
		if err := h.conn.QueryRowCtx(ctx, &p, `SELECT price::text, fiat_amount::text FROM orders WHERE id = $1`, o.id); err != nil {
			t.Fatal(err)
		}
		return decimal.RequireFromString(p.Price), decimal.RequireFromString(p.Fiat)
	}

	first := h.placeOrder(t, buyer, id, "300")
	if err := h.listingSvc.UpdateTerms(ctx, seller.id, id, terms("35"), h.merchantGuard(seller.id)); err != nil {
		t.Fatalf("update terms: %v", err)
	}
	if price, fiat := priceOf(first); !price.Equal(decimal.NewFromInt(30)) || !fiat.Equal(decimal.NewFromInt(300)) {
		t.Fatalf("existing order price/fiat = %s/%s, want 30/300", price, fiat)
	}
	second := h.placeOrder(t, buyer, id, "350")
	if price, fiat := priceOf(second); !price.Equal(decimal.NewFromInt(35)) || !fiat.Equal(decimal.NewFromInt(350)) {
		t.Fatalf("new order price/fiat = %s/%s, want 35/350", price, fiat)
	}

	h.mustPay(t, buyer, first)
	if err := h.orderSvc.Confirm(ctx, seller.id, first.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	h.requireBalance(t, "buyer after confirm", buyer, "10", "0")

	low := terms("35")
	low.MinOrderFiat = decimal.RequireFromString("0.5")
	requireAppError(t, "min below system minimum", h.listingSvc.UpdateTerms(ctx, seller.id, id, low, h.merchantGuard(seller.id)), 400, "")
	requireAppError(t, "too many price decimals", h.listingSvc.UpdateTerms(ctx, seller.id, id, terms("35.123456789"), h.merchantGuard(seller.id)), 400, "")
	h.promoteToMerchant(t, other)
	requireAppError(t, "other merchant", h.listingSvc.UpdateTerms(ctx, other.id, id, terms("40"), h.merchantGuard(other.id)), 403, "")
	if err := h.cancelListing(ctx, seller, id); err != nil {
		t.Fatalf("cancel listing: %v", err)
	}
	requireAppError(t, "cancelled listing", h.listingSvc.UpdateTerms(ctx, seller.id, id, terms("40"), h.merchantGuard(seller.id)), 400, "")
	h.requireConsistent(t, "after price change", seller, buyer)
}

// TestListingCancelRacesOrderRelease 下架掛單與訂單取消 / 逾時並發（多輪）：兩者都成功，同一額度只解除一次，
// 解除總額恰為掛單總量；下架先生效時剩餘量不再還原。
func TestListingCancelRacesOrderRelease(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for _, path := range []string{"cancel", "timeout"} {
		for round := 0; round < 8; round++ {
			label := fmt.Sprintf("%s round %d", path, round)
			seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
			id := h.createSellListing(t, seller, "100")
			o := h.placeOrder(t, buyer, id, "900")
			if path == "timeout" {
				h.exec(t, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, o.id)
			}

			var cancelErr, releaseErr error
			runConcurrently(
				func() { cancelErr = h.cancelListing(ctx, seller, id) },
				func() {
					if path == "cancel" {
						releaseErr = h.cancelOrder(buyer.id, o)
					} else {
						releaseErr = order_service.ProcessExpiredOrders(ctx, h.expired)
					}
				},
			)
			if cancelErr != nil || releaseErr != nil {
				t.Fatalf("%s: listing cancel %v, release %v", label, cancelErr, releaseErr)
			}

			wantOrder := map[string]string{"cancel": "cancelled", "timeout": "timeout"}[path]
			if got := h.orderStatus(t, o.id); got != wantOrder {
				t.Fatalf("%s: order status %s, want %s", label, got, wantOrder)
			}
			unfreezes := h.unfreezesOf(t, label, seller)
			l := h.listing(t, id)
			switch len(unfreezes) {
			case 1: // 訂單先釋放（剩餘量還原為 100），下架一次解除 100。
				h.requireListing(t, label, id, "cancelled", "100")
			case 2: // 先下架（解除剩餘 70），訂單釋放再解除 30。
				h.requireListing(t, label, id, "cancelled", "70")
			default:
				t.Fatalf("%s: unexpected unfreezes %v (listing %+v)", label, unfreezes, l)
			}
			if !sum(unfreezes).Equal(decimal.NewFromInt(100)) {
				t.Fatalf("%s: unfrozen %s in total, want 100", label, sum(unfreezes))
			}
			h.requireBalance(t, label, seller, "100", "0")
			h.requireConsistent(t, label, seller, buyer)
		}
	}
}

// TestCancelListingWithActiveOrders 有 matched 與 paid 訂單時可下架（商家路由與 App 路由相同）：只解除剩餘量；
// 之後放行 paid 訂單由鎖定轉出，逾時 matched 訂單以訂單編號解除鎖定，掛單剩餘量不還原。
func TestCancelListingWithActiveOrders(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for _, route := range []string{"merchant", "app"} {
		t.Run(route, func(t *testing.T) {
			seller, b1, b2 := h.newUser(t, "100"), h.newUser(t, "0"), h.newUser(t, "0")
			id := h.createSellListing(t, seller, "100")
			matched := h.placeOrder(t, b1, id, "900")
			paid := h.placeOrder(t, b2, id, "600")
			h.mustPay(t, b2, paid)

			var err error
			if route == "merchant" {
				err = h.cancelListing(ctx, seller, id)
			} else {
				err = h.listingSvc.Cancel(ctx, seller.id, id, nil)
			}
			if err != nil {
				t.Fatalf("cancel listing: %v", err)
			}
			h.requireListing(t, "after listing cancel", id, "cancelled", "50")
			h.requireBalance(t, "after listing cancel", seller, "50", "50")
			h.requireConsistent(t, "after listing cancel", seller, b1, b2)
			requireAppError(t, "cancel twice", h.cancelListing(ctx, seller, id), 400, "")

			if err := h.orderSvc.Confirm(ctx, seller.id, paid.id); err != nil {
				t.Fatalf("confirm: %v", err)
			}
			h.requireBalance(t, "after confirm", seller, "50", "30")
			h.requireConsistent(t, "after confirm", seller, b1, b2)

			h.expireAndProcess(t, matched)
			if got := h.orderStatus(t, matched.id); got != "timeout" {
				t.Fatalf("matched order status %s, want timeout", got)
			}
			h.requireListing(t, "after timeout", id, "cancelled", "50")
			h.requireBalance(t, "seller after timeout", seller, "80", "0")
			h.requireBalance(t, "paid buyer", b2, "20", "0")
			h.requireConsistent(t, "after timeout", seller, b1, b2)

			ref := fmt.Sprintf("L%d", id)
			var got []string
			for _, l := range h.ledgers(t, seller) {
				if l.Type != "deposit" {
					got = append(got, fmt.Sprintf("%s %s %s", l.Type, decimal.RequireFromString(l.Amount), l.Ref))
				}
			}
			want := []string{"freeze -100 " + ref, "unfreeze 50 " + ref, "transfer_out -20 " + paid.orderNo, "unfreeze 30 " + matched.orderNo}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("seller ledgers = %v, want %v", got, want)
			}
		})
	}
}

// TestConfirmCompletesDrainedListing 剩餘量為 0 且最後一筆進行中訂單放行後，掛單轉為 completed；仍有進行中訂單時維持 active。
func TestConfirmCompletesDrainedListing(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	id := h.createSellListing(t, seller, "100")
	o1, o2 := h.placeOrder(t, buyer, id, "1200"), h.placeOrder(t, buyer, id, "1800")
	h.mustPay(t, buyer, o1)
	h.mustPay(t, buyer, o2)

	if err := h.orderSvc.Confirm(ctx, seller.id, o1.id); err != nil {
		t.Fatal(err)
	}
	h.requireListing(t, "one order still active", id, "active", "0")
	if err := h.orderSvc.Confirm(ctx, seller.id, o2.id); err != nil {
		t.Fatal(err)
	}
	h.requireListing(t, "drained", id, "completed", "0")
	h.requireBalance(t, "seller", seller, "0", "0")
	requireAppError(t, "cancel completed listing", h.cancelListing(ctx, seller, id), 400, "")
	h.requireConsistent(t, "after completion", seller, buyer)
}

// TestCompletionRacesListingCancel 最後一筆訂單放行與下架並發（多輪）：放行一定成功；下架成功時掛單為 cancelled，
// 失敗時掛單為 completed；兩種結果都沒有解除鎖定流水，額度一致。
func TestCompletionRacesListingCancel(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for round := 0; round < 8; round++ {
		label := fmt.Sprintf("round %d", round)
		seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
		id := h.createSellListing(t, seller, "100")
		o := h.placeOrder(t, buyer, id, "3000")
		h.mustPay(t, buyer, o)

		var confirmErr, cancelErr error
		runConcurrently(
			func() { confirmErr = h.orderSvc.Confirm(ctx, seller.id, o.id) },
			func() { cancelErr = h.cancelListing(ctx, seller, id) },
		)
		if confirmErr != nil {
			t.Fatalf("%s: confirm: %v", label, confirmErr)
		}
		requireNoServerError(t, label+" cancel", cancelErr)
		wantStatus := "completed"
		if cancelErr == nil {
			wantStatus = "cancelled"
		}
		h.requireListing(t, label, id, wantStatus, "0")
		h.requireBalance(t, label+" seller", seller, "0", "0")
		h.requireBalance(t, label+" buyer", buyer, "100", "0")
		if u := h.unfreezesOf(t, label, seller); len(u) != 0 {
			t.Fatalf("%s: unexpected unfreezes %v", label, u)
		}
		h.requireConsistent(t, label, seller, buyer)
	}
}

// TestMerchantSuspensionCancelsListingsRacingOrders 停權與多張掛單上的訂單取消、逾時、放行及商家下架並發（多輪）：
// 不死結；停權後全部掛單 cancelled，訂單各自到達終態，每筆額度只解除一次，鎖定歸零。
func TestMerchantSuspensionCancelsListingsRacingOrders(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.merchantAdmin()
	operator := h.newOperator(t)

	for round := 0; round < 5; round++ {
		label := fmt.Sprintf("round %d", round)
		seller := h.newUser(t, "1000")
		canceller, expirer, payer := h.newUser(t, "0"), h.newUser(t, "0"), h.newUser(t, "0")
		type listingOrders struct {
			id                       int64
			cancelled, expired, paid placedOrder
		}
		var all []listingOrders
		for i := 0; i < 3; i++ {
			id := h.createSellListing(t, seller, "100")
			lo := listingOrders{
				id:        id,
				cancelled: h.placeOrder(t, canceller, id, "900"),
				expired:   h.placeOrder(t, expirer, id, "600"),
				paid:      h.placeOrder(t, payer, id, "300"),
			}
			h.mustPay(t, payer, lo.paid)
			h.exec(t, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, lo.expired.id)
			all = append(all, lo)
		}
		merchantID := h.merchantIDOf(t, seller)

		var mu sync.Mutex
		errs := map[string]error{}
		record := func(name string, err error) {
			mu.Lock()
			defer mu.Unlock()
			errs[name] = err
		}
		fns := []func(){
			func() { record("suspend", admin.Suspend(ctx, operator, merchantID)) },
			func() { record("expire", order_service.ProcessExpiredOrders(ctx, h.expired)) },
			func() { record("merchant cancel", h.cancelListing(ctx, seller, all[0].id)) },
		}
		for i, lo := range all {
			lo := lo
			fns = append(fns,
				func() { record(fmt.Sprintf("cancel order %d", i), h.cancelOrder(canceller.id, lo.cancelled)) },
				func() { record(fmt.Sprintf("confirm %d", i), h.orderSvc.Confirm(ctx, seller.id, lo.paid.id)) },
			)
		}
		runConcurrently(fns...)

		for name, err := range errs {
			if name == "merchant cancel" {
				requireNoServerError(t, label+" "+name, err)
				continue
			}
			if err != nil {
				t.Fatalf("%s: %s: %v", label, name, err)
			}
		}
		if n := h.count(t, `SELECT COUNT(*) FROM merchants WHERE id = $1 AND status = 'suspended'`, merchantID); n != 1 {
			t.Fatalf("%s: merchant not suspended", label)
		}
		for _, lo := range all {
			if st := h.listing(t, lo.id).Status; st != "cancelled" {
				t.Fatalf("%s: listing %d status %s, want cancelled", label, lo.id, st)
			}
			for o, want := range map[placedOrder]string{lo.cancelled: "cancelled", lo.expired: "timeout", lo.paid: "completed"} {
				if got := h.orderStatus(t, o.id); got != want {
					t.Fatalf("%s: order %d status %s, want %s", label, o.id, got, want)
				}
			}
		}
		unfreezes := h.unfreezesOf(t, label, seller)
		if !sum(unfreezes).Equal(decimal.NewFromInt(270)) {
			t.Fatalf("%s: unfrozen %s in total, want 270 (%v)", label, sum(unfreezes), unfreezes)
		}
		h.requireBalance(t, label+" seller", seller, "970", "0")
		h.requireBalance(t, label+" payer", payer, "30", "0")
		h.requireConsistent(t, label, seller, canceller, expirer, payer)
	}
}

// TestForceCancelListing 營運強制下架：與下架相同的額度處理，同一交易寫入操作紀錄；
// 已下架回 400、不存在回 404，皆不寫紀錄。（finance / cs 角色回 403 由 server 的路由權限矩陣測試驗證。）
func TestForceCancelListing(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)
	seller, buyer := h.newUser(t, "200"), h.newUser(t, "0")
	active := h.createSellListing(t, seller, "100")
	paused := h.createSellListing(t, seller, "100")
	if err := h.listingSvc.Pause(ctx, seller.id, paused, h.merchantGuard(seller.id)); err != nil {
		t.Fatal(err)
	}
	o := h.placeOrder(t, buyer, active, "900")

	logsOf := func(id int64) int64 {
		return h.count(t, `SELECT COUNT(*) FROM listing_operation_logs WHERE listing_id = $1`, id)
	}
	for id, before := range map[int64]string{active: "active", paused: "paused"} {
		if err := admin.ForceCancelListing(ctx, operator, id); err != nil {
			t.Fatalf("force cancel %s listing: %v", before, err)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM listing_operation_logs
			WHERE listing_id = $1 AND action = 'force_cancel' AND status_before = $2 AND status_after = 'cancelled' AND operator_id = $3`,
			id, before, operator); n != 1 {
			t.Fatalf("force cancel of %s listing: %d matching operation logs, want 1", before, n)
		}
	}
	h.requireListing(t, "active after force cancel", active, "cancelled", "70")
	h.requireListing(t, "paused after force cancel", paused, "cancelled", "100")
	h.requireBalance(t, "after force cancel", seller, "170", "30")
	h.requireConsistent(t, "after force cancel", seller, buyer)

	requireAppError(t, "force cancel twice", admin.ForceCancelListing(ctx, operator, active), 400, "")
	missing := h.count(t, `SELECT COALESCE(MAX(id), 0) + 1000 FROM listings`)
	requireAppError(t, "force cancel missing", admin.ForceCancelListing(ctx, operator, missing), 404, "")
	if logsOf(active) != 1 || logsOf(missing) != 0 {
		t.Fatalf("rejected force cancel must not write logs")
	}

	if err := h.cancelOrder(buyer.id, o); err != nil {
		t.Fatalf("cancel order: %v", err)
	}
	h.requireBalance(t, "after order cancel", seller, "200", "0")
	h.requireConsistent(t, "after order cancel", seller, buyer)
}

// TestBackendListingsOrderStats 營運掛單列表：filledAmount 只加總 completed 訂單，activeOrderCount 只計
// matched、paid、releasing；已下架掛單照常回報，沒有訂單的掛單兩者皆為 0。
func TestBackendListingsOrderStats(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer := h.newUser(t, "200"), h.newUser(t, "0")
	id := h.createSellListing(t, seller, "100")
	untouched := h.createSellListing(t, seller, "100")

	for _, fiat := range []string{"300", "150"} {
		o := h.placeOrder(t, buyer, id, fiat)
		h.mustPay(t, buyer, o)
		if err := h.orderSvc.Confirm(ctx, seller.id, o.id); err != nil {
			t.Fatalf("confirm: %v", err)
		}
	}
	if err := h.cancelOrder(buyer.id, h.placeOrder(t, buyer, id, "210")); err != nil {
		t.Fatalf("cancel order: %v", err)
	}
	h.expireAndProcess(t, h.placeOrder(t, buyer, id, "240"))
	h.placeOrder(t, buyer, id, "330")
	h.mustPay(t, buyer, h.placeOrder(t, buyer, id, "360"))
	releasing := h.placeOrder(t, buyer, id, "390")

	requireStats := func(label, status string, listingID int64, filled, reserved string, active int64) {
		t.Helper()
		resp, err := h.adminService().ListListings(ctx, backend_interface.BackendListListingsRequest{Status: status, Limit: 200})
		if err != nil {
			t.Fatalf("%s: list: %v", label, err)
		}
		for _, item := range resp.List {
			if item.ID != listingID {
				continue
			}
			if !item.FilledAmount.Equal(decimal.RequireFromString(filled)) ||
				!item.ReservedAmount.Equal(decimal.RequireFromString(reserved)) || item.ActiveOrderCount != active {
				t.Fatalf("%s: filled/reserved/active = %s/%s/%d, want %s/%s/%d",
					label, item.FilledAmount, item.ReservedAmount, item.ActiveOrderCount, filled, reserved, active)
			}
			return
		}
		t.Fatalf("%s: listing %d not returned", label, listingID)
	}

	// releasing 是放行交易內的中間態，服務流程無法停在此狀態，直接改資料列。
	h.exec(t, `UPDATE orders SET status = 'releasing' WHERE id = $1`, releasing.id)
	requireStats("active listing", "active", id, "15", "23", 3)
	requireStats("listing without orders", "active", untouched, "0", "0", 0)
	h.exec(t, `UPDATE orders SET status = 'matched' WHERE id = $1`, releasing.id)

	if err := h.adminService().ForceCancelListing(ctx, h.newOperator(t), id); err != nil {
		t.Fatalf("force cancel: %v", err)
	}
	requireStats("cancelled listing", "cancelled", id, "15", "36", 3)
}
