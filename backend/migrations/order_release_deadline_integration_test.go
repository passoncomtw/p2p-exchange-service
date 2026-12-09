// 020_order_release_deadline.sql 在含既有訂單資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"testing"
)

const migration020 = "020_order_release_deadline.sql"

// TestMigration020Backfill 只有 paid 且有付款時間的訂單回填放行期限 = paid_at + 目前的放行逾時分鐘數；
// 其餘訂單為 NULL；催辦時間全為 NULL；催辦紀錄表可寫入並參照訂單與後台帳號。
func TestMigration020Backfill(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration020)
	ctx := context.Background()
	ids := seed019Orders(t, conn)
	mustExec(t, conn, `UPDATE system_settings SET release_timeout_minutes = 20 WHERE id = 1`)
	mustExec(t, conn, `UPDATE orders SET paid_at = NOW() - INTERVAL '30 minutes' WHERE id IN ($1, $2, $3)`,
		ids["M_PAID"], ids["E_PAID"], ids["E_DONE"])
	var paidWithoutTime int64
	if err := conn.QueryRow(ctx, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price,
		fiat_amount, total_amount, payment_method_id, status, payment_channel, payment_deadline)
		SELECT 'M_PAID_NO_TIME', listing_id, listing_type, seller_id, buyer_id, crypto_amount, price, fiat_amount, total_amount,
		       payment_method_id, 'paid', 'manual', NOW() FROM orders WHERE id = $1 RETURNING id`, ids["M_PAID"]).Scan(&paidWithoutTime); err != nil {
		t.Fatal(err)
	}

	applyFile(t, conn, migration020)

	for no, id := range ids {
		var backfilled, isNull, remindedNull bool
		if err := conn.QueryRow(ctx, `SELECT COALESCE(release_deadline = paid_at + INTERVAL '20 minutes', FALSE),
			release_deadline IS NULL, reminded_at IS NULL FROM orders WHERE id = $1`, id).Scan(&backfilled, &isNull, &remindedNull); err != nil {
			t.Fatal(err)
		}
		wantBackfill := no == "M_PAID" || no == "E_PAID"
		if wantBackfill != !isNull || (wantBackfill && !backfilled) || !remindedNull {
			t.Fatalf("%s: backfilled=%v null=%v reminded_null=%v", no, backfilled, isNull, remindedNull)
		}
	}
	var deadlineNull bool
	if err := conn.QueryRow(ctx, `SELECT release_deadline IS NULL FROM orders WHERE id = $1`, paidWithoutTime).Scan(&deadlineNull); err != nil || !deadlineNull {
		t.Fatalf("paid order without paid_at must stay NULL: %v", err)
	}

	var adminID int64
	if err := conn.QueryRow(ctx, `SELECT MIN(id) FROM backend_users`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, `INSERT INTO order_reminders (order_id, admin_id) VALUES ($1, $2)`, ids["E_PAID"], adminID)
	if _, err := conn.Exec(ctx, `INSERT INTO order_reminders (order_id, admin_id) VALUES ($1, $2)`, ids["E_PAID"], adminID+100000); err == nil {
		t.Fatal("reminder must reference an existing backend user")
	}
	// 舊版程式在套用後轉為 paid（不寫 release_deadline）仍可成立。
	mustExec(t, conn, `UPDATE orders SET status = 'paid', paid_at = NOW() WHERE id = $1`, ids["M_MATCHED"])
}
