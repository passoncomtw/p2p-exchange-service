// 充值地址配發的整合測試：真實 repository 接 PostgreSQL。
//
// 環境變數 TEST_DATABASE_DSN 指向拋棄式 PostgreSQL；未設定時略過。每個情境以該連線另建暫時資料庫並套用全部 migration，
// 結束時刪除，不動 TEST_DATABASE_DSN 指向的資料庫內容（配發序號與啟動檢查涵蓋整張表，須與其他資料隔離）。
// 擴充金鑰皆取自 BIP32 規格公布的測試向量。
package cryptodeposit_service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	"p2p-exchange/migrations"
	"p2p-exchange/pkg/database_module/postgresql"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

type addressHarness struct {
	t    *testing.T
	conn sqlx.SqlConn
	seq  int
}

// newAddressHarness 建立已套用全部 migration 的暫時資料庫。
func newAddressHarness(t *testing.T) *addressHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping deposit address integration test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("depaddr_%d", time.Now().UnixNano())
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
	for _, f := range files {
		body, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrateConn.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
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
	return &addressHarness{t: t, conn: conn}
}

func (h *addressHarness) newUser() int64 {
	h.t.Helper()
	h.seq++
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("depaddr-%d", h.seq),
	); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *addressHarness) allocator(xpub string) (*DepositAddressAllocator, error) {
	return NewDepositAddressAllocator(&config.Config{Tron: depositTronConf(xpub)}, cryptodepositaddressrepo.New(h.conn))
}

func (h *addressHarness) mustAllocator(xpub string) *DepositAddressAllocator {
	h.t.Helper()
	a, err := h.allocator(xpub)
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

func (h *addressHarness) count(query string, args ...any) int64 {
	h.t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *addressHarness) exec(query string, args ...any) {
	h.t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		h.t.Fatalf("%s: %v", query, err)
	}
}

// chainCodeVariant 與官方帳戶 xpub 公鑰相同、chain code 不同的擴充公鑰。
func chainCodeVariant(t *testing.T) string {
	t.Helper()
	k, err := tron.ParseExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	cc := k.ChainCode()
	cc[31] ^= 0x80
	s, err := trontest.ReplaceExtendedKeyFields(trontest.BIP32V1AccountXPub, nil, nil, nil, cc[:])
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestDepositAddressConcurrentSameUser 同一使用者 20 個並發請求得到同一地址，且只有一列；地址等於 xpub/0/索引。
func TestDepositAddressConcurrentSameUser(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	uid := h.newUser()

	const workers = 20
	results := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = a.GetOrCreate(context.Background(), uid)
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d: %v", i, errs[i])
		}
		if results[i] != results[0] {
			t.Fatalf("worker %d got %s, want %s", i, results[i], results[0])
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses WHERE user_id = $1`, uid); n != 1 {
		t.Fatalf("rows for user = %d, want 1", n)
	}

	var index int64
	if err := h.conn.QueryRowCtx(context.Background(), &index,
		`SELECT derivation_index FROM crypto_deposit_addresses WHERE user_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	account, _ := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	raw, err := account.Address(tron.ExternalBranch, uint32(index))
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := tron.BytesToTronBase58(raw); results[0] != want {
		t.Fatalf("address %s, want xpub/0/%d = %s", results[0], index, want)
	}

	// 再次查詢回傳相同地址，不新增列。
	again, err := a.GetOrCreate(context.Background(), uid)
	if err != nil || again != results[0] {
		t.Fatalf("repeat GetOrCreate = %s, %v", again, err)
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses`); n != 1 {
		t.Fatalf("total rows = %d, want 1", n)
	}
}

// TestDepositAddressDistinctUsers 不同使用者的地址與派生索引皆不同。
func TestDepositAddressDistinctUsers(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		addr, err := a.GetOrCreate(context.Background(), h.newUser())
		if err != nil {
			t.Fatal(err)
		}
		if seen[addr] {
			t.Fatalf("address %s allocated twice", addr)
		}
		seen[addr] = true
	}
	if n := h.count(`SELECT COUNT(DISTINCT derivation_index) FROM crypto_deposit_addresses`); n != 5 {
		t.Fatalf("distinct indexes = %d, want 5", n)
	}
	if err := RunDepositAddressStartupCheck(a); err != nil {
		t.Fatalf("startup check with matching rows: %v", err)
	}
}

// TestDepositAddressReusedIndexRejected 序號被調回已使用的值時，新使用者配發回錯誤且不新增列。
func TestDepositAddressReusedIndexRejected(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	if _, err := a.GetOrCreate(context.Background(), h.newUser()); err != nil {
		t.Fatal(err)
	}
	var used int64
	if err := h.conn.QueryRowCtx(context.Background(), &used,
		`SELECT MAX(derivation_index) FROM crypto_deposit_addresses`); err != nil {
		t.Fatal(err)
	}
	h.exec(`SELECT setval('crypto_deposit_address_index_seq', $1, false)`, used)

	uid := h.newUser()
	if addr, err := a.GetOrCreate(context.Background(), uid); err == nil {
		t.Fatalf("reused index allocated %s", addr)
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses WHERE user_id = $1`, uid); n != 0 {
		t.Fatalf("rows for user = %d, want 0", n)
	}
}

// TestDepositAddressStartupRejectsDifferentXPub 已配發後換成其他 xpub（含公鑰相同、chain code 不同）時，啟動檢查失敗。
func TestDepositAddressStartupRejectsDifferentXPub(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	uid := h.newUser()
	if _, err := a.GetOrCreate(context.Background(), uid); err != nil {
		t.Fatal(err)
	}

	variant := chainCodeVariant(t)
	other := h.mustAllocator(variant)
	err := RunDepositAddressStartupCheck(other)
	if !errors.Is(err, ErrDepositAddressMismatch) {
		t.Fatalf("startup check with other xpub: err = %v, want ErrDepositAddressMismatch", err)
	}
	assertNoInputFragment(t, err.Error(), variant)

	// 換 xpub 後既有使用者查詢不回地址。
	if addr, err := other.GetOrCreate(context.Background(), uid); !errors.Is(err, ErrDepositAddressMismatch) || addr != "" {
		t.Fatalf("GetOrCreate with other xpub = %q, %v", addr, err)
	}
}

// TestDepositAddressStartupRejectsForeignFingerprint 任一列（非最小、非最大索引）的指紋不同即啟動失敗。
func TestDepositAddressStartupRejectsForeignFingerprint(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	for i := 0; i < 3; i++ {
		if _, err := a.GetOrCreate(context.Background(), h.newUser()); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunDepositAddressStartupCheck(a); err != nil {
		t.Fatalf("baseline startup check: %v", err)
	}
	h.exec(`UPDATE crypto_deposit_addresses SET xpub_fingerprint = $1
		 WHERE derivation_index = (SELECT derivation_index FROM crypto_deposit_addresses ORDER BY derivation_index OFFSET 1 LIMIT 1)`,
		fmt.Sprintf("%064x", 1))
	if err := RunDepositAddressStartupCheck(a); !errors.Is(err, ErrDepositAddressMismatch) {
		t.Fatalf("startup check err = %v, want ErrDepositAddressMismatch", err)
	}
}

// TestDepositAddressStartupRejectsTamperedBoundaryRow 最大索引列的地址與重新派生結果不同即啟動失敗，且該使用者查詢不回地址。
func TestDepositAddressStartupRejectsTamperedBoundaryRow(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	if _, err := a.GetOrCreate(context.Background(), h.newUser()); err != nil {
		t.Fatal(err)
	}
	victim := h.newUser()
	if _, err := a.GetOrCreate(context.Background(), victim); err != nil {
		t.Fatal(err)
	}
	h.exec(`UPDATE crypto_deposit_addresses SET address = $1 WHERE user_id = $2`, platformAddr, victim)

	if err := RunDepositAddressStartupCheck(a); !errors.Is(err, ErrDepositAddressMismatch) {
		t.Fatalf("startup check err = %v, want ErrDepositAddressMismatch", err)
	}
	if addr, err := a.GetOrCreate(context.Background(), victim); !errors.Is(err, ErrDepositAddressMismatch) || addr != "" {
		t.Fatalf("GetOrCreate on tampered row = %q, %v", addr, err)
	}
}

// TestDepositAddressStartupFailsWhenQueryFails 已設定 xpub 時查表失敗即啟動失敗。
func TestDepositAddressStartupFailsWhenQueryFails(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	h.exec(`ALTER TABLE crypto_deposit_addresses RENAME TO crypto_deposit_addresses_moved`)
	if err := RunDepositAddressStartupCheck(a); err == nil {
		t.Fatal("startup check must fail when the table cannot be queried")
	}
}

// TestDepositAddressUserCannotBeDeleted 已配發地址的使用者不可被刪除（外鍵不串聯）。
func TestDepositAddressUserCannotBeDeleted(t *testing.T) {
	h := newAddressHarness(t)
	a := h.mustAllocator(trontest.BIP32V1AccountXPub)
	uid := h.newUser()
	if _, err := a.GetOrCreate(context.Background(), uid); err != nil {
		t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(context.Background(), `DELETE FROM app_users WHERE id = $1`, uid); err == nil {
		t.Fatal("deleting a user with an allocated deposit address must fail")
	}
	if n := h.count(`SELECT COUNT(*) FROM crypto_deposit_addresses WHERE user_id = $1`, uid); n != 1 {
		t.Fatalf("rows for user = %d, want 1", n)
	}
}
