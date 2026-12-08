// 018_order_payments.sql 在含既有訂單資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"p2p-exchange/migrations"
)

const migration018 = "018_order_payments.sql"

// newScratchDatabaseBefore 建立暫時資料庫並套用 stop 之前的所有 migration。
func newScratchDatabaseBefore(t *testing.T, stop string) *pgx.Conn {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping migration integration test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("mig018_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = name
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close(ctx)
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, f := range files {
		if f >= stop {
			break
		}
		applyFile(t, conn, f)
	}
	return conn
}

// TestMigration018AppliesWithExistingOrders 既有訂單套用 018 後付款管道皆為 manual、狀態與金額不變；
// 新表的約束：同一訂單最多一筆 pending 付款嘗試、交易號唯一、異常紀錄不重複。
func TestMigration018AppliesWithExistingOrders(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration018)
	ctx := context.Background()

	seller := insertUser(t, conn, "mig018_seller")
	buyer := insertUser(t, conn, "mig018_buyer")
	var pmID, listingID int64
	if err := conn.QueryRow(ctx, `INSERT INTO payment_methods (user_id, bank_name, account_name, account_number)
		VALUES ($1, 'b', 'a', '000') RETURNING id`, seller).Scan(&pmID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO listings (user_id, type, total_amount, remaining_amount, price, min_order_fiat, max_order_fiat)
		VALUES ($1, 'sell', 100, 80, 30, 1, 100000) RETURNING id`, seller).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"matched", "paid", "completed", "cancelled", "timeout"} {
		mustExec(t, conn, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price,
			fiat_amount, total_amount, payment_method_id, status, payment_deadline)
			VALUES ($1, $2, 'sell', $3, $4, 4, 30, 120, 120, $5, $6, NOW())`,
			fmt.Sprintf("MIG018%02d", i), listingID, seller, buyer, pmID, status)
	}

	applyFile(t, conn, migration018)

	var total, manual int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE payment_channel = 'manual'
		AND crypto_amount = 4 AND total_amount = 120) FROM orders`).Scan(&total, &manual); err != nil {
		t.Fatal(err)
	}
	if total != 5 || manual != 5 {
		t.Fatalf("orders=%d manual=%d", total, manual)
	}

	var orderID int64
	if err := conn.QueryRow(ctx, `SELECT id FROM orders WHERE status = 'matched'`).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount) VALUES ($1, 'atm', 'O1', 120)`, orderID)
	for label, sql := range map[string]string{
		"second pending":     `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount) VALUES ($1, 'credit', 'O2', 120)`,
		"duplicate trade no": `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status) VALUES ($1, 'credit', 'O1', 120, 'void')`,
		"paid without trade": `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status) VALUES ($1, 'credit', 'O3', 120, 'paid')`,
		"bad channel":        `UPDATE orders SET payment_channel = 'cash' WHERE id = $1`,
	} {
		if _, err := conn.Exec(ctx, sql, orderID); err == nil {
			t.Fatalf("%s: expected constraint violation", label)
		}
	}
	mustExec(t, conn, `UPDATE order_payments SET status = 'void' WHERE merchant_trade_no = 'O1'`)
	mustExec(t, conn, `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount) VALUES ($1, 'credit', 'O2', 120)`, orderID)

	for i := 0; i < 2; i++ {
		mustExec(t, conn, `INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount)
			VALUES ($1, 'O1', 'G1', 'late_payment', 120) ON CONFLICT ON CONSTRAINT payment_anomalies_dedup DO NOTHING`, orderID)
	}
	mustExec(t, conn, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
		VALUES ('P1', 'G2', 'amount_mismatch', 99)`)
	var anomalies int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM payment_anomalies`).Scan(&anomalies); err != nil {
		t.Fatal(err)
	}
	if anomalies != 2 {
		t.Fatalf("anomalies = %d, want 2", anomalies)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
		VALUES ('P1', 'G3', 'refund', 1)`); err == nil || !strings.Contains(err.Error(), "payment_anomalies_type_check") {
		t.Fatalf("unknown anomaly type accepted: %v", err)
	}
}
