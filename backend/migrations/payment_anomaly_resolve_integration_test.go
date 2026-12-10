// 026_payment_anomaly_resolve.sql 在含既有付款異常的資料庫（已套用至 025）上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"strings"
	"testing"
)

const migration026 = "026_payment_anomaly_resolve.sql"

// TestMigration026ExistingAnomaliesBecomePending 既有異常一律為 pending 且處理欄位皆為 NULL；
// 套用後處理狀態與處理欄位須一致（pending 三者皆 NULL；resolved 三者皆有值且說明不可空白），
// 說明超過 200 字、未知狀態與不存在的處理人皆被拒絕，去重條件不變。
func TestMigration026ExistingAnomaliesBecomePending(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration026)
	ctx := context.Background()
	for _, kind := range []string{"late_payment", "callback_missing"} {
		mustExec(t, conn, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
			VALUES ('M026', 'G026', $1, 100)`, kind)
	}

	applyFile(t, conn, migration026)

	var total, pendingClean int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE status = 'pending' AND resolved_by IS NULL AND resolved_at IS NULL AND resolve_note IS NULL)
		FROM payment_anomalies`).Scan(&total, &pendingClean); err != nil {
		t.Fatal(err)
	}
	if total != 2 || pendingClean != 2 {
		t.Fatalf("existing anomalies: total=%d pendingClean=%d", total, pendingClean)
	}

	var adminID int64
	if err := conn.QueryRow(ctx, `INSERT INTO backend_users (username, name, password_hash, role, status)
		VALUES ('mig026_admin', 'mig026', 'x', 'super', 'active') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}

	mustFail := func(label, sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err == nil {
			t.Fatalf("%s must be rejected", label)
		}
	}
	mustFail("resolved without operator", `UPDATE payment_anomalies SET status = 'resolved', resolved_at = NOW(), resolve_note = 'x' WHERE type = 'late_payment'`)
	mustFail("resolved with blank note", `UPDATE payment_anomalies SET status = 'resolved', resolved_by = $1, resolved_at = NOW(), resolve_note = '   ' WHERE type = 'late_payment'`, adminID)
	mustFail("resolved with note over 200", `UPDATE payment_anomalies SET status = 'resolved', resolved_by = $1, resolved_at = NOW(), resolve_note = $2 WHERE type = 'late_payment'`,
		adminID, strings.Repeat("處", 201))
	mustFail("pending with resolve fields", `UPDATE payment_anomalies SET resolved_by = $1, resolved_at = NOW(), resolve_note = 'x' WHERE type = 'late_payment'`, adminID)
	mustFail("unknown status", `UPDATE payment_anomalies SET status = 'closed' WHERE type = 'late_payment'`)
	mustFail("unknown operator", `UPDATE payment_anomalies SET status = 'resolved', resolved_by = 987654321, resolved_at = NOW(), resolve_note = 'x' WHERE type = 'late_payment'`)

	mustExec(t, conn, `UPDATE payment_anomalies SET status = 'resolved', resolved_by = $1, resolved_at = NOW(), resolve_note = $2 WHERE type = 'late_payment'`,
		adminID, strings.Repeat("處", 200))

	var resolved int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM payment_anomalies WHERE status = 'resolved'`).Scan(&resolved); err != nil {
		t.Fatal(err)
	}
	if resolved != 1 {
		t.Fatalf("resolved = %d, want 1", resolved)
	}

	mustFail("duplicate anomaly after resolve", `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
		VALUES ('M026', 'G026', 'late_payment', 100)`)
	mustExec(t, conn, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
		VALUES ('M026', 'G026', 'amount_mismatch', 100)`)
}
