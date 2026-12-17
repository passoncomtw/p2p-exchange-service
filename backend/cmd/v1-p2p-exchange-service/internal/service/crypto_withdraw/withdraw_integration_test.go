// 鏈上 USDT 提幣的整合測試：真實 repository 接 PostgreSQL，鏈上節點為 trontest 假節點。
//
// 環境變數 TEST_DATABASE_DSN 指向拋棄式 PostgreSQL；未設定時略過。每個測試另建一個暫存資料庫並套用全部 migration，
// 結束時刪除，不動 TEST_DATABASE_DSN 指向的資料庫內容（系統設定為單列，各測試可自行修改）。
package cryptowithdraw_service

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
	pkgws "p2p-exchange/pkg/ws"
)

// backendSignals 記錄出金程序發出的後台提幣清單事件次數。
type backendSignals struct{ count int }

func (s *backendSignals) Publish(context.Context, string, []byte) error { return nil }

func (s *backendSignals) PublishAsync(_ string, data []byte) {
	if strings.Contains(string(data), pkgws.EventCryptoWithdrawalChanged) {
		s.count++
	}
}

type dbHarness struct {
	t       *testing.T
	conn    sqlx.SqlConn
	repo    cryptowithdrawrepo.CryptoWithdrawRepository
	wallets walletrepo.WalletRepository
	svc     CryptoWithdrawService
	review  CryptoWithdrawReviewService
	node    *trontest.Node
	client  *tron.Client
	runner  *TronWithdrawRunner
	admins  map[string]int64
}

var dbSeq atomic.Int64

// newScratchConn 建立暫存資料庫並套用全部 migration，回傳連線；測試結束時刪除。
func newScratchConn(t *testing.T) sqlx.SqlConn {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping crypto withdraw integration test")
	}
	logx.Disable()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("cw27_%d_%d", time.Now().UnixNano(), dbSeq.Add(1))
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		t.Fatalf("TEST_DATABASE_DSN must be a URL: %v", err)
	}
	u.Path = "/" + name
	scratchDSN := u.String()
	scratch, err := pgx.Connect(ctx, scratchDSN)
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, f := range files {
		body, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scratch.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
	}
	_ = scratch.Close(ctx)
	conn := postgresql.NewConn(scratchDSN)
	t.Cleanup(func() {
		if db, err := conn.RawDB(); err == nil {
			_ = db.Close()
		}
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})
	return conn
}

func newDBHarness(t *testing.T) *dbHarness {
	t.Helper()
	conn := newScratchConn(t)
	repo := cryptowithdrawrepo.New(conn)
	wallets := walletrepo.New(conn, nil)
	node := trontest.NewNode()
	t.Cleanup(node.Close)
	runner := NewTronWithdrawRunner(conn, nil, repo, wallets, &config.Config{Tron: config.TronConf{
		HotWalletAddress:    hotWalletAddr,
		HotWalletPrivateKey: testPrivateKeyHex,
		USDTContractAddress: usdtAddr,
	}}, nil)
	h := &dbHarness{t: t, conn: conn, repo: repo, wallets: wallets,
		svc:    New(conn, wallets, repo, systemsettingrepo.New(conn), nil),
		review: NewReviewService(conn, wallets, repo, nil),
		node:   node,
		client: tron.NewClientWithHTTP(node.URL, "", &http.Client{Timeout: 2 * time.Second}), runner: runner,
		admins: map[string]int64{},
	}
	for _, role := range []string{"super", "cs", "finance"} {
		var id int64
		if err := conn.QueryRowCtx(context.Background(), &id,
			`INSERT INTO backend_users (username, name, password_hash, role, status) VALUES ($1, $2, 'x', $3, 'active') RETURNING id`,
			"cw27_"+role, "審核"+role, role); err != nil {
			t.Fatal(err)
		}
		h.admins[role] = id
	}
	// 預設設定：手續費 1、自動通過門檻 100（與 002 種子相同，明確寫入避免依賴種子）。
	h.setFee(t, "1", "100")
	return h
}

func (h *dbHarness) setFee(t *testing.T, fee, threshold string) {
	t.Helper()
	h.exec(t, `UPDATE system_settings SET withdraw_fee = $1, withdraw_auto_approve_threshold = $2 WHERE id = 1`, fee, threshold)
}

func (h *dbHarness) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func (h *dbHarness) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// newUser 建立 App 使用者與 USDT 錢包（可用 available、鎖定 0）。
func (h *dbHarness) newUser(t *testing.T, available string) int64 {
	t.Helper()
	var uid int64
	if err := h.conn.QueryRowCtx(context.Background(), &uid, `INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("cw_%d_%d", time.Now().UnixNano(), dbSeq.Add(1))); err != nil {
		t.Fatal(err)
	}
	h.exec(t, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', $2, 0)`, uid, available)
	return uid
}

// create 以服務建立提幣並回傳 DB 記錄。
func (h *dbHarness) create(t *testing.T, uid int64, amount string) *entity.CryptoWithdrawal {
	t.Helper()
	item, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, amount, "", "0")
	if err != nil {
		t.Fatalf("RequestWithdraw %s: %v", amount, err)
	}
	return h.find(t, item.ID)
}

func (h *dbHarness) find(t *testing.T, id int64) *entity.CryptoWithdrawal {
	t.Helper()
	var w entity.CryptoWithdrawal
	if err := h.conn.QueryRowCtx(context.Background(), &w,
		`SELECT id, order_no, user_id, currency, amount::text, fee::text, network_fee::text, to_address, tx_hash, status, approval_mode, reviewed_by,
		        reviewed_at, reject_reason, tx_expiration, broadcast_at, confirmed_at, created_at, updated_at
		 FROM crypto_withdrawals WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return &w
}

// newApprovedWithdrawal 建立可用 25 的使用者並申請提幣 25（手續費 1、自動通過）。
func (h *dbHarness) newApprovedWithdrawal() *entity.CryptoWithdrawal {
	h.t.Helper()
	uid := h.newUser(h.t, "25")
	w := h.create(h.t, uid, "25")
	if w.Status != entity.CryptoWithdrawStatusApproved {
		h.t.Fatalf("status = %s, want approved", w.Status)
	}
	return w
}

type withdrawRow struct {
	Status       string     `db:"status"`
	TxHash       *string    `db:"tx_hash"`
	TxExpiration *time.Time `db:"tx_expiration"`
	Available    string     `db:"available"`
	Frozen       string     `db:"frozen"`
	Deducts      int64      `db:"deducts"`
	FeeDeducts   int64      `db:"fee_deducts"`
	Unfreezes    int64      `db:"unfreezes"`
}

func (h *dbHarness) row(w *entity.CryptoWithdrawal) withdrawRow {
	h.t.Helper()
	var r withdrawRow
	if err := h.conn.QueryRowCtx(context.Background(), &r,
		`SELECT c.status, c.tx_hash, c.tx_expiration, w.available_balance::text AS available, w.frozen_balance::text AS frozen,
		        (SELECT COUNT(*) FROM wallet_ledgers l WHERE l.wallet_id = w.id AND l.type = 'crypto_withdraw') AS deducts,
		        (SELECT COUNT(*) FROM wallet_ledgers l WHERE l.wallet_id = w.id AND l.type = 'fee_deduct') AS fee_deducts,
		        (SELECT COUNT(*) FROM wallet_ledgers l WHERE l.wallet_id = w.id AND l.type = 'unfreeze') AS unfreezes
		 FROM crypto_withdrawals c JOIN wallets w ON w.user_id = c.user_id AND w.currency = c.currency
		 WHERE c.id = $1`, w.ID); err != nil {
		h.t.Fatal(err)
	}
	return r
}

// ledgerRow 一筆帳本流水。
type ledgerRow struct {
	Type         string  `db:"type"`
	Amount       string  `db:"amount"`
	BalanceAfter string  `db:"balance_after"`
	RefOrderNo   *string `db:"ref_order_no"`
	TxHash       *string `db:"tx_hash"`
}

func (h *dbHarness) ledgers(t *testing.T, uid int64) []ledgerRow {
	t.Helper()
	var rows []ledgerRow
	if err := h.conn.QueryRowsCtx(context.Background(), &rows,
		`SELECT l.type, l.amount::text AS amount, l.balance_after::text AS balance_after, l.ref_order_no, l.tx_hash
		 FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		 WHERE w.user_id = $1 AND w.currency = 'USDT' ORDER BY l.id`, uid); err != nil {
		t.Fatal(err)
	}
	return rows
}

func (h *dbHarness) settle(w *entity.CryptoWithdrawal) {
	h.t.Helper()
	list, err := h.repo.ListSending(context.Background(), 0)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, item := range list {
		if item.ID == w.ID {
			h.runner.settleSending(context.Background(), h.client, item)
			return
		}
	}
}

// process 依出金程序的方式取出已通過清單後處理指定提幣；不在清單中時仍以傳入記錄嘗試（驗證認領守衛）。
func (h *dbHarness) process(w *entity.CryptoWithdrawal) {
	h.t.Helper()
	h.runner.processWithdrawal(context.Background(), h.client, w)
}

func assertBalances(t *testing.T, r withdrawRow, available, frozen string) {
	t.Helper()
	if !decimal.RequireFromString(r.Available).Equal(decimal.RequireFromString(available)) ||
		!decimal.RequireFromString(r.Frozen).Equal(decimal.RequireFromString(frozen)) {
		t.Fatalf("available=%s frozen=%s, want %s/%s", r.Available, r.Frozen, available, frozen)
	}
}

func sameAmount(t *testing.T, got, want string) bool {
	t.Helper()
	return decimal.RequireFromString(got).Equal(decimal.RequireFromString(want))
}

// captureTrigger 記錄出金程序請節點建立交易時的送出數量。
func (h *dbHarness) captureTrigger() *atomic.Pointer[big.Int] {
	var sent atomic.Pointer[big.Int]
	h.node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		sent.Store(req.Amount)
		spec := trontest.LegitSpec(req, time.Now())
		return trontest.TriggerReply(spec, spec)
	})
	return &sent
}

// TestWithdrawDBHappyPath 已通過的提幣：鏈上送出 amount - fee；tx_hash 與 tx_expiration 在廣播前寫入；
// 固化收據成功後錢包減少 amount，兩筆流水（送出數量、手續費）合計 amount，皆帶訂單編號與 tx_hash，balance_after 正確。
func TestWithdrawDBHappyPath(t *testing.T) {
	h := newDBHarness(t)
	w := h.newApprovedWithdrawal()
	sent := h.captureTrigger()
	signals := &backendSignals{}
	h.runner.publisher = signals

	h.process(w)
	if signals.count != 1 {
		t.Fatalf("signals after claim = %d, want 1", signals.count)
	}

	r := h.row(w)
	if r.Status != "sending" || r.TxHash == nil || r.TxExpiration == nil || h.node.CallCount(trontest.PathBroadcast) != 1 {
		t.Fatalf("after broadcast: %+v broadcasts=%d", r, h.node.CallCount(trontest.PathBroadcast))
	}
	if got := sent.Load(); got == nil || got.Cmp(mustSun(t, "24")) != 0 {
		t.Fatalf("sent = %v, want 24 USDT", got)
	}
	// 已寫入 tx_hash 的記錄不可再被覆寫。
	var affected int64
	if err := h.conn.TransactCtx(context.Background(), func(ctx context.Context, s sqlx.Session) error {
		var err error
		affected, err = h.repo.RecordSignedTxInTx(ctx, s, w.ID, trontest.TxID("other"), time.Now(), time.Now())
		return err
	}); err != nil || affected != 0 {
		t.Fatalf("second RecordSignedTxInTx: affected=%d err=%v", affected, err)
	}

	h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.SuccessInfoJSON(*r.TxHash)))
	h.settle(w)
	h.settle(w)

	r = h.row(w)
	if r.Status != "confirmed" || r.Deducts != 1 || r.FeeDeducts != 1 || r.Unfreezes != 0 {
		t.Fatalf("after confirm: %+v", r)
	}
	if signals.count != 2 {
		t.Fatalf("signals after confirm = %d, want 2", signals.count)
	}
	assertBalances(t, r, "0", "0")

	ledgers := h.ledgers(t, w.UserID)
	if len(ledgers) != 3 {
		t.Fatalf("ledgers = %+v", ledgers)
	}
	want := []struct{ typ, amount, balanceAfter string }{
		{"freeze", "-25", "0"},
		{"crypto_withdraw", "-24", "1"},
		{"fee_deduct", "-1", "0"},
	}
	total := decimal.Zero
	for i, l := range ledgers {
		if l.Type != want[i].typ || !sameAmount(t, l.Amount, want[i].amount) || !sameAmount(t, l.BalanceAfter, want[i].balanceAfter) ||
			l.RefOrderNo == nil || *l.RefOrderNo != w.OrderNo {
			t.Fatalf("ledger %d = %+v, want %+v ref %s", i, l, want[i], w.OrderNo)
		}
		if i > 0 {
			if l.TxHash == nil || *l.TxHash != *r.TxHash {
				t.Fatalf("ledger %d tx_hash = %v, want %s", i, l.TxHash, *r.TxHash)
			}
			total = total.Add(decimal.RequireFromString(l.Amount))
		}
	}
	if !total.Equal(decimal.NewFromInt(-25)) {
		t.Fatalf("deduct total = %s, want -25", total)
	}
}

// TestWithdrawDBExpiredUnfreezesOnce 過期且固化節點查無交易：轉 failed 並全額解除鎖定恰一次，不寫手續費。
func TestWithdrawDBExpiredUnfreezesOnce(t *testing.T) {
	h := newDBHarness(t)
	w := h.newApprovedWithdrawal()
	h.process(w)
	// 模擬時間經過：expiration 改為 10 分鐘前，固化區塊時間已晚於 expiration。
	h.exec(t, `UPDATE crypto_withdrawals SET tx_expiration = NOW() - INTERVAL '10 minutes' WHERE id = $1`, w.ID)
	h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now())))

	h.settle(w)
	h.settle(w)
	h.runner.markFailedAndUnfreeze(context.Background(), h.find(t, w.ID), "測試失敗")

	r := h.row(w)
	if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 || r.FeeDeducts != 0 {
		t.Fatalf("after expiry: %+v", r)
	}
	assertBalances(t, r, "25", "0")
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND l.type = 'unfreeze' AND l.ref_order_no = $2 AND l.amount = 25`, w.UserID, w.OrderNo); n != 1 {
		t.Fatalf("unfreeze ledger with order_no = %d", n)
	}
}

// TestWithdrawDBRevertUnfreezesWithoutDeduct 固化收據 REVERT：全額解除鎖定、不扣除、不收手續費。
func TestWithdrawDBRevertUnfreezesWithoutDeduct(t *testing.T) {
	h := newDBHarness(t)
	w := h.newApprovedWithdrawal()
	h.process(w)
	r := h.row(w)
	h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.FailedInfoJSON(*r.TxHash, "REVERT")))

	h.settle(w)

	r = h.row(w)
	if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 || r.FeeDeducts != 0 {
		t.Fatalf("after revert: %+v", r)
	}
	assertBalances(t, r, "25", "0")
}

// TestWithdrawDBBroadcastErrorKeepsFrozen 廣播失敗：維持 sending，額度仍在鎖定中。
func TestWithdrawDBBroadcastErrorKeepsFrozen(t *testing.T) {
	h := newDBHarness(t)
	w := h.newApprovedWithdrawal()
	h.node.SetBroadcast(func(map[string]json.RawMessage) trontest.Reply { return trontest.JSON(`{"result":false}`) })

	h.process(w)
	h.settle(w)

	r := h.row(w)
	if r.Status != "sending" || r.TxHash == nil || r.Unfreezes != 0 {
		t.Fatalf("after broadcast error: %+v", r)
	}
	assertBalances(t, r, "0", "25")
}

// TestWithdrawDBRunnerSkipsUnapproved 待審核與已駁回的提幣：不在出金清單中，即使直接處理也認領失敗、不呼叫節點、不寫 tx_hash。
func TestWithdrawDBRunnerSkipsUnapproved(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "1000")
	pending := h.create(t, uid, "150")
	rejected := h.create(t, uid, "200")
	if err := h.review.Reject(context.Background(), h.admins["finance"], rejected.ID, "地址有誤"); err != nil {
		t.Fatal(err)
	}

	approved, err := h.repo.ListApproved(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range approved {
		if a.ID == pending.ID || a.ID == rejected.ID {
			t.Fatalf("unapproved withdrawal %d listed for sending", a.ID)
		}
	}
	h.runner.sendApproved(context.Background(), h.client)
	h.process(pending)
	h.process(h.find(t, rejected.ID))

	if calls := h.node.Calls(); len(calls) != 0 {
		t.Fatalf("expected no node calls, got %v", calls)
	}
	if got := h.find(t, pending.ID); got.Status != "pending_review" || got.TxHash != nil {
		t.Fatalf("pending: %+v", got)
	}
	if got := h.find(t, rejected.ID); got.Status != "rejected" || got.TxHash != nil {
		t.Fatalf("rejected: %+v", got)
	}
}
