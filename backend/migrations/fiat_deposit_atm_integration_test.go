// 028_fiat_deposit_atm.sql 在含既有充值訂單的資料庫（已套用至 027）上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"testing"
)

const migration028 = "028_fiat_deposit_atm.sql"

// TestMigration028ExistingDepositsAreCredit 既有充值訂單（各狀態）套用後一律為 credit，取號與付款頁欄位皆為 NULL；
// 新列未指定付款方式時為 credit，可寫入 atm 與取號欄位，其他付款方式與 NULL 被拒絕。
func TestMigration028ExistingDepositsAreCredit(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration028)
	ctx := context.Background()
	uid := insertUser(t, conn, "mig028_user")
	other := insertUser(t, conn, "mig028_other")
	for i, status := range []string{"pending", "paid", "failed", "expired"} {
		mustExec(t, conn, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status, expires_at)
			VALUES ($1, 'TWD', 1000, $2, $3, NOW())`, uid, "P00000000000028"+string(rune('1'+i)), status)
	}

	applyFile(t, conn, migration028)

	var total, legacyOK int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE payment_method = 'credit' AND bank_code IS NULL
		AND virtual_account IS NULL AND payment_expire_at IS NULL AND page_opened_at IS NULL) FROM fiat_deposits`).Scan(&total, &legacyOK); err != nil {
		t.Fatal(err)
	}
	if total != 4 || legacyOK != 4 {
		t.Fatalf("existing deposits: total=%d credit-with-null-columns=%d", total, legacyOK)
	}

	mustExec(t, conn, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status, payment_method,
		bank_code, virtual_account, payment_expire_at, page_opened_at)
		VALUES ($1, 'TWD', 1000, 'P000000000000289', 'pending', 'atm', '812', '9103522175887271', NOW(), NOW())`, other)
	var method string
	if err := conn.QueryRow(ctx, `SELECT payment_method FROM fiat_deposits WHERE merchant_trade_no = 'P000000000000289'`).Scan(&method); err != nil {
		t.Fatal(err)
	}
	if method != "atm" {
		t.Fatalf("payment_method = %s", method)
	}
	for _, bad := range []string{`'foo'`, `NULL`} {
		if _, err := conn.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status, payment_method)
			VALUES ($1, 'TWD', 1000, 'P000000000000280', 'failed', `+bad+`)`, other); err == nil {
			t.Fatalf("payment_method %s must be rejected", bad)
		}
	}
}
