package walletflow

// 系統設定（issue #33）的 PostgreSQL 整合測試，沿用 flow_integration_test.go 的 harness 與 TEST_DATABASE_DSN。
// 設定一律經由後台系統設定服務修改（寫入操作人與變更紀錄），下單經由 order / listing 服務。

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
	apierrors "p2p-exchange/internal/errors"
)

const validTronAddress = "TLa2f6VPqDgRE67v1736s7bJ8Ray5wYjU7"

func (h *harness) settingService() systemsetting_service.SystemSettingService {
	return systemsetting_service.New(h.conn, h.settings)
}

// permissiveRequest 與 resetPermissiveSettings 相同的寬鬆值，各情境只改需要的欄位。
func permissiveRequest() backend_interface.UpdateSystemSettingsRequest {
	return backend_interface.UpdateSystemSettingsRequest{
		PaymentTimeLimitMinutes:      15,
		ReleaseTimeoutMinutes:        15,
		OrderMinFiat:                 amt("1"),
		OrderMaxFiat:                 amt("100000000"),
		MaxActiveOrders:              100,
		MaxDailyCancellations:        100,
		WithdrawFee:                  amt("1"),
		WithdrawAutoApproveThreshold: amt("100"),
		CardDepositMinFiat:           amt("100"),
		CardDepositMaxFiat:           amt("50000"),
	}
}

func (h *harness) mustUpdateSettings(t *testing.T, operator int64, mutate func(*backend_interface.UpdateSystemSettingsRequest)) {
	t.Helper()
	req := permissiveRequest()
	mutate(&req)
	if _, err := h.settingService().Update(context.Background(), operator, req); err != nil {
		t.Fatalf("update settings: %v", err)
	}
}

// paymentMinutesOf 訂單的付款期限距建立時間的分鐘數。
func (h *harness) paymentMinutesOf(t *testing.T, o placedOrder) int64 {
	t.Helper()
	return h.count(t, `SELECT ROUND(EXTRACT(EPOCH FROM payment_deadline - created_at) / 60)::bigint FROM orders WHERE id = $1`, o.id)
}

func (h *harness) tryOrder(taker user, listingID int64, amount string) error {
	_, err := h.orderSvc.Create(context.Background(), taker.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt(amount)})
	return err
}

// TestSettingsApplyToNewOrdersOnly 修改後新訂單套用新的付款時限（取自設定，不取自掛單），既有訂單的期限不變；
// 修改紀錄寫入操作人與修改前後的值。
func TestSettingsApplyToNewOrdersOnly(t *testing.T) {
	h := newHarness(t)
	operator := h.newOperator(t)
	seller, buyer := h.newUser(t, "1000"), h.newUser(t, "0")

	// 掛單的 paymentTimeLimit 為 15，與設定不同時以設定為準。
	listingID := h.createSellListing(t, seller, "1000")
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 30 })
	first := h.placeOrder(t, buyer, listingID, "10")
	if got := h.paymentMinutesOf(t, first); got != 30 {
		t.Fatalf("first order payment minutes = %d, want 30", got)
	}

	changesBefore := h.count(t, `SELECT COUNT(*) FROM system_setting_changes WHERE operator_id = $1`, operator)
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 45 })
	second := h.placeOrder(t, buyer, listingID, "10")
	if got := h.paymentMinutesOf(t, second); got != 45 {
		t.Fatalf("second order payment minutes = %d, want 45", got)
	}
	if got := h.paymentMinutesOf(t, first); got != 30 {
		t.Fatalf("existing order payment minutes changed to %d, want 30", got)
	}

	if n := h.count(t, `SELECT COUNT(*) FROM system_setting_changes WHERE operator_id = $1`, operator); n != changesBefore+1 {
		t.Fatalf("change log rows for operator = %d, want %d", n, changesBefore+1)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM system_setting_changes
		WHERE id = (SELECT MAX(id) FROM system_setting_changes) AND operator_id = $1
		  AND (old_values->>'paymentTimeLimitMinutes')::int = 30 AND (new_values->>'paymentTimeLimitMinutes')::int = 45`, operator); n != 1 {
		t.Fatalf("latest change log must record operator and old/new values")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM system_settings WHERE updated_by = $1`, operator); n != 1 {
		t.Fatalf("system_settings.updated_by must be the operator")
	}

	// 超出範圍：400 且設定與紀錄都不變。
	req := permissiveRequest()
	req.PaymentTimeLimitMinutes = 61
	_, err := h.settingService().Update(context.Background(), operator, req)
	requireAppError(t, "payment 61", err, 400, "paymentTimeLimitMinutes 須為 5 至 60 的整數")
	if n := h.count(t, `SELECT payment_time_limit_minutes FROM system_settings`); n != 45 {
		t.Fatalf("settings changed by rejected update: %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM system_setting_changes WHERE operator_id = $1`, operator); n != changesBefore+1 {
		t.Fatalf("rejected update must not write a change log")
	}
}

// TestPlatformFiatLimits 訂單法幣金額須同時滿足掛單與系統的單筆上下限（單價 30）。
func TestPlatformFiatLimits(t *testing.T) {
	h := newHarness(t)
	operator := h.newOperator(t)
	seller, buyer := h.newUser(t, "1000"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "1000")
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) {
		r.OrderMinFiat, r.OrderMaxFiat = amt("500"), amt("600")
	})

	before := h.snapshotOf(t, buyer)
	requireAppError(t, "300 TWD", h.tryOrder(buyer, listingID, "10"), 400, "order amount below platform minimum")
	requireAppError(t, "601.5 TWD", h.tryOrder(buyer, listingID, "20.05"), 400, "order amount above platform maximum")
	h.requireUnchanged(t, "rejected orders", buyer, before)

	// 上下限邊界成立。
	h.placeOrder(t, buyer, listingID, "20")
	h.placeOrder(t, buyer, listingID, "16.67")
	h.requireListing(t, "after boundary orders", listingID, "active", "963.33")
}

// TestNonTWDListingsRejected 建立掛單只接受 TWD；既有的非 TWD 掛單不可成交。
func TestNonTWDListingsRejected(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "1000"), h.newUser(t, "0")

	req := sellRequest(seller, "100")
	req.FiatCurrency = "USD"
	before := h.snapshotOf(t, seller)
	_, err := h.listingSvc.Create(context.Background(), seller.id, req)
	requireAppError(t, "create USD listing", err, 400, "fiatCurrency must be TWD")
	h.requireUnchanged(t, "rejected listing", seller, before)

	// 直接寫入的 USD 掛單（例如舊資料）：吃單被拒且沒有任何異動。
	var listingID int64
	if err := h.conn.QueryRowCtx(context.Background(), &listingID,
		`INSERT INTO listings (user_id, type, crypto_currency, fiat_currency, total_amount, remaining_amount, price,
		   min_order_fiat, max_order_fiat, payment_time_limit, payment_method_id, status)
		 VALUES ($1, 'buy', 'USDT', 'USD', 100, 100, 30, 0, 100000000, 15, $2, 'active') RETURNING id`,
		buyer.id, buyer.paymentMethodID); err != nil {
		t.Fatal(err)
	}
	before = h.snapshotOf(t, seller)
	requireAppError(t, "take USD listing", h.tryOrder(seller, listingID, "10"), 400, "listing fiat currency is not supported")
	h.requireUnchanged(t, "rejected take", seller, before)
	h.requireListing(t, "USD listing", listingID, "active", "100")
}

const activeLimitMessage = "進行中的訂單已達上限（%d 筆），請先完成或取消後再下單"

// TestActiveOrderLimit 吃單者本人為吃單者的進行中訂單達上限時拒絕；完成或取消後可再下單；身為掛單方的訂單不計。
func TestActiveOrderLimit(t *testing.T) {
	h := newHarness(t)
	operator := h.newOperator(t)
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxActiveOrders = 1 })

	seller, taker, other := h.newUser(t, "1000"), h.newUser(t, "1000"), h.newUser(t, "0")
	sellListing := h.createSellListing(t, seller, "1000")

	// taker 身為掛單方、他人吃單的進行中訂單不計入。
	ownListing := h.createSellListing(t, taker, "100")
	h.placeOrder(t, other, ownListing, "10")

	first := h.placeOrder(t, taker, sellListing, "10")
	requireAppError(t, "second while matched", h.tryOrder(taker, sellListing, "10"), 400, fmt.Sprintf(activeLimitMessage, 1))
	h.mustPay(t, taker, first)
	requireAppError(t, "second while paid", h.tryOrder(taker, sellListing, "10"), 400, fmt.Sprintf(activeLimitMessage, 1))
	if err := h.orderSvc.Confirm(context.Background(), seller.id, first.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	second := h.placeOrder(t, taker, sellListing, "10")
	if err := h.cancelOrder(taker.id, second); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	h.placeOrder(t, taker, sellListing, "10")
	h.requireConserved(t, "active limit", seller, taker, other)
}

// TestActiveOrderLimitUnderConcurrency 同一吃單者並發吃不同掛單（sell 與 buy 混合）時，成立的訂單數恰為上限。
func TestActiveOrderLimitUnderConcurrency(t *testing.T) {
	h := newHarness(t)
	operator := h.newOperator(t)
	const limit = 2
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxActiveOrders = limit })
	ctx := context.Background()

	for round := 0; round < 5; round++ {
		taker := h.newUser(t, "1000")
		var listings []int64
		for i := 0; i < 4; i++ {
			owner := h.newUser(t, "1000")
			listings = append(listings, h.createSellListing(t, owner, "100"))
			resp, err := h.listingSvc.Create(ctx, owner.id, buyRequest(owner, "100"))
			if err != nil {
				t.Fatalf("create buy listing: %v", err)
			}
			listings = append(listings, resp.ID)
		}

		var (
			wg        sync.WaitGroup
			start     = make(chan struct{})
			mu        sync.Mutex
			succeeded int
			failures  []error
		)
		for _, listingID := range listings {
			wg.Add(1)
			go func(listingID int64) {
				defer wg.Done()
				<-start
				err := h.tryOrder(taker, listingID, "10")
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					succeeded++
					return
				}
				failures = append(failures, err)
			}(listingID)
		}
		close(start)
		wg.Wait()

		if succeeded != limit {
			t.Fatalf("round %d: %d orders succeeded, want %d (failures %v)", round, succeeded, limit, failures)
		}
		for _, err := range failures {
			requireAppError(t, fmt.Sprintf("round %d rejection", round), err, 400, fmt.Sprintf(activeLimitMessage, limit))
		}
		if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE status = 'matched'
			AND ((listing_type = 'sell' AND buyer_id = $1) OR (listing_type = 'buy' AND seller_id = $1))`, taker.id); n != limit {
			t.Fatalf("round %d: %d active orders as taker, want %d", round, n, limit)
		}
	}
}

// TestDailyCancellationLimit 吃單者今日由本人取消、本人為吃單者的訂單達上限時拒絕；
// 對方取消、付款逾時、身為掛單方時取消與台北時間昨日的取消都不計。
func TestDailyCancellationLimit(t *testing.T) {
	h := newHarness(t)
	operator := h.newOperator(t)
	h.mustUpdateSettings(t, operator, func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxDailyCancellations = 2 })
	const message = "今日取消訂單已達 2 次，今日無法再下單"

	seller, taker, other := h.newUser(t, "1000"), h.newUser(t, "1000"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "1000")

	// 不計入：對方（掛單者）取消、付款逾時、本人身為掛單方時取消。
	byOwner := h.placeOrder(t, taker, listingID, "10")
	if err := h.cancelOrder(seller.id, byOwner); err != nil {
		t.Fatalf("owner cancel: %v", err)
	}
	expired := h.placeOrder(t, taker, listingID, "10")
	h.expireAndProcess(t, expired)
	ownListing := h.createSellListing(t, taker, "100")
	asOwner := h.placeOrder(t, other, ownListing, "10")
	if err := h.cancelOrder(taker.id, asOwner); err != nil {
		t.Fatalf("cancel as owner: %v", err)
	}

	// 計入：本人為吃單者且本人取消，兩次後達上限。
	for i := 0; i < 2; i++ {
		o := h.placeOrder(t, taker, listingID, "10")
		if err := h.cancelOrder(taker.id, o); err != nil {
			t.Fatalf("cancel %d: %v", i, err)
		}
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE cancelled_by_user_id = $1 AND status = 'cancelled'`, taker.id); n != 3 {
		t.Fatalf("orders cancelled by taker = %d, want 3 (2 as taker, 1 as owner)", n)
	}
	before := h.snapshotOf(t, taker)
	requireAppError(t, "third take", h.tryOrder(taker, listingID, "10"), 400, message)
	h.requireUnchanged(t, "rejected take", taker, before)

	// 把其中一筆的取消時間移到台北時間昨日：不再計入，可再下單。
	h.exec(t, `UPDATE orders SET cancelled_at = date_trunc('day', NOW() AT TIME ZONE 'Asia/Taipei') AT TIME ZONE 'Asia/Taipei' - INTERVAL '1 second'
		WHERE id = (SELECT MIN(id) FROM orders WHERE cancelled_by_user_id = $1 AND buyer_id = $1)`, taker.id)
	h.placeOrder(t, taker, listingID, "10")
	h.requireConserved(t, "daily cancellations", seller, taker, other)
}

// TestWithdrawAndTakeBuyListingDoNotDeadlock 同一使用者並發申請提幣與吃 buy 掛單（兩者都鎖錢包列，
// 提幣另以外鍵檢查讀使用者列）：吃單者使用者列的鎖不得與外鍵檢查互斥，否則形成死結。
func TestWithdrawAndTakeBuyListingDoNotDeadlock(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	withdrawSvc := cryptowithdraw_service.New(h.conn, h.wallets, cryptowithdrawrepo.New(h.conn))

	for round := 0; round < 20; round++ {
		owner, taker := h.newUser(t, "0"), h.newUser(t, "1000")
		resp, err := h.listingSvc.Create(ctx, owner.id, buyRequest(owner, "100"))
		if err != nil {
			t.Fatalf("create buy listing: %v", err)
		}

		var (
			wg                    sync.WaitGroup
			start                 = make(chan struct{})
			orderErr, withdrawErr error
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			orderErr = h.tryOrder(taker, resp.ID, "10")
		}()
		go func() {
			defer wg.Done()
			<-start
			_, withdrawErr = withdrawSvc.RequestWithdraw(ctx, taker.id, validTronAddress, "10")
		}()
		close(start)
		wg.Wait()

		for name, err := range map[string]error{"order": orderErr, "withdraw": withdrawErr} {
			var appErr *apierrors.AppError
			if err != nil && (!errors.As(err, &appErr) || appErr.Code >= 500) {
				t.Fatalf("round %d: %s failed (possible deadlock): %v", round, name, err)
			}
			if err != nil {
				t.Fatalf("round %d: %s rejected: %v", round, name, err)
			}
		}
		h.requireBalance(t, fmt.Sprintf("round %d", round), taker, "980", "20")
	}
}
