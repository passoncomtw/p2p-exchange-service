package listing_service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/internal/money"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
)

const testUID int64 = 1001

// createTxConn 模擬交易：記錄開了幾次交易，並把 createSession 傳給 fn，讓 fake 能確認自己在交易內被呼叫。
type createTxConn struct {
	sqlx.SqlConn
	txCount *int
}

func (c createTxConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	*c.txCount++
	return fn(ctx, createSession{})
}

type createSession struct {
	sqlx.Session
}

// fakeWalletRepo 只實作 FreezeInTx 並記錄呼叫，其餘方法沿用內嵌的 nil 介面（誤用即 panic）。
type fakeWalletRepo struct {
	walletrepo.WalletRepository
	freezeCalls  int
	freezeAmount string
	freezeRef    string
	freezeErr    error
}

func (r *fakeWalletRepo) FreezeInTx(_ context.Context, session sqlx.Session, _ int64, _ string, amount string, refOrderNo string) error {
	if _, ok := session.(createSession); !ok {
		return errors.New("FreezeInTx called outside transaction")
	}
	r.freezeCalls++
	r.freezeAmount = amount
	r.freezeRef = refOrderNo
	return r.freezeErr
}

// fakeListingRepo 只實作 CreateInTx 並記錄呼叫次數。
type fakeListingRepo struct {
	listingrepo.ListingRepository
	createCalls int
}

func (r *fakeListingRepo) CreateInTx(_ context.Context, session sqlx.Session, _ *entity.Listing) (int64, error) {
	if _, ok := session.(createSession); !ok {
		return 0, errors.New("CreateInTx called outside transaction")
	}
	r.createCalls++
	return 1, nil
}

// fakeSuspensionRepo 暫停下單狀態：suspended 內的 user id 視為暫停中（值為原因）。
type fakeSuspensionRepo struct {
	ordersuspensionrepo.OrderSuspensionRepository
	suspended map[int64]string
	calls     int
}

func (r *fakeSuspensionRepo) FindForShareInTx(_ context.Context, session sqlx.Session, userIDs ...int64) ([]entity.OrderSuspension, error) {
	if _, ok := session.(createSession); !ok {
		return nil, errors.New("FindForShareInTx called outside transaction")
	}
	r.calls++
	out := make([]entity.OrderSuspension, 0, len(userIDs))
	for _, id := range userIDs {
		reason, suspended := r.suspended[id]
		out = append(out, entity.OrderSuspension{UserID: id, Suspended: suspended, Reason: reason})
	}
	return out, nil
}

// fakePaymentRepo 收款帳戶擁有者檢查：owned 內的 (id, userID) 視為本人啟用中的收款帳戶；nil 時一律視為本人。
type fakePaymentRepo struct {
	paymentrepo.PaymentMethodRepository
	owned map[[2]int64]bool
	calls int
}

func (r *fakePaymentRepo) IsActiveOwnedForShareInTx(_ context.Context, session sqlx.Session, id, userID int64) (bool, error) {
	if _, ok := session.(createSession); !ok {
		return false, errors.New("IsActiveOwnedForShareInTx called outside transaction")
	}
	r.calls++
	if r.owned == nil {
		return true, nil
	}
	return r.owned[[2]int64{id, userID}], nil
}

func newCreateService(listings *fakeListingRepo, wallet *fakeWalletRepo) (ListingService, *int) {
	return newCreateServiceWithSuspensions(listings, wallet, &fakeSuspensionRepo{})
}

func newCreateServiceWithSuspensions(listings *fakeListingRepo, wallet *fakeWalletRepo, suspensions *fakeSuspensionRepo) (ListingService, *int) {
	return newCreateServiceWithPayments(listings, wallet, suspensions, &fakePaymentRepo{})
}

func newCreateServiceWithPayments(listings *fakeListingRepo, wallet *fakeWalletRepo, suspensions *fakeSuspensionRepo, payments *fakePaymentRepo) (ListingService, *int) {
	txCount := 0
	return New(createTxConn{txCount: &txCount}, nil, listings, nil, wallet, suspensions, payments), &txCount
}

// amt 以測試用的字串建立 API 金額型別。
func amt(s string) money.Amount {
	return money.Amount{Decimal: decimal.RequireFromString(s)}
}

func validSellListingRequest() app_interface.CreateListingRequest {
	paymentMethodID := int64(5)
	return app_interface.CreateListingRequest{
		Type:             "sell",
		CryptoCurrency:   "USDT",
		FiatCurrency:     "TWD",
		TotalAmount:      amt("100"),
		Price:            amt("32.5"),
		MinOrderFiat:     amt("100"),
		MaxOrderFiat:     amt("3250"),
		PaymentTimeLimit: 15,
		PaymentMethodID:  &paymentMethodID,
	}
}

// TestCreateListingValidatesAmounts 迴歸測試：掛單的數值欄位必須在 Freeze 之前驗證。
// 重現場景：已登入使用者送出 totalAmount=-1000 的賣幣掛單，legacy 直接以負數呼叫 Freeze，
// `available_balance - (-1000)` 讓可用餘額憑空增加 1000。
// 修正後所有非法輸入回 400，且完全不會呼叫 Freeze 或寫入掛單。
func TestCreateListingValidatesAmounts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*app_interface.CreateListingRequest)
	}{
		{name: "negative totalAmount", mutate: func(r *app_interface.CreateListingRequest) { r.TotalAmount = amt("-1000") }},
		{name: "zero totalAmount", mutate: func(r *app_interface.CreateListingRequest) { r.TotalAmount = amt("0") }},
		{name: "negative price", mutate: func(r *app_interface.CreateListingRequest) { r.Price = amt("-1") }},
		{name: "zero price", mutate: func(r *app_interface.CreateListingRequest) { r.Price = amt("0") }},
		{name: "negative minOrderFiat", mutate: func(r *app_interface.CreateListingRequest) { r.MinOrderFiat = amt("-1") }},
		{name: "min greater than max", mutate: func(r *app_interface.CreateListingRequest) { r.MinOrderFiat, r.MaxOrderFiat = amt("500"), amt("100") }},
		{name: "zero paymentTimeLimit", mutate: func(r *app_interface.CreateListingRequest) { r.PaymentTimeLimit = 0 }},
		{name: "negative paymentTimeLimit", mutate: func(r *app_interface.CreateListingRequest) { r.PaymentTimeLimit = -5 }},
		{name: "totalAmount over 18 decimals", mutate: func(r *app_interface.CreateListingRequest) { r.TotalAmount = amt("1.0000000000000000001") }},
		// 系統設定的單筆上下限以 TWD 計，非 TWD 掛單一律拒絕。
		{name: "fiatCurrency USD", mutate: func(r *app_interface.CreateListingRequest) { r.FiatCurrency = "USD" }},
		{name: "fiatCurrency lowercase twd", mutate: func(r *app_interface.CreateListingRequest) { r.FiatCurrency = "twd" }},
		{name: "fiatCurrency empty", mutate: func(r *app_interface.CreateListingRequest) { r.FiatCurrency = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wallet := &fakeWalletRepo{}
			listings := &fakeListingRepo{}
			svc, txCount := newCreateService(listings, wallet)

			req := validSellListingRequest()
			tc.mutate(&req)

			_, err := svc.Create(context.Background(), testUID, req)
			if *txCount != 0 {
				t.Fatalf("transaction must not start for invalid input, got %d", *txCount)
			}
			if code := errCode(t, err); code != 400 {
				t.Fatalf("expected 400, got %d (%v)", code, err)
			}
			if wallet.freezeCalls != 0 {
				t.Fatalf("Freeze must not be called for invalid input, got %d calls", wallet.freezeCalls)
			}
			if listings.createCalls != 0 {
				t.Fatalf("listing must not be created for invalid input, got %d calls", listings.createCalls)
			}
		})
	}
}

// TestCreateListingAcceptsValidInput 合法輸入：賣幣掛單凍結一次並建立掛單；min == max 與 min == 0 屬合法邊界。
func TestCreateListingAcceptsValidInput(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*app_interface.CreateListingRequest)
	}{
		{name: "typical", mutate: func(*app_interface.CreateListingRequest) {}},
		{name: "min equals max", mutate: func(r *app_interface.CreateListingRequest) { r.MinOrderFiat, r.MaxOrderFiat = amt("1000"), amt("1000") }},
		{name: "zero minOrderFiat", mutate: func(r *app_interface.CreateListingRequest) { r.MinOrderFiat = amt("0") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wallet := &fakeWalletRepo{}
			listings := &fakeListingRepo{}
			svc, txCount := newCreateService(listings, wallet)

			req := validSellListingRequest()
			tc.mutate(&req)

			resp, err := svc.Create(context.Background(), testUID, req)
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if resp == nil || resp.ID != 1 {
				t.Fatalf("unexpected response: %+v", resp)
			}
			if wallet.freezeCalls != 1 {
				t.Fatalf("expected exactly 1 Freeze, got %d", wallet.freezeCalls)
			}
			if listings.createCalls != 1 {
				t.Fatalf("expected exactly 1 listing create, got %d", listings.createCalls)
			}
			if *txCount != 1 {
				t.Fatalf("listing create and freeze must share one transaction, got %d transactions", *txCount)
			}
			if wallet.freezeRef != "L1" {
				t.Fatalf("freeze ledger ref = %q, want L1", wallet.freezeRef)
			}
			if wallet.freezeAmount != "100.000000000000000000" {
				t.Fatalf("freeze amount = %q, want fixed 18-decimal totalAmount", wallet.freezeAmount)
			}
		})
	}
}

// TestCreateListingFreezeErrorIsReturned 可用額度不足時 FreezeInTx 的 400 必須原樣回傳（交易因此回滾，掛單不成立）；
// 其他非預期錯誤一律轉為 500，不把資料庫訊息回給使用者。
func TestCreateListingFreezeErrorIsReturned(t *testing.T) {
	insufficient := apierrors.New(400, "insufficient balance")
	for _, tc := range []struct {
		name     string
		err      error
		wantCode int
	}{
		{name: "insufficient balance", err: insufficient, wantCode: 400},
		{name: "database error", err: errors.New("pq: connection reset"), wantCode: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wallet := &fakeWalletRepo{freezeErr: tc.err}
			svc, _ := newCreateService(&fakeListingRepo{}, wallet)

			resp, err := svc.Create(context.Background(), testUID, validSellListingRequest())
			if resp != nil {
				t.Fatalf("expected no response, got %+v", resp)
			}
			if code := errCode(t, err); code != tc.wantCode {
				t.Fatalf("expected %d, got %d (%v)", tc.wantCode, code, err)
			}
		})
	}
}

// TestCreateBuyListingDoesNotFreeze 買幣掛單不鎖定任何額度（鎖定發生在吃單時）。
func TestCreateBuyListingDoesNotFreeze(t *testing.T) {
	wallet := &fakeWalletRepo{}
	listings := &fakeListingRepo{}
	svc, _ := newCreateService(listings, wallet)

	req := validSellListingRequest()
	req.Type = "buy"
	if _, err := svc.Create(context.Background(), testUID, req); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if wallet.freezeCalls != 0 || listings.createCalls != 1 {
		t.Fatalf("freezeCalls=%d createCalls=%d, want 0 and 1", wallet.freezeCalls, listings.createCalls)
	}
}

func errCode(t *testing.T, err error) int {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apierrors.AppError, got %T: %v", err, err)
	}
	return appErr.Code
}

// TestCreateListingRejectsSuspendedUser 暫停下單的使用者建立掛單（sell 與 buy）：交易內回 403 並帶原因，
// 不會鎖定錢包額度（交易回滾後新掛單列也不留下，由整合測試以真實資料庫驗證）。
func TestCreateListingRejectsSuspendedUser(t *testing.T) {
	for _, listingType := range []string{"sell", "buy"} {
		t.Run(listingType, func(t *testing.T) {
			wallet := &fakeWalletRepo{}
			suspensions := &fakeSuspensionRepo{suspended: map[int64]string{testUID: "違規測試"}}
			svc, txCount := newCreateServiceWithSuspensions(&fakeListingRepo{}, wallet, suspensions)

			req := validSellListingRequest()
			req.Type = listingType
			_, err := svc.Create(context.Background(), testUID, req)
			if code := errCode(t, err); code != 403 || err.Error() != "您的下單功能已暫停，原因：違規測試" {
				t.Fatalf("expected 403 with reason, got %d %q", code, err.Error())
			}
			if *txCount != 1 || suspensions.calls != 1 {
				t.Fatalf("suspension must be checked once inside the transaction (tx=%d checks=%d)", *txCount, suspensions.calls)
			}
			if wallet.freezeCalls != 0 {
				t.Fatalf("suspended user must not freeze balance, got %d calls", wallet.freezeCalls)
			}
		})
	}
}

// TestCreateListingRejectsForeignOrInactivePaymentMethod 迴歸測試：paymentMethodId 不是掛單者本人啟用中的收款帳戶時回 400，
// 整筆交易在寫入掛單與鎖定之前即中止（App 與商家共用此檢查）。
func TestCreateListingRejectsForeignOrInactivePaymentMethod(t *testing.T) {
	for _, typ := range []string{"sell", "buy"} {
		t.Run(typ, func(t *testing.T) {
			wallet := &fakeWalletRepo{}
			listings := &fakeListingRepo{}
			payments := &fakePaymentRepo{owned: map[[2]int64]bool{{5, testUID + 1}: true}}
			svc, _ := newCreateServiceWithPayments(listings, wallet, &fakeSuspensionRepo{}, payments)

			req := validSellListingRequest()
			req.Type = typ
			_, err := svc.Create(context.Background(), testUID, req)
			if code := errCode(t, err); code != 400 {
				t.Fatalf("expected 400, got %d (%v)", code, err)
			}
			if payments.calls != 1 || listings.createCalls != 0 || wallet.freezeCalls != 0 {
				t.Fatalf("payment checks=%d creates=%d freezes=%d, want 1/0/0", payments.calls, listings.createCalls, wallet.freezeCalls)
			}
		})
	}
}

// TestCreateGuardedRunsGuardFirst guard 在同一交易內、寫入任何資料之前執行；guard 失敗時錯誤原樣回傳且不寫入。
func TestCreateGuardedRunsGuardFirst(t *testing.T) {
	guardErr := apierrors.New(401, "guard rejected")
	wallet := &fakeWalletRepo{}
	listings := &fakeListingRepo{}
	payments := &fakePaymentRepo{}
	svc, txCount := newCreateServiceWithPayments(listings, wallet, &fakeSuspensionRepo{}, payments)

	guardCalls := 0
	_, err := svc.CreateGuarded(context.Background(), testUID, validSellListingRequest(), func(_ context.Context, session sqlx.Session) error {
		if _, ok := session.(createSession); !ok {
			t.Fatal("guard called outside transaction")
		}
		guardCalls++
		return guardErr
	})
	if !errors.Is(err, guardErr) {
		t.Fatalf("got %v, want guard error", err)
	}
	if guardCalls != 1 || *txCount != 1 || payments.calls != 0 || listings.createCalls != 0 || wallet.freezeCalls != 0 {
		t.Fatalf("guard=%d tx=%d payment=%d create=%d freeze=%d", guardCalls, *txCount, payments.calls, listings.createCalls, wallet.freezeCalls)
	}

	if _, err := svc.CreateGuarded(context.Background(), testUID, validSellListingRequest(), nil); errCode(t, err) != 500 {
		t.Fatalf("nil guard must be rejected, got %v", err)
	}
}
