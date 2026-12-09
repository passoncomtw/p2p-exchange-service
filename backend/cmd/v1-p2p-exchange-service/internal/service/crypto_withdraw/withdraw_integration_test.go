// 鏈上 USDT 提領 runner 的整合測試：真實 repository 接 PostgreSQL，鏈上節點為 trontest 假節點。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL；未設定時略過。
// 每個情境建立自己的使用者與提領記錄，斷言只針對該情境的資料。
package cryptowithdraw_service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

type dbHarness struct {
	t      *testing.T
	conn   sqlx.SqlConn
	repo   cryptowithdrawrepo.CryptoWithdrawRepository
	node   *trontest.Node
	client *tron.Client
	runner *TronWithdrawRunner
}

func newDBHarness(t *testing.T) *dbHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping tron withdraw integration test")
	}
	conn := sqlx.NewSqlConn("pgx", dsn)
	repo := cryptowithdrawrepo.New(conn)
	node := trontest.NewNode()
	t.Cleanup(node.Close)
	runner := NewTronWithdrawRunner(conn, nil, repo, walletrepo.New(conn, nil), &config.Config{Tron: config.TronConf{
		HotWalletAddress:    hotWalletAddr,
		HotWalletPrivateKey: testPrivateKeyHex,
		USDTContractAddress: usdtAddr,
	}})
	return &dbHarness{t: t, conn: conn, repo: repo, node: node,
		client: tron.NewClientWithHTTP(node.URL, "", &http.Client{Timeout: 2 * time.Second}), runner: runner}
}

// newPendingWithdrawal 建立使用者、凍結 25 USDT 的錢包與對應的 pending 提領。
func (h *dbHarness) newPendingWithdrawal() *entity.CryptoWithdrawal {
	h.t.Helper()
	ctx := context.Background()
	var uid int64
	if err := h.conn.QueryRowCtx(ctx, &uid, `INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("cw_%d", time.Now().UnixNano())); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(ctx,
		`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', 0, 25)`, uid); err != nil {
		h.t.Fatal(err)
	}
	var w *entity.CryptoWithdrawal
	if err := h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
		var err error
		w, err = h.repo.CreateInTx(ctx, s, &entity.CryptoWithdrawal{UserID: uid, Currency: "USDT", Amount: "25", ToAddress: recipientAddr})
		return err
	}); err != nil {
		h.t.Fatal(err)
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
	Unfreezes    int64      `db:"unfreezes"`
}

func (h *dbHarness) row(w *entity.CryptoWithdrawal) withdrawRow {
	h.t.Helper()
	var r withdrawRow
	if err := h.conn.QueryRowCtx(context.Background(), &r,
		`SELECT c.status, c.tx_hash, c.tx_expiration, w.available_balance::text AS available, w.frozen_balance::text AS frozen,
		        (SELECT COUNT(*) FROM wallet_ledgers l WHERE l.wallet_id = w.id AND l.type = 'crypto_withdraw') AS deducts,
		        (SELECT COUNT(*) FROM wallet_ledgers l WHERE l.wallet_id = w.id AND l.type = 'unfreeze') AS unfreezes
		 FROM crypto_withdrawals c JOIN wallets w ON w.user_id = c.user_id AND w.currency = c.currency
		 WHERE c.id = $1`, w.ID); err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *dbHarness) settle(w *entity.CryptoWithdrawal) {
	h.t.Helper()
	list, err := h.repo.ListBroadcasting(context.Background(), 0)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, item := range list {
		if item.ID == w.ID {
			h.runner.settleBroadcasting(context.Background(), h.client, item)
			return
		}
	}
}

func assertBalances(t *testing.T, r withdrawRow, available, frozen string) {
	t.Helper()
	if !decimal.RequireFromString(r.Available).Equal(decimal.RequireFromString(available)) ||
		!decimal.RequireFromString(r.Frozen).Equal(decimal.RequireFromString(frozen)) {
		t.Fatalf("available=%s frozen=%s, want %s/%s", r.Available, r.Frozen, available, frozen)
	}
}

// TestWithdrawDBHappyPath 合法流程：tx_hash 與 tx_expiration 在廣播前寫入；固化收據成功後扣款恰一次。
func TestWithdrawDBHappyPath(t *testing.T) {
	h := newDBHarness(t)
	w := h.newPendingWithdrawal()

	h.runner.processWithdrawal(context.Background(), h.client, w)

	r := h.row(w)
	if r.Status != "broadcasting" || r.TxHash == nil || r.TxExpiration == nil || h.node.CallCount(trontest.PathBroadcast) != 1 {
		t.Fatalf("after broadcast: %+v broadcasts=%d", r, h.node.CallCount(trontest.PathBroadcast))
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
	if r.Status != "confirmed" || r.Deducts != 1 || r.Unfreezes != 0 {
		t.Fatalf("after confirm: %+v", r)
	}
	assertBalances(t, r, "0", "0")
}

// TestWithdrawDBExpiredUnfreezesOnce 過期且固化節點查無交易：轉 failed 並解凍恰一次（同一交易內）。
func TestWithdrawDBExpiredUnfreezesOnce(t *testing.T) {
	h := newDBHarness(t)
	w := h.newPendingWithdrawal()
	h.runner.processWithdrawal(context.Background(), h.client, w)
	// 模擬時間經過：expiration 改為 10 分鐘前，固化區塊時間已晚於 expiration。
	if _, err := h.conn.ExecCtx(context.Background(),
		`UPDATE crypto_withdrawals SET tx_expiration = NOW() - INTERVAL '10 minutes' WHERE id = $1`, w.ID); err != nil {
		t.Fatal(err)
	}
	h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now())))

	h.settle(w)
	h.settle(w)
	h.runner.markFailedAndUnfreeze(context.Background(), w)

	r := h.row(w)
	if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 {
		t.Fatalf("after expiry: %+v", r)
	}
	assertBalances(t, r, "25", "0")
}

// TestWithdrawDBRevertUnfreezesWithoutDeduct 固化收據 REVERT：解凍、不扣款。
func TestWithdrawDBRevertUnfreezesWithoutDeduct(t *testing.T) {
	h := newDBHarness(t)
	w := h.newPendingWithdrawal()
	h.runner.processWithdrawal(context.Background(), h.client, w)
	r := h.row(w)
	h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.FailedInfoJSON(*r.TxHash, "REVERT")))

	h.settle(w)

	r = h.row(w)
	if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 {
		t.Fatalf("after revert: %+v", r)
	}
	assertBalances(t, r, "25", "0")
}

// TestWithdrawDBBroadcastErrorKeepsFrozen 廣播失敗：維持 broadcasting，餘額仍在凍結中。
func TestWithdrawDBBroadcastErrorKeepsFrozen(t *testing.T) {
	h := newDBHarness(t)
	w := h.newPendingWithdrawal()
	h.node.SetBroadcast(func(map[string]json.RawMessage) trontest.Reply { return trontest.JSON(`{"result":false}`) })

	h.runner.processWithdrawal(context.Background(), h.client, w)
	h.settle(w)

	r := h.row(w)
	if r.Status != "broadcasting" || r.TxHash == nil || r.Unfreezes != 0 {
		t.Fatalf("after broadcast error: %+v", r)
	}
	assertBalances(t, r, "0", "25")
}
