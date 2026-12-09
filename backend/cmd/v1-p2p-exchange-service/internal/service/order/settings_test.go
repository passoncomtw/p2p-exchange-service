package order_service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// addOrder 直接寫入一筆既有訂單（不經過建單流程），用來布置進行中與取消筆數。
func addOrder(d *testDeps, id int64, listingType string, sellerID, buyerID int64, status string) {
	d.store.state.orders[id] = entity.Order{
		ID:              id,
		ListingType:     listingType,
		SellerID:        sellerID,
		BuyerID:         buyerID,
		CryptoCurrency:  "USDT",
		CryptoAmount:    toDecimal(testCryptoValue),
		Status:          status,
		PaymentDeadline: time.Now().Add(15 * time.Minute),
	}
	if id >= d.store.state.nextOrderID {
		d.store.state.nextOrderID = id + 1
	}
}

// requireRejectedUnchanged 建單被拒：回 400 與指定訊息、整筆回滾、不發布任何事件。
func requireRejectedUnchanged(t *testing.T, d *testDeps, before ledgerState, err error, wantMsg string) {
	t.Helper()
	if code := errCode(t, err); code != 400 || err.Error() != wantMsg {
		t.Fatalf("expected 400 %q, got %d %q", wantMsg, code, err.Error())
	}
	if !reflect.DeepEqual(d.store.state, before) {
		t.Fatalf("state must not change on rejection")
	}
	if len(d.store.publishLog) != 0 {
		t.Fatalf("nothing must be published on rejection")
	}
}

// TestCreateOrderPaymentDeadlineFromSettings 訂單的付款期限取自系統設定，不取自掛單的 paymentTimeLimit。
func TestCreateOrderPaymentDeadlineFromSettings(t *testing.T) {
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		t.Run(listingType, func(t *testing.T) {
			d := newDepsFor(listingType)
			d.store.state.listing.PaymentTimeLimit = 900
			d.settings.settings.PaymentTimeLimitMinutes = 40

			start := time.Now()
			resp, err := d.create(takerOf(listingType), testFiatValue)
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			deadline := d.store.state.orders[resp.ID].PaymentDeadline
			if deadline.Before(start.Add(40*time.Minute)) || deadline.After(time.Now().Add(40*time.Minute)) {
				t.Fatalf("payment deadline %v is not created_at + 40 minutes (start %v)", deadline, start)
			}
		})
	}
}

// TestCreateOrderEnforcesPlatformFiatLimits 法幣金額須同時落在掛單與系統的單筆上下限內（testCryptoValue x 32 = 320）。
func TestCreateOrderEnforcesPlatformFiatLimits(t *testing.T) {
	cases := []struct {
		name    string
		min     int64
		max     int64
		wantMsg string
	}{
		{name: "below platform minimum", min: 321, max: 100000, wantMsg: "order amount below platform minimum"},
		{name: "above platform maximum", min: 1, max: 319, wantMsg: "order amount above platform maximum"},
	}
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		for _, tc := range cases {
			t.Run(listingType+"/"+tc.name, func(t *testing.T) {
				d := newDepsFor(listingType)
				d.settings.settings.OrderMinFiat = decimal.NewFromInt(tc.min)
				d.settings.settings.OrderMaxFiat = decimal.NewFromInt(tc.max)
				before := d.store.state.clone()

				_, err := d.create(takerOf(listingType), testFiatValue)
				requireRejectedUnchanged(t, d, before, err, tc.wantMsg)
			})
		}
	}

	// 剛好等於上下限時成立。
	d := newSellDeps()
	d.settings.settings.OrderMinFiat = decimal.NewFromInt(320)
	d.settings.settings.OrderMaxFiat = decimal.NewFromInt(320)
	if _, err := d.create(testBuyerID, testFiatValue); err != nil {
		t.Fatalf("fiat amount equal to both limits must be accepted: %v", err)
	}
}

// TestCreateOrderRejectsNonTWDListing 系統上下限以 TWD 計，非 TWD 掛單一律不可成交。
func TestCreateOrderRejectsNonTWDListing(t *testing.T) {
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		t.Run(listingType, func(t *testing.T) {
			d := newDepsFor(listingType)
			d.store.state.listing.FiatCurrency = "USD"
			before := d.store.state.clone()

			_, err := d.create(takerOf(listingType), testFiatValue)
			requireRejectedUnchanged(t, d, before, err, "listing fiat currency is not supported")
		})
	}
}

// TestCreateOrderActiveOrderLimit 吃單者本人為吃單者的進行中訂單（matched、paid、releasing）達上限時拒絕；
// 身為掛單方的訂單與已結束的訂單不計。
func TestCreateOrderActiveOrderLimit(t *testing.T) {
	const other int64 = 3003
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		taker := takerOf(listingType)
		for _, status := range []string{"matched", "paid", "releasing"} {
			t.Run(listingType+"/taker "+status, func(t *testing.T) {
				d := newDepsFor(listingType)
				d.settings.settings.MaxActiveOrders = 1
				// 吃單者在另一筆 sell 掛單當買方（吃單者）。
				addOrder(d, 50, "sell", other, taker, status)
				before := d.store.state.clone()

				_, err := d.create(taker, testFiatValue)
				requireRejectedUnchanged(t, d, before, err, "進行中的訂單已達上限（1 筆），請先完成或取消後再下單")
			})
		}

		t.Run(listingType+"/owner side and finished orders not counted", func(t *testing.T) {
			d := newDepsFor(listingType)
			d.settings.settings.MaxActiveOrders = 1
			// 吃單者身為掛單方（sell 掛單的賣方、buy 掛單的買方）的進行中訂單。
			addOrder(d, 50, "sell", taker, other, "matched")
			addOrder(d, 51, "buy", other, taker, "paid")
			// 吃單者為吃單者但已結束的訂單。
			addOrder(d, 52, "sell", other, taker, "completed")
			addOrder(d, 53, "buy", taker, other, "timeout")

			if _, err := d.create(taker, testFiatValue); err != nil {
				t.Fatalf("owner-side and finished orders must not count: %v", err)
			}
		})
	}
}

// TestCreateOrderDailyCancellationLimit 吃單者今日由本人取消或付款逾時、且本人為吃單者的訂單達上限時拒絕；
// 對方取消與身為掛單方時取消、逾時的訂單不計。
func TestCreateOrderDailyCancellationLimit(t *testing.T) {
	const other int64 = 3003
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		taker := takerOf(listingType)
		t.Run(listingType+"/self cancelled as taker", func(t *testing.T) {
			d := newDepsFor(listingType)
			d.settings.settings.MaxDailyCancellations = 2
			addOrder(d, 50, "sell", other, taker, "cancelled")
			addOrder(d, 51, "buy", taker, other, "cancelled")
			d.store.state.cancelledBy[50] = taker
			d.store.state.cancelledBy[51] = taker
			before := d.store.state.clone()

			_, err := d.create(taker, testFiatValue)
			requireRejectedUnchanged(t, d, before, err, "今日取消訂單已達 2 次，今日無法再下單")
		})

		t.Run(listingType+"/two timeouts and one cancel reach the limit", func(t *testing.T) {
			d := newDepsFor(listingType)
			d.settings.settings.MaxDailyCancellations = 3
			// 付款逾時（未寫取消人）兩筆，本人取消一筆。
			addOrder(d, 50, "sell", other, taker, "timeout")
			addOrder(d, 51, "sell", other, taker, "timeout")
			addOrder(d, 52, "sell", other, taker, "cancelled")
			d.store.state.cancelledBy[52] = taker
			before := d.store.state.clone()

			_, err := d.create(taker, testFiatValue)
			requireRejectedUnchanged(t, d, before, err, "今日取消訂單已達 3 次，今日無法再下單")
		})

		t.Run(listingType+"/other cancellations not counted", func(t *testing.T) {
			d := newDepsFor(listingType)
			d.settings.settings.MaxDailyCancellations = 1
			// 對方取消。
			addOrder(d, 50, "sell", other, taker, "cancelled")
			d.store.state.cancelledBy[50] = other
			// 本人身為掛單方時取消。
			addOrder(d, 52, "sell", taker, other, "cancelled")
			d.store.state.cancelledBy[52] = taker
			// 本人身為掛單方時對方付款逾時。
			addOrder(d, 53, "sell", taker, other, "timeout")

			if _, err := d.create(taker, testFiatValue); err != nil {
				t.Fatalf("cancellations by others and owner-side cancellations or timeouts must not count: %v", err)
			}
		})
	}
}

// TestCreateOrderLocksTakerForSerialization 吃單者的使用者列以吃單者模式（FOR NO KEY UPDATE）鎖定，
// 且筆數檢查在鎖之後、寫入訂單之前。
func TestCreateOrderLocksTakerForSerialization(t *testing.T) {
	for _, listingType := range []string{"sell"} { // buy 掛單已不可吃單（見 TestCreateOrderRejectsBuyListing）
		t.Run(listingType, func(t *testing.T) {
			d := newDepsFor(listingType)
			taker := takerOf(listingType)
			if _, err := d.create(taker, testFiatValue); err != nil {
				t.Fatalf("create: %v", err)
			}
			if want := []int64{taker}; !reflect.DeepEqual(d.suspensions.takerLocks, want) {
				t.Fatalf("taker locks = %v, want %v", d.suspensions.takerLocks, want)
			}
			index := func(name string) int {
				for i, c := range d.store.calls {
					if c == name {
						return i
					}
				}
				t.Fatalf("missing call %q in %v", name, d.store.calls)
				return -1
			}
			lock, active, cancelled, insert := index("suspensionCheck"), index("countActive"), index("countCancelled"), index("createOrder")
			if !(lock < active && active < insert && lock < cancelled && cancelled < insert) {
				t.Fatalf("limit checks must run after the user lock and before the insert, calls=%v", d.store.calls)
			}
		})
	}
}

// TestCancelRecordsCanceller 使用者取消訂單時，取消人與狀態在同一條件式 UPDATE 寫入。
func TestCancelRecordsCanceller(t *testing.T) {
	for _, canceller := range []int64{testBuyerID, testSellerID} {
		d := newSellDeps()
		seedOrder(d, "matched")
		if err := d.cancel(canceller); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		if got := d.store.state.cancelledBy[testOrderID]; got != canceller {
			t.Fatalf("cancelled_by_user_id = %d, want %d", got, canceller)
		}
	}
}

// TestTimeoutDoesNotRecordCanceller 付款逾時不寫取消人（每日取消上限以狀態 timeout 另行計入）。
func TestTimeoutDoesNotRecordCanceller(t *testing.T) {
	d := newSellDeps()
	seedOrder(d, "matched")
	if err := d.timeout(); err != nil {
		t.Fatalf("timeout: %v", err)
	}
	if _, ok := d.store.state.cancelledBy[testOrderID]; ok {
		t.Fatalf("timeout must not record a canceller")
	}
}

// TestPayWritesReleaseDeadlineFromSettings 手動標記付款時寫入放行期限 = 付款時間 + 系統設定的放行逾時分鐘數。
func TestPayWritesReleaseDeadlineFromSettings(t *testing.T) {
	d := newSellDeps()
	seedOrder(d, "matched")
	d.settings.settings.ReleaseTimeoutMinutes = 25

	if err := d.svc.Pay(context.Background(), testBuyerID, testOrderID); err != nil {
		t.Fatalf("pay: %v", err)
	}
	o := d.store.state.orders[testOrderID]
	if o.Status != "paid" || o.PaidAt == nil || o.ReleaseDeadline == nil {
		t.Fatalf("order = %+v", o)
	}
	if want := o.PaidAt.Add(25 * time.Minute); !o.ReleaseDeadline.Equal(want) {
		t.Fatalf("release deadline %v, want paid_at + 25m = %v", o.ReleaseDeadline, want)
	}
}

// TestPayRejectedWhenSettingsUnavailable 讀不到系統設定時手動標記付款被拒，訂單不轉換狀態、不發布事件。
func TestPayRejectedWhenSettingsUnavailable(t *testing.T) {
	d := newSellDeps()
	seedOrder(d, "matched")
	d.settings.getErr = errors.New("settings unavailable")
	before := d.store.state.clone()

	err := d.svc.Pay(context.Background(), testBuyerID, testOrderID)
	if code := errCode(t, err); code != 500 {
		t.Fatalf("expected 500, got %d (%v)", code, err)
	}
	if !reflect.DeepEqual(d.store.state, before) || len(d.store.calls) != 0 || len(d.store.publishLog) != 0 {
		t.Fatalf("state must not change when settings are unavailable (calls %v)", d.store.calls)
	}
}
