// 019_order_paid_amount.sql 在含既有訂單資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

const migration019 = "019_order_paid_amount.sql"

// seed019Orders 建立一張掛單與各狀態、各付款管道的訂單（每筆 4 USDT、120 元），回傳訂單編號對應的 ID。
func seed019Orders(t *testing.T, conn *pgx.Conn) map[string]int64 {
	t.Helper()
	ctx := context.Background()
	seller := insertUser(t, conn, "mig019_seller")
	buyer := insertUser(t, conn, "mig019_buyer")
	var pmID, listingID int64
	if err := conn.QueryRow(ctx, `INSERT INTO payment_methods (user_id, bank_name, account_name, account_number)
		VALUES ($1, 'b', 'a', '000') RETURNING id`, seller).Scan(&pmID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO listings (user_id, type, total_amount, remaining_amount, price, min_order_fiat, max_order_fiat)
		VALUES ($1, 'sell', 100, 60, 30, 1, 100000) RETURNING id`, seller).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, o := range []struct{ no, channel, status string }{
		{"M_MATCHED", "manual", "matched"},
		{"M_PAID", "manual", "paid"},
		{"M_DONE", "manual", "completed"},
		{"M_CANCEL", "manual", "cancelled"},
		{"E_MATCHED", "ecpay", "matched"},
		{"E_PAID", "ecpay", "paid"},
		{"E_DONE", "ecpay", "completed"},
		{"E_TIMEOUT", "ecpay", "timeout"},
	} {
		var id int64
		if err := conn.QueryRow(ctx, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price,
			fiat_amount, total_amount, payment_method_id, status, payment_channel, payment_deadline)
			VALUES ($1, $2, 'sell', $3, $4, 4, 30, 120, 120, $5, $6, $7, NOW()) RETURNING id`,
			o.no, listingID, seller, buyer, pmID, o.status, o.channel).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[o.no] = id
	}
	// 已確認付款的付款嘗試（舊規則下實付與應付相同）；逾時訂單的付款嘗試未確認；另有一筆作廢的嘗試。
	n := 0
	payment := func(orderNo, status string, paid bool) {
		n++
		gateway, paidAt := "NULL", "NULL"
		if paid {
			gateway, paidAt = fmt.Sprintf("'G%d'", n), "NOW()"
		}
		mustExec(t, conn, fmt.Sprintf(`INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status, gateway_trade_no, paid_at)
			VALUES ($1, 'atm', 'O%d', 120, $2, %s, %s)`, n, gateway, paidAt), ids[orderNo], status)
	}
	payment("E_MATCHED", "pending", false)
	payment("E_PAID", "void", false)
	payment("E_PAID", "paid", true)
	payment("E_DONE", "paid", true)
	payment("E_TIMEOUT", "void", false)
	return ids
}

// TestMigration019Backfill 既有資料回填：completed 訂單的放行數量為 crypto_amount；
// ecpay 已付款與已完成訂單的實付金額為已確認付款的金額；其餘為 NULL。約束拒絕不合法的金額。
func TestMigration019Backfill(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration019)
	ctx := context.Background()
	ids := seed019Orders(t, conn)

	applyFile(t, conn, migration019)

	want := map[string]struct{ paid, released string }{
		"M_MATCHED": {"", ""},
		"M_PAID":    {"", ""},
		"M_DONE":    {"", "4"},
		"M_CANCEL":  {"", ""},
		"E_MATCHED": {"", ""},
		"E_PAID":    {"120", ""},
		"E_DONE":    {"120", "4"},
		"E_TIMEOUT": {"", ""},
	}
	for no, w := range want {
		var paid, released *string
		if err := conn.QueryRow(ctx, `SELECT paid_amount::text, released_amount::text FROM orders WHERE id = $1`, ids[no]).
			Scan(&paid, &released); err != nil {
			t.Fatal(err)
		}
		if !sameAmount(paid, w.paid) || !sameAmount(released, w.released) {
			t.Fatalf("%s: paid=%v released=%v, want %q %q", no, deref(paid), deref(released), w.paid, w.released)
		}
	}

	for label, sql := range map[string]string{
		"zero paid":         `UPDATE orders SET paid_amount = 0 WHERE id = $1`,
		"negative paid":     `UPDATE orders SET paid_amount = -1 WHERE id = $1`,
		"zero released":     `UPDATE orders SET released_amount = 0 WHERE id = $1`,
		"released > crypto": `UPDATE orders SET released_amount = 4.000000000000000001 WHERE id = $1`,
	} {
		_, err := conn.Exec(ctx, sql, ids["E_PAID"])
		if err == nil || !strings.Contains(err.Error(), "check") {
			t.Fatalf("%s: expected check violation, got %v", label, err)
		}
	}
	// 舊版程式在套用後放行（不寫 released_amount）仍可成立。
	mustExec(t, conn, `UPDATE orders SET status = 'completed' WHERE id = $1`, ids["M_PAID"])
	mustExec(t, conn, `UPDATE orders SET released_amount = 3.5 WHERE id = $1`, ids["E_PAID"])
}

// TestMigration019AbortsOnMultipleConfirmedPayments 同一訂單有兩筆已確認付款時整檔中止，欄位不建立。
func TestMigration019AbortsOnMultipleConfirmedPayments(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration019)
	ctx := context.Background()
	ids := seed019Orders(t, conn)
	mustExec(t, conn, `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status, gateway_trade_no, paid_at)
		VALUES ($1, 'credit', 'O99', 120, 'paid', 'G99', NOW())`, ids["E_PAID"])

	if err := execFile(conn, migration019); err == nil || !strings.Contains(err.Error(), "more than one confirmed payment") {
		t.Fatalf("expected abort, got %v", err)
	}
	var columns int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_name = 'orders' AND column_name IN ('paid_amount', 'released_amount')`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 0 {
		t.Fatalf("aborted migration left %d columns", columns)
	}
}

func sameAmount(got *string, want string) bool {
	if want == "" || got == nil {
		return want == "" && got == nil
	}
	return decimal.RequireFromString(*got).Equal(decimal.RequireFromString(want))
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
