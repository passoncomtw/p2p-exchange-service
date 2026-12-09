// Package walletflow 以真實 repository 與 service 接 PostgreSQL，驗證掛單與訂單的錢包額度流程（issue #26、#40）：
// 可用額度與鎖定額度的異動、流水來源、非負約束、重複與並發操作只異動一次。
// 本版只有 active 商家的 sell 掛單可建立與成交：掛單者一律以 SQL 開通為商家（略過開通流程），
// 舊資料（buy 掛單、非商家的掛單）以 SQL 直接寫入。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL；未設定時整個套件略過。
// Redis 一律傳 nil，並發情境只靠資料庫守衛（列鎖、條件式 UPDATE、非負約束）成立。
// 每個情境建立自己的使用者，不清除資料；斷言只針對該情境建立的使用者與掛單。
package walletflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
)

const (
	dsnEnv   = "TEST_DATABASE_DSN"
	currency = "USDT"
)

// TestMain 關閉 go-zero 的 SQL 日誌，讓失敗訊息不被每條 SQL 淹沒。
func TestMain(m *testing.M) {
	logx.Disable()
	os.Exit(m.Run())
}

type harness struct {
	conn        sqlx.SqlConn
	wallets     walletrepo.WalletRepository
	suspensions ordersuspensionrepo.OrderSuspensionRepository
	settings    systemsettingrepo.SystemSettingRepository
	listingSvc  listing_service.ListingService
	orderSvc    order_service.OrderService
	expired     order_service.ExpiredOrderConsumerDeps
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s not set; skipping PostgreSQL wallet flow integration test", dsnEnv)
	}
	conn := sqlx.NewSqlConn("pgx", dsn)
	wallets := walletrepo.New(conn, nil)
	listings := listingrepo.New(conn)
	orders := orderrepo.New(conn)
	statusLogs := orderstatuslogrepo.New(conn)
	suspensions := ordersuspensionrepo.New()
	settings := systemsettingrepo.New(conn)
	resetPermissiveSettings(t, conn)
	return &harness{
		conn:        conn,
		wallets:     wallets,
		suspensions: suspensions,
		settings:    settings,
		listingSvc:  listing_service.New(conn, nil, listings, wallets, suspensions, paymentrepo.New(conn), settings),
		orderSvc: order_service.New(order_service.Params{
			DB:             conn,
			OrderRepo:      orders,
			ListingRepo:    listings,
			PaymentRepo:    paymentrepo.New(conn),
			WalletRepo:     wallets,
			EscrowRepo:     escrowrepo.New(conn),
			StatusLogRepo:  statusLogs,
			SuspensionRepo: suspensions,
			SettingRepo:    settings,
			KYCRepo:        kycrepo.New(conn),
		}),
		expired: order_service.ExpiredOrderConsumerDeps{
			DB:            conn,
			OrderRepo:     orders,
			ListingRepo:   listings,
			WalletRepo:    wallets,
			StatusLogRepo: statusLogs,
		},
	}
}

// resetPermissiveSettings 把系統設定改為寬鬆值（單筆 1 至 100000000 TWD、進行中與每日取消上限 100），
// 讓錢包流程情境不受系統上下限影響。系統設定為全域單列，本套件的測試不平行執行；
// 驗證系統設定的情境自行修改後，下一個情境建立 harness 時會再重設。
func resetPermissiveSettings(t *testing.T, conn sqlx.SqlConn) {
	t.Helper()
	if _, err := conn.ExecCtx(context.Background(), `UPDATE system_settings SET
		payment_time_limit_minutes = 15, release_timeout_minutes = 15, order_min_fiat = 1, order_max_fiat = 100000000,
		max_active_orders = 100, max_daily_cancellations = 100 WHERE id = 1`); err != nil {
		t.Fatalf("reset system settings: %v", err)
	}
}

// ---------- 測試資料 ----------

// approvedKYCFixture 把使用者的實名設為已通過（測試資料，密文欄位為佔位值；審核人取任一後台帳號）。
// 吃單需要吃單者已通過實名（issue #35），既有吃單情境的使用者一律以此設定。
const approvedKYCFixture = `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc, front_photo_enc, front_photo_mime,
	back_photo_enc, back_photo_mime, reviewed_at, reviewed_by)
	VALUES ($1, 'approved', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png', NOW(), (SELECT MIN(id) FROM backend_users))`

type user struct {
	id              int64
	paymentMethodID int64
	// initial 為建立時入帳的總額，用於總額守恆斷言。
	initial decimal.Decimal
}

var userSeq atomic.Int64

// newUser 建立使用者、收款帳戶與 USDT 錢包；initial 大於 0 時以 Deposit 入帳（寫 deposit 流水）。
func (h *harness) newUser(t *testing.T, initial string) user {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("wf_%d_%d", time.Now().UnixNano(), userSeq.Add(1))
	var id int64
	if err := h.conn.QueryRowCtx(ctx, &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`, name); err != nil {
		t.Fatal(err)
	}
	var pmID int64
	if err := h.conn.QueryRowCtx(ctx, &pmID,
		`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, 'b', 'a', '000') RETURNING id`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(ctx, approvedKYCFixture, id); err != nil {
		t.Fatal(err)
	}
	amount := decimal.RequireFromString(initial)
	if amount.IsPositive() {
		if _, _, err := h.wallets.Deposit(ctx, id, currency, initial); err != nil {
			t.Fatal(err)
		}
	} else if err := h.wallets.CreateEmpty(ctx, id, currency); err != nil {
		t.Fatal(err)
	}
	return user{id: id, paymentMethodID: pmID, initial: amount}
}

// sellInput 單價 30、單筆 1 至 100000000 TWD 的 sell 掛單（系統下限為寬鬆設定的 1）。
func sellInput(total string) listing_service.CreateInput {
	return listing_service.CreateInput{
		CryptoCurrency: currency,
		FiatCurrency:   "TWD",
		TotalAmount:    decimal.RequireFromString(total),
		Terms: listing_service.Terms{
			Price:        decimal.RequireFromString("30"),
			MinOrderFiat: decimal.RequireFromString("1"),
			MaxOrderFiat: decimal.RequireFromString("100000000"),
		},
	}
}

func amt(s string) money.Amount {
	return money.Amount{Decimal: decimal.RequireFromString(s)}
}

var merchantSeq atomic.Int64

// promoteToMerchant 以 SQL 把使用者開通為 active 商家（略過營運開通與首次設定；重複呼叫不變）。
// 建立人取既有的第一個後台帳號。
func (h *harness) promoteToMerchant(t *testing.T, u user) {
	t.Helper()
	n := merchantSeq.Add(1)
	if _, err := h.conn.ExecCtx(context.Background(),
		`INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash,
		   must_change_password, status, totp_secret_enc, totp_confirmed, created_by)
		 VALUES ($1, $2, 'wf', '00000000', 'wf', '0900000000', $3, 'x', FALSE, 'active', '\x00'::bytea, TRUE,
		   (SELECT id FROM backend_users ORDER BY id LIMIT 1))
		 ON CONFLICT (app_user_id) DO NOTHING`,
		u.id, fmt.Sprintf("wf_m_%d_%d", time.Now().UnixNano(), n), fmt.Sprintf("wf_m_%d_%d@example.com", time.Now().UnixNano(), n)); err != nil {
		t.Fatalf("promote user %d to merchant: %v", u.id, err)
	}
}

// merchantGuard 與商家路由相同位置的交易開頭守衛：FOR SHARE 讀取商家列並要求 active。
func (h *harness) merchantGuard(uid int64) listing_service.TxGuard {
	return func(ctx context.Context, s sqlx.Session) error {
		var status string
		err := s.QueryRowCtx(ctx, &status, `SELECT status FROM merchants WHERE app_user_id = $1 FOR SHARE`, uid)
		if err == sqlx.ErrNotFound || (err == nil && status != "active") {
			return apierrors.ErrForbidden
		}
		return err
	}
}

// postListing 以商家身分建立掛單（不自動開通商家）。
func (h *harness) postListing(ctx context.Context, u user, in listing_service.CreateInput) (*app_interface.CreateListingResponse, error) {
	return h.listingSvc.Create(ctx, u.id, in, h.merchantGuard(u.id))
}

// cancelListing 商家下架本人掛單。
func (h *harness) cancelListing(ctx context.Context, u user, listingID int64) error {
	return h.listingSvc.Cancel(ctx, u.id, listingID, h.merchantGuard(u.id))
}

// createSellListing 開通賣方為商家後建立 sell 掛單。
func (h *harness) createSellListing(t *testing.T, seller user, total string) int64 {
	t.Helper()
	h.promoteToMerchant(t, seller)
	resp, err := h.postListing(context.Background(), seller, sellInput(total))
	if err != nil {
		t.Fatalf("create sell listing: %v", err)
	}
	return resp.ID
}

// insertLegacyListing 直接寫入 active 掛單（本版之前的資料，例如 buy 掛單或一般使用者的掛單），不鎖定額度。
func (h *harness) insertLegacyListing(t *testing.T, owner user, listingType, fiat, total string) int64 {
	t.Helper()
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO listings (user_id, type, crypto_currency, fiat_currency, total_amount, remaining_amount, price,
		   min_order_fiat, max_order_fiat, payment_time_limit, payment_method_id, status)
		 VALUES ($1, $2, 'USDT', $3, $4, $4, 30, 1, 100000000, 15, $5, 'active') RETURNING id`,
		owner.id, listingType, fiat, total, owner.paymentMethodID); err != nil {
		t.Fatal(err)
	}
	return id
}

type placedOrder struct {
	id      int64
	orderNo string
	// amount 為訂單成立的加密貨幣數量（由法幣金額依單價換算）。
	amount string
}

// placeOrder 以新台幣金額 fiat 吃單（測試掛單單價多為 30），回傳訂單與換算後的加密貨幣數量。
func (h *harness) placeOrder(t *testing.T, buyer user, listingID int64, fiat string) placedOrder {
	t.Helper()
	resp, err := h.orderSvc.Create(context.Background(), buyer.id, app_interface.CreateOrderRequest{ListingID: listingID, FiatAmount: amt(fiat)})
	if err != nil {
		t.Fatalf("place order: %v", err)
	}
	return placedOrder{id: resp.ID, orderNo: resp.OrderNo, amount: h.orderCryptoAmount(t, resp.ID)}
}

func (h *harness) orderCryptoAmount(t *testing.T, id int64) string {
	t.Helper()
	var amount string
	if err := h.conn.QueryRowCtx(context.Background(), &amount, `SELECT crypto_amount::text FROM orders WHERE id = $1`, id); err != nil {
		t.Fatalf("read order %d: %v", id, err)
	}
	return decimal.RequireFromString(amount).String()
}

func (h *harness) mustPay(t *testing.T, buyer user, o placedOrder) {
	t.Helper()
	if err := h.orderSvc.Pay(context.Background(), buyer.id, o.id); err != nil {
		t.Fatalf("pay: %v", err)
	}
}

func (h *harness) cancelOrder(uid int64, o placedOrder) error {
	return h.orderSvc.Cancel(context.Background(), uid, app_interface.CancelOrderRequest{ID: o.id, Reason: "test"})
}

// expireAndProcess 把訂單的付款期限改到過去，再呼叫 expired consumer 的處理函式。
func (h *harness) expireAndProcess(t *testing.T, orders ...placedOrder) {
	t.Helper()
	for _, o := range orders {
		h.exec(t, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, o.id)
	}
	if err := order_service.ProcessExpiredOrders(context.Background(), h.expired); err != nil {
		t.Fatalf("process expired orders: %v", err)
	}
}

func (h *harness) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// ---------- 查詢與斷言 ----------

type balance struct {
	Available string `db:"available_balance"`
	Frozen    string `db:"frozen_balance"`
}

func (h *harness) balanceOf(t *testing.T, u user) (available, frozen decimal.Decimal) {
	t.Helper()
	var b balance
	if err := h.conn.QueryRowCtx(context.Background(), &b,
		`SELECT available_balance::text, frozen_balance::text FROM wallets WHERE user_id = $1 AND currency = $2`, u.id, currency); err != nil {
		t.Fatalf("read wallet of user %d: %v", u.id, err)
	}
	return decimal.RequireFromString(b.Available), decimal.RequireFromString(b.Frozen)
}

func (h *harness) requireBalance(t *testing.T, label string, u user, wantAvailable, wantFrozen string) {
	t.Helper()
	avail, frozen := h.balanceOf(t, u)
	if !avail.Equal(decimal.RequireFromString(wantAvailable)) || !frozen.Equal(decimal.RequireFromString(wantFrozen)) {
		t.Fatalf("%s: user %d available/frozen = %s/%s, want %s/%s", label, u.id, avail, frozen, wantAvailable, wantFrozen)
	}
}

type listingState struct {
	Status    string `db:"status"`
	Remaining string `db:"remaining_amount"`
}

func (h *harness) listing(t *testing.T, id int64) listingState {
	t.Helper()
	var l listingState
	if err := h.conn.QueryRowCtx(context.Background(), &l,
		`SELECT status, remaining_amount::text FROM listings WHERE id = $1`, id); err != nil {
		t.Fatalf("read listing %d: %v", id, err)
	}
	return l
}

func (h *harness) requireListing(t *testing.T, label string, id int64, wantStatus, wantRemaining string) {
	t.Helper()
	l := h.listing(t, id)
	if l.Status != wantStatus || !decimal.RequireFromString(l.Remaining).Equal(decimal.RequireFromString(wantRemaining)) {
		t.Fatalf("%s: listing %d status/remaining = %s/%s, want %s/%s", label, id, l.Status, l.Remaining, wantStatus, wantRemaining)
	}
}

func (h *harness) orderStatus(t *testing.T, id int64) string {
	t.Helper()
	var status string
	if err := h.conn.QueryRowCtx(context.Background(), &status, `SELECT status FROM orders WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return status
}

type ledger struct {
	Type   string `db:"type"`
	Amount string `db:"amount"`
	Ref    string `db:"ref"`
	IsNull bool   `db:"ref_is_null"`
}

func (h *harness) ledgers(t *testing.T, u user) []ledger {
	t.Helper()
	var rows []ledger
	if err := h.conn.QueryRowsCtx(context.Background(), &rows,
		`SELECT l.type, l.amount::text, COALESCE(l.ref_order_no, '') AS ref, l.ref_order_no IS NULL AS ref_is_null
		 FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		 WHERE w.user_id = $1 AND w.currency = $2 ORDER BY l.id`, u.id, currency); err != nil {
		t.Fatal(err)
	}
	return rows
}

// requireLedgerMatchesBalance 每次額度異動都有流水：由流水重算的可用與鎖定額度必須等於錢包現值。
//
//	可用 = deposit + freeze（負）+ unfreeze + transfer_in
//	鎖定 = -freeze - unfreeze + transfer_out（負）
func (h *harness) requireLedgerMatchesBalance(t *testing.T, label string, users ...user) {
	t.Helper()
	for _, u := range users {
		var avail, frozen decimal.Decimal
		for _, l := range h.ledgers(t, u) {
			a := decimal.RequireFromString(l.Amount)
			switch l.Type {
			case "deposit", "transfer_in":
				avail = avail.Add(a)
			case "freeze":
				avail = avail.Add(a)
				frozen = frozen.Sub(a)
			case "unfreeze":
				avail = avail.Add(a)
				frozen = frozen.Sub(a)
			case "transfer_out":
				frozen = frozen.Add(a)
			default:
				t.Fatalf("%s: unexpected ledger type %q", label, l.Type)
			}
		}
		gotAvail, gotFrozen := h.balanceOf(t, u)
		if !avail.Equal(gotAvail) || !frozen.Equal(gotFrozen) {
			t.Fatalf("%s: user %d ledger implies %s/%s, wallet has %s/%s", label, u.id, avail, frozen, gotAvail, gotFrozen)
		}
	}
}

// requireConserved 資料異動前後，參與者在本幣種的總額（可用 + 鎖定）合計不變，且沒有任何負值。
func (h *harness) requireConserved(t *testing.T, label string, users ...user) {
	t.Helper()
	var want, got decimal.Decimal
	for _, u := range users {
		avail, frozen := h.balanceOf(t, u)
		if avail.IsNegative() || frozen.IsNegative() {
			t.Fatalf("%s: user %d has negative balance %s/%s", label, u.id, avail, frozen)
		}
		want = want.Add(u.initial)
		got = got.Add(avail).Add(frozen)
	}
	if !got.Equal(want) {
		t.Fatalf("%s: total balance %s, want %s", label, got, want)
	}
	h.requireLedgerMatchesBalance(t, label, users...)
}

// requireListingInvariants 掛單與鎖定額度的不變量（本版沒有其他鎖定來源的使用者適用）：
//
//	I1：鎖定 = 本人 active / paused sell 掛單的剩餘量 + 本人 sell 掛單上進行中訂單的數量
//	    + 本人以賣方身分吃 buy 掛單（本版之前）且進行中的訂單數量
//	I2：每張掛單 0 <= 剩餘量 <= 總量
func (h *harness) requireListingInvariants(t *testing.T, label string, users ...user) {
	t.Helper()
	ctx := context.Background()
	for _, u := range users {
		var want string
		if err := h.conn.QueryRowCtx(ctx, &want, `SELECT (
			  COALESCE((SELECT SUM(remaining_amount) FROM listings WHERE user_id = $1 AND type = 'sell' AND status IN ('active', 'paused')), 0)
			+ COALESCE((SELECT SUM(o.crypto_amount) FROM orders o JOIN listings l ON l.id = o.listing_id
			            WHERE l.user_id = $1 AND l.type = 'sell' AND o.status IN ('matched', 'paid', 'releasing')), 0)
			+ COALESCE((SELECT SUM(crypto_amount) FROM orders
			            WHERE seller_id = $1 AND listing_type = 'buy' AND status IN ('matched', 'paid', 'releasing')), 0)
			)::text`, u.id); err != nil {
			t.Fatal(err)
		}
		if _, frozen := h.balanceOf(t, u); !frozen.Equal(decimal.RequireFromString(want)) {
			t.Fatalf("%s: I1 violated for user %d: frozen %s, listings and active orders reserve %s", label, u.id, frozen, want)
		}
		var outOfRange int64
		if err := h.conn.QueryRowCtx(ctx, &outOfRange,
			`SELECT COUNT(*) FROM listings WHERE user_id = $1 AND (remaining_amount < 0 OR remaining_amount > total_amount)`, u.id); err != nil {
			t.Fatal(err)
		}
		if outOfRange != 0 {
			t.Fatalf("%s: I2 violated for user %d: %d listings out of range", label, u.id, outOfRange)
		}
	}
}

// requireConsistent 守恆、流水與不變量一併檢查。
func (h *harness) requireConsistent(t *testing.T, label string, users ...user) {
	t.Helper()
	h.requireConserved(t, label, users...)
	h.requireListingInvariants(t, label, users...)
}

func requireAppError(t *testing.T, label string, err error, wantCode int, wantMessage string) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("%s: expected AppError %d, got %T %v", label, wantCode, err, err)
	}
	if appErr.Code != wantCode || (wantMessage != "" && appErr.Message != wantMessage) {
		t.Fatalf("%s: got %d %q, want %d %q", label, appErr.Code, appErr.Message, wantCode, wantMessage)
	}
}

// ---------- 情境 ----------

// TestCreateSellListing 建立掛單：可用足夠時掛單成立、可用 → 鎖定（掛單總量）；
// 可用不足時掛單與鎖定都不成立，也沒有任何流水。
func TestCreateSellListing(t *testing.T) {
	h := newHarness(t)

	t.Run("sufficient", func(t *testing.T) {
		seller := h.newUser(t, "100")
		id := h.createSellListing(t, seller, "60")

		h.requireListing(t, "after create", id, "active", "60")
		h.requireBalance(t, "after create", seller, "40", "60")
		h.requireConsistent(t, "after create", seller)
	})

	t.Run("insufficient", func(t *testing.T) {
		seller := h.newUser(t, "50")
		h.promoteToMerchant(t, seller)
		ledgersBefore := len(h.ledgers(t, seller))

		_, err := h.postListing(context.Background(), seller, sellInput("60"))
		requireAppError(t, "create", err, 400, "insufficient balance")

		var listings int64
		if err := h.conn.QueryRowCtx(context.Background(), &listings, `SELECT COUNT(*) FROM listings WHERE user_id = $1`, seller.id); err != nil {
			t.Fatal(err)
		}
		if listings != 0 {
			t.Fatalf("insufficient balance must not leave a listing, found %d", listings)
		}
		if got := len(h.ledgers(t, seller)); got != ledgersBefore {
			t.Fatalf("insufficient balance must not write ledgers, got %d want %d", got, ledgersBefore)
		}
		h.requireBalance(t, "after rejected create", seller, "50", "0")
		h.requireConserved(t, "after rejected create", seller)
	})
}

// TestPlaceOrder 使用者下單：掛單剩餘可購減少，雙方錢包不變。
func TestPlaceOrder(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")

	h.placeOrder(t, buyer, listingID, "900")

	h.requireListing(t, "after order", listingID, "active", "70")
	h.requireBalance(t, "seller after order", seller, "0", "100")
	h.requireBalance(t, "buyer after order", buyer, "0", "0")
	h.requireConsistent(t, "after order", seller, buyer)
}

// TestCancelAndTimeoutActiveListing 掛單有效時取消或付款逾時：保留數量退回掛單，鎖定維持不變。
func TestCancelAndTimeoutActiveListing(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")

	cancelled := h.placeOrder(t, buyer, listingID, "900")
	if err := h.cancelOrder(buyer.id, cancelled); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	h.requireListing(t, "after cancel", listingID, "active", "100")
	h.requireBalance(t, "seller after cancel", seller, "0", "100")

	expired := h.placeOrder(t, buyer, listingID, "600")
	h.expireAndProcess(t, expired)
	if got := h.orderStatus(t, expired.id); got != "timeout" {
		t.Fatalf("expired order status = %s, want timeout", got)
	}
	h.requireListing(t, "after timeout", listingID, "active", "100")
	h.requireBalance(t, "seller after timeout", seller, "0", "100")
	h.requireBalance(t, "buyer after timeout", buyer, "0", "0")
	h.requireConsistent(t, "after cancel and timeout", seller, buyer)
}

// TestCancelOnCompletedListing 掛單已下架（completed）時訂單取消或逾時：該訂單的鎖定 → 可用，掛單剩餘量不還原。
// 現行流程不會自然產生 completed，以 SQL 設定；設定前讓訂單吃完全部數量，維持「鎖定 = 保留中 + 剩餘」。
func TestCancelOnCompletedListing(t *testing.T) {
	h := newHarness(t)

	for _, path := range []string{"cancel", "timeout"} {
		t.Run(path, func(t *testing.T) {
			seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
			listingID := h.createSellListing(t, seller, "100")
			o := h.placeOrder(t, buyer, listingID, "3000")
			h.requireListing(t, "before completing listing", listingID, "active", "0")
			h.exec(t, `UPDATE listings SET status = 'completed' WHERE id = $1`, listingID)

			if path == "cancel" {
				if err := h.cancelOrder(seller.id, o); err != nil {
					t.Fatalf("cancel: %v", err)
				}
			} else {
				h.expireAndProcess(t, o)
			}

			h.requireListing(t, "after release", listingID, "completed", "0")
			h.requireBalance(t, "seller after release", seller, "100", "0")
			h.requireBalance(t, "buyer after release", buyer, "0", "0")
			h.requireConsistent(t, "after release", seller, buyer)
		})
	}
}

// TestConfirmRelease 商家放行（依訂單數量）：賣方鎖定減少、買方可用增加。
func TestConfirmRelease(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")
	o := h.placeOrder(t, buyer, listingID, "900")
	h.mustPay(t, buyer, o)

	if err := h.orderSvc.Confirm(context.Background(), seller.id, o.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	if got := h.orderStatus(t, o.id); got != "completed" {
		t.Fatalf("order status = %s, want completed", got)
	}
	h.requireListing(t, "after confirm", listingID, "active", "70")
	h.requireBalance(t, "seller after confirm", seller, "0", "70")
	h.requireBalance(t, "buyer after confirm", buyer, "30", "0")
	h.requireConsistent(t, "after confirm", seller, buyer)
}

// TestCancelListingNoOrders 下架且沒有進行中訂單：剩餘可購的鎖定 → 可用，已成交的部分不受影響。
func TestCancelListingNoOrders(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")
	o := h.placeOrder(t, buyer, listingID, "900")
	h.mustPay(t, buyer, o)
	if err := h.orderSvc.Confirm(context.Background(), seller.id, o.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	if err := h.cancelListing(context.Background(), seller, listingID); err != nil {
		t.Fatalf("cancel listing: %v", err)
	}

	h.requireListing(t, "after listing cancel", listingID, "cancelled", "70")
	h.requireBalance(t, "seller after listing cancel", seller, "70", "0")
	h.requireBalance(t, "buyer after listing cancel", buyer, "30", "0")
	h.requireConsistent(t, "after listing cancel", seller, buyer)
}

// TestSeedListingCancelRejected 002 種子的 seller001 sell 掛單沒有對應的鎖定額度（已知資料殘留，不修資料）。
// 取消它時解除鎖定的守衛必須拒絕（400），掛單、錢包與流水都不變；修正前會把鎖定扣成負數並憑空增加可用額度。
func TestSeedListingCancelRejected(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	var seed struct {
		ListingID int64 `db:"listing_id"`
		UserID    int64 `db:"user_id"`
	}
	err := h.conn.QueryRowCtx(ctx, &seed,
		`SELECT l.id AS listing_id, l.user_id FROM listings l JOIN app_users u ON u.id = l.user_id
		 WHERE u.username = 'seller001' AND l.type = 'sell' AND l.status = 'active' ORDER BY l.id LIMIT 1`)
	if err == sqlx.ErrNotFound {
		t.Skip("seed listing of seller001 not present in this database")
	}
	if err != nil {
		t.Fatal(err)
	}
	seller := user{id: seed.UserID}
	before := h.listing(t, seed.ListingID)
	availBefore, frozenBefore := h.balanceOf(t, seller)
	if frozenBefore.GreaterThanOrEqual(decimal.RequireFromString(before.Remaining)) {
		t.Fatalf("precondition: seller001 frozen %s must be below seed remaining %s", frozenBefore, before.Remaining)
	}
	ledgersBefore := len(h.ledgers(t, seller))

	err = h.listingSvc.Cancel(ctx, seed.UserID, seed.ListingID, nil)
	requireAppError(t, "cancel seed listing", err, 400, "insufficient frozen balance")

	if after := h.listing(t, seed.ListingID); after != before {
		t.Fatalf("seed listing changed: %+v -> %+v", before, after)
	}
	h.requireBalance(t, "seller001 after rejected cancel", seller, availBefore.String(), frozenBefore.String())
	if got := len(h.ledgers(t, seller)); got != ledgersBefore {
		t.Fatalf("rejected cancel must not write ledgers, got %d want %d", got, ledgersBefore)
	}
}

// TestInsufficientFrozenRollsBack 鎖定額度不足時 UnfreezeInTx / TransferInTx 回 400，且整筆交易回滾
// （同一交易內先前的異動也不留下）；放行時賣方鎖定不足，訂單維持 paid、買方不入帳。
func TestInsufficientFrozenRollsBack(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	t.Run("repository", func(t *testing.T) {
		owner, other := h.newUser(t, "100"), h.newUser(t, "0")
		if err := h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
			return h.wallets.FreezeInTx(ctx, s, owner.id, currency, "10", "Ltest")
		}); err != nil {
			t.Fatal(err)
		}
		ownerLedgers, otherLedgers := len(h.ledgers(t, owner)), len(h.ledgers(t, other))

		for name, op := range map[string]func(context.Context, sqlx.Session) error{
			"unfreeze": func(ctx context.Context, s sqlx.Session) error {
				return h.wallets.UnfreezeInTx(ctx, s, owner.id, currency, decimal.RequireFromString("10.000000000000000001"), "Ltest")
			},
			"transfer": func(ctx context.Context, s sqlx.Session) error {
				return h.wallets.TransferInTx(ctx, s, owner.id, other.id, currency, decimal.RequireFromString("20"), "P2PTEST")
			},
		} {
			err := h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
				// 同一交易內先做一筆合法異動，用來證明失敗時整筆回滾。
				if err := h.wallets.DepositWithLedgerTypeInTx(ctx, s, other.id, currency, "5", "deposit", ""); err != nil {
					return err
				}
				return op(ctx, s)
			})
			requireAppError(t, name, err, 400, "insufficient frozen balance")
		}

		h.requireBalance(t, "owner after rejected ops", owner, "90", "10")
		h.requireBalance(t, "other after rejected ops", other, "0", "0")
		if len(h.ledgers(t, owner)) != ownerLedgers || len(h.ledgers(t, other)) != otherLedgers {
			t.Fatalf("rejected ops must not leave ledgers")
		}
		h.requireConserved(t, "after rejected ops", owner, other)
	})

	t.Run("confirm", func(t *testing.T) {
		seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
		listingID := h.createSellListing(t, seller, "100")
		o := h.placeOrder(t, buyer, listingID, "900")
		h.mustPay(t, buyer, o)
		// 模擬資料不一致：賣方鎖定被其他流程移走，只剩 10（少於訂單的 30）。
		h.exec(t, `UPDATE wallets SET frozen_balance = 10, available_balance = 90 WHERE user_id = $1 AND currency = $2`, seller.id, currency)

		err := h.orderSvc.Confirm(ctx, seller.id, o.id)
		requireAppError(t, "confirm", err, 400, "insufficient frozen balance")

		if got := h.orderStatus(t, o.id); got != "paid" {
			t.Fatalf("order status = %s, want paid (rolled back)", got)
		}
		h.requireBalance(t, "seller after rejected confirm", seller, "90", "10")
		h.requireBalance(t, "buyer after rejected confirm", buyer, "0", "0")
		if n := len(h.ledgers(t, buyer)); n != 0 {
			t.Fatalf("buyer must not receive ledgers, got %d", n)
		}
	})
}

// TestRepeatConfirmAndCancel 同一訂單重複放行、重複取消、取消後再逾時，都只異動一次。
func TestRepeatConfirmAndCancel(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")

	confirmed := h.placeOrder(t, buyer, listingID, "900")
	h.mustPay(t, buyer, confirmed)
	if err := h.orderSvc.Confirm(ctx, seller.id, confirmed.id); err != nil {
		t.Fatalf("first confirm: %v", err)
	}
	requireAppError(t, "second confirm", h.orderSvc.Confirm(ctx, seller.id, confirmed.id), 400, "order is not in paid status")

	cancelled := h.placeOrder(t, buyer, listingID, "600")
	if err := h.cancelOrder(buyer.id, cancelled); err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	requireAppError(t, "second cancel", h.cancelOrder(seller.id, cancelled), 400, "order can only be cancelled in matched status")
	h.expireAndProcess(t, cancelled)
	if got := h.orderStatus(t, cancelled.id); got != "cancelled" {
		t.Fatalf("cancelled order status = %s, want cancelled", got)
	}

	h.requireListing(t, "after repeats", listingID, "active", "70")
	h.requireBalance(t, "seller after repeats", seller, "0", "70")
	h.requireBalance(t, "buyer after repeats", buyer, "30", "0")
	h.requireConsistent(t, "after repeats", seller, buyer)

	refCount := func(ref, ledgerType string) int {
		n := 0
		for _, u := range []user{seller, buyer} {
			for _, l := range h.ledgers(t, u) {
				if l.Ref == ref && l.Type == ledgerType {
					n++
				}
			}
		}
		return n
	}
	if refCount(confirmed.orderNo, "transfer_out") != 1 || refCount(confirmed.orderNo, "transfer_in") != 1 {
		t.Fatalf("repeat confirm must transfer exactly once")
	}
}

// TestConcurrentOrderCancelConfirm 並發下單、付款與取消、逾時、放行（Redis 為 nil，只靠資料庫守衛）：
// 不超賣、不重複釋放、不產生負值，最後額度與各訂單的終態一致。
func TestConcurrentOrderCancelConfirm(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller := h.newUser(t, "100")
	buyers := make([]user, 8)
	for i := range buyers {
		buyers[i] = h.newUser(t, "0")
	}
	listingID := h.createSellListing(t, seller, "100")

	// 8 位買家同時各下 600 TWD（20 USDT）：掛單 100 只能成立 5 筆，其餘以剩餘量不足拒絕。
	type placed struct {
		buyer user
		order placedOrder
	}
	var (
		mu      sync.Mutex
		orders  []placed
		wg      sync.WaitGroup
		start   = make(chan struct{})
		failure atomic.Value
	)
	for _, b := range buyers {
		wg.Add(1)
		go func(b user) {
			defer wg.Done()
			<-start
			resp, err := h.orderSvc.Create(ctx, b.id, app_interface.CreateOrderRequest{ListingID: listingID, FiatAmount: amt("600")})
			if err != nil {
				var appErr *apierrors.AppError
				if !errors.As(err, &appErr) || appErr.Code != 400 {
					failure.Store(fmt.Sprintf("unexpected create error: %v", err))
				}
				return
			}
			mu.Lock()
			orders = append(orders, placed{buyer: b, order: placedOrder{id: resp.ID, orderNo: resp.OrderNo, amount: "20"}})
			mu.Unlock()
		}(b)
	}
	close(start)
	wg.Wait()
	if msg := failure.Load(); msg != nil {
		t.Fatal(msg)
	}
	if len(orders) != 5 {
		t.Fatalf("placed %d orders, want exactly 5 (no oversell)", len(orders))
	}
	h.requireListing(t, "after concurrent orders", listingID, "active", "0")

	// 前兩筆：付款、取消（買方與賣方）與逾時同時競爭，只能有一個生效。
	for _, p := range orders[:2] {
		h.exec(t, `UPDATE orders SET payment_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, p.order.id)
		var wg sync.WaitGroup
		start := make(chan struct{})
		run := func(fn func()) {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; fn() }()
		}
		run(func() { _ = h.orderSvc.Pay(ctx, p.buyer.id, p.order.id) })
		run(func() { _ = h.cancelOrder(p.buyer.id, p.order) })
		run(func() { _ = h.cancelOrder(seller.id, p.order) })
		run(func() { _ = order_service.ProcessExpiredOrders(ctx, h.expired) })
		close(start)
		wg.Wait()
	}

	// 其餘三筆先付款，再各自同時放行三次：只能成功一次；同時下架掛單（有進行中訂單也可下架）。
	for _, p := range orders[2:] {
		h.mustPay(t, p.buyer, p.order)
	}
	var successes atomic.Int64
	{
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, p := range orders[2:] {
			for i := 0; i < 3; i++ {
				wg.Add(1)
				go func(p placed) {
					defer wg.Done()
					<-start
					if err := h.orderSvc.Confirm(ctx, seller.id, p.order.id); err == nil {
						successes.Add(1)
					}
				}(p)
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = h.cancelListing(ctx, seller, listingID)
		}()
		close(start)
		wg.Wait()
	}
	if successes.Load() != 3 {
		t.Fatalf("confirm succeeded %d times, want exactly 3 (once per order)", successes.Load())
	}

	// 依各訂單終態推算期望額度。
	reserved, completed := decimal.Zero, decimal.Zero
	for _, p := range orders {
		a := decimal.RequireFromString(p.order.amount)
		switch status := h.orderStatus(t, p.order.id); status {
		case "matched", "paid":
			reserved = reserved.Add(a)
		case "completed":
			completed = completed.Add(a)
			h.requireBalance(t, "buyer of completed order", p.buyer, "20", "0")
		case "cancelled", "timeout":
			h.requireBalance(t, "buyer of released order", p.buyer, "0", "0")
		default:
			t.Fatalf("order %d has unexpected status %s", p.order.id, status)
		}
	}
	l := h.listing(t, listingID)
	remaining := decimal.RequireFromString(l.Remaining)
	wantRemaining := decimal.NewFromInt(100).Sub(reserved).Sub(completed)
	if !remaining.Equal(wantRemaining) {
		t.Fatalf("listing remaining %s, want %s", remaining, wantRemaining)
	}
	// 鎖定 = 保留中 + 剩餘（只在掛單仍為 active / paused 時計入）。
	wantFrozen := reserved
	if l.Status == "active" || l.Status == "paused" {
		wantFrozen = wantFrozen.Add(remaining)
	}
	_, frozen := h.balanceOf(t, seller)
	if !frozen.Equal(wantFrozen) {
		t.Fatalf("seller frozen %s, want %s (status %s)", frozen, wantFrozen, l.Status)
	}
	h.requireConsistent(t, "after concurrent flow", append([]user{seller}, buyers...)...)
}

// TestLedgerRefs 每次額度異動都有流水，且可追溯到掛單（"L{id}"）或訂單（訂單編號）；
// 提領的鎖定（ref 為空字串）維持寫入 NULL。
func TestLedgerRefs(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer, taker := h.newUser(t, "100"), h.newUser(t, "100"), h.newUser(t, "50")
	h.promoteToMerchant(t, seller)
	listingRef := func(id int64) string { return fmt.Sprintf("L%d", id) }

	// 賣幣掛單：建立（freeze L）→ 成交（transfer 訂單）→ 下架（unfreeze L）。
	sellID := h.createSellListing(t, seller, "100")
	sold := h.placeOrder(t, buyer, sellID, "900")
	h.mustPay(t, buyer, sold)
	if err := h.orderSvc.Confirm(ctx, seller.id, sold.id); err != nil {
		t.Fatal(err)
	}
	if err := h.cancelListing(ctx, seller, sellID); err != nil {
		t.Fatal(err)
	}

	// 已下架掛單的訂單取消（unfreeze 訂單）。
	completedID := h.createSellListing(t, seller, "10")
	onCompleted := h.placeOrder(t, buyer, completedID, "300")
	h.exec(t, `UPDATE listings SET status = 'completed' WHERE id = $1`, completedID)
	if err := h.cancelOrder(buyer.id, onCompleted); err != nil {
		t.Fatal(err)
	}

	// 本版之前的買幣掛單：不可再吃單，吃單者不鎖定也沒有流水。
	buyID := h.insertLegacyListing(t, buyer, "buy", "TWD", "40")
	_, err := h.orderSvc.Create(ctx, taker.id, app_interface.CreateOrderRequest{ListingID: buyID, FiatAmount: amt("450")})
	requireAppError(t, "take legacy buy listing", err, 400, "listing is not available")

	type entry struct{ typ, amount, ref string }
	collect := func(u user) []entry {
		var out []entry
		for _, l := range h.ledgers(t, u) {
			if l.Type == "deposit" {
				continue
			}
			if l.IsNull || l.Ref == "" {
				t.Fatalf("user %d ledger %s %s has no ref", u.id, l.Type, l.Amount)
			}
			out = append(out, entry{l.Type, decimal.RequireFromString(l.Amount).String(), l.Ref})
		}
		return out
	}
	requireEntries := func(label string, got, want []entry) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s ledgers = %v, want %v", label, got, want)
		}
	}
	requireEntries("seller", collect(seller), []entry{
		{"freeze", "-100", listingRef(sellID)},
		{"transfer_out", "-30", sold.orderNo},
		{"unfreeze", "70", listingRef(sellID)},
		{"freeze", "-10", listingRef(completedID)},
		{"unfreeze", "10", onCompleted.orderNo},
	})
	requireEntries("buyer", collect(buyer), []entry{{"transfer_in", "30", sold.orderNo}})
	requireEntries("taker", collect(taker), nil)
	h.requireConserved(t, "after ref flows", seller, buyer, taker)

	// 提領呼叫端傳空字串：ref_order_no 存為 NULL（與修改前的提領流水相同）。
	withdrawer := h.newUser(t, "10")
	if err := h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
		return h.wallets.FreezeInTx(ctx, s, withdrawer.id, currency, "3", "")
	}); err != nil {
		t.Fatal(err)
	}
	rows := h.ledgers(t, withdrawer)
	if last := rows[len(rows)-1]; last.Type != "freeze" || !last.IsNull {
		t.Fatalf("withdraw freeze ledger = %+v, want freeze with NULL ref", last)
	}
}

// TestBalanceConserved 混合流程（掛單、下單、取消、逾時、放行、下架）結束後，
// 參與者各自的總額變化只來自成交轉移，合計守恆，且流水重算結果與錢包一致。
func TestBalanceConserved(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, b1, b2 := h.newUser(t, "500"), h.newUser(t, "7"), h.newUser(t, "0")

	listingID := h.createSellListing(t, seller, "123.456789")
	o1 := h.placeOrder(t, b1, listingID, "3")
	o2 := h.placeOrder(t, b2, listingID, "9")
	o3 := h.placeOrder(t, b1, listingID, "700") // 700 / 30 = 23.333333333333333333（無條件捨去）
	o4 := h.placeOrder(t, b2, listingID, "1500")
	h.mustPay(t, b1, o1)
	h.mustPay(t, b1, o3)
	if err := h.orderSvc.Confirm(ctx, seller.id, o1.id); err != nil {
		t.Fatal(err)
	}
	if err := h.orderSvc.Confirm(ctx, seller.id, o3.id); err != nil {
		t.Fatal(err)
	}
	if err := h.cancelOrder(b2.id, o2); err != nil {
		t.Fatal(err)
	}
	h.expireAndProcess(t, o4)
	if err := h.cancelListing(ctx, seller, listingID); err != nil {
		t.Fatal(err)
	}

	h.requireBalance(t, "seller", seller, "476.566666666666666667", "0")
	h.requireBalance(t, "b1", b1, "30.433333333333333333", "0")
	h.requireBalance(t, "b2", b2, "0", "0")
	h.requireConsistent(t, "after mixed flow", seller, b1, b2)
}

// TestNonNegativeConstraint migration 008 的資料庫約束：可用或鎖定額度寫成負數的 UPDATE 一律失敗。
func TestNonNegativeConstraint(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	var validated bool
	if err := h.conn.QueryRowCtx(ctx, &validated,
		`SELECT convalidated FROM pg_constraint WHERE conname = 'wallets_balances_non_negative' AND conrelid = 'wallets'::regclass`); err != nil {
		t.Fatalf("constraint wallets_balances_non_negative not found: %v", err)
	}
	if !validated {
		t.Fatal("constraint wallets_balances_non_negative is not validated")
	}

	u := h.newUser(t, "5")
	for _, column := range []string{"available_balance", "frozen_balance"} {
		_, err := h.conn.ExecCtx(ctx,
			`UPDATE wallets SET `+column+` = -0.000000000000000001 WHERE user_id = $1 AND currency = $2`, u.id, currency)
		if err == nil || !strings.Contains(err.Error(), "wallets_balances_non_negative") {
			t.Fatalf("negative %s must violate wallets_balances_non_negative, got %v", column, err)
		}
	}
	h.requireBalance(t, "after rejected updates", u, "5", "0")
}
