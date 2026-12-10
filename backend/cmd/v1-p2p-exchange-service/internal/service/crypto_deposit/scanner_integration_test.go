// 熱錢包 memo 充值掃描的整合測試：真實 repository 接 PostgreSQL、游標存於 DB，鏈上節點為 trontest 假節點。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL、TEST_REDIS_ADDR 指向拋棄式 Redis；
// 任一未設定時略過。每個情境建立自己的使用者、交易雜湊、游標名稱與 Redis key，斷言只針對該情境的資料。
package cryptodeposit_service

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

var (
	platformBytes, platformAddr = trontest.Address(0x22)
	usdtBytes, usdtAddr         = trontest.Address(0xc0)
	otherContractBytes, _       = trontest.Address(0xc1)
	senderBytes, senderAddr     = trontest.Address(0x11)
	strangerBytes, _            = trontest.Address(0x33)
	scanSeq                     atomic.Int64
)

// t0 測試用的區塊時間基準（毫秒）；清單查詢起點為游標往前回看 scanOverlap。
const t0 = int64(1_700_000_000_000)

type scanHarness struct {
	t      *testing.T
	conn   sqlx.SqlConn
	redis  *rdb.Client
	node   *trontest.Node
	client *tron.Client
	runner *TronScannerRunner
	nonce  string
}

func newScanHarness(t *testing.T) *scanHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("TEST_DATABASE_DSN or TEST_REDIS_ADDR not set; skipping tron scanner integration test")
	}
	conn := postgresql.NewConn(dsn)
	redisClient := rdb.NewFromConfig(rdb.Config{Addr: redisAddr})
	node := trontest.NewNode()
	cfg := &config.Config{Tron: config.TronConf{
		HotWalletAddress:    platformAddr,
		HotWalletPrivateKey: "unused",
		USDTContractAddress: usdtAddr,
	}}
	runner := NewTronScannerRunner(conn, redisClient, cryptodepositrepo.New(conn), cryptodepositaddressrepo.New(conn),
		walletrepo.New(conn, nil), userrepo.New(conn), nil, cfg, nil)
	nonce := fmt.Sprintf("%d-%d", time.Now().UnixNano(), scanSeq.Add(1))
	runner.hotWalletCursor = "test:hot:" + nonce
	runner.legacyCursorKey = "tron:scanner:test:" + nonce
	runner.lockKey = "lock:tron-scanner:test:" + nonce
	t.Cleanup(func() {
		node.Close()
		_ = redisClient.Del(context.Background(), runner.legacyCursorKey)
		_ = redisClient.Del(context.Background(), runner.lockKey)
		_, _ = conn.ExecCtx(context.Background(), `DELETE FROM crypto_deposit_scan_cursors WHERE name = $1`, runner.hotWalletCursor)
	})
	return &scanHarness{t: t, conn: conn, redis: redisClient, node: node,
		client: tron.NewClient(node.URL, ""), runner: runner, nonce: nonce}
}

func (h *scanHarness) newUser() int64 {
	h.t.Helper()
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		"scan_"+h.nonce+"_"+strconv.FormatInt(scanSeq.Add(1), 10)); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *scanHarness) txID(label string) string {
	return trontest.TxID(h.nonce + "/" + label)
}

func (h *scanHarness) setCursor(ts int64) {
	h.t.Helper()
	if err := h.runner.depositRepo.SaveScanCursor(context.Background(), h.runner.hotWalletCursor, ts); err != nil {
		h.t.Fatal(err)
	}
}

func (h *scanHarness) cursor() int64 {
	h.t.Helper()
	ts, found, err := h.runner.depositRepo.GetScanCursor(context.Background(), h.runner.hotWalletCursor)
	if err != nil || !found {
		h.t.Fatalf("cursor missing: found=%v err=%v", found, err)
	}
	return ts
}

func (h *scanHarness) scan() { h.runner.scanHotWallet(context.Background(), h.client) }

// anomalies 回傳 txID 的無法入帳紀錄原因。
func (h *scanHarness) anomalies(txID string) []string {
	h.t.Helper()
	var reasons []string
	if err := h.conn.QueryRowsCtx(context.Background(), &reasons,
		`SELECT reason FROM crypto_deposit_anomalies WHERE tx_hash = $1 ORDER BY reason`, txID); err != nil {
		h.t.Fatal(err)
	}
	return reasons
}

// solid 讓假節點對 txID 回應已固化的成功收據與帶 memo 的交易本體。
func (h *scanHarness) solid(txID, memo string, logs ...tron.EventLog) {
	h.node.SetTxInfo(txID, trontest.JSON(trontest.SuccessInfoJSON(txID, logs...)))
	h.node.SetTx(txID, trontest.JSON(trontest.TxJSON(txID, memo)))
}

func listed(txID string, ts int64, value string) tron.TRC20Transfer {
	return tron.TRC20Transfer{TransactionID: txID, From: senderAddr, To: platformAddr, Type: "Transfer", Value: value, BlockTimestamp: ts}
}

func sun(v int64) *big.Int { return big.NewInt(v) }

type depositState struct {
	rows    int
	amount  decimal.Decimal
	userID  int64
	status  string
	from    string
	balance decimal.Decimal
	ledgers int
	ledger  decimal.Decimal
}

// state 讀取 txID 的充值記錄，以及 uid 的 USDT 可用餘額與 crypto_deposit 帳本。
func (h *scanHarness) state(txID string, uid int64) depositState {
	h.t.Helper()
	ctx := context.Background()
	var s depositState
	var rows []struct {
		Amount string `db:"amount"`
		UserID int64  `db:"user_id"`
		Status string `db:"status"`
		From   string `db:"from_address"`
	}
	if err := h.conn.QueryRowsCtx(ctx, &rows,
		`SELECT amount::text AS amount, user_id, status, from_address FROM crypto_deposits
		 WHERE tx_hash = $1 AND deposit_address = ''`, txID); err != nil {
		h.t.Fatal(err)
	}
	s.rows = len(rows)
	if len(rows) == 1 {
		s.amount = decimal.RequireFromString(rows[0].Amount)
		s.userID, s.status, s.from = rows[0].UserID, rows[0].Status, rows[0].From
	}
	var balance string
	if err := h.conn.QueryRowCtx(ctx, &balance,
		`SELECT COALESCE((SELECT available_balance::text FROM wallets WHERE user_id = $1 AND currency = 'USDT'), '0')`, uid); err != nil {
		h.t.Fatal(err)
	}
	s.balance = decimal.RequireFromString(balance)
	var ledger struct {
		Count int64  `db:"count"`
		Sum   string `db:"sum"`
	}
	if err := h.conn.QueryRowCtx(ctx, &ledger,
		`SELECT COUNT(*) AS count, COALESCE(SUM(l.amount), 0)::text AS sum FROM wallet_ledgers l
		 JOIN wallets w ON w.id = l.wallet_id WHERE w.user_id = $1 AND l.type = 'crypto_deposit'`, uid); err != nil {
		h.t.Fatal(err)
	}
	s.ledgers = int(ledger.Count)
	s.ledger = decimal.RequireFromString(ledger.Sum)
	return s
}

func (h *scanHarness) assertCredited(txID string, uid int64, amount string) {
	h.t.Helper()
	want := decimal.RequireFromString(amount)
	s := h.state(txID, uid)
	if s.rows != 1 || !s.amount.Equal(want) || s.userID != uid || s.status != statusConfirmed {
		h.t.Fatalf("deposit %s: rows=%d amount=%s user=%d status=%s, want 1 row %s for user %d",
			txID, s.rows, s.amount, s.userID, s.status, want, uid)
	}
	if s.ledgers != 1 || !s.ledger.Equal(want) || !s.balance.Equal(want) {
		h.t.Fatalf("user %d: ledgers=%d ledger=%s balance=%s, want 1 ledger and balance %s", uid, s.ledgers, s.ledger, s.balance, want)
	}
}

// assertNoDepositRow 驗證 txID 沒有建立充值記錄（使用者的帳本與餘額由 assertCredited 一併核對）。
func (h *scanHarness) assertNoDepositRow(txID string, uid int64) {
	h.t.Helper()
	if s := h.state(txID, uid); s.rows != 0 {
		h.t.Fatalf("deposit %s: rows=%d, want none", txID, s.rows)
	}
}

// TestScanCreditsOnlyVerifiedReceipts Approval、錯誤合約、錯誤收款方、REVERT 不入帳且視為已處理；
// 無 memo 與查無使用者寫入無法入帳紀錄後視為已處理；合法轉帳入帳一次，重複掃描不重複入帳。
func TestScanCreditsOnlyVerifiedReceipts(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	memo := depositMemo(uid)
	amount := sun(5_000_000)

	cases := []struct {
		label   string
		anomaly string
		setup   func(txID string)
	}{
		{"approval", "", func(txID string) {
			h.solid(txID, memo, trontest.ApprovalLog(usdtBytes, senderBytes, platformBytes, amount))
		}},
		{"wrong-contract", "", func(txID string) {
			h.solid(txID, memo, trontest.TransferLog(otherContractBytes, senderBytes, platformBytes, amount))
		}},
		{"wrong-recipient", "", func(txID string) {
			h.solid(txID, memo, trontest.TransferLog(usdtBytes, senderBytes, strangerBytes, amount))
		}},
		{"revert", "", func(txID string) {
			h.node.SetTxInfo(txID, trontest.JSON(trontest.FailedInfoJSON(txID, "REVERT")))
			h.node.SetTx(txID, trontest.JSON(trontest.TxJSON(txID, memo)))
		}},
		{"no-memo", anomalyInvalidMemo, func(txID string) {
			h.solid(txID, "", trontest.TransferLog(usdtBytes, senderBytes, platformBytes, amount))
		}},
		{"unknown-user", anomalyUnknownUser, func(txID string) {
			h.solid(txID, depositMemo(0x7fffffff), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, amount))
		}},
	}

	h.setCursor(t0 + 1000)
	var list []tron.TRC20Transfer
	for i, c := range cases {
		txID := h.txID(c.label)
		c.setup(txID)
		list = append(list, listed(txID, t0+int64(2000+i), "5000000"))
	}
	valid := h.txID("valid")
	h.solid(valid, memo, trontest.TransferLog(usdtBytes, senderBytes, platformBytes, amount))
	list = append(list, listed(valid, t0+1500, "5000000"))
	h.node.SetTransferPages(list)

	h.scan()

	for _, c := range cases {
		txID := h.txID(c.label)
		h.assertNoDepositRow(txID, uid)
		got := h.anomalies(txID)
		if c.anomaly == "" && len(got) != 0 || c.anomaly != "" && (len(got) != 1 || got[0] != c.anomaly) {
			t.Fatalf("%s: anomalies = %v, want %q", c.label, got, c.anomaly)
		}
	}
	// 帳本恰一筆、餘額 5：只有合法那筆入帳。
	h.assertCredited(valid, uid, "5")
	if s := h.state(valid, uid); s.from != senderAddr {
		t.Fatalf("from_address = %q, want %q", s.from, senderAddr)
	}
	if got := h.cursor(); got != t0+2000+int64(len(cases)) {
		t.Fatalf("cursor = %d, want %d", got, t0+2000+int64(len(cases)))
	}

	h.setCursor(t0 + 1000)
	h.scan()
	h.assertCredited(valid, uid, "5")
	if got := h.anomalies(h.txID("no-memo")); len(got) != 1 {
		t.Fatalf("anomaly recorded %d times after rescan, want 1", len(got))
	}
}

// TestScanRetriesUntilSolidified 收據為空物件、404、429，或交易本體查詢失敗時不入帳且游標不越過該筆；
// 恢復後只入帳一次；清單查詢起點為游標往前回看重疊區間。
func TestScanRetriesUntilSolidified(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	memo := depositMemo(uid)
	pending := h.txID("pending")
	later := h.txID("later")

	h.setCursor(t0 + 1000)
	h.node.SetTransferPages([]tron.TRC20Transfer{listed(pending, t0+2000, "1000000"), listed(later, t0+3000, "2000000")})
	h.solid(later, memo, trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(2_000_000)))
	h.node.SetTx(pending, trontest.JSON(trontest.TxJSON(pending, memo)))

	failures := []struct {
		name  string
		apply func()
	}{
		{"收據 {}", func() { h.node.SetTxInfo(pending, trontest.JSON(`{}`)) }},
		{"收據 404", func() { h.node.SetTxInfo(pending, trontest.Status(http.StatusNotFound)) }},
		{"收據 429", func() { h.node.SetTxInfo(pending, trontest.Status(http.StatusTooManyRequests)) }},
		{"交易本體 500", func() {
			h.node.SetTxInfo(pending, trontest.JSON(trontest.SuccessInfoJSON(pending,
				trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(1_000_000)))))
			h.node.SetTx(pending, trontest.Status(http.StatusInternalServerError))
		}},
	}
	for _, f := range failures {
		f.apply()
		h.scan()
		if s := h.state(pending, uid); s.rows != 0 {
			t.Fatalf("%s: pending tx credited", f.name)
		}
		if got := h.cursor(); got != t0+2000 {
			t.Fatalf("%s: cursor = %d, want %d (not past the unprocessed tx)", f.name, got, t0+2000)
		}
		if n := len(h.anomalies(pending)); n != 0 {
			t.Fatalf("%s: transient failure recorded as anomaly", f.name)
		}
	}
	// 後面已入帳的那筆不會因重掃而重複入帳。
	if s := h.state(later, uid); s.rows != 1 || s.ledgers != 1 || !s.balance.Equal(decimal.RequireFromString("2")) {
		t.Fatalf("later tx: rows=%d ledgers=%d balance=%s", s.rows, s.ledgers, s.balance)
	}

	h.solid(pending, memo, trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(1_000_000)))
	h.scan()
	h.scan()

	if got := h.cursor(); got != t0+3001 {
		t.Fatalf("cursor after recovery = %d, want %d", got, t0+3001)
	}
	s := h.state(pending, uid)
	if s.rows != 1 || !s.amount.Equal(decimal.RequireFromString("1")) || s.ledgers != 2 || !s.balance.Equal(decimal.RequireFromString("3")) {
		t.Fatalf("after recovery: rows=%d amount=%s ledgers=%d balance=%s", s.rows, s.amount, s.ledgers, s.balance)
	}
	overlap := scanOverlap.Milliseconds()
	mins := h.node.ListMinTimestamps()
	if mins[0] != t0+1000-overlap || mins[len(mins)-1] != t0+3001-overlap {
		t.Fatalf("list min_timestamp sequence = %v", mins)
	}
}

// TestScanListErrorKeepsCursor 清單查詢失敗（429）時不處理任何一筆、游標不變。
func TestScanListErrorKeepsCursor(t *testing.T) {
	h := newScanHarness(t)
	h.setCursor(t0 + 1000)
	h.node.SetListReply(&trontest.Reply{Status: http.StatusTooManyRequests, Body: `{}`})
	h.scan()
	if got := h.cursor(); got != t0+1000 {
		t.Fatalf("cursor = %d, want %d", got, t0+1000)
	}
}

// TestScanProcessesAllPages 三頁清單全部處理並入帳。
func TestScanProcessesAllPages(t *testing.T) {
	h := newScanHarness(t)
	h.setCursor(t0 + 1000)
	var pages [][]tron.TRC20Transfer
	var users []int64
	var txIDs []string
	for i := 0; i < 3; i++ {
		uid := h.newUser()
		txID := h.txID("page" + strconv.Itoa(i))
		h.solid(txID, depositMemo(uid), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(int64(i+1)*1_000_000)))
		pages = append(pages, []tron.TRC20Transfer{listed(txID, t0+int64(2000+i), "0")})
		users = append(users, uid)
		txIDs = append(txIDs, txID)
	}
	h.node.SetTransferPages(pages...)

	h.scan()

	for i := range txIDs {
		h.assertCredited(txIDs[i], users[i], strconv.Itoa(i+1))
	}
	if n := h.node.CallCount(trontest.PathList); n != 3 {
		t.Fatalf("list requests = %d, want 3", n)
	}
	if got := h.cursor(); got != t0+2003 {
		t.Fatalf("cursor = %d, want %d", got, t0+2003)
	}
}

// TestScanCreditsReceiptAmountNotListValue 清單 value（999 USDT）與收據 log data（12.345678 USDT）不同時，
// 充值記錄、帳本與餘額皆以 log data 為準。
func TestScanCreditsReceiptAmountNotListValue(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	txID := h.txID("amount")
	h.setCursor(t0 + 1000)
	h.node.SetTransferPages([]tron.TRC20Transfer{listed(txID, t0+2000, "999000000")})
	h.solid(txID, depositMemo(uid), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(12_345_678)))

	h.scan()

	h.assertCredited(txID, uid, "12.345678")
}

// TestScanSumsTransferLogsInOneTx 同一交易兩個符合的 Transfer 事件（1.5 與 2.25）只建一筆、金額 3.75；
// 重複掃描只入帳一次。
func TestScanSumsTransferLogsInOneTx(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	txID := h.txID("multi")
	h.setCursor(t0 + 1000)
	// TronGrid 對同一交易的兩個事件列出兩筆。
	h.node.SetTransferPages([]tron.TRC20Transfer{listed(txID, t0+2000, "1500000"), listed(txID, t0+2000, "2250000")})
	h.solid(txID, depositMemo(uid),
		trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(1_500_000)),
		trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(2_250_000)))

	h.scan()
	h.setCursor(t0 + 1000)
	h.scan()

	h.assertCredited(txID, uid, "3.75")
}

// TestScanAmountOutOfRangeRecordedAsAnomaly 金額超出可存範圍時不入帳、寫入無法入帳紀錄並推進游標。
func TestScanAmountOutOfRangeRecordedAsAnomaly(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	txID := h.txID("huge")
	huge := new(big.Int).Add(maxDepositSun, big.NewInt(1))
	h.setCursor(t0 + 1000)
	h.node.SetTransferPages([]tron.TRC20Transfer{listed(txID, t0+2000, "0")})
	h.solid(txID, depositMemo(uid), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, huge))

	h.scan()

	h.assertNoDepositRow(txID, uid)
	var amountRaw string
	if err := h.conn.QueryRowCtx(context.Background(), &amountRaw,
		`SELECT amount_raw FROM crypto_deposit_anomalies WHERE tx_hash = $1 AND reason = $2 AND to_address = $3`,
		txID, anomalyAmountOutOfRange, platformAddr); err != nil {
		t.Fatalf("anomaly row: %v", err)
	}
	if amountRaw != huge.String() {
		t.Fatalf("amount_raw = %s, want %s", amountRaw, huge)
	}
	if got := h.cursor(); got != t0+2001 {
		t.Fatalf("cursor = %d, want %d", got, t0+2001)
	}
}

// TestHotWalletCursorStartsFromLegacyRedisCursor DB 尚無熱錢包游標時沿用先前 Redis 游標的值（之後以 DB 為準）；
// 兩者皆無時回看 24 小時。
func TestHotWalletCursorStartsFromLegacyRedisCursor(t *testing.T) {
	h := newScanHarness(t)
	overlap := scanOverlap.Milliseconds()

	if err := h.redis.Set(context.Background(), h.runner.legacyCursorKey, strconv.FormatInt(t0+5000, 10), time.Hour); err != nil {
		t.Fatal(err)
	}
	h.scan()
	if got := h.cursor(); got != t0+5000 {
		t.Fatalf("cursor = %d, want legacy value %d", got, t0+5000)
	}
	if err := h.redis.Set(context.Background(), h.runner.legacyCursorKey, strconv.FormatInt(t0+9000, 10), time.Hour); err != nil {
		t.Fatal(err)
	}
	h.scan()
	mins := h.node.ListMinTimestamps()
	if len(mins) != 2 || mins[0] != t0+5000-overlap || mins[1] != t0+5000-overlap {
		t.Fatalf("list min_timestamp = %v, want both %d (DB cursor wins after first round)", mins, t0+5000-overlap)
	}

	fresh := newScanHarness(t)
	now := time.Now()
	fresh.runner.now = func() time.Time { return now }
	fresh.scan()
	want := now.Add(-hotWalletInitialLookback).UnixMilli()
	if got := fresh.cursor(); got != want {
		t.Fatalf("cursor without any prior cursor = %d, want %d (24h lookback)", got, want)
	}
}

// TestScanRoundSkippedWhileLockHeld 另一實例持有掃描鎖時本輪不查詢節點。
func TestScanRoundSkippedWhileLockHeld(t *testing.T) {
	h := newScanHarness(t)
	h.setCursor(t0)
	if _, err := h.redis.AcquireLock(context.Background(), h.runner.lockKey, time.Minute); err != nil {
		t.Fatal(err)
	}
	h.runner.runRound(context.Background(), h.client)
	if n := len(h.node.Calls()); n != 0 {
		t.Fatalf("node calls while lock held = %d, want 0", n)
	}
	_ = h.redis.Del(context.Background(), h.runner.lockKey)
	h.runner.runRound(context.Background(), h.client)
	if n := h.node.CallCount(trontest.PathList); n != 1 {
		t.Fatalf("list calls after lock released = %d, want 1", n)
	}
}

// TestConfirmPendingDepositsRevalidatesReceipt 既有 pending 記錄只有在固化收據的使用者與金額一致時才確認入帳，
// 帳本的關聯單號為該筆的充值訂單編號、交易雜湊為該筆交易。
func TestConfirmPendingDepositsRevalidatesReceipt(t *testing.T) {
	h := newScanHarness(t)
	uid := h.newUser()
	match := h.txID("pending-match")
	mismatch := h.txID("pending-mismatch")
	for _, txID := range []string{match, mismatch} {
		if _, err := h.conn.ExecCtx(context.Background(),
			`INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, memo, status)
			 VALUES ($1, 'USDT', 4, $2, $3, $4, 'pending')`, uid, txID, senderAddr, depositMemo(uid)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = h.conn.ExecCtx(context.Background(), `DELETE FROM crypto_deposits WHERE tx_hash = $1 AND status = 'pending'`, mismatch)
	})
	h.solid(match, depositMemo(uid), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(4_000_000)))
	h.solid(mismatch, depositMemo(uid), trontest.TransferLog(usdtBytes, senderBytes, platformBytes, sun(400_000_000)))

	h.runner.confirmPendingDeposits(context.Background(), h.client)
	h.runner.confirmPendingDeposits(context.Background(), h.client)

	if s := h.state(match, uid); s.status != statusConfirmed || s.ledgers != 1 || !s.balance.Equal(decimal.RequireFromString("4")) {
		t.Fatalf("match: status=%s ledgers=%d balance=%s", s.status, s.ledgers, s.balance)
	}
	if s := h.state(mismatch, uid); s.status != "pending" {
		t.Fatalf("mismatch: status=%s, want pending", s.status)
	}
	var trace struct {
		Ref string `db:"ref_order_no"`
		Tx  string `db:"tx_hash"`
		No  string `db:"order_no"`
	}
	if err := h.conn.QueryRowCtx(context.Background(), &trace,
		`SELECT l.ref_order_no, l.tx_hash, d.order_no FROM wallet_ledgers l
		 JOIN wallets w ON w.id = l.wallet_id
		 JOIN crypto_deposits d ON d.tx_hash = l.tx_hash AND d.order_no = l.ref_order_no
		 WHERE w.user_id = $1 AND l.type = 'crypto_deposit'`, uid); err != nil {
		t.Fatalf("ledger trace: %v", err)
	}
	if trace.Tx != match || trace.Ref != trace.No {
		t.Fatalf("ledger trace = %+v", trace)
	}
}
