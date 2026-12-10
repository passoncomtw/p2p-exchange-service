package server

// 商家更換收款帳戶（PUT /merchant/payment-methods/:id）的 PostgreSQL 整合測試，沿用 bizHarness（正式路由、授權中介層與服務）。
// 環境變數 TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	merchant_trade_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_trade"
	apierrors "p2p-exchange/internal/errors"
)

func changePaymentMethodPath(id int64) string {
	return fmt.Sprintf("/merchant/payment-methods/%d", id)
}

// changeBody 更換收款帳戶的請求內容；code 為空字串時不帶 totpCode。
func changeBody(bank, name, number, code string) map[string]any {
	body := map[string]any{"bankName": bank, "accountName": name, "accountNumber": number}
	if code != "" {
		body["totpCode"] = code
	}
	return body
}

// paymentSnapshot 商家收款方式與掛單、訂單指向的快照，用來確認被拒的請求沒有留下任何異動。
type paymentSnapshot struct {
	activeMethods  []int64
	totalMethods   int64
	listingMethods map[int64]int64
	orderMethods   map[int64]int64
}

func (h *bizHarness) paymentSnapshot(t *testing.T, uid int64) paymentSnapshot {
	t.Helper()
	ctx := context.Background()
	snap := paymentSnapshot{listingMethods: map[int64]int64{}, orderMethods: map[int64]int64{}}
	if err := h.conn.QueryRowsCtx(ctx, &snap.activeMethods,
		`SELECT id FROM payment_methods WHERE user_id = $1 AND is_active ORDER BY id`, uid); err != nil {
		t.Fatal(err)
	}
	snap.totalMethods = h.count(t, `SELECT COUNT(*) FROM payment_methods WHERE user_id = $1`, uid)
	var rows []struct {
		ID              int64 `db:"id"`
		PaymentMethodID int64 `db:"payment_method_id"`
	}
	if err := h.conn.QueryRowsCtx(ctx, &rows, `SELECT id, payment_method_id FROM listings WHERE user_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		snap.listingMethods[r.ID] = r.PaymentMethodID
	}
	rows = nil
	if err := h.conn.QueryRowsCtx(ctx, &rows, `SELECT id, payment_method_id FROM orders WHERE seller_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		snap.orderMethods[r.ID] = r.PaymentMethodID
	}
	return snap
}

func requireSameSnapshot(t *testing.T, label string, before, after paymentSnapshot) {
	t.Helper()
	if !slices.Equal(before.activeMethods, after.activeMethods) || before.totalMethods != after.totalMethods ||
		fmt.Sprint(before.listingMethods) != fmt.Sprint(after.listingMethods) || fmt.Sprint(before.orderMethods) != fmt.Sprint(after.orderMethods) {
		t.Fatalf("%s changed data: before %+v, after %+v", label, before, after)
	}
}

func (h *bizHarness) listingPaymentMethod(t *testing.T, id int64) int64 {
	t.Helper()
	var pm int64
	if err := h.conn.QueryRowCtx(context.Background(), &pm, `SELECT payment_method_id FROM listings WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return pm
}

func (h *bizHarness) orderPaymentMethod(t *testing.T, id int64) int64 {
	t.Helper()
	var pm int64
	if err := h.conn.QueryRowCtx(context.Background(), &pm, `SELECT payment_method_id FROM orders WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return pm
}

func (h *bizHarness) orderReceivingAccount(t *testing.T, m *activeMerchant, orderID int64) *merchant_interface.ReceivingAccount {
	t.Helper()
	var detail merchant_interface.OrderDetailResponse
	h.mustDo(t, http.MethodGet, fmt.Sprintf("/merchant/orders/%d", orderID), m.token, nil, &detail)
	return detail.ReceivingAccount
}

// TestMerchantChangePaymentMethod 更換成功：本人只剩新帳戶啟用；active / paused 掛單改指向新帳戶，已下架掛單與既有訂單不改寫；
// 既有訂單詳情顯示舊帳戶，之後成立的訂單使用新帳戶；回應帶進行中訂單筆數。
func TestMerchantChangePaymentMethod(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)
	oldID := h.paymentMethodOf(t, m)

	activeListing := h.createListing(t, m, "100")
	pausedListing := h.createListing(t, m, "50")
	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/listings/%d/pause", pausedListing), m.token, nil, nil)
	cancelledListing := h.createListing(t, m, "10")
	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/listings/%d/cancel", cancelledListing), m.token, nil, nil)
	before, err := h.takeListing(buyer, activeListing, "300")
	if err != nil {
		t.Fatalf("take listing: %v", err)
	}

	var resp merchant_interface.ChangePaymentMethodResponse
	h.mustDo(t, http.MethodPut, changePaymentMethodPath(oldID), m.token,
		changeBody("  新銀行  ", " 新商行 ", " 0123-4567890 ", h.freshCode(t, m)), &resp)
	if resp.ID == 0 || resp.ID == oldID || resp.ActiveOrderCount != 1 {
		t.Fatalf("change response = %+v", resp)
	}

	var list app_interface.ListPaymentMethodsResponse
	h.mustDo(t, http.MethodGet, "/merchant/payment-methods", m.token, nil, &list)
	if len(list.List) != 1 || list.List[0].ID != resp.ID || list.List[0].BankName != "新銀行" ||
		list.List[0].AccountName != "新商行" || list.List[0].AccountNumber != "0123-4567890" || list.List[0].Type != "bank_transfer" {
		t.Fatalf("payment methods after change = %+v", list.List)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_methods WHERE user_id = $1 AND is_active`, m.appUserID); n != 1 {
		t.Fatalf("active payment methods = %d, want 1", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_methods WHERE id = $1 AND merchant_id = $2 AND is_active`, resp.ID, m.id); n != 1 {
		t.Fatal("new payment method not recorded for merchant")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_methods WHERE id = $1 AND NOT is_active`, oldID); n != 1 {
		t.Fatal("old payment method still active")
	}

	for _, c := range []struct {
		label     string
		listingID int64
		want      int64
	}{{"active", activeListing, resp.ID}, {"paused", pausedListing, resp.ID}, {"cancelled", cancelledListing, oldID}} {
		if got := h.listingPaymentMethod(t, c.listingID); got != c.want {
			t.Fatalf("%s listing payment method = %d, want %d", c.label, got, c.want)
		}
	}
	if got := h.orderPaymentMethod(t, before.ID); got != oldID {
		t.Fatalf("existing order payment method = %d, want %d", got, oldID)
	}
	if acc := h.orderReceivingAccount(t, m, before.ID); acc == nil || acc.BankName != "測試銀行" ||
		acc.AccountName != "測試商行" || acc.AccountNumber != "000123456789" {
		t.Fatalf("existing order receiving account = %+v", acc)
	}

	after, err := h.takeListing(h.newAppUser(t), activeListing, "300")
	if err != nil {
		t.Fatalf("take listing after change: %v", err)
	}
	if got := h.orderPaymentMethod(t, after.ID); got != resp.ID {
		t.Fatalf("new order payment method = %d, want %d", got, resp.ID)
	}
	if acc := h.orderReceivingAccount(t, m, after.ID); acc == nil || acc.AccountNumber != "0123-4567890" {
		t.Fatalf("new order receiving account = %+v", acc)
	}
	// 既有訂單照常完成，不受更換影響。
	if err := h.orderSvc.Pay(context.Background(), buyer, before.ID); err != nil {
		t.Fatalf("pay existing order: %v", err)
	}
	h.mustDo(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", before.ID), m.token, nil, nil)
}

// TestMerchantChangePaymentMethodRejections 被拒的更換一律不異動：缺碼、錯碼、重用碼 400；欄位不合法 400；
// 他人、已停用、不存在的 id 404（交易回滾）；停權後 401。
func TestMerchantChangePaymentMethodRejections(t *testing.T) {
	h := newBizHarness(t)
	m, other := h.newActiveMerchant(t, "1000"), h.newActiveMerchant(t, "0")
	listingID := h.createListing(t, m, "100")
	if _, err := h.takeListing(h.newAppUser(t), listingID, "300"); err != nil {
		t.Fatalf("take listing: %v", err)
	}
	current := h.paymentMethodOf(t, m)
	otherBefore := h.paymentSnapshot(t, other.appUserID)

	expectRejected := func(label string, want int, id int64, body map[string]any) {
		t.Helper()
		before := h.paymentSnapshot(t, m.appUserID)
		h.expectStatus(t, label, want, http.MethodPut, changePaymentMethodPath(id), m.token, body)
		requireSameSnapshot(t, label, before, h.paymentSnapshot(t, m.appUserID))
	}

	expectRejected("missing code", http.StatusBadRequest, current, changeBody("新銀行", "新商行", "123", ""))
	expectRejected("blank code", http.StatusBadRequest, current, changeBody("新銀行", "新商行", "123", "   "))
	valid := h.freshCode(t, m)
	wrong := "000000"
	if wrong == valid {
		wrong = "111111"
	}
	expectRejected("wrong code", http.StatusBadRequest, current, changeBody("新銀行", "新商行", "123", wrong))

	for _, c := range []struct {
		label string
		body  map[string]any
	}{
		{"blank bank", changeBody("   ", "新商行", "123", valid)},
		{"blank account name", changeBody("新銀行", " ", "123", valid)},
		{"blank account number", changeBody("新銀行", "新商行", "  ", valid)},
		{"letters in account number", changeBody("新銀行", "新商行", "12A3", valid)},
		{"bank too long", changeBody(fmt.Sprintf("%0101d", 0), "新商行", "123", valid)},
		{"account name too long", changeBody("新銀行", fmt.Sprintf("%0101d", 0), "123", valid)},
		{"account number too long", changeBody("新銀行", "新商行", fmt.Sprintf("%051d", 0), valid)},
		{"missing field", map[string]any{"bankName": "新銀行", "accountName": "新商行", "totpCode": valid}},
	} {
		expectRejected(c.label, http.StatusBadRequest, current, c.body)
	}

	var changed merchant_interface.ChangePaymentMethodResponse
	h.mustDo(t, http.MethodPut, changePaymentMethodPath(current), m.token, changeBody("新銀行", "新商行", "123", valid), &changed)
	expectRejected("replayed code", http.StatusBadRequest, changed.ID, changeBody("再換銀行", "新商行", "456", valid))

	expectRejected("peer payment method", http.StatusNotFound, h.paymentMethodOf(t, other), changeBody("新銀行", "新商行", "789", h.freshCode(t, m)))
	requireSameSnapshot(t, "peer merchant", otherBefore, h.paymentSnapshot(t, other.appUserID))
	expectRejected("deactivated payment method", http.StatusNotFound, current, changeBody("新銀行", "新商行", "789", h.freshCode(t, m)))
	expectRejected("missing payment method", http.StatusNotFound, 9_000_000_000_000, changeBody("新銀行", "新商行", "789", h.freshCode(t, m)))

	if err := h.admin.Suspend(context.Background(), h.superID, m.id); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	expectRejected("suspended", http.StatusUnauthorized, changed.ID, changeBody("新銀行", "新商行", "789", h.freshCode(t, m)))
}

// TestMerchantChangePaymentMethodSuspendedService 略過授權中介層直接呼叫服務：商家已停權時回 401 且不異動。
func TestMerchantChangePaymentMethodSuspendedService(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "0")
	session, err := h.auth.ParseToken(m.token)
	if err != nil {
		t.Fatal(err)
	}
	current := h.paymentMethodOf(t, m)
	before := h.paymentSnapshot(t, m.appUserID)
	if err := h.admin.Suspend(context.Background(), h.superID, m.id); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	_, err = h.trade.ChangePaymentMethod(context.Background(),
		merchant_trade_service.Merchant{MerchantID: m.id, AppUserID: m.appUserID, Session: session},
		merchant_interface.ChangePaymentMethodRequest{ID: current, BankName: "新銀行", AccountName: "新商行", AccountNumber: "123", TOTPCode: h.freshCode(t, m)})
	requireAppStatus(t, "suspended merchant", err, http.StatusUnauthorized)
	requireSameSnapshot(t, "suspended merchant", before, h.paymentSnapshot(t, m.appUserID))
}

// TestMerchantChangePaymentMethodLegacyDuplicates 舊資料有兩筆啟用中且 merchant_id 為 NULL 的收款方式（無法建立掛單）：
// 更換後全部停用、只剩新帳戶，可以建立掛單。
func TestMerchantChangePaymentMethodLegacyDuplicates(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchantWithoutPaymentMethod(t)
	if _, _, err := h.wallets.Deposit(ctx, m.appUserID, bizCurrency, "100"); err != nil {
		t.Fatal(err)
	}
	var legacy []int64
	for i := 0; i < 2; i++ {
		var id int64
		if err := h.conn.QueryRowCtx(ctx, &id,
			`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, '舊銀行', '舊商行', $2) RETURNING id`,
			m.appUserID, fmt.Sprintf("00%d", i)); err != nil {
			t.Fatal(err)
		}
		legacy = append(legacy, id)
	}
	h.expectStatus(t, "listing with duplicate payment methods", http.StatusConflict, http.MethodPost, "/merchant/listings", m.token, listingBody("10"))

	var resp merchant_interface.ChangePaymentMethodResponse
	h.mustDo(t, http.MethodPut, changePaymentMethodPath(legacy[1]), m.token, changeBody("新銀行", "新商行", "123", h.freshCode(t, m)), &resp)
	if resp.ActiveOrderCount != 0 {
		t.Fatalf("change response = %+v", resp)
	}
	snap := h.paymentSnapshot(t, m.appUserID)
	if !slices.Equal(snap.activeMethods, []int64{resp.ID}) || snap.totalMethods != 3 {
		t.Fatalf("payment methods after change = %+v", snap)
	}
	listingID := h.createListing(t, m, "10")
	if got := h.listingPaymentMethod(t, listingID); got != resp.ID {
		t.Fatalf("listing payment method = %d, want %d", got, resp.ID)
	}
	h.requireBalance(t, "after listing", m.appUserID, "90", "10")
}

// TestMerchantChangePaymentMethodRacesOrders 更換與吃單、商家建立掛單並發多輪：全部成功（沒有死鎖或其他錯誤）；
// 每輪結束後本人只有一筆啟用中的收款方式，active / paused 掛單都指向它，每筆訂單指向更換前或更換後的帳戶。
func TestMerchantChangePaymentMethodRacesOrders(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "100000")
	const rounds, takers = 6, 4
	buyers := make([]int64, takers)
	for i := range buyers {
		buyers[i] = h.newAppUser(t)
	}
	targets := []int64{h.createListing(t, m, "1000"), h.createListing(t, m, "1000")}
	session, err := h.auth.ParseToken(m.token)
	if err != nil {
		t.Fatal(err)
	}
	who := merchant_trade_service.Merchant{MerchantID: m.id, AppUserID: m.appUserID, Session: session}

	for round := 0; round < rounds; round++ {
		oldID := h.paymentMethodOf(t, m)
		code := h.freshCode(t, m)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		var orderIDs []int64
		var newID int64

		for i, buyer := range buyers {
			wg.Add(1)
			go func(i int, buyer int64) {
				defer wg.Done()
				<-start
				order, err := h.takeListing(buyer, targets[i%len(targets)], "30")
				if err != nil {
					t.Errorf("round %d take: %v", round, err)
					return
				}
				mu.Lock()
				orderIDs = append(orderIDs, order.ID)
				mu.Unlock()
			}(i, buyer)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := h.trade.CreateListing(context.Background(), who, merchant_interface.CreateListingRequest{
				CryptoCurrency: bizCurrency, FiatCurrency: "TWD", TotalAmount: bizAmt("10"), Price: bizAmt("30"),
				MinOrderFiat: bizAmt("1"), MaxOrderFiat: bizAmt("100000000"),
			}); err != nil {
				t.Errorf("round %d create listing: %v", round, err)
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resp, err := h.trade.ChangePaymentMethod(context.Background(), who, merchant_interface.ChangePaymentMethodRequest{
				ID: oldID, BankName: "並發銀行", AccountName: "並發商行", AccountNumber: fmt.Sprintf("%d", round), TOTPCode: code,
			})
			if err != nil {
				t.Errorf("round %d change: %v", round, err)
				return
			}
			newID = resp.ID
		}()
		close(start)
		wg.Wait()
		if t.Failed() {
			t.FailNow()
		}

		snap := h.paymentSnapshot(t, m.appUserID)
		if !slices.Equal(snap.activeMethods, []int64{newID}) {
			t.Fatalf("round %d: active payment methods = %v, want [%d]", round, snap.activeMethods, newID)
		}
		var stale int64
		if err := h.conn.QueryRowCtx(context.Background(), &stale,
			`SELECT COUNT(*) FROM listings WHERE user_id = $1 AND status IN ('active', 'paused') AND payment_method_id <> $2`,
			m.appUserID, newID); err != nil {
			t.Fatal(err)
		}
		if stale != 0 {
			t.Fatalf("round %d: %d open listings not pointing at the new payment method", round, stale)
		}
		for _, id := range orderIDs {
			if got := snap.orderMethods[id]; got != oldID && got != newID {
				t.Fatalf("round %d: order %d payment method = %d, want %d or %d", round, id, got, oldID, newID)
			}
		}
	}
}

// TestMerchantChangePaymentMethodSameCodeConcurrent 同一驗證碼並發更換兩次：只有一次成功，另一次 400，只留下一筆新帳戶。
func TestMerchantChangePaymentMethodSameCodeConcurrent(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "0")
	current := h.paymentMethodOf(t, m)
	code := h.freshCode(t, m)

	codes := make([]int, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i], _ = h.do(t, http.MethodPut, changePaymentMethodPath(current), m.token,
				changeBody("新銀行", "新商行", fmt.Sprintf("12-%d", i), code))
		}(i)
	}
	close(start)
	wg.Wait()

	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusBadRequest}) {
		t.Fatalf("statuses = %v, want one 200 and one 400", codes)
	}
	snap := h.paymentSnapshot(t, m.appUserID)
	if len(snap.activeMethods) != 1 || snap.activeMethods[0] == current || snap.totalMethods != 2 {
		t.Fatalf("payment methods after concurrent change = %+v", snap)
	}
}

// requireAppStatus 錯誤須為指定 HTTP 狀態的 AppError。
func requireAppStatus(t *testing.T, label string, err error, want int) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != want {
		t.Fatalf("%s: got %v, want status %d", label, err, want)
	}
}
