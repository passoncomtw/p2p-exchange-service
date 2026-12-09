// 024_crypto_withdrawal_review.sql 在含既有提領資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"regexp"
	"testing"
	"time"
)

const migration024 = "024_crypto_withdrawal_review.sql"

// TestMigration024Backfill 既有提領：pending 轉為 pending_review（手續費 0、須審核），已進入出金流程的標記為 legacy；
// 每列回填唯一的提幣訂單編號（日期取 created_at 的 UTC 日期）。之後舊版程式的 INSERT 'pending' 被拒絕，
// 未帶新欄位的 INSERT 取得預設狀態 pending_review 與編號。
func TestMigration024Backfill(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration024)
	ctx := context.Background()
	uid := insertUser(t, conn, "mig024_user")
	createdAt := time.Date(2026, 11, 30, 23, 59, 0, 0, time.UTC)
	seed := []struct {
		status string
		txHash any
	}{
		{"pending", nil},
		{"broadcasting", "legacy-tx-b"},
		{"confirmed", "legacy-tx-c"},
		{"failed", "legacy-tx-d"},
	}
	for _, s := range seed {
		mustExec(t, conn, `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, tx_hash, status, created_at)
			VALUES ($1, 'USDT', 25, 'Trecipient', $2, $3, $4)`, uid, s.txHash, s.status, createdAt)
	}

	applyFile(t, conn, migration024)

	pattern := regexp.MustCompile(`^CW[0-9]{8}[0-9]{12}$`)
	want := map[string]struct {
		status string
		mode   *string
	}{
		"pending":      {"pending_review", nil},
		"broadcasting": {"broadcasting", ptr("legacy")},
		"confirmed":    {"confirmed", ptr("legacy")},
		"failed":       {"failed", ptr("legacy")},
	}
	rows, err := conn.Query(ctx, `SELECT status, approval_mode, fee::text, order_no, to_char(created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
		FROM crypto_withdrawals ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	i := 0
	for rows.Next() {
		var status, fee, orderNo, day string
		var mode *string
		if err := rows.Scan(&status, &mode, &fee, &orderNo, &day); err != nil {
			t.Fatal(err)
		}
		w := want[seed[i].status]
		if status != w.status || (mode == nil) != (w.mode == nil) || (mode != nil && *mode != *w.mode) {
			t.Fatalf("row %d (%s): status=%s mode=%v", i, seed[i].status, status, mode)
		}
		if !sameAmount(&fee, "0") || !pattern.MatchString(orderNo) || orderNo[2:10] != day || seen[orderNo] {
			t.Fatalf("row %d: fee=%s order_no=%q day=%s duplicate=%v", i, fee, orderNo, day, seen[orderNo])
		}
		seen[orderNo] = true
		i++
	}
	rows.Close()
	if i != len(seed) {
		t.Fatalf("rows = %d, want %d", i, len(seed))
	}

	// 舊版程式的 INSERT（status 'pending'）被拒絕；未帶狀態與編號的 INSERT 取得預設值。
	if _, err := conn.Exec(ctx, `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, status)
		VALUES ($1, 'USDT', 10, 'Trecipient', 'pending')`, uid); err == nil {
		t.Fatal("legacy INSERT with status 'pending' must be rejected")
	}
	var status, orderNo, today string
	if err := conn.QueryRow(ctx, `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address)
		VALUES ($1, 'USDT', 10, 'Trecipient')
		RETURNING status, order_no, to_char(NOW() AT TIME ZONE 'UTC', 'YYYYMMDD')`, uid).Scan(&status, &orderNo, &today); err != nil {
		t.Fatalf("insert after 024: %v", err)
	}
	if status != "pending_review" || !pattern.MatchString(orderNo) || orderNo[2:10] != today {
		t.Fatalf("default insert: status=%s order_no=%q", status, orderNo)
	}

	// 約束：手續費不得大於等於數量；已通過須有通過方式；人工通過須有審核人。
	for name, sql := range map[string]string{
		"fee >= amount":         `INSERT INTO crypto_withdrawals (user_id, currency, amount, fee, to_address) VALUES ($1, 'USDT', 10, 10, 'T')`,
		"approved without mode": `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, status) VALUES ($1, 'USDT', 10, 'T', 'approved')`,
		"manual without reviewer": `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, status, approval_mode)
			VALUES ($1, 'USDT', 10, 'T', 'approved', 'manual')`,
		"new broadcasting": `INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, status, approval_mode)
			VALUES ($1, 'USDT', 10, 'T', 'broadcasting', 'auto')`,
	} {
		if _, err := conn.Exec(ctx, sql, uid); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

func ptr(s string) *string { return &s }
