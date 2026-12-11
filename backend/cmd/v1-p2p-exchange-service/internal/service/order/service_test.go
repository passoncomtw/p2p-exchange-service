package order_service

import (
	"context"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"p2p-exchange/internal/money"
	"reflect"
	"testing"
	"time"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	apierrors "p2p-exchange/internal/errors"
)

const (
	testListingID   int64 = 10
	testOrderID     int64 = 20
	testSellerID    int64 = 1001
	testBuyerID     int64 = 2002
	testCryptoValue       = 10.0
	testListingSize       = 100.0
	// testFiatValue 以單價 32 買 testCryptoValue 的新台幣金額。
	testFiatValue = "320"
)

type testDeps struct {
	store       *fakeStore
	payments    *fakePaymentRepo
	suspensions *fakeSuspensionRepo
	kyc         *fakeKYCRepo
	settings    *fakeSettingRepo
	svc         OrderService
	expired     ExpiredOrderConsumerDeps
}

func newTestDeps(listing entity.Listing) *testDeps {
	st := newFakeStore(listing)
	conn := fakeConn{store: st}
	orders := &fakeOrderRepo{store: st}
	listings := &fakeListingRepo{store: st}
	wallets := &fakeWalletRepo{store: st}
	logs := &fakeStatusLogRepo{store: st}
	payments := &fakePaymentRepo{store: st}
	suspensions := &fakeSuspensionRepo{store: st, suspended: map[int64]string{}}
	settings := &fakeSettingRepo{store: st, settings: permissiveSettings()}
	kyc := &fakeKYCRepo{store: st, unverified: map[int64]bool{}}
	return &testDeps{
		store:       st,
		payments:    payments,
		suspensions: suspensions,
		kyc:         kyc,
		settings:    settings,
		svc: New(Params{
			DB:             conn,
			MQPublisher:    fakePublisher{store: st},
			OrderRepo:      orders,
			ListingRepo:    listings,
			PaymentRepo:    payments,
			WalletRepo:     wallets,
			EscrowRepo:     &fakeEscrowRepo{store: st},
			StatusLogRepo:  logs,
			SuspensionRepo: suspensions,
			SettingRepo:    settings,
			KYCRepo:        kyc,
		}),
		expired: ExpiredOrderConsumerDeps{
			DB:            conn,
			OrderRepo:     orders,
			ListingRepo:   listings,
			WalletRepo:    wallets,
			StatusLogRepo: logs,
			Publisher:     fakePublisher{store: st},
		},
	}
}

func baseListing(listingType string, ownerID int64) entity.Listing {
	return entity.Listing{
		ID:               testListingID,
		UserID:           ownerID,
		Type:             listingType,
		CryptoCurrency:   "USDT",
		FiatCurrency:     "TWD",
		TotalAmount:      toDecimal(testListingSize),
		RemainingAmount:  toDecimal(testListingSize),
		Price:            decimal.NewFromInt(32),
		MinOrderFiat:     decimal.Zero,
		MaxOrderFiat:     decimal.NewFromInt(100000),
		PaymentTimeLimit: 15,
		Status:           "active",
	}
}

// newSellDeps：賣方掛 100 USDT 的 sell 掛單，掛單時已凍結 100。
func newSellDeps() *testDeps {
	l := baseListing("sell", testSellerID)
	paymentMethodID := int64(5)
	l.PaymentMethodID = &paymentMethodID
	d := newTestDeps(l)
	d.store.setWallet(testSellerID, 0, testListingSize)
	d.store.setWallet(testBuyerID, 0, 0)
	return d
}

// newBuyDeps：買方掛 buy 掛單（不凍結），吃單的賣方可用餘額 100。
func newBuyDeps() *testDeps {
	d := newTestDeps(baseListing("buy", testBuyerID))
	d.store.setWallet(testSellerID, testListingSize, 0)
	d.store.setWallet(testBuyerID, 0, 0)
	return d
}

func newDepsFor(listingType string) *testDeps {
	if listingType == "buy" {
		return newBuyDeps()
	}
	return newSellDeps()
}

// takerOf 回傳吃單者：sell 掛單由買方吃單，buy 掛單由賣方吃單。
func takerOf(listingType string) int64 {
	if listingType == "buy" {
		return testSellerID
	}
	return testBuyerID
}

// create 以新台幣金額（十進位字串）吃測試掛單。
func (d *testDeps) create(uid int64, fiat string) (*app_interface.CreateOrderResponse, error) {
	return d.svc.Create(context.Background(), uid, app_interface.CreateOrderRequest{
		ListingID:  testListingID,
		FiatAmount: money.Amount{Decimal: decimal.RequireFromString(fiat)},
	})
}

func errCode(t *testing.T, err error) int {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apierrors.AppError, got %T: %v", err, err)
	}
	return appErr.Code
}

func assertWallet(t *testing.T, d *testDeps, userID int64, available, frozen float64) {
	t.Helper()
	if got := d.store.wallet(userID); !got.equals(balance{available: toDecimal(available), frozen: toDecimal(frozen)}) {
		t.Fatalf("wallet of %d = %+v, want available=%v frozen=%v", userID, got, available, frozen)
	}
}

func assertRemaining(t *testing.T, d *testDeps, want float64) {
	t.Helper()
	if got := d.store.state.listing.RemainingAmount; !got.Equal(toDecimal(want)) {
		t.Fatalf("listing remaining = %v, want %v", got, want)
	}
}

// TestCreateOrderRejectsInvalidFiatAmount 下單金額以新台幣元計，只接受正整數：
// 零、負數與含小數的金額在碰觸資料庫前回 400。
func TestCreateOrderRejectsInvalidFiatAmount(t *testing.T) {
	for _, fiat := range []string{"-1", "-320", "0", "0.5", "320.5", "320.000000000000000001"} {
		d := newSellDeps()

		_, err := d.create(testBuyerID, fiat)
		if code := errCode(t, err); code != 400 || err.Error() != "fiatAmount must be a positive whole number" {
			t.Errorf("fiatAmount=%s: expected 400 invalid amount, got %d %q", fiat, code, err.Error())
		}
		if len(d.store.state.orders) != 0 || len(d.store.calls) != 0 {
			t.Errorf("fiatAmount=%s: must be rejected before touching the database, calls=%v", fiat, d.store.calls)
		}
	}

	// 小數部分為零的寫法視為整數。
	d := newSellDeps()
	if _, err := d.create(testBuyerID, "320.00"); err != nil {
		t.Fatalf("fiatAmount=320.00: expected success, got %v", err)
	}
}

// TestCreateOrderConvertsFiatToCrypto 加密貨幣數量 = 法幣金額 / 單價，無條件捨去至 18 位小數（乘回單價不大於法幣金額）；
// 訂單法幣金額為輸入值，各項手續費為 0（掛單設定的費率不套用），應付總額等於法幣金額；掛單剩餘量扣減換算後的數量。
func TestCreateOrderConvertsFiatToCrypto(t *testing.T) {
	cases := []struct{ name, price, fiat, crypto string }{
		{"整除", "32", "320", "10"},
		{"整除為小數", "32", "100", "3.125"},
		{"除不盡捨去", "33", "100", "3.030303030303030303"},
		{"除不盡捨去（單價含小數）", "32.45", "1000", "30.816640986132511556"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newSellDeps()
			d.store.state.listing.Price = decimal.RequireFromString(tc.price)
			d.store.state.listing.PlatformFeeBase = decimal.NewFromInt(10)
			d.store.state.listing.PlatformFeeRate = decimal.RequireFromString("0.01")
			d.store.state.listing.PaymentFeeBase = decimal.NewFromInt(5)
			d.store.state.listing.PaymentFeeRate = decimal.RequireFromString("0.02")

			resp, err := d.create(testBuyerID, tc.fiat)
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			o := d.store.state.orders[resp.ID]
			fiat, price, crypto := decimal.RequireFromString(tc.fiat), decimal.RequireFromString(tc.price), decimal.RequireFromString(tc.crypto)
			if !o.CryptoAmount.Equal(crypto) {
				t.Fatalf("crypto amount = %s, want %s", o.CryptoAmount, crypto)
			}
			if o.CryptoAmount.Mul(price).GreaterThan(fiat) {
				t.Fatalf("crypto %s x price %s exceeds fiat %s", o.CryptoAmount, price, fiat)
			}
			if !o.FiatAmount.Equal(fiat) || !o.TotalAmount.Equal(fiat) || !o.Price.Equal(price) {
				t.Fatalf("fiat/total/price = %s/%s/%s, want %s/%s/%s", o.FiatAmount, o.TotalAmount, o.Price, fiat, fiat, price)
			}
			for name, fee := range map[string]decimal.Decimal{
				"platformFeeBase": o.PlatformFeeBase, "platformFeeAmount": o.PlatformFeeAmount,
				"paymentFeeBase": o.PaymentFeeBase, "paymentFeeAmount": o.PaymentFeeAmount, "totalFee": o.TotalFee,
			} {
				if !fee.IsZero() {
					t.Fatalf("%s = %s, want 0", name, fee)
				}
			}
			if got, want := d.store.state.listing.RemainingAmount, decimal.NewFromInt(100).Sub(crypto); !got.Equal(want) {
				t.Fatalf("listing remaining = %s, want %s", got, want)
			}
			if !d.store.state.escrows[0].Amount.Equal(crypto) {
				t.Fatalf("escrow amount = %s, want %s", d.store.state.escrows[0].Amount, crypto)
			}
		})
	}
}

// TestCreateOrderTailAmount 尾量：法幣金額換算後的數量超過剩餘量時回剩餘不足，不自動調整為剩餘量；
// 不超過剩餘量的最大整數金額可成立。
func TestCreateOrderTailAmount(t *testing.T) {
	// 剩餘 9.99、單價 32：剩餘可成交額 319.68，四捨五入為 320，換算 10 超過剩餘量。
	d := newSellDeps()
	d.store.state.listing.RemainingAmount = decimal.RequireFromString("9.99")
	before := d.store.state.clone()
	_, err := d.create(testBuyerID, "320")
	requireRejectedUnchanged(t, d, before, err, "insufficient remaining amount in listing")

	if _, err := d.create(testBuyerID, "319"); err != nil {
		t.Fatalf("319 TWD within remaining must be accepted: %v", err)
	}
	if got := d.store.state.listing.RemainingAmount; !got.Equal(decimal.RequireFromString("0.02125")) {
		t.Fatalf("listing remaining = %s, want 0.02125 (9.99 - 319/32)", got)
	}
}

// TestCreateOrderRejectsOwnListing 迴歸測試：掛單者不得吃自己的單（單一帳號自行造幣的路徑）。
func TestCreateOrderRejectsOwnListing(t *testing.T) {
	d := newSellDeps()

	_, err := d.create(testSellerID, testFiatValue)
	if code := errCode(t, err); code != 400 {
		t.Fatalf("expected 400, got %d (%v)", code, err)
	}
	if err.Error() != "cannot take own listing" {
		t.Fatalf("unexpected message: %q", err.Error())
	}
	if len(d.store.state.orders) != 0 {
		t.Fatalf("order must not be created, got %d", len(d.store.state.orders))
	}
}

// TestCreateOrderRevalidatesInsideLock 迴歸測試：掛單狀態與剩餘量必須以 FOR UPDATE 鎖內讀到的值驗證。
// legacy 在交易外讀掛單後才建單，掛單被取消或被並發吃單吃光後仍能成立訂單（超賣）。
// 非 active 的掛單不符合可成交條件，回 400 listing is not available。
func TestCreateOrderRevalidatesInsideLock(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*entity.Listing)
		wantMsg string
	}{
		{name: "cancelled listing", mutate: func(l *entity.Listing) { l.Status = "cancelled" }, wantMsg: "listing is not available"},
		{name: "paused listing", mutate: func(l *entity.Listing) { l.Status = "paused" }, wantMsg: "listing is not available"},
		{name: "completed listing", mutate: func(l *entity.Listing) { l.Status = "completed" }, wantMsg: "listing is not available"},
		{name: "insufficient remaining", mutate: func(l *entity.Listing) { l.RemainingAmount = decimal.NewFromInt(5) }, wantMsg: "insufficient remaining amount in listing"},
		{name: "below minimum", mutate: func(l *entity.Listing) { l.MinOrderFiat = decimal.NewFromInt(1000) }, wantMsg: "order amount below minimum"},
		{name: "above maximum", mutate: func(l *entity.Listing) { l.MaxOrderFiat = decimal.NewFromInt(100) }, wantMsg: "order amount above maximum"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newSellDeps()
			tc.mutate(&d.store.state.listing)
			before := d.store.state.clone()

			_, err := d.create(testBuyerID, testFiatValue)
			if code := errCode(t, err); code != 400 || err.Error() != tc.wantMsg {
				t.Fatalf("expected 400 %q, got %d %q", tc.wantMsg, code, err.Error())
			}
			if len(d.store.calls) == 0 || d.store.calls[0] != "lockListing" {
				t.Fatalf("listing must be read with FOR UPDATE first, calls=%v", d.store.calls)
			}
			if !reflect.DeepEqual(d.store.state, before) {
				t.Fatalf("state must not change")
			}
		})
	}
}

// TestCreateOrderSellListingDoesNotFreeze 吃 sell 掛單：額度已在掛單時凍結，建單不動錢包，只扣減剩餘量；
// 所有寫入在同一交易內依序完成，NATS 在提交後才發布。
func TestCreateOrderSellListingDoesNotFreeze(t *testing.T) {
	d := newSellDeps()

	resp, err := d.create(testBuyerID, testFiatValue)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if resp == nil || resp.ID != testOrderID || resp.OrderNo == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	wantCalls := []string{"lockListing", "ownerMerchant", "suspensionCheck", "kycCheck", "settings", "countActive", "countCancelled", "createOrder", "deductListing", "escrow", "statusLog"}
	if !reflect.DeepEqual(d.store.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", d.store.calls, wantCalls)
	}
	assertWallet(t, d, testSellerID, 0, testListingSize)
	assertWallet(t, d, testBuyerID, 0, 0)
	assertRemaining(t, d, testListingSize-testCryptoValue)

	o := d.store.state.orders[testOrderID]
	if o.SellerID != testSellerID || o.BuyerID != testBuyerID || o.ListingType != "sell" || o.Status != "matched" || o.PaymentMethodID == nil || *o.PaymentMethodID != 5 {
		t.Fatalf("unexpected order: %+v", o)
	}
	if len(d.store.state.escrows) != 1 || d.store.state.escrows[0].Action != "lock" || d.store.state.escrows[0].Amount.Equal(toDecimal(testCryptoValue)) == false {
		t.Fatalf("expected one escrow lock record, got %+v", d.store.state.escrows)
	}
	if len(d.store.state.logs) != 1 || d.store.state.logs[0].ToStatus != "matched" {
		t.Fatalf("expected one matched status log, got %+v", d.store.state.logs)
	}
	if len(d.store.publishLog) == 0 {
		t.Fatalf("expected order.status.changed to be published")
	}
	for _, inTx := range d.store.publishLog {
		if inTx {
			t.Fatalf("NATS must be published after commit, not inside the transaction")
		}
	}
}

// TestCreateOrderRejectsBuyListing 本版不開放 buy 掛單：既有的 buy 掛單不可再被吃單，
// 在掛單列鎖之後立即回 400，不凍結吃單者、不建立訂單、不查詢擁有者。
func TestCreateOrderRejectsBuyListing(t *testing.T) {
	d := newBuyDeps()
	before := d.store.state.clone()

	_, err := d.create(testSellerID, testFiatValue)
	if code := errCode(t, err); code != 400 || err.Error() != "listing is not available" {
		t.Fatalf("expected 400 listing is not available, got %d %q", code, err.Error())
	}
	if want := []string{"lockListing"}; !reflect.DeepEqual(d.store.calls, want) {
		t.Fatalf("calls = %v, want %v", d.store.calls, want)
	}
	if d.store.rollbacks != 1 || !reflect.DeepEqual(d.store.state, before) {
		t.Fatalf("state must be fully rolled back (rollbacks=%d)", d.store.rollbacks)
	}
}

// TestCreateOrderRejectsListingOfNonActiveMerchant 可成交條件：掛單擁有者必須是 active 商家。
// 一般使用者（不是商家）、待開通與停權商家的掛單一律回 400，且不透露原因。
func TestCreateOrderRejectsListingOfNonActiveMerchant(t *testing.T) {
	for _, status := range []string{"", entity.MerchantStatusPending, entity.MerchantStatusSuspended} {
		t.Run("owner="+status, func(t *testing.T) {
			d := newSellDeps()
			d.store.ownerMerchantStatus = status
			before := d.store.state.clone()

			_, err := d.create(testBuyerID, testFiatValue)
			if code := errCode(t, err); code != 400 || err.Error() != "listing is not available" {
				t.Fatalf("expected 400 listing is not available, got %d %q", code, err.Error())
			}
			if want := []string{"lockListing", "ownerMerchant"}; !reflect.DeepEqual(d.store.calls, want) {
				t.Fatalf("calls = %v, want %v", d.store.calls, want)
			}
			if d.store.rollbacks != 1 || !reflect.DeepEqual(d.store.state, before) {
				t.Fatalf("state must be fully rolled back (rollbacks=%d)", d.store.rollbacks)
			}
		})
	}
}

// TestCreateOrderRollsBackOnAnyStepFailure 迴歸測試：建單任一步失敗都必須整筆回滾，
// 不留下訂單、凍結、扣量、託管紀錄或狀態日誌，並回 500（不外洩資料庫錯誤訊息）。
// legacy 的託管紀錄、狀態日誌與扣量都在交易外執行且忽略錯誤。
func TestCreateOrderRollsBackOnAnyStepFailure(t *testing.T) {
	steps := []string{"lockListing", "ownerMerchant", "suspensionCheck", "kycCheck", "settings", "countActive", "countCancelled", "createOrder", "deductListing", "escrow", "statusLog"}
	for _, step := range steps {
		t.Run(step, func(t *testing.T) {
			d := newSellDeps()
			d.store.failStep = step
			before := d.store.state.clone()

			_, err := d.create(testBuyerID, testFiatValue)
			if code := errCode(t, err); code != 500 || err.Error() != "internal server error" {
				t.Fatalf("expected 500 internal server error, got %d %q", code, err.Error())
			}
			if d.store.rollbacks != 1 {
				t.Fatalf("expected the transaction to roll back once, got %d", d.store.rollbacks)
			}
			if !reflect.DeepEqual(d.store.state, before) {
				t.Fatalf("state must be fully rolled back")
			}
			if len(d.store.publishLog) != 0 {
				t.Fatalf("nothing must be published on failure")
			}
		})
	}
}

// TestCreateOrderDeductZeroRowsRollsBack 迴歸測試：條件式扣量影響 0 列（掛單已非 active 或剩餘量不足）時
// 回 400 並整筆回滾。legacy 忽略扣量結果，訂單照樣成立（超賣）。
func TestCreateOrderDeductZeroRowsRollsBack(t *testing.T) {
	d := newSellDeps()
	zero := int64(0)
	d.store.forceDeductRows = &zero
	before := d.store.state.clone()

	_, err := d.create(testBuyerID, testFiatValue)
	if code := errCode(t, err); code != 400 || err.Error() != "insufficient remaining amount in listing" {
		t.Fatalf("expected 400 insufficient remaining, got %d %q", code, err.Error())
	}
	if !d.store.hasCall("deductListing") {
		t.Fatalf("expected deduct to be attempted, calls=%v", d.store.calls)
	}
	if d.store.rollbacks != 1 || !reflect.DeepEqual(d.store.state, before) {
		t.Fatalf("state must be fully rolled back (rollbacks=%d)", d.store.rollbacks)
	}
}

// TestCreateOrderNotFound 掛單不存在回 404。
func TestCreateOrderNotFound(t *testing.T) {
	d := newSellDeps()
	_, err := d.svc.Create(context.Background(), testBuyerID, app_interface.CreateOrderRequest{ListingID: 999, FiatAmount: money.Amount{Decimal: decimal.NewFromInt(320)}})
	if code := errCode(t, err); code != 404 {
		t.Fatalf("expected 404, got %d (%v)", code, err)
	}
}

// TestGetOrderOnlyForParties 訂單詳情只回給該筆訂單的買方與賣方；第三人與訂單不存在回相同的 404，
// 未帶使用者身分回 401。
func TestGetOrderOnlyForParties(t *testing.T) {
	ctx := context.Background()
	d := newSellDeps()
	seedOrder(d, "matched")

	for _, uid := range []int64{testBuyerID, testSellerID} {
		item, err := d.svc.Get(ctx, uid, testOrderID)
		if err != nil {
			t.Fatalf("party %d: %v", uid, err)
		}
		if item.ID != testOrderID || item.BuyerID != testBuyerID || item.SellerID != testSellerID {
			t.Fatalf("party %d: unexpected order %+v", uid, item)
		}
	}

	_, missingErr := d.svc.Get(ctx, testBuyerID, 999)
	item, strangerErr := d.svc.Get(ctx, 3003, testOrderID)
	if item != nil || errCode(t, strangerErr) != 404 || errCode(t, missingErr) != 404 || strangerErr.Error() != missingErr.Error() {
		t.Fatalf("third party must get the same 404 as a missing order, got %v / %v", strangerErr, missingErr)
	}

	if item, err := d.svc.Get(ctx, 0, testOrderID); item != nil || errCode(t, err) != 401 {
		t.Fatalf("missing uid must be rejected with 401, got %v", err)
	}
}

func seedOrder(d *testDeps, status string) {
	l := d.store.state.listing
	o := entity.Order{
		ID:              testOrderID,
		OrderNo:         "P2P20261108000001",
		ListingID:       l.ID,
		ListingType:     l.Type,
		SellerID:        testSellerID,
		BuyerID:         testBuyerID,
		CryptoCurrency:  "USDT",
		CryptoAmount:    toDecimal(testCryptoValue),
		Status:          status,
		PaymentDeadline: time.Now().Add(15 * time.Minute),
	}
	d.store.state.orders[o.ID] = o
	d.store.state.nextOrderID = o.ID + 1
}

// statusTransitionCase 描述一個使用者端的狀態轉換操作與其前置狀態。
type statusTransitionCase struct {
	name       string
	fromStatus string
	toStatus   string
	run        func(svc OrderService) error
}

func statusTransitionCases() []statusTransitionCase {
	ctx := context.Background()
	return []statusTransitionCase{
		{
			name: "Pay", fromStatus: "matched", toStatus: "paid",
			run: func(svc OrderService) error { return svc.Pay(ctx, testBuyerID, testOrderID) },
		},
		{
			name: "Confirm", fromStatus: "paid", toStatus: "completed",
			run: func(svc OrderService) error { return svc.Confirm(ctx, testSellerID, testOrderID) },
		},
		{
			name: "Cancel", fromStatus: "matched", toStatus: "cancelled",
			run: func(svc OrderService) error {
				return svc.Cancel(ctx, testBuyerID, app_interface.CancelOrderRequest{ID: testOrderID, Reason: "changed mind"})
			},
		},
	}
}

// TestStatusTransitionConflictSkipsWalletOps 迴歸測試：條件式狀態轉換影響 0 列時必須回 409，
// 且不得執行任何錢包或掛單剩餘量操作（也不得鎖掛單）、不得寫狀態紀錄。
//
// 重現場景：同一筆 paid 訂單同時收到賣方 Confirm 與另一個請求（重送、或 Dispute 後的後台裁決）。
// legacy 的 UPDATE 只比對 id，兩個請求在 FindByID 都看到舊狀態後各自成功改寫，
// 並各自執行一次轉帳或解凍，造成同一筆託管資金被重複放出。
func TestStatusTransitionConflictSkipsWalletOps(t *testing.T) {
	for _, listingType := range []string{"sell", "buy"} {
		for _, tc := range statusTransitionCases() {
			t.Run(listingType+"/"+tc.name, func(t *testing.T) {
				d := newDepsFor(listingType)
				seedOrder(d, tc.fromStatus)
				zero := int64(0)
				d.store.forceOrderRows = &zero
				before := d.store.state.clone()

				err := tc.run(d.svc)
				if code := errCode(t, err); code != 409 {
					t.Fatalf("expected 409, got %d (%v)", code, err)
				}
				if err.Error() != "order status changed" {
					t.Fatalf("unexpected message: %q", err.Error())
				}
				wantCalls := []string{"updateOrder:" + tc.fromStatus + "->" + tc.toStatus}
				if tc.name == "Confirm" {
					// 放行先鎖訂單列讀取實付金額，再做條件式轉換。
					wantCalls = append([]string{"lockOrder"}, wantCalls...)
				}
				if !reflect.DeepEqual(d.store.calls, wantCalls) {
					t.Fatalf("calls = %v, want only %v", d.store.calls, wantCalls)
				}
				if !reflect.DeepEqual(d.store.state, before) {
					t.Fatalf("state must not change on conflict")
				}
			})
		}
	}
}

// TestStatusTransitionSucceedsWhenRowUpdated 對照組：影響 1 列時操作成功，狀態紀錄一次。
func TestStatusTransitionSucceedsWhenRowUpdated(t *testing.T) {
	for _, tc := range statusTransitionCases() {
		t.Run(tc.name, func(t *testing.T) {
			d := newSellDeps()
			seedOrder(d, tc.fromStatus)
			d.store.state.listing.RemainingAmount = toDecimal(testListingSize - testCryptoValue)

			if err := tc.run(d.svc); err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if got := d.store.state.orders[testOrderID].Status; got != tc.toStatus {
				t.Fatalf("order status = %q, want %q", got, tc.toStatus)
			}
			if len(d.store.state.logs) != 1 {
				t.Fatalf("expected exactly 1 status log, got %d", len(d.store.state.logs))
			}
		})
	}
}

// formatAmount 與錢包 repository 內部的金額格式相同。
func formatAmount(v decimal.Decimal) string {
	return v.StringFixed(money.Scale)
}

func (d *testDeps) cancel(uid int64) error {
	return d.svc.Cancel(context.Background(), uid, app_interface.CancelOrderRequest{ID: testOrderID, Reason: "changed mind"})
}

func (d *testDeps) timeout() error {
	o, err := d.expired.OrderRepo.FindByID(context.Background(), testOrderID)
	if err != nil {
		return err
	}
	_, err = cancelExpiredOrder(context.Background(), d.expired, o)
	return err
}

func (d *testDeps) payAndConfirm() error {
	if err := d.svc.Pay(context.Background(), testBuyerID, testOrderID); err != nil {
		return err
	}
	return d.svc.Confirm(context.Background(), testSellerID, testOrderID)
}

type walletWant struct {
	sellerAvailable, sellerFrozen, buyerAvailable, buyerFrozen, remaining float64
}

// seedLegacyBuyOrder 種入本版之前吃 buy 掛單成立的 matched 訂單：賣方已凍結 cryptoAmount，掛單剩餘量已扣減。
func seedLegacyBuyOrder(d *testDeps) {
	seedOrder(d, "matched")
	d.store.setWallet(testSellerID, testListingSize-testCryptoValue, testCryptoValue)
	d.store.state.listing.RemainingAmount = toDecimal(testListingSize - testCryptoValue)
}

// TestAccountingPaths 依 p2p-order「吃單的凍結規則」驗證 buy/sell × 建單後取消/逾時/確認 的記帳結果，
// 並驗證全部錢包 available + frozen 總和守恆、凍結餘額不為負。（refund 於 backend_admin 驗證。）
//
// 迴歸重點：legacy 對 sell 掛單的取消/逾時會解凍賣方並還原剩餘量，額度被釋放兩次；
// 對 buy 掛單則建單不凍結、Confirm 卻從賣方凍結餘額轉出。
func TestAccountingPaths(t *testing.T) {
	afterCreate := map[string]walletWant{
		"sell": {sellerAvailable: 0, sellerFrozen: 100, buyerAvailable: 0, buyerFrozen: 0, remaining: 90},
		"buy":  {sellerAvailable: 90, sellerFrozen: 10, buyerAvailable: 0, buyerFrozen: 0, remaining: 90},
	}
	cases := []struct {
		path string
		run  func(d *testDeps) error
		want map[string]walletWant
	}{
		{
			path: "cancel by buyer",
			run:  func(d *testDeps) error { return d.cancel(testBuyerID) },
			want: map[string]walletWant{
				"sell": {sellerAvailable: 0, sellerFrozen: 100, remaining: 100},
				"buy":  {sellerAvailable: 100, sellerFrozen: 0, remaining: 100},
			},
		},
		{
			path: "cancel by seller",
			run:  func(d *testDeps) error { return d.cancel(testSellerID) },
			want: map[string]walletWant{
				"sell": {sellerAvailable: 0, sellerFrozen: 100, remaining: 100},
				"buy":  {sellerAvailable: 100, sellerFrozen: 0, remaining: 100},
			},
		},
		{
			path: "timeout",
			run:  func(d *testDeps) error { return d.timeout() },
			want: map[string]walletWant{
				"sell": {sellerAvailable: 0, sellerFrozen: 100, remaining: 100},
				"buy":  {sellerAvailable: 100, sellerFrozen: 0, remaining: 100},
			},
		},
		{
			path: "pay and confirm",
			run:  func(d *testDeps) error { return d.payAndConfirm() },
			want: map[string]walletWant{
				"sell": {sellerAvailable: 0, sellerFrozen: 90, buyerAvailable: 10, remaining: 90},
				"buy":  {sellerAvailable: 90, sellerFrozen: 0, buyerAvailable: 10, remaining: 90},
			},
		},
	}

	for _, listingType := range []string{"sell", "buy"} {
		for _, tc := range cases {
			t.Run(listingType+"/"+tc.path, func(t *testing.T) {
				d := newDepsFor(listingType)
				total := d.store.totalUSDT()

				// buy 掛單已不可吃單，只剩本版之前成立的在途訂單：以建單後的狀態直接種入。
				if listingType == "buy" {
					seedLegacyBuyOrder(d)
				} else if _, err := d.create(testBuyerID, testFiatValue); err != nil {
					t.Fatalf("create: %v", err)
				}
				w := afterCreate[listingType]
				assertWallet(t, d, testSellerID, w.sellerAvailable, w.sellerFrozen)
				assertWallet(t, d, testBuyerID, w.buyerAvailable, w.buyerFrozen)
				assertRemaining(t, d, w.remaining)

				if err := tc.run(d); err != nil {
					t.Fatalf("%s: %v", tc.path, err)
				}
				w = tc.want[listingType]
				assertWallet(t, d, testSellerID, w.sellerAvailable, w.sellerFrozen)
				assertWallet(t, d, testBuyerID, w.buyerAvailable, w.buyerFrozen)
				assertRemaining(t, d, w.remaining)
				if got := d.store.totalUSDT(); !got.Equal(total) {
					t.Fatalf("total balance changed from %v to %v", total, got)
				}
			})
		}
	}
}

// TestRepeatedSellCancelThenListingCancelNeverNegative 迴歸測試（F2）：sell 掛單連續 3 輪「吃單 → 取消/逾時」後，
// 賣方錢包不變、掛單剩餘量回到 100；此時取消掛單只會解凍 remaining 100，凍結歸零而不為負。
// legacy 每輪都會先解凍賣方再還原剩餘量，三輪後取消掛單會讓凍結餘額變成 -30。
func TestRepeatedSellCancelThenListingCancelNeverNegative(t *testing.T) {
	d := newSellDeps()
	for i := 0; i < 3; i++ {
		if _, err := d.create(testBuyerID, testFiatValue); err != nil {
			t.Fatalf("round %d create: %v", i, err)
		}
		o := d.store.state.orders[d.store.state.nextOrderID-1]
		var err error
		if i%2 == 0 {
			err = d.svc.Cancel(context.Background(), testBuyerID, app_interface.CancelOrderRequest{ID: o.ID, Reason: "r"})
		} else {
			_, err = cancelExpiredOrder(context.Background(), d.expired, &o)
		}
		if err != nil {
			t.Fatalf("round %d release: %v", i, err)
		}
		assertWallet(t, d, testSellerID, 0, testListingSize)
		assertRemaining(t, d, testListingSize)
	}
	if d.store.hasCall("unfreeze") {
		t.Fatalf("sell order release must not unfreeze the seller while the listing is active, calls=%v", d.store.calls)
	}

	// 取消掛單在 listing service 驗證；這裡只確認凍結額度與 remaining 一致，解凍 remaining 後恰好歸零。
	if got := d.store.wallet(testSellerID).frozen.Sub(d.store.state.listing.RemainingAmount); !got.IsZero() {
		t.Fatalf("seller frozen must equal listing remaining before listing cancel, diff=%v", got)
	}
}

// TestReleaseAfterSellListingCancelled 舊資料情境：H2 之前可以「先取消 sell 掛單、訂單仍在途」，
// 掛單取消時只解凍了當時的 remaining，在途訂單的額度仍凍結在賣方。取消或逾時這筆訂單時必須解凍賣方，
// 且不得還原已取消掛單的剩餘量。
func TestReleaseAfterSellListingCancelled(t *testing.T) {
	for _, path := range []string{"cancel", "timeout"} {
		t.Run(path, func(t *testing.T) {
			d := newSellDeps()
			d.store.state.listing.Status = "cancelled"
			d.store.state.listing.RemainingAmount = decimal.Zero
			d.store.setWallet(testSellerID, 90, testCryptoValue)
			seedOrder(d, "matched")

			var err error
			if path == "cancel" {
				err = d.cancel(testBuyerID)
			} else {
				err = d.timeout()
			}
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			assertWallet(t, d, testSellerID, testListingSize, 0)
			assertRemaining(t, d, 0)
		})
	}
}

// TestReleaseLockOrder 驗證取消與逾時的鎖序固定為「訂單列條件式 UPDATE → 掛單列 FOR UPDATE → 錢包/剩餘量」，
// 與建單、取消掛單「先鎖掛單列」不形成相反鎖序；且釋放只在條件式 UPDATE 影響 1 列之後發生。
func TestReleaseLockOrder(t *testing.T) {
	cases := []struct {
		listingType, path string
		want              []string
	}{
		{"buy", "cancel", []string{"updateOrder:matched->cancelled", "lockListing", "unfreeze", "restoreListing"}},
		{"sell", "cancel", []string{"updateOrder:matched->cancelled", "lockListing", "restoreListing"}},
		{"buy", "timeout", []string{"updateOrder:matched->timeout", "lockListing", "unfreeze", "restoreListing", "statusLog"}},
		{"sell", "timeout", []string{"updateOrder:matched->timeout", "lockListing", "restoreListing", "statusLog"}},
	}
	for _, tc := range cases {
		t.Run(tc.listingType+"/"+tc.path, func(t *testing.T) {
			d := newDepsFor(tc.listingType)
			seedOrder(d, "matched")
			if tc.listingType == "buy" {
				d.store.setWallet(testSellerID, 90, testCryptoValue)
			}

			var err error
			if tc.path == "cancel" {
				err = d.cancel(testBuyerID)
			} else {
				err = d.timeout()
			}
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			got := d.store.calls
			if tc.path == "cancel" {
				// 取消的狀態日誌在交易提交後寫入（既有行為），不屬於交易內的鎖序。
				got = got[:len(got)-1]
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("calls = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestTimeoutSkipsWhenOrderNoLongerMatched 與付款或取消競速：逾時的條件式 UPDATE 影響 0 列時直接結束，
// 不鎖掛單、不動錢包與剩餘量、不寫狀態日誌。
func TestTimeoutSkipsWhenOrderNoLongerMatched(t *testing.T) {
	for _, listingType := range []string{"sell", "buy"} {
		t.Run(listingType, func(t *testing.T) {
			d := newDepsFor(listingType)
			seedOrder(d, "paid")
			before := d.store.state.clone()

			if err := d.timeout(); err != nil {
				t.Fatalf("expected nil, got %v", err)
			}
			if want := []string{"updateOrder:matched->timeout"}; !reflect.DeepEqual(d.store.calls, want) {
				t.Fatalf("calls = %v, want %v", d.store.calls, want)
			}
			if !reflect.DeepEqual(d.store.state, before) {
				t.Fatalf("state must not change")
			}
		})
	}
}

// TestProcessExpiredOrdersPublishesTimeout 逾時轉換成功時於交易提交後發布 timeout 推播；
// 訂單已不是 matched（例如已付款）時不發布。
func TestProcessExpiredOrdersPublishesTimeout(t *testing.T) {
	cases := []struct {
		status      string
		wantPublish bool
	}{
		{"matched", true},
		{"paid", false},
	}
	for _, tc := range cases {
		t.Run(tc.status, func(t *testing.T) {
			d := newDepsFor("sell")
			seedOrder(d, tc.status)

			if err := ProcessExpiredOrders(context.Background(), d.expired); err != nil {
				t.Fatalf("expected nil, got %v", err)
			}
			if !tc.wantPublish {
				if len(d.store.publishLog) != 0 {
					t.Fatalf("must not publish when the order was not timed out, got %v", d.store.publishLog)
				}
				return
			}
			if got := d.store.state.orders[testOrderID].Status; got != "timeout" {
				t.Fatalf("status = %s, want timeout", got)
			}
			// 後台、買方、賣方的即時事件各一則，買賣雙方的推播各一則，且都在交易提交後。
			if len(d.store.publishLog) != 5 {
				t.Fatalf("expected 5 publishes, got %v", d.store.publishLog)
			}
			for _, inTx := range d.store.publishLog {
				if inTx {
					t.Fatalf("NATS must be published after commit, not inside the transaction")
				}
			}
		})
	}
}

// TestReleaseFailureRollsBackStatusChange 釋放任一步失敗時，訂單狀態轉換必須一併回滾，額度不變。
func TestReleaseFailureRollsBackStatusChange(t *testing.T) {
	for _, path := range []string{"cancel", "timeout"} {
		for _, step := range []string{"lockListing", "unfreeze", "restoreListing"} {
			t.Run(path+"/"+step, func(t *testing.T) {
				d := newBuyDeps()
				d.store.setWallet(testSellerID, 90, testCryptoValue)
				seedOrder(d, "matched")
				d.store.failStep = step
				before := d.store.state.clone()

				var err error
				if path == "cancel" {
					err = d.cancel(testBuyerID)
				} else {
					err = d.timeout()
				}
				if !errors.Is(err, errInjected) {
					t.Fatalf("expected injected error, got %v", err)
				}
				if !reflect.DeepEqual(d.store.state, before) {
					t.Fatalf("state must be fully rolled back")
				}
			})
		}
	}
}

// TestFreezeAndReleaseAmountFormatConsistent 迴歸測試（S7）：本版之前吃 buy 掛單凍結的金額
// （固定 18 位小數字串）必須與取消/逾時時解凍的金額完全相同，小數金額（0.1、0.3）才不會留下凍結殘差。
func TestFreezeAndReleaseAmountFormatConsistent(t *testing.T) {
	for _, amount := range []float64{0.1, 0.3, 1.1, 33.333333} {
		for _, path := range []string{"cancel", "timeout"} {
			t.Run(fmt.Sprintf("%v/%s", amount, path), func(t *testing.T) {
				d := newBuyDeps()
				seedOrder(d, "matched")
				o := d.store.state.orders[testOrderID]
				o.CryptoAmount = toDecimal(amount)
				d.store.state.orders[testOrderID] = o
				frozen := formatAmount(toDecimal(amount))
				d.store.setWallet(testSellerID, testListingSize-amount, amount)

				var err error
				if path == "cancel" {
					err = d.cancel(testSellerID)
				} else {
					err = d.timeout()
				}
				if err != nil {
					t.Fatalf("%s: %v", path, err)
				}

				if len(d.store.unfreezeAmounts) != 1 {
					t.Fatalf("expected one unfreeze, got %v", d.store.unfreezeAmounts)
				}
				if released := formatAmount(d.store.unfreezeAmounts[0]); released != frozen {
					t.Fatalf("release amount %q differs from frozen amount %q", released, frozen)
				}
				if got := d.store.wallet(testSellerID).frozen; !got.IsZero() {
					t.Fatalf("seller frozen must return to 0, got %v", got)
				}
			})
		}
	}
}

// TestCreateOrderRejectsSuspendedUsers 暫停下單：吃單者被暫停回 403 並帶原因；掛單者被暫停回 400 且不透露原因。
// 兩種情況都在掛單列鎖之後、任何錢包或訂單寫入之前拒絕，狀態完全不變；
// 吃單者與掛單者依 user id 升冪查詢。
func TestCreateOrderRejectsSuspendedUsers(t *testing.T) {
	for _, listingType := range []string{"sell"} {
		taker := takerOf(listingType)
		owner := testSellerID
		cases := []struct {
			name      string
			suspended int64
			wantCode  int
			wantMsg   string
		}{
			{name: "taker suspended", suspended: taker, wantCode: 403, wantMsg: "您的下單功能已暫停，原因：違規測試"},
			{name: "owner suspended", suspended: owner, wantCode: 400, wantMsg: "listing is not available"},
		}
		for _, tc := range cases {
			t.Run(listingType+"/"+tc.name, func(t *testing.T) {
				d := newDepsFor(listingType)
				d.suspensions.suspended[tc.suspended] = "違規測試"
				before := d.store.state.clone()

				_, err := d.create(taker, testFiatValue)
				if code := errCode(t, err); code != tc.wantCode || err.Error() != tc.wantMsg {
					t.Fatalf("expected %d %q, got %d %q", tc.wantCode, tc.wantMsg, code, err.Error())
				}
				if want := []string{"lockListing", "ownerMerchant", "suspensionCheck"}; !reflect.DeepEqual(d.store.calls, want) {
					t.Fatalf("calls = %v, want %v", d.store.calls, want)
				}
				if want := [][]int64{{testSellerID, testBuyerID}}; !reflect.DeepEqual(d.suspensions.lookups, want) {
					t.Fatalf("suspension lookups = %v, want %v (ascending user id)", d.suspensions.lookups, want)
				}
				if d.store.rollbacks != 1 || !reflect.DeepEqual(d.store.state, before) {
					t.Fatalf("state must be fully rolled back (rollbacks=%d)", d.store.rollbacks)
				}
				if len(d.store.publishLog) != 0 {
					t.Fatalf("nothing must be published on rejection")
				}
			})
		}
	}
}

// TestConfirmCompletesDrainedListing 放行後掛單剩餘量為 0 且沒有其他進行中訂單時轉為 completed；
// 鎖序為「訂單列 FOR UPDATE 與條件式 UPDATE → 掛單列 FOR UPDATE → 錢包轉帳」，完成檢查在掛單列鎖內，
// 託管紀錄與狀態紀錄與放行同一交易寫入。
func TestConfirmCompletesDrainedListing(t *testing.T) {
	d := newSellDeps()
	d.store.state.listing.RemainingAmount = decimal.Zero
	d.store.setWallet(testSellerID, 0, testCryptoValue)
	seedOrder(d, "paid")

	if err := d.svc.Confirm(context.Background(), testSellerID, testOrderID); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	want := []string{"lockOrder", "updateOrder:paid->completed", "lockListing", "transfer", "escrow", "hasActiveOrders", "completeListing", "statusLog"}
	if got := d.store.calls; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if o := d.store.state.orders[testOrderID]; !o.ReleasedAmount.Valid || !o.ReleasedAmount.Decimal.Equal(toDecimal(testCryptoValue)) {
		t.Fatalf("released amount = %+v, want %v", o.ReleasedAmount, testCryptoValue)
	}
	if got := d.store.state.listing.Status; got != entity.ListingStatusCompleted {
		t.Fatalf("listing status = %q, want completed", got)
	}
	assertWallet(t, d, testSellerID, 0, 0)
	assertWallet(t, d, testBuyerID, testCryptoValue, 0)
}

// TestConfirmKeepsListingOpen 剩餘量不為 0，或仍有其他進行中訂單時，放行不改變掛單狀態。
func TestConfirmKeepsListingOpen(t *testing.T) {
	t.Run("remaining", func(t *testing.T) {
		d := newSellDeps()
		d.store.state.listing.RemainingAmount = toDecimal(testListingSize - testCryptoValue)
		seedOrder(d, "paid")

		if err := d.svc.Confirm(context.Background(), testSellerID, testOrderID); err != nil {
			t.Fatalf("confirm: %v", err)
		}
		if d.store.hasCall("completeListing") || d.store.state.listing.Status != entity.ListingStatusActive {
			t.Fatalf("listing must stay active, calls=%v", d.store.calls)
		}
	})
	t.Run("other active order", func(t *testing.T) {
		d := newSellDeps()
		d.store.state.listing.RemainingAmount = decimal.Zero
		d.store.setWallet(testSellerID, 0, 2*testCryptoValue)
		seedOrder(d, "paid")
		other := d.store.state.orders[testOrderID]
		other.ID, other.OrderNo, other.Status = testOrderID+1, "P2P20261108000002", "matched"
		d.store.state.orders[other.ID] = other

		if err := d.svc.Confirm(context.Background(), testSellerID, testOrderID); err != nil {
			t.Fatalf("confirm: %v", err)
		}
		if d.store.hasCall("completeListing") || d.store.state.listing.Status != entity.ListingStatusActive {
			t.Fatalf("listing must stay active while another order is in progress, calls=%v", d.store.calls)
		}
	})
}

// TestCreateOrderRejectsUnverifiedTaker 吃單者未通過實名：在暫停檢查之後、讀取系統設定之前回 403（ErrVerificationRequired），
// 只查詢吃單者，整筆回滾（不建單、不扣量、不寫託管與日誌）、不發布事件。
func TestCreateOrderRejectsUnverifiedTaker(t *testing.T) {
	d := newSellDeps()
	d.kyc.unverified[testBuyerID] = true
	before := d.store.state.clone()

	_, err := d.create(testBuyerID, testFiatValue)
	if !errors.Is(err, kyc_service.ErrVerificationRequired) {
		t.Fatalf("expected ErrVerificationRequired, got %v", err)
	}
	if code := errCode(t, err); code != 403 {
		t.Fatalf("expected 403, got %d", code)
	}
	if want := []string{"lockListing", "ownerMerchant", "suspensionCheck", "kycCheck"}; !reflect.DeepEqual(d.store.calls, want) {
		t.Fatalf("calls = %v, want %v", d.store.calls, want)
	}
	if want := []int64{testBuyerID}; !reflect.DeepEqual(d.kyc.lookups, want) {
		t.Fatalf("kyc lookups = %v, want %v (taker only)", d.kyc.lookups, want)
	}
	if d.store.rollbacks != 1 || !reflect.DeepEqual(d.store.state, before) || len(d.store.publishLog) != 0 {
		t.Fatalf("state must be fully rolled back without publishing (rollbacks=%d)", d.store.rollbacks)
	}
}

// TestCreateOrderSuspensionCheckedBeforeKYC 吃單者同時被暫停且未通過實名時回暫停的 403（暫停檢查在前）。
func TestCreateOrderSuspensionCheckedBeforeKYC(t *testing.T) {
	d := newSellDeps()
	d.kyc.unverified[testBuyerID] = true
	d.suspensions.suspended[testBuyerID] = "違規測試"

	_, err := d.create(testBuyerID, testFiatValue)
	if errors.Is(err, kyc_service.ErrVerificationRequired) || errCode(t, err) != 403 {
		t.Fatalf("expected suspension 403, got %v", err)
	}
	if d.store.hasCall("kycCheck") {
		t.Fatalf("kyc must not be checked after a suspension rejection, calls=%v", d.store.calls)
	}
}

// seedPaidOrder 建立 paid 訂單：單價 32、數量 testCryptoValue，實付金額為 paid（新台幣元）。
func seedPaidOrder(d *testDeps, paid int64) {
	seedOrder(d, "paid")
	o := d.store.state.orders[testOrderID]
	o.Price = toDecimal(32)
	o.PaymentChannel = entity.PaymentChannelECPay
	o.PaidAmount = decimal.NullDecimal{Decimal: decimal.NewFromInt(paid), Valid: true}
	d.store.state.orders[testOrderID] = o
}

// TestConfirmPartialRelease 少付時只放行實付金額換算的數量，其餘退回掛單；
// 放行、退回、託管紀錄與狀態紀錄在同一交易，且 released + returned = cryptoAmount。
func TestConfirmPartialRelease(t *testing.T) {
	d := newSellDeps()
	d.store.state.listing.RemainingAmount = toDecimal(testListingSize - testCryptoValue)
	seedPaidOrder(d, 160) // 160 / 32 = 5

	if err := d.svc.Confirm(context.Background(), testSellerID, testOrderID); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	want := []string{"lockOrder", "updateOrder:paid->completed", "lockListing", "transfer", "escrow",
		"lockListing", "restoreListing", "escrow", "lockListing", "statusLog"}
	if got := d.store.calls; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	released, returned := toDecimal(5), toDecimal(5)
	o := d.store.state.orders[testOrderID]
	if !o.ReleasedAmount.Valid || !o.ReleasedAmount.Decimal.Equal(released) {
		t.Fatalf("released amount = %+v, want %v", o.ReleasedAmount, released)
	}
	if got := d.store.state.listing.RemainingAmount; !got.Equal(toDecimal(testListingSize - testCryptoValue).Add(returned)) {
		t.Fatalf("listing remaining = %v, want returned amount restored", got)
	}
	if b := d.store.state.wallets[walletKey{testBuyerID, "USDT"}]; !b.available.Equal(released) {
		t.Fatalf("buyer available = %v, want %v", b.available, released)
	}
	escrows := d.store.state.escrows
	if len(escrows) != 2 || escrows[0].Action != "release" || !escrows[0].Amount.Equal(released) ||
		escrows[1].Action != "refund" || !escrows[1].Amount.Equal(returned) {
		t.Fatalf("escrows = %+v, want release 5 then refund 5", escrows)
	}
	logs := d.store.state.logs
	if len(logs) != 1 || logs[0].Remark == nil || logs[0].ToStatus != "completed" {
		t.Fatalf("status log must note the partial release, got %+v", logs)
	}
	if d.store.state.listing.Status == entity.ListingStatusCompleted {
		t.Fatalf("listing with returned amount must not complete")
	}
}

// TestConfirmNothingToRelease 實付金額換算的放行數量為 0 時回 409，狀態與資金皆不變。
func TestConfirmNothingToRelease(t *testing.T) {
	d := newSellDeps()
	seedPaidOrder(d, 0)
	o := d.store.state.orders[testOrderID]
	o.PaidAmount = decimal.NullDecimal{Decimal: toDecimal(0.0000000000000000001), Valid: true}
	d.store.state.orders[testOrderID] = o
	before := d.store.state.clone()

	err := d.svc.Confirm(context.Background(), testSellerID, testOrderID)
	if errCode(t, err) != 409 {
		t.Fatalf("expected 409, got %v", err)
	}
	if !reflect.DeepEqual(d.store.state, before) {
		t.Fatalf("state must be unchanged")
	}
	if len(d.store.publishLog) != 0 {
		t.Fatalf("nothing must be published")
	}
}
