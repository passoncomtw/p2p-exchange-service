// 023_crypto_deposit_scan.sql 在含既有充值資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"regexp"
	"testing"
	"time"
)

const migration023 = "023_crypto_deposit_scan.sql"

// TestMigration023Backfill 既有充值列回填唯一的充值訂單編號（日期取 created_at 的 UTC 日期）、收款地址為空字串；
// 冪等鍵改為 (tx_hash, deposit_address)；不帶新欄位的舊版 INSERT 仍可寫入並取得編號；新表與新欄位可用。
func TestMigration023Backfill(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration023)
	ctx := context.Background()
	uid := insertUser(t, conn, "mig023_user")
	createdAt := []time.Time{
		time.Date(2026, 11, 30, 23, 59, 0, 0, time.UTC),
		time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC),
		time.Date(2026, 12, 1, 8, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)),
	}
	for i, at := range createdAt {
		mustExec(t, conn, `INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, memo, status, confirmed_at, created_at)
			VALUES ($1, 'USDT', 5, $2, 'Tsender', 'memo', 'confirmed', $3, $3)`, uid, "legacy-tx-"+string(rune('a'+i)), at)
	}

	applyFile(t, conn, migration023)

	pattern := regexp.MustCompile(`^CD[0-9]{8}[0-9]{12}$`)
	rows, err := conn.Query(ctx, `SELECT tx_hash, order_no, deposit_address, to_char(created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
		FROM crypto_deposits ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	count := 0
	for rows.Next() {
		var txHash, orderNo, depositAddress, day string
		if err := rows.Scan(&txHash, &orderNo, &depositAddress, &day); err != nil {
			t.Fatal(err)
		}
		count++
		if !pattern.MatchString(orderNo) || orderNo[2:10] != day || depositAddress != "" || seen[orderNo] {
			t.Fatalf("%s: order_no=%q day=%s deposit_address=%q duplicate=%v", txHash, orderNo, day, depositAddress, seen[orderNo])
		}
		seen[orderNo] = true
	}
	rows.Close()
	if count != len(createdAt) {
		t.Fatalf("rows = %d, want %d", count, len(createdAt))
	}

	// 同一交易可轉入不同收款地址；同一交易與收款地址只能一列。
	mustExec(t, conn, `INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, status, deposit_address)
		VALUES ($1, 'USDT', 1, 'legacy-tx-a', 'Tsender', 'confirmed', 'Tdedicated')`, uid)
	if _, err := conn.Exec(ctx, `INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, status)
		VALUES ($1, 'USDT', 1, 'legacy-tx-a', 'Tsender', 'confirmed')`, uid); err == nil {
		t.Fatal("duplicate (tx_hash, '') must be rejected")
	}

	// 舊版程式的 INSERT（不帶 order_no 與 deposit_address）仍可寫入，取得今日（UTC）的編號。
	var orderNo, depositAddress, today string
	if err := conn.QueryRow(ctx, `INSERT INTO crypto_deposits (user_id, currency, amount, tx_hash, from_address, memo, status, confirmed_at)
		VALUES ($1, 'USDT', 3, 'old-binary-tx', 'Tsender', 'memo', 'confirmed', NOW())
		RETURNING order_no, deposit_address, to_char(NOW() AT TIME ZONE 'UTC', 'YYYYMMDD')`, uid).Scan(&orderNo, &depositAddress, &today); err != nil {
		t.Fatalf("legacy insert after 023: %v", err)
	}
	if !pattern.MatchString(orderNo) || orderNo[2:10] != today || depositAddress != "" {
		t.Fatalf("legacy insert: order_no=%q deposit_address=%q", orderNo, depositAddress)
	}

	// 新欄位與新表可用。
	mustExec(t, conn, `INSERT INTO crypto_deposit_scan_cursors (name, cursor_ms) VALUES ('tron:hot_wallet', 1)`)
	mustExec(t, conn, `INSERT INTO crypto_deposit_anomalies (tx_hash, to_address, reason, amount_raw) VALUES ('t', 'a', 'invalid_memo', '1')`)
	if _, err := conn.Exec(ctx, `INSERT INTO crypto_deposit_anomalies (tx_hash, to_address, reason) VALUES ('t', 'a', 'invalid_memo')`); err == nil {
		t.Fatal("duplicate anomaly must be rejected")
	}
	var n int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_name = 'crypto_deposit_addresses' AND column_name IN ('scan_cursor_ms', 'last_scanned_at')`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("crypto_deposit_addresses scan columns = %d, %v", n, err)
	}
}
