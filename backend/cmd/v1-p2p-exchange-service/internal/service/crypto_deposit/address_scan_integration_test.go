// 專屬地址充值掃描的整合測試：真實 repository 接 PostgreSQL，鏈上節點為 trontest 假節點。
//
// 環境變數 TEST_DATABASE_DSN 指向拋棄式 PostgreSQL；未設定時略過。每個情境以該連線另建暫時資料庫並套用 migration，
// 結束時刪除（掃描批次與地址配發涵蓋整張表，須與其他資料隔離）。擴充公鑰取自 BIP32 規格公布的測試向量。
package cryptodeposit_service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// newScratchConn 建立暫時資料庫：先套用檔名小於 before 的 migration、執行 seed，再套用其餘 migration。
// before 為空字串時直接套用全部 migration。
func newScratchConn(t *testing.T, before string, seed func(ctx context.Context, conn *pgx.Conn)) sqlx.SqlConn {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping deposit address scan integration test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("depscan_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = name
	migrateConn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	seeded := seed == nil
	for _, f := range files {
		if !seeded && before != "" && f >= before {
			seed(ctx, migrateConn)
			seeded = true
		}
		body, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrateConn.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
	}
	if !seeded {
		seed(ctx, migrateConn)
	}
	_ = migrateConn.Close(ctx)

	connName := stdlib.RegisterConnConfig(cfg)
	conn := postgresql.NewConn(connName)
	t.Cleanup(func() {
		if raw, err := conn.RawDB(); err == nil {
			_ = raw.Close()
		}
		stdlib.UnregisterConnConfig(connName)
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})
	return conn
}

type addressScanHarness struct {
	t         *testing.T
	conn      sqlx.SqlConn
	node      *trontest.Node
	client    *tron.Client
	cfg       *config.Config
	allocator *DepositAddressAllocator
	runner    *TronScannerRunner
	// base 測試開始時的區塊時間（毫秒）；新地址的掃描起點為配發時間往前回看 scanOverlap。
	base int64
	seq  int
}

func newAddressScanHarness(t *testing.T) *addressScanHarness {
	t.Helper()
	return newAddressScanHarnessOn(t, newScratchConn(t, "", nil))
}

func newAddressScanHarnessOn(t *testing.T, conn sqlx.SqlConn) *addressScanHarness {
	t.Helper()
	cfg := &config.Config{Tron: depositTronConf(trontest.BIP32V1AccountXPub)}
	allocator, err := NewDepositAddressAllocator(cfg, cryptodepositaddressrepo.New(conn))
	if err != nil {
		t.Fatal(err)
	}
	node := trontest.NewNode()
	t.Cleanup(node.Close)
	h := &addressScanHarness{
		t:         t,
		conn:      conn,
		node:      node,
		client:    tron.NewClient(node.URL, ""),
		cfg:       cfg,
		allocator: allocator,
		// 區塊時間基準取一分鐘後，確保測試轉入的時間晚於地址配發時間。
		base: time.Now().Add(time.Minute).UnixMilli(),
	}
	h.runner = h.newRunner(cryptodepositrepo.New(conn))
	return h
}

// newRunner 建立不使用 Redis 的掃描器（不靠掃描鎖）。
func (h *addressScanHarness) newRunner(depositRepo cryptodepositrepo.CryptoDepositRepository) *TronScannerRunner {
	return NewTronScannerRunner(h.conn, nil, depositRepo, cryptodepositaddressrepo.New(h.conn),
		walletrepo.New(h.conn, nil), userrepo.New(h.conn), h.allocator, h.cfg, nil)
}

func (h *addressScanHarness) newUser() int64 {
	h.t.Helper()
	h.seq++
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("depscan-%d", h.seq)); err != nil {
		h.t.Fatal(err)
	}
	return id
}

// newDepositor 建立使用者並配發專屬地址，回傳使用者、地址字串與 21 位元組地址。
func (h *addressScanHarness) newDepositor() (int64, string, []byte) {
	h.t.Helper()
	uid := h.newUser()
	addr, err := h.allocator.GetOrCreate(context.Background(), uid)
	if err != nil {
		h.t.Fatal(err)
	}
	raw, err := tron.ParseAddress(addr)
	if err != nil {
		h.t.Fatal(err)
	}
	return uid, addr, raw
}

func (h *addressScanHarness) txID(label string) string {
	return trontest.TxID(fmt.Sprintf("depscan/%d/%s", h.base, label))
}

func (h *addressScanHarness) scan() { h.runner.scanDepositAddresses(context.Background(), h.client) }

// receipt 讓假節點對 txID 回應已固化的成功收據。
func (h *addressScanHarness) receipt(txID string, logs ...tron.EventLog) {
	h.node.SetTxInfo(txID, trontest.JSON(trontest.SuccessInfoJSON(txID, logs...)))
}

func transferTo(txID, to string, ts int64) tron.TRC20Transfer {
	return tron.TRC20Transfer{TransactionID: txID, From: senderAddr, To: to, Type: "Transfer", Value: "0", BlockTimestamp: ts}
}

func (h *addressScanHarness) exec(query string, args ...any) {
	h.t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		h.t.Fatalf("%s: %v", query, err)
	}
}

func (h *addressScanHarness) count(query string, args ...any) int64 {
	h.t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// cursor 回傳地址的掃描游標；valid 為 false 代表尚未寫入。
func (h *addressScanHarness) cursor(address string) (int64, bool) {
	h.t.Helper()
	var row struct {
		Cursor *int64 `db:"scan_cursor_ms"`
	}
	if err := h.conn.QueryRowCtx(context.Background(), &row,
		`SELECT scan_cursor_ms FROM crypto_deposit_addresses WHERE address = $1`, address); err != nil {
		h.t.Fatal(err)
	}
	if row.Cursor == nil {
		return 0, false
	}
	return *row.Cursor, true
}

func (h *addressScanHarness) setCursor(address string, ts int64) {
	h.exec(`UPDATE crypto_deposit_addresses SET scan_cursor_ms = $2 WHERE address = $1`, address, ts)
}

type userFunds struct {
	balance decimal.Decimal
	ledgers int64
}

func (h *addressScanHarness) funds(uid int64) userFunds {
	h.t.Helper()
	var balance string
	if err := h.conn.QueryRowCtx(context.Background(), &balance,
		`SELECT COALESCE((SELECT available_balance::text FROM wallets WHERE user_id = $1 AND currency = 'USDT'), '0')`, uid); err != nil {
		h.t.Fatal(err)
	}
	return userFunds{
		balance: decimal.RequireFromString(balance),
		ledgers: h.count(`SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
			WHERE w.user_id = $1 AND l.type = 'crypto_deposit'`, uid),
	}
}

func (h *addressScanHarness) assertFunds(uid int64, balance string, ledgers int64) {
	h.t.Helper()
	got := h.funds(uid)
	if !got.balance.Equal(decimal.RequireFromString(balance)) || got.ledgers != ledgers {
		h.t.Fatalf("user %d: balance=%s ledgers=%d, want %s and %d", uid, got.balance, got.ledgers, balance, ledgers)
	}
}

func (h *addressScanHarness) depositRows(txID string) int64 {
	return h.count(`SELECT COUNT(*) FROM crypto_deposits WHERE tx_hash = $1`, txID)
}

var depositOrderNoPattern = regexp.MustCompile(`^CD[0-9]{8}[0-9]{12}$`)

// fakeKYC 只實作 RequireVerified：verified 中的使用者放行，其餘回 ErrVerificationRequired。
type fakeKYC struct {
	kyc_service.KYCService
	verified map[int64]bool
}

var errKYCRequired = kyc_service.ErrVerificationRequired

func (f fakeKYC) RequireVerified(_ context.Context, uid int64) error {
	if f.verified[uid] {
		return nil
	}
	return errKYCRequired
}

// TestAddressScanCreditsAllPages 專屬地址三頁各兩筆全部入帳一次；每筆帳本的關聯單號為充值訂單編號、
// 交易雜湊為該筆交易，balance_after 等於當時的可用餘額；充值記錄 API 含訂單編號與狀態；重掃不重複入帳。
func TestAddressScanCreditsAllPages(t *testing.T) {
	h := newAddressScanHarness(t)
	uid, addr, raw := h.newDepositor()

	var pages [][]tron.TRC20Transfer
	total := decimal.Zero
	n := 0
	for p := 0; p < 3; p++ {
		var page []tron.TRC20Transfer
		for i := 0; i < 2; i++ {
			n++
			txID := h.txID(fmt.Sprintf("page%d-%d", p, i))
			h.receipt(txID, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(int64(n)*1_000_000)))
			page = append(page, transferTo(txID, addr, h.base+int64(n*1000)))
			total = total.Add(decimal.NewFromInt(int64(n)))
		}
		pages = append(pages, page)
	}
	h.node.SetAddressTransferPages(addr, pages...)

	h.scan()

	h.assertFunds(uid, total.String(), 6)
	if got, ok := h.cursor(addr); !ok || got != h.base+6001 {
		t.Fatalf("cursor = %d (set=%v), want %d", got, ok, h.base+6001)
	}
	if calls := h.node.CallCount(trontest.PathList); calls != 3 {
		t.Fatalf("list requests = %d, want 3", calls)
	}
	type traceRow struct {
		OrderNo      string `db:"order_no"`
		TxHash       string `db:"tx_hash"`
		Deposit      string `db:"deposit_address"`
		Status       string `db:"status"`
		LedgerRef    string `db:"ref_order_no"`
		LedgerTx     string `db:"ledger_tx"`
		Amount       string `db:"amount"`
		BalanceAfter string `db:"balance_after"`
	}
	var trace []traceRow
	if err := h.conn.QueryRowsCtx(context.Background(), &trace,
		`SELECT d.order_no, d.tx_hash, d.deposit_address, d.status, l.ref_order_no, l.tx_hash AS ledger_tx,
		        l.amount::text AS amount, l.balance_after::text AS balance_after
		 FROM crypto_deposits d
		 JOIN wallet_ledgers l ON l.ref_order_no = d.order_no AND l.type = 'crypto_deposit'
		 WHERE d.user_id = $1 ORDER BY l.id`, uid); err != nil {
		t.Fatal(err)
	}
	if len(trace) != 6 {
		t.Fatalf("traceable deposits = %d, want 6", len(trace))
	}
	running := decimal.Zero
	for _, r := range trace {
		running = running.Add(decimal.RequireFromString(r.Amount))
		if !depositOrderNoPattern.MatchString(r.OrderNo) || r.LedgerRef != r.OrderNo || r.LedgerTx != r.TxHash ||
			r.Deposit != addr || r.Status != statusConfirmed || !decimal.RequireFromString(r.BalanceAfter).Equal(running) {
			t.Fatalf("trace row %+v (running balance %s)", r, running)
		}
	}
	if !running.Equal(h.funds(uid).balance) {
		t.Fatalf("last balance_after %s != available %s", running, h.funds(uid).balance)
	}

	svc := New(h.cfg, cryptodepositrepo.New(h.conn), h.allocator, nil)
	list, err := svc.ListDeposits(context.Background(), uid, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 6 || len(list.List) != 6 {
		t.Fatalf("ListDeposits total=%d len=%d", list.Total, len(list.List))
	}
	for _, item := range list.List {
		if !depositOrderNoPattern.MatchString(item.OrderNo) || item.Status != statusConfirmed {
			t.Fatalf("list item %+v", item)
		}
	}

	h.setCursor(addr, h.base)
	h.scan()
	h.assertFunds(uid, total.String(), 6)
}

// TestAddressScanDBErrorKeepsCursor 一筆因 DB 錯誤未入帳時其他筆照常入帳、游標停在該筆；錯誤排除後只入帳一次。
func TestAddressScanDBErrorKeepsCursor(t *testing.T) {
	h := newAddressScanHarness(t)
	uid, addr, raw := h.newDepositor()
	failing := h.txID("failing")
	ok := h.txID("ok")
	h.receipt(failing, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(1_000_000)))
	h.receipt(ok, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(2_000_000)))
	h.node.SetAddressTransferPages(addr, []tron.TRC20Transfer{
		transferTo(failing, addr, h.base+1000), transferTo(ok, addr, h.base+2000),
	})
	h.exec(`CREATE FUNCTION test_reject_deposit() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql`)
	h.exec(fmt.Sprintf(`CREATE TRIGGER test_reject_deposit BEFORE INSERT ON crypto_deposits
		FOR EACH ROW WHEN (NEW.tx_hash = '%s') EXECUTE FUNCTION test_reject_deposit()`, failing))

	h.scan()
	h.scan()

	if h.depositRows(failing) != 0 || h.depositRows(ok) != 1 {
		t.Fatalf("rows failing=%d ok=%d", h.depositRows(failing), h.depositRows(ok))
	}
	h.assertFunds(uid, "2", 1)
	if got, _ := h.cursor(addr); got != h.base+1000 {
		t.Fatalf("cursor = %d, want %d (not past the failed tx)", got, h.base+1000)
	}

	h.exec(`DROP TRIGGER test_reject_deposit ON crypto_deposits`)
	h.scan()
	h.scan()

	if h.depositRows(failing) != 1 || h.depositRows(ok) != 1 {
		t.Fatalf("after recovery rows failing=%d ok=%d", h.depositRows(failing), h.depositRows(ok))
	}
	h.assertFunds(uid, "3", 2)
	if got, _ := h.cursor(addr); got != h.base+2001 {
		t.Fatalf("cursor after recovery = %d, want %d", got, h.base+2001)
	}
}

// TestAddressScanConcurrentScannersCreditOnce 兩個掃描器不靠 Redis 鎖並發處理相同的轉入：每筆只有一列、只入帳一次。
func TestAddressScanConcurrentScannersCreditOnce(t *testing.T) {
	h := newAddressScanHarness(t)
	type depositor struct {
		uid  int64
		addr string
		tx   string
	}
	var ds []depositor
	for i := 0; i < 8; i++ {
		uid, addr, raw := h.newDepositor()
		txID := h.txID(fmt.Sprintf("race-%d", i))
		h.receipt(txID, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(1_250_000)))
		h.node.SetAddressTransferPages(addr, []tron.TRC20Transfer{transferTo(txID, addr, h.base+1000)})
		ds = append(ds, depositor{uid, addr, txID})
	}
	scanners := []*TronScannerRunner{h.newRunner(cryptodepositrepo.New(h.conn)), h.newRunner(cryptodepositrepo.New(h.conn))}

	for round := 0; round < 3; round++ {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, s := range scanners {
			wg.Add(1)
			go func(s *TronScannerRunner) {
				defer wg.Done()
				<-start
				s.scanDepositAddresses(context.Background(), h.client)
			}(s)
		}
		close(start)
		wg.Wait()
		for _, d := range ds {
			h.setCursor(d.addr, h.base)
		}
	}

	for _, d := range ds {
		if rows := h.depositRows(d.tx); rows != 1 {
			t.Fatalf("tx %s rows = %d, want 1", d.tx, rows)
		}
		h.assertFunds(d.uid, "1.25", 1)
	}
}

// blindDepositRepo 去重查詢一律回查無，模擬「先查無、插入時另一實例已寫入」。
type blindDepositRepo struct {
	cryptodepositrepo.CryptoDepositRepository
}

func (blindDepositRepo) FindByTxHashAndAddress(context.Context, string, string) (*entity.CryptoDeposit, error) {
	return nil, sqlx.ErrNotFound
}

// TestAddressScanUniqueConflictRollsBack 去重查詢查無、寫入時撞 (tx_hash, deposit_address) 唯一鍵：
// 整筆回滾、入帳 0 次、視為已處理；之後重掃也不補入帳。
func TestAddressScanUniqueConflictRollsBack(t *testing.T) {
	h := newAddressScanHarness(t)
	uid, addr, raw := h.newDepositor()
	txID := h.txID("conflict")
	h.receipt(txID, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(7_000_000)))
	h.node.SetAddressTransferPages(addr, []tron.TRC20Transfer{transferTo(txID, addr, h.base+1000)})
	h.exec(`INSERT INTO crypto_deposits (order_no, user_id, currency, amount, tx_hash, deposit_address, from_address, status, confirmed_at)
		VALUES ('CD20260101000000000001', $1, 'USDT', 7, $2, $3, $4, 'confirmed', NOW())`, uid, txID, addr, senderAddr)

	blind := h.newRunner(blindDepositRepo{cryptodepositrepo.New(h.conn)})
	blind.scanDepositAddresses(context.Background(), h.client)

	if rows := h.depositRows(txID); rows != 1 {
		t.Fatalf("rows = %d, want the pre-existing 1", rows)
	}
	h.assertFunds(uid, "0", 0)
	if got, _ := h.cursor(addr); got != h.base+1001 {
		t.Fatalf("cursor = %d, want %d (conflict treated as processed)", got, h.base+1001)
	}

	h.setCursor(addr, h.base)
	blind.scanDepositAddresses(context.Background(), h.client)
	h.setCursor(addr, h.base)
	h.scan()
	h.assertFunds(uid, "0", 0)
	if rows := h.depositRows(txID); rows != 1 {
		t.Fatalf("rows after rescans = %d, want 1", rows)
	}
}

// TestAddressScanSameTxToTwoUsers 同一交易轉入兩個使用者的專屬地址：兩筆各自入帳一次。
func TestAddressScanSameTxToTwoUsers(t *testing.T) {
	h := newAddressScanHarness(t)
	uidA, addrA, rawA := h.newDepositor()
	uidB, addrB, rawB := h.newDepositor()
	txID := h.txID("batch")
	h.receipt(txID,
		trontest.TransferLog(usdtBytes, senderBytes, rawA, sun(1_500_000)),
		trontest.TransferLog(usdtBytes, senderBytes, rawB, sun(2_500_000)))
	h.node.SetAddressTransferPages(addrA, []tron.TRC20Transfer{transferTo(txID, addrA, h.base+1000)})
	h.node.SetAddressTransferPages(addrB, []tron.TRC20Transfer{transferTo(txID, addrB, h.base+1000)})

	h.scan()
	h.setCursor(addrA, h.base)
	h.setCursor(addrB, h.base)
	h.scan()

	if rows := h.depositRows(txID); rows != 2 {
		t.Fatalf("rows = %d, want 2", rows)
	}
	h.assertFunds(uidA, "1.5", 1)
	h.assertFunds(uidB, "2.5", 1)
}

// TestAddressScanCatchesUpAfterDowntime 游標落後（停機期間的轉入）時自游標往前回看重疊區間補掃並全部入帳。
func TestAddressScanCatchesUpAfterDowntime(t *testing.T) {
	h := newAddressScanHarness(t)
	uid, addr, raw := h.newDepositor()
	h.scan()
	if got, ok := h.cursor(addr); !ok || got > h.base+1000 {
		t.Fatalf("cursor after first empty scan = %d (set=%v)", got, ok)
	}

	stopped := h.base - 3*time.Hour.Milliseconds()
	h.setCursor(addr, stopped)
	first := h.txID("downtime-1")
	second := h.txID("downtime-2")
	h.receipt(first, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(1_000_000)))
	h.receipt(second, trontest.TransferLog(usdtBytes, senderBytes, raw, sun(4_000_000)))
	h.node.SetAddressTransferPages(addr, []tron.TRC20Transfer{
		transferTo(first, addr, h.base-2*time.Hour.Milliseconds()),
		transferTo(second, addr, h.base-time.Hour.Milliseconds()),
	})

	h.scan()

	h.assertFunds(uid, "5", 2)
	if got, _ := h.cursor(addr); got != h.base-time.Hour.Milliseconds()+1 {
		t.Fatalf("cursor = %d, want %d", got, h.base-time.Hour.Milliseconds()+1)
	}
	mins := h.node.ListMinTimestamps()
	if mins[len(mins)-1] != stopped-scanOverlap.Milliseconds() {
		t.Fatalf("catch-up query start = %d, want %d", mins[len(mins)-1], stopped-scanOverlap.Milliseconds())
	}
}

// TestAddressScanSkipsTamperedRows 地址或派生索引被竄改的地址列不查詢、不入帳，未被竄改的地址照常入帳。
func TestAddressScanSkipsTamperedRows(t *testing.T) {
	h := newAddressScanHarness(t)
	uidA, addrA, _ := h.newDepositor()
	uidB, addrB, rawB := h.newDepositor()
	uidC, addrC, rawC := h.newDepositor()

	account, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	foreignRaw, err := account.Address(tron.ExternalBranch, 999)
	if err != nil {
		t.Fatal(err)
	}
	foreign, _ := tron.BytesToTronBase58(foreignRaw)
	h.exec(`UPDATE crypto_deposit_addresses SET address = $2 WHERE address = $1`, addrA, foreign)
	h.exec(`UPDATE crypto_deposit_addresses SET derivation_index = 777 WHERE address = $1`, addrB)

	for _, target := range []struct {
		addr string
		raw  []byte
	}{{foreign, foreignRaw}, {addrB, rawB}, {addrC, rawC}} {
		txID := h.txID("tamper-" + target.addr)
		h.receipt(txID, trontest.TransferLog(usdtBytes, senderBytes, target.raw, sun(3_000_000)))
		h.node.SetAddressTransferPages(target.addr, []tron.TRC20Transfer{transferTo(txID, target.addr, h.base+1000)})
	}

	h.scan()

	h.assertFunds(uidA, "0", 0)
	h.assertFunds(uidB, "0", 0)
	h.assertFunds(uidC, "3", 1)
	for _, listedAddr := range h.node.ListedAddresses() {
		if listedAddr == foreign || listedAddr == addrB {
			t.Fatalf("tampered address %s was queried", listedAddr)
		}
	}
	if _, set := h.cursor(foreign); set {
		t.Fatal("tampered row cursor must not move")
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses WHERE last_scanned_at IS NULL`); n != 0 {
		t.Fatalf("%d rows never marked scanned; tampered rows must still rotate", n)
	}
}

// TestAddressScanRotatesBatches 地址數超過每輪上限時，依最後掃描時間輪替，數輪內每個地址都被掃到。
func TestAddressScanRotatesBatches(t *testing.T) {
	h := newAddressScanHarness(t)
	want := map[string]bool{}
	for i := 0; i < 5; i++ {
		_, addr, _ := h.newDepositor()
		want[addr] = true
	}
	h.runner.addressBatch = 2

	h.scan()
	if n := len(h.node.ListedAddresses()); n != 2 {
		t.Fatalf("addresses scanned in first round = %d, want 2", n)
	}
	h.scan()
	h.scan()

	seen := map[string]bool{}
	for _, a := range h.node.ListedAddresses() {
		seen[a] = true
	}
	for addr := range want {
		if !seen[addr] {
			t.Fatalf("address %s not scanned within 3 rounds (seen %v)", addr, seen)
		}
	}
}

// TestHotWalletMemoScanWithDedicatedAddresses 專屬地址啟用時熱錢包 memo 充值仍入帳；
// 由熱錢包或已配發地址轉入熱錢包者不入帳、不記錄為無法入帳。
func TestHotWalletMemoScanWithDedicatedAddresses(t *testing.T) {
	h := newAddressScanHarness(t)
	depositor, _, allocatedRaw := h.newDepositor()
	memoUser := h.newUser()
	memoTx := h.txID("memo")
	selfTx := h.txID("from-hot-wallet")
	sweepTx := h.txID("from-allocated")
	h.receipt(memoTx, trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(6_000_000)))
	h.receipt(selfTx, trontest.TransferLog(usdtBytes, platformBytes, platformBytes, sun(6_000_000)))
	h.receipt(sweepTx, trontest.TransferLog(usdtBytes, allocatedRaw, platformBytes, sun(6_000_000)))
	for _, txID := range []string{memoTx, selfTx, sweepTx} {
		h.node.SetTx(txID, trontest.JSON(trontest.TxJSON(txID, depositMemo(memoUser))))
	}
	h.node.SetAddressTransferPages(platformAddr, []tron.TRC20Transfer{
		listed(memoTx, h.base+1000, "0"), listed(selfTx, h.base+2000, "0"), listed(sweepTx, h.base+3000, "0"),
	})
	if err := h.runner.depositRepo.SaveScanCursor(context.Background(), hotWalletCursorName, h.base); err != nil {
		t.Fatal(err)
	}

	h.runner.scanHotWallet(context.Background(), h.client)

	h.assertFunds(memoUser, "6", 1)
	h.assertFunds(depositor, "0", 0)
	if h.depositRows(selfTx) != 0 || h.depositRows(sweepTx) != 0 {
		t.Fatal("platform-originated transfer credited")
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_anomalies`); n != 0 {
		t.Fatalf("anomalies = %d, want 0", n)
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposits WHERE tx_hash = $1 AND deposit_address = ''`, memoTx); n != 1 {
		t.Fatalf("memo deposit rows with empty deposit address = %d", n)
	}
	cursor, _, err := h.runner.depositRepo.GetScanCursor(context.Background(), hotWalletCursorName)
	if err != nil || cursor != h.base+3001 {
		t.Fatalf("hot wallet cursor = %d, %v; want %d", cursor, err, h.base+3001)
	}
}

// TestHotWalletRescanOfLegacyRowAfterMigration 023 套用前已 confirmed 的熱錢包充值，套用後由 memo 掃描
// （無任何游標，回看 24 小時）重掃同一交易時不新增記錄、不重複入帳。
func TestHotWalletRescanOfLegacyRowAfterMigration(t *testing.T) {
	txTime := time.Now().Add(-time.Hour)
	var uid int64
	var legacyTx string
	conn := newScratchConn(t, "023_crypto_deposit_scan.sql", func(ctx context.Context, c *pgx.Conn) {
		if err := c.QueryRow(ctx, `INSERT INTO app_users (username, password_hash) VALUES ('legacy-depositor', 'x') RETURNING id`).Scan(&uid); err != nil {
			t.Fatal(err)
		}
		legacyTx = trontest.TxID(fmt.Sprintf("legacy/%d", txTime.UnixNano()))
		var walletID int64
		if err := c.QueryRow(ctx, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
			VALUES ($1, 'USDT', 5, 0) RETURNING id`, uid).Scan(&walletID); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Exec(ctx, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
			VALUES ($1, 'crypto_deposit', 5, 5, '')`, walletID); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Exec(ctx, `INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, memo, status, confirmed_at)
			VALUES ($1, 'USDT', 5, $2, $3, $4, 'confirmed', $5)`, uid, legacyTx, senderAddr, depositMemo(uid), txTime); err != nil {
			t.Fatal(err)
		}
	})
	h := newAddressScanHarnessOn(t, conn)
	now := time.Now()
	h.runner.now = func() time.Time { return now }
	h.receipt(legacyTx, trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(5_000_000)))
	h.node.SetTx(legacyTx, trontest.JSON(trontest.TxJSON(legacyTx, depositMemo(uid))))
	h.node.SetAddressTransferPages(platformAddr, []tron.TRC20Transfer{listed(legacyTx, txTime.UnixMilli(), "5000000")})

	h.runner.scanHotWallet(context.Background(), h.client)
	h.runner.scanHotWallet(context.Background(), h.client)

	if rows := h.depositRows(legacyTx); rows != 1 {
		t.Fatalf("rows = %d, want the legacy 1", rows)
	}
	h.assertFunds(uid, "5", 1)
	mins := h.node.ListMinTimestamps()
	wantStart := now.Add(-hotWalletInitialLookback).UnixMilli() - scanOverlap.Milliseconds()
	if len(mins) == 0 || mins[0] != wantStart {
		t.Fatalf("first query start = %v, want %d (24h lookback)", mins, wantStart)
	}
	var orderNo string
	if err := h.conn.QueryRowCtx(context.Background(), &orderNo,
		`SELECT order_no FROM crypto_deposits WHERE tx_hash = $1 AND deposit_address = ''`, legacyTx); err != nil || !depositOrderNoPattern.MatchString(orderNo) {
		t.Fatalf("legacy row order_no = %q, %v", orderNo, err)
	}
}

// TestDepositInfoDedicatedAddress 地址配發啟用時回傳專屬地址（memo 為空、不需 memo，重複查詢相同地址）；
// 未通過實名回 ErrVerificationRequired 且不配發；配發未啟用時回傳熱錢包地址與 memo。
func TestDepositInfoDedicatedAddress(t *testing.T) {
	h := newAddressScanHarness(t)
	h.cfg.Tron.HotWalletPrivateKey = "placeholder-enables-tron"
	verified := h.newUser()
	unverified := h.newUser()
	kyc := fakeKYC{verified: map[int64]bool{verified: true}}
	svc := New(h.cfg, cryptodepositrepo.New(h.conn), h.allocator, kyc)

	info, err := svc.GetDepositInfo(context.Background(), verified)
	if err != nil {
		t.Fatal(err)
	}
	want, err := h.allocator.GetOrCreate(context.Background(), verified)
	if err != nil {
		t.Fatal(err)
	}
	if info.Address != want || info.Memo != "" || info.MemoRequired || info.Address == platformAddr {
		t.Fatalf("enabled info = %+v, want dedicated %s", info, want)
	}
	again, err := svc.GetDepositInfo(context.Background(), verified)
	if err != nil || again.Address != info.Address {
		t.Fatalf("repeat = %+v, %v", again, err)
	}

	if _, err := svc.GetDepositInfo(context.Background(), unverified); !errors.Is(err, errKYCRequired) {
		t.Fatalf("unverified err = %v", err)
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses WHERE user_id = $1`, unverified); n != 0 {
		t.Fatalf("address allocated for unverified user: %d", n)
	}

	disabled, err := NewDepositAddressAllocator(&config.Config{Tron: depositTronConf("")}, cryptodepositaddressrepo.New(h.conn))
	if err != nil {
		t.Fatal(err)
	}
	memoInfo, err := New(h.cfg, cryptodepositrepo.New(h.conn), disabled, kyc).GetDepositInfo(context.Background(), unverified)
	if err != nil {
		t.Fatal(err)
	}
	if memoInfo.Address != platformAddr || memoInfo.Memo != depositMemo(unverified) || !memoInfo.MemoRequired {
		t.Fatalf("disabled info = %+v", memoInfo)
	}
}
