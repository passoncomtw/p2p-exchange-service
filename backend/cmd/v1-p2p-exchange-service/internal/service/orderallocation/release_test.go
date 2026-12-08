package orderallocation

import (
	"context"
	"errors"
	"github.com/shopspring/decimal"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
)

const (
	testListingID int64 = 10
	testOrderID   int64 = 20
	testSellerID  int64 = 1001
	testBuyerID   int64 = 2002
	testAmount          = "10"
	testOrderNo         = "P2P20261208000001"
)

type movement struct {
	op     string
	userID int64
	amount string
	ref    string
}

// fakeListingRepo 刻意不實作 FindByID：釋放若改用不加鎖的讀取會直接 panic。
type fakeListingRepo struct {
	listingrepo.ListingRepository
	listing *entity.Listing
	log     *[]movement
}

func (r *fakeListingRepo) FindByIDForUpdateInTx(_ context.Context, _ sqlx.Session, id int64) (*entity.Listing, error) {
	*r.log = append(*r.log, movement{op: "lockListing"})
	if r.listing == nil || r.listing.ID != id {
		return nil, sqlx.ErrNotFound
	}
	l := *r.listing
	return &l, nil
}

func (r *fakeListingRepo) RestoreAmountInTx(_ context.Context, _ sqlx.Session, _ int64, amount decimal.Decimal) error {
	*r.log = append(*r.log, movement{op: "restoreListing", amount: amount.String()})
	return nil
}

type fakeWalletRepo struct {
	walletrepo.WalletRepository
	log *[]movement
}

func (r *fakeWalletRepo) UnfreezeInTx(_ context.Context, _ sqlx.Session, userID int64, _ string, amount decimal.Decimal, refOrderNo string) error {
	*r.log = append(*r.log, movement{op: "unfreeze", userID: userID, amount: amount.String(), ref: refOrderNo})
	return nil
}

type fakeSession struct {
	sqlx.Session
}

func orderFor(listingType string) *entity.Order {
	return &entity.Order{
		ID:             testOrderID,
		OrderNo:        testOrderNo,
		ListingID:      testListingID,
		ListingType:    listingType,
		SellerID:       testSellerID,
		BuyerID:        testBuyerID,
		CryptoCurrency: "USDT",
		CryptoAmount:   decimal.RequireFromString(testAmount),
	}
}

func release(listing *entity.Listing, order *entity.Order) ([]movement, error) {
	var log []movement
	err := ReleaseInTx(context.Background(), fakeSession{},
		&fakeListingRepo{listing: listing, log: &log},
		&fakeWalletRepo{log: &log},
		order,
	)
	return log, err
}

// TestReleaseInTxBranches 依 p2p-order 凍結規則驗證每個分支的記帳動作，且一律先以 FOR UPDATE 鎖掛單。
//
// 迴歸重點：legacy 的取消/逾時/refund 一律「解凍賣方 + 還原剩餘量」。對 sell 掛單而言額度同時回到
// 賣方可用餘額與掛單剩餘量，之後取消掛單又再解凍一次，同一筆額度被釋放兩次（frozen 變負、可重複提領）。
func TestReleaseInTxBranches(t *testing.T) {
	cases := []struct {
		name          string
		listingType   string
		listingStatus string
		want          []movement
	}{
		{
			name: "buy listing unfreezes taker and restores remaining", listingType: "buy", listingStatus: "active",
			want: []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: testAmount, ref: testOrderNo}, {op: "restoreListing", amount: testAmount}},
		},
		{
			name: "buy listing already cancelled still unfreezes taker", listingType: "buy", listingStatus: "cancelled",
			want: []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: testAmount, ref: testOrderNo}, {op: "restoreListing", amount: testAmount}},
		},
		{
			name: "sell active listing only restores remaining", listingType: "sell", listingStatus: "active",
			want: []movement{{op: "lockListing"}, {op: "restoreListing", amount: testAmount}},
		},
		{
			name: "sell paused listing only restores remaining", listingType: "sell", listingStatus: "paused",
			want: []movement{{op: "lockListing"}, {op: "restoreListing", amount: testAmount}},
		},
		{
			name: "sell cancelled listing only unfreezes seller", listingType: "sell", listingStatus: "cancelled",
			want: []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: testAmount, ref: testOrderNo}},
		},
		{
			name: "sell completed listing only unfreezes seller", listingType: "sell", listingStatus: "completed",
			want: []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: testAmount, ref: testOrderNo}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			listing := &entity.Listing{ID: testListingID, UserID: testSellerID, Type: tc.listingType, Status: tc.listingStatus}
			if tc.listingType == "buy" {
				listing.UserID = testBuyerID
			}

			got, err := release(listing, orderFor(tc.listingType))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("movements = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestReleaseInTxFailsClosed 不認得的掛單類型或狀態、訂單與掛單類型不一致、掛單不存在時必須回錯誤，
// 且不得做任何錢包或剩餘量異動（呼叫端交易會因此回滾）。
func TestReleaseInTxFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		listing *entity.Listing
		order   *entity.Order
	}{
		{name: "unknown sell listing status", listing: &entity.Listing{ID: testListingID, Type: "sell", Status: "frozen"}, order: orderFor("sell")},
		{name: "unknown listing type", listing: &entity.Listing{ID: testListingID, Type: "swap", Status: "active"}, order: orderFor("swap")},
		{name: "order and listing type mismatch", listing: &entity.Listing{ID: testListingID, Type: "sell", Status: "active"}, order: orderFor("buy")},
		{name: "listing not found", listing: nil, order: orderFor("sell")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := release(tc.listing, tc.order)
			if err == nil {
				t.Fatalf("expected an error")
			}
			if tc.listing == nil && !errors.Is(err, sqlx.ErrNotFound) {
				t.Fatalf("expected ErrNotFound, got %v", err)
			}
			if want := []movement{{op: "lockListing"}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("movements = %+v, want only the listing lock", got)
			}
		})
	}
}

// TestTransactionIsolationLevelUnchanged 迴歸測試（S6）：建單、釋放與取消掛單的正確性依賴 PostgreSQL 預設的
// READ COMMITTED（取得掛單列鎖後的一般 SELECT 看得到已提交的並發訂單）。程式碼不得自行指定交易隔離級別；
// 改用 REPEATABLE READ / SERIALIZABLE 會讓鎖內查詢讀到交易開始時的快照而漏看並發建立的訂單。
func TestTransactionIsolationLevelUnchanged(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	serviceDir := filepath.Dir(file)
	roots := []string{
		// cmd/v1-p2p-exchange-service/internal：repository 與 service。
		filepath.Clean(filepath.Join(serviceDir, "..", "..")),
		// backend/internal：資料庫連線等基礎設施。
		filepath.Clean(filepath.Join(serviceDir, "..", "..", "..", "..", "..", "internal")),
	}
	forbidden := regexp.MustCompile(`(?i)ISOLATION\s+LEVEL|default_transaction_isolation|sql\.TxOptions|sql\.Level(Serializable|RepeatableRead|Snapshot|Linearizable)|BeginTx\(`)

	scanned := 0
	for _, root := range roots {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			scanned++
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if loc := forbidden.FindIndex(src); loc != nil {
				t.Errorf("%s sets a transaction isolation level: %q", path, src[loc[0]:loc[1]])
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if scanned == 0 {
		t.Fatalf("no source files scanned under %v", roots)
	}
}

// TestReturnInTxPartialAmount 部分退回沿用相同分支，只異動 amount；amount 為 0 時不鎖掛單、不做任何異動；
// 超出訂單數量或為負時回錯誤且不異動。
func TestReturnInTxPartialAmount(t *testing.T) {
	const part = "3.5"
	run := func(listing *entity.Listing, order *entity.Order, amount string) ([]movement, error) {
		var log []movement
		err := ReturnInTx(context.Background(), fakeSession{},
			&fakeListingRepo{listing: listing, log: &log}, &fakeWalletRepo{log: &log},
			order, decimal.RequireFromString(amount))
		return log, err
	}
	cases := []struct {
		listingType, listingStatus string
		want                       []movement
	}{
		{"buy", "active", []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: part, ref: testOrderNo}, {op: "restoreListing", amount: part}}},
		{"sell", "active", []movement{{op: "lockListing"}, {op: "restoreListing", amount: part}}},
		{"sell", "paused", []movement{{op: "lockListing"}, {op: "restoreListing", amount: part}}},
		{"sell", "cancelled", []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: part, ref: testOrderNo}}},
		{"sell", "completed", []movement{{op: "lockListing"}, {op: "unfreeze", userID: testSellerID, amount: part, ref: testOrderNo}}},
	}
	for _, tc := range cases {
		t.Run(tc.listingType+"/"+tc.listingStatus, func(t *testing.T) {
			listing := &entity.Listing{ID: testListingID, Type: tc.listingType, Status: tc.listingStatus}
			got, err := run(listing, orderFor(tc.listingType), part)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("movements = %+v, want %+v", got, tc.want)
			}
		})
	}

	listing := &entity.Listing{ID: testListingID, Type: "sell", Status: "active"}
	if got, err := run(listing, orderFor("sell"), "0"); err != nil || len(got) != 0 {
		t.Fatalf("zero amount: movements = %+v, err = %v", got, err)
	}
	for _, amount := range []string{"-1", "10.000000000000000001"} {
		if got, err := run(listing, orderFor("sell"), amount); err == nil || len(got) != 0 {
			t.Fatalf("amount %s: movements = %+v, err = %v", amount, got, err)
		}
	}
}

// TestReleasableAmountFor 放行數量 = min(訂單數量, 實付金額 / 單價（無條件捨去）)；沒有實付金額時為訂單數量。
func TestReleasableAmountFor(t *testing.T) {
	d := decimal.RequireFromString
	paid := func(s string) decimal.NullDecimal { return decimal.NullDecimal{Decimal: d(s), Valid: true} }
	cases := []struct {
		name   string
		crypto string
		price  string
		paid   decimal.NullDecimal
		want   string
	}{
		{"manual order", "10", "30", decimal.NullDecimal{}, "10"},
		{"exact", "10", "30", paid("300"), "10"},
		{"underpaid", "10", "30", paid("299"), "9.966666666666666666"},
		{"overpaid capped", "10", "30", paid("301"), "10"},
		{"tail order rounding down", "9.999999999999999999", "30", paid("299.99"), "9.999666666666666666"},
		{"zero paid", "10", "30", paid("0"), "0"},
		{"negative paid", "10", "30", paid("-5"), "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ReleasableAmountFor(d(tc.crypto), d(tc.price), tc.paid)
			if !got.Equal(d(tc.want)) {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

// TestSettledReleasedAmount completed 訂單的放行數量：有記錄時取記錄值，沒有記錄（舊資料）時為訂單數量；其他狀態為 nil。
func TestSettledReleasedAmount(t *testing.T) {
	o := orderFor("sell")
	o.Status = "paid"
	if SettledReleasedAmount(o) != nil {
		t.Fatal("paid order must have no settled amount")
	}
	o.Status = "completed"
	if got := SettledReleasedAmount(o); got == nil || !got.Equal(o.CryptoAmount) {
		t.Fatalf("legacy completed = %v", got)
	}
	o.ReleasedAmount = decimal.NullDecimal{Decimal: decimal.RequireFromString("7"), Valid: true}
	if got := SettledReleasedAmount(o); got == nil || !got.Equal(decimal.RequireFromString("7")) {
		t.Fatalf("recorded completed = %v", got)
	}
}
