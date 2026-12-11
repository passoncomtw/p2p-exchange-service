package listing_service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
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

// fakeWalletRepo 只實作 AcquireLocks 與 FreezeInTx，AcquireLocks 回傳 lockErr，其餘方法沿用內嵌的 nil 介面（誤用即 panic）。
type fakeWalletRepo struct {
	walletrepo.WalletRepository
	freezeCalls  int
	freezeAmount string
	freezeRef    string
	freezeErr    error
	lockErr      error
	lockCalls    int
}

func (r *fakeWalletRepo) AcquireLocks(context.Context, []int64, string) (func(), error) {
	r.lockCalls++
	return func() {}, r.lockErr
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

// fakeListingRepo 只實作 CreateInTx 並記錄呼叫次數與寫入的掛單。
type fakeListingRepo struct {
	listingrepo.ListingRepository
	createCalls int
	created     *entity.Listing
}

func (r *fakeListingRepo) CreateInTx(_ context.Context, session sqlx.Session, l *entity.Listing) (int64, error) {
	if _, ok := session.(createSession); !ok {
		return 0, errors.New("CreateInTx called outside transaction")
	}
	r.createCalls++
	copied := *l
	r.created = &copied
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

// fakePaymentRepo 掛單者啟用中的收款方式：methods 為 nil 時視為只有一筆 id = testPaymentMethodID。
type fakePaymentRepo struct {
	paymentrepo.PaymentMethodRepository
	methods []*entity.PaymentMethod
	calls   int
}

const testPaymentMethodID int64 = 5

func (r *fakePaymentRepo) FindActiveByUserForShareInTx(_ context.Context, session sqlx.Session, _ int64) ([]*entity.PaymentMethod, error) {
	if _, ok := session.(createSession); !ok {
		return nil, errors.New("FindActiveByUserForShareInTx called outside transaction")
	}
	r.calls++
	if r.methods == nil {
		return []*entity.PaymentMethod{{ID: testPaymentMethodID, UserID: testUID, IsActive: true}}, nil
	}
	return r.methods, nil
}

// fakeSettingRepo 系統設定：單筆 500 至 500000 TWD、付款時限 15 分。
type fakeSettingRepo struct {
	systemsettingrepo.SystemSettingRepository
}

func (fakeSettingRepo) GetInTx(_ context.Context, session sqlx.Session) (*entity.SystemSettings, error) {
	if _, ok := session.(createSession); !ok {
		return nil, errors.New("GetInTx called outside transaction")
	}
	return &entity.SystemSettings{
		PaymentTimeLimitMinutes: 15,
		OrderMinFiat:            decimal.NewFromInt(500),
		OrderMaxFiat:            decimal.NewFromInt(500000),
	}, nil
}

type createDeps struct {
	svc         ListingService
	txCount     *int
	listings    *fakeListingRepo
	wallet      *fakeWalletRepo
	suspensions *fakeSuspensionRepo
	payments    *fakePaymentRepo
}

func newCreateDeps() *createDeps {
	d := &createDeps{
		txCount:     new(int),
		listings:    &fakeListingRepo{},
		wallet:      &fakeWalletRepo{},
		suspensions: &fakeSuspensionRepo{},
		payments:    &fakePaymentRepo{},
	}
	d.svc = New(createTxConn{txCount: d.txCount}, d.listings, d.wallet, d.suspensions, d.payments, fakeSettingRepo{})
	return d
}

// allowGuard 模擬通過的商家守衛（必須在交易內被呼叫）。
func allowGuard(_ context.Context, session sqlx.Session) error {
	if _, ok := session.(createSession); !ok {
		return errors.New("guard called outside transaction")
	}
	return nil
}

func (d *createDeps) create(in CreateInput) (*app_interface.CreateListingResponse, error) {
	return d.svc.Create(context.Background(), testUID, in, allowGuard)
}

func validCreateInput() CreateInput {
	return CreateInput{
		CryptoCurrency: "USDT",
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString("100"),
		Terms: Terms{
			Price:        decimal.RequireFromString("32.5"),
			MinOrderFiat: decimal.RequireFromString("500"),
			MaxOrderFiat: decimal.RequireFromString("3250"),
		},
	}
}

func dec(s string) decimal.Decimal {
	return decimal.RequireFromString(s)
}

// TestCreateListingValidatesAmounts 迴歸測試：掛單的數值欄位必須在 Freeze 之前驗證。
// 重現場景：送出 totalAmount=-1000 的賣幣掛單，legacy 直接以負數呼叫 Freeze，
// `available_balance - (-1000)` 讓可用餘額憑空增加 1000。
// 修正後所有非法輸入回 400，且不開交易、不呼叫 Freeze、不寫入掛單。
func TestCreateListingValidatesAmounts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CreateInput)
	}{
		{name: "negative totalAmount", mutate: func(in *CreateInput) { in.TotalAmount = dec("-1000") }},
		{name: "zero totalAmount", mutate: func(in *CreateInput) { in.TotalAmount = dec("0") }},
		{name: "negative price", mutate: func(in *CreateInput) { in.Terms.Price = dec("-1") }},
		{name: "zero price", mutate: func(in *CreateInput) { in.Terms.Price = dec("0") }},
		{name: "price over 8 decimals", mutate: func(in *CreateInput) { in.Terms.Price = dec("32.123456789") }},
		{name: "negative minOrderFiat", mutate: func(in *CreateInput) { in.Terms.MinOrderFiat = dec("-1") }},
		{name: "min greater than max", mutate: func(in *CreateInput) { in.Terms.MinOrderFiat, in.Terms.MaxOrderFiat = dec("5000"), dec("1000") }},
		{name: "totalAmount over 18 decimals", mutate: func(in *CreateInput) { in.TotalAmount = dec("1.0000000000000000001") }},
		// 系統設定的單筆上下限以 TWD 計，非 TWD 掛單一律拒絕。
		{name: "fiatCurrency USD", mutate: func(in *CreateInput) { in.FiatCurrency = "USD" }},
		{name: "fiatCurrency lowercase twd", mutate: func(in *CreateInput) { in.FiatCurrency = "twd" }},
		{name: "fiatCurrency empty", mutate: func(in *CreateInput) { in.FiatCurrency = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newCreateDeps()
			in := validCreateInput()
			tc.mutate(&in)

			_, err := d.create(in)
			if *d.txCount != 0 {
				t.Fatalf("transaction must not start for invalid input, got %d", *d.txCount)
			}
			if code := errCode(t, err); code != 400 {
				t.Fatalf("expected 400, got %d (%v)", code, err)
			}
			if d.wallet.freezeCalls != 0 || d.listings.createCalls != 0 {
				t.Fatalf("freeze=%d create=%d, want 0/0", d.wallet.freezeCalls, d.listings.createCalls)
			}
		})
	}
}

// TestCreateListingRejectsTermsOutsideSettings 單筆限額須落在系統單筆上下限內（交易內讀設定）；
// 超出時回 400，不寫入掛單也不鎖定。
func TestCreateListingRejectsTermsOutsideSettings(t *testing.T) {
	for name, mutate := range map[string]func(*CreateInput){
		"min below platform minimum": func(in *CreateInput) { in.Terms.MinOrderFiat = dec("499.9999") },
		"max above platform maximum": func(in *CreateInput) { in.Terms.MaxOrderFiat = dec("500000.0001") },
	} {
		t.Run(name, func(t *testing.T) {
			d := newCreateDeps()
			in := validCreateInput()
			mutate(&in)
			_, err := d.create(in)
			if code := errCode(t, err); code != 400 {
				t.Fatalf("expected 400, got %d (%v)", code, err)
			}
			if d.listings.createCalls != 0 || d.wallet.freezeCalls != 0 || d.payments.calls != 0 {
				t.Fatalf("create=%d freeze=%d payment=%d, want 0/0/0", d.listings.createCalls, d.wallet.freezeCalls, d.payments.calls)
			}
		})
	}
}

// TestCreateListingAcceptsValidInput 合法輸入：建立 sell 掛單並鎖定一次；收款帳戶取自唯一啟用中的收款方式，
// 付款時限取自系統設定；min == max 與 min == 系統下限屬合法邊界。
func TestCreateListingAcceptsValidInput(t *testing.T) {
	for name, mutate := range map[string]func(*CreateInput){
		"typical":               func(*CreateInput) {},
		"min equals max":        func(in *CreateInput) { in.Terms.MinOrderFiat, in.Terms.MaxOrderFiat = dec("1000"), dec("1000") },
		"price with 8 decimals": func(in *CreateInput) { in.Terms.Price = dec("32.12345678") },
	} {
		t.Run(name, func(t *testing.T) {
			d := newCreateDeps()
			in := validCreateInput()
			mutate(&in)

			resp, err := d.create(in)
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if resp == nil || resp.ID != 1 {
				t.Fatalf("unexpected response: %+v", resp)
			}
			if d.wallet.freezeCalls != 1 || d.listings.createCalls != 1 || *d.txCount != 1 {
				t.Fatalf("freeze=%d create=%d tx=%d, want 1/1/1", d.wallet.freezeCalls, d.listings.createCalls, *d.txCount)
			}
			if d.wallet.freezeRef != "L1" || d.wallet.freezeAmount != "100.000000000000000000" {
				t.Fatalf("freeze ref/amount = %q/%q", d.wallet.freezeRef, d.wallet.freezeAmount)
			}
			l := d.listings.created
			if l.Type != "sell" || l.Status != "active" || l.PaymentMethodID == nil || *l.PaymentMethodID != testPaymentMethodID || l.PaymentTimeLimit != 15 {
				t.Fatalf("created listing = %+v", l)
			}
		})
	}
}

// TestCreateListingPaymentMethodResolution 收款帳戶固定為唯一啟用中的收款方式：沒有時 400、不只一筆時 409，皆不寫入掛單。
func TestCreateListingPaymentMethodResolution(t *testing.T) {
	for _, tc := range []struct {
		name     string
		methods  []*entity.PaymentMethod
		wantCode int
	}{
		{name: "none", methods: []*entity.PaymentMethod{}, wantCode: 400},
		{name: "two", methods: []*entity.PaymentMethod{{ID: 5}, {ID: 6}}, wantCode: 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newCreateDeps()
			d.payments.methods = tc.methods
			_, err := d.create(validCreateInput())
			if code := errCode(t, err); code != tc.wantCode {
				t.Fatalf("expected %d, got %d (%v)", tc.wantCode, code, err)
			}
			if d.listings.createCalls != 0 || d.wallet.freezeCalls != 0 {
				t.Fatalf("create=%d freeze=%d, want 0/0", d.listings.createCalls, d.wallet.freezeCalls)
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
			d := newCreateDeps()
			d.wallet.freezeErr = tc.err
			resp, err := d.create(validCreateInput())
			if resp != nil {
				t.Fatalf("expected no response, got %+v", resp)
			}
			if code := errCode(t, err); code != tc.wantCode {
				t.Fatalf("expected %d, got %d (%v)", tc.wantCode, code, err)
			}
		})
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

// TestCreateListingRejectsSuspendedUser 暫停下單的掛單者建立掛單：交易內回 403 並帶原因，不鎖定錢包額度。
func TestCreateListingRejectsSuspendedUser(t *testing.T) {
	d := newCreateDeps()
	d.suspensions.suspended = map[int64]string{testUID: "違規測試"}

	_, err := d.create(validCreateInput())
	if code := errCode(t, err); code != 403 || err.Error() != "您的下單功能已暫停，原因：違規測試" {
		t.Fatalf("expected 403 with reason, got %d %q", code, err.Error())
	}
	if *d.txCount != 1 || d.suspensions.calls != 1 || d.wallet.freezeCalls != 0 {
		t.Fatalf("tx=%d checks=%d freeze=%d", *d.txCount, d.suspensions.calls, d.wallet.freezeCalls)
	}
}

// TestCreateRunsGuardFirst guard 在同一交易內、讀寫任何資料之前執行；guard 失敗時錯誤原樣回傳且不寫入。
// guard 為 nil 時（非商家路徑）一律拒絕，不開交易。
func TestCreateRunsGuardFirst(t *testing.T) {
	guardErr := apierrors.New(401, "guard rejected")
	d := newCreateDeps()

	guardCalls := 0
	_, err := d.svc.Create(context.Background(), testUID, validCreateInput(), func(ctx context.Context, session sqlx.Session) error {
		guardCalls++
		if err := allowGuard(ctx, session); err != nil {
			t.Fatal(err)
		}
		return guardErr
	})
	if !errors.Is(err, guardErr) {
		t.Fatalf("got %v, want guard error", err)
	}
	if guardCalls != 1 || *d.txCount != 1 || d.payments.calls != 0 || d.listings.createCalls != 0 || d.wallet.freezeCalls != 0 {
		t.Fatalf("guard=%d tx=%d payment=%d create=%d freeze=%d", guardCalls, *d.txCount, d.payments.calls, d.listings.createCalls, d.wallet.freezeCalls)
	}
}

// TestMerchantOnlyOperationsRequireGuard 建立、修改、暫停、恢復都必須帶商家守衛；nil 時回 500 且不開交易。
func TestMerchantOnlyOperationsRequireGuard(t *testing.T) {
	d := newCreateDeps()
	ctx := context.Background()
	terms := validCreateInput().Terms
	for name, run := range map[string]func() error{
		"create": func() error { _, err := d.svc.Create(ctx, testUID, validCreateInput(), nil); return err },
		"update": func() error { return d.svc.UpdateTerms(ctx, testUID, 1, terms, nil) },
		"pause":  func() error { return d.svc.Pause(ctx, testUID, 1, nil) },
		"resume": func() error { return d.svc.Resume(ctx, testUID, 1, nil) },
	} {
		if code := errCode(t, run()); code != 500 {
			t.Fatalf("%s without guard: got %d, want 500", name, code)
		}
	}
	if *d.txCount != 0 {
		t.Fatalf("transactions started without guard: %d", *d.txCount)
	}
}
