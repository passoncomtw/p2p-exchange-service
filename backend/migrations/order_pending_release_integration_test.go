// 027_order_pending_release.sql 在含既有訂單的資料庫（已套用至 026）上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"testing"
)

const migration027 = "027_order_pending_release.sql"

const insertOrderWithoutPaymentMethod = `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price,
	fiat_amount, total_amount, payment_method_id, status, payment_channel, payment_deadline)
	SELECT $1, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price, fiat_amount, total_amount,
	       NULL, 'matched', 'manual', NOW() FROM orders WHERE id = $2`

// TestMigration027PaymentMethodNullableAndIndex 套用前訂單不可沒有收款方式；套用後可為 NULL、既有列不變，
// 外鍵仍有效，放行期限索引改為涵蓋 matched 與 paid，舊版程式的 paid 轉換照常成立。
func TestMigration027PaymentMethodNullableAndIndex(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration027)
	ctx := context.Background()
	ids := seed019Orders(t, conn)

	if _, err := conn.Exec(ctx, insertOrderWithoutPaymentMethod, "BEFORE_027", ids["M_MATCHED"]); err == nil {
		t.Fatal("payment_method_id must be NOT NULL before 027")
	}

	applyFile(t, conn, migration027)

	mustExec(t, conn, insertOrderWithoutPaymentMethod, "AFTER_027", ids["M_MATCHED"])
	var nullCount, existingNull int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE payment_method_id IS NULL),
		COUNT(*) FILTER (WHERE payment_method_id IS NULL AND order_no <> 'AFTER_027') FROM orders`).Scan(&nullCount, &existingNull); err != nil {
		t.Fatal(err)
	}
	if nullCount != 1 || existingNull != 0 {
		t.Fatalf("null payment methods: total=%d existing=%d", nullCount, existingNull)
	}
	if _, err := conn.Exec(ctx, `UPDATE orders SET payment_method_id = 987654321 WHERE order_no = 'AFTER_027'`); err == nil {
		t.Fatal("payment_method_id must still reference payment_methods")
	}

	var newIndex, oldIndex int
	if err := conn.QueryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE indexname = 'idx_orders_open_release_deadline' AND indexdef LIKE '%matched%' AND indexdef LIKE '%paid%'),
		COUNT(*) FILTER (WHERE indexname = 'idx_orders_paid_release_deadline')
		FROM pg_indexes WHERE tablename = 'orders'`).Scan(&newIndex, &oldIndex); err != nil {
		t.Fatal(err)
	}
	if newIndex != 1 || oldIndex != 0 {
		t.Fatalf("release deadline index: new=%d old=%d", newIndex, oldIndex)
	}

	// 舊版程式在套用後轉為 paid（寫入放行期限）仍可成立。
	mustExec(t, conn, `UPDATE orders SET status = 'paid', paid_at = NOW(), release_deadline = NOW() WHERE id = $1`, ids["M_MATCHED"])
}
