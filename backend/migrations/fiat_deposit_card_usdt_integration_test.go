// 025_fiat_deposit_card_usdt.sql 在含既有入金資料的資料庫上套用的整合測試（TEST_DATABASE_DSN 未設定時略過）。
package migrations_test

import (
	"context"
	"testing"
)

const migration025 = "025_fiat_deposit_card_usdt.sql"

// TestMigration025LegacyDeposits 既有入金：pending 轉為 failed（改版前未完成、不入帳），其餘狀態不變，新欄位皆為 NULL；
// 套用後狀態可為 expired、每位使用者最多一筆 pending，充值流水類型與新的付款異常類型可寫入。
func TestMigration025LegacyDeposits(t *testing.T) {
	conn := newScratchDatabaseBefore(t, migration025)
	ctx := context.Background()
	uid := insertUser(t, conn, "mig025_user")
	for i, status := range []string{"pending", "paid", "failed"} {
		mustExec(t, conn, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
			VALUES ($1, 'TWD', 1000, $2, $3)`, uid, "P00000000000000"+string(rune('1'+i)), status)
	}

	applyFile(t, conn, migration025)

	rows, err := conn.Query(ctx, `SELECT merchant_trade_no, status,
		exchange_rate IS NULL AND rate_record_id IS NULL AND rate_source IS NULL AND locked_usdt IS NULL
		AND credited_usdt IS NULL AND paid_amount IS NULL AND expires_at IS NULL AND notified_at IS NULL
		FROM fiat_deposits ORDER BY merchant_trade_no`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"P000000000000001": "failed", "P000000000000002": "paid", "P000000000000003": "failed"}
	n := 0
	for rows.Next() {
		var tradeNo, status string
		var newColsNull bool
		if err := rows.Scan(&tradeNo, &status, &newColsNull); err != nil {
			t.Fatal(err)
		}
		if status != want[tradeNo] || !newColsNull {
			t.Fatalf("%s: status=%s newColsNull=%v", tradeNo, status, newColsNull)
		}
		n++
	}
	rows.Close()
	if n != 3 {
		t.Fatalf("rows = %d", n)
	}

	mustExec(t, conn, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
		VALUES ($1, 'TWD', 100, 'P000000000000004', 'expired')`, uid)
	mustExec(t, conn, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status, expires_at)
		VALUES ($1, 'TWD', 100, 'P000000000000005', 'pending', NOW())`, uid)
	if _, err := conn.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
		VALUES ($1, 'TWD', 100, 'P000000000000006', 'pending')`, uid); err == nil {
		t.Fatal("second pending deposit for the same user must be rejected")
	}
	if _, err := conn.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
		VALUES ($1, 'TWD', 100, 'P000000000000007', 'refunded')`, uid); err == nil {
		t.Fatal("unknown status must be rejected")
	}

	mustExec(t, conn, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', 0, 0)`, uid)
	for _, kind := range []string{"fiat_dep_lock", "fiat_dep_credit", "fiat_dep_release"} {
		mustExec(t, conn, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
			SELECT id, $2, 1, 1, 'P000000000000005' FROM wallets WHERE user_id = $1 AND currency = 'USDT'`, uid, kind)
	}
	for _, kind := range []string{"late_payment", "amount_mismatch", "wrong_payment_type", "callback_missing"} {
		mustExec(t, conn, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
			VALUES ('P000000000000005', 'G1', $1, 100)`, kind)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO payment_anomalies (merchant_trade_no, gateway_trade_no, type, amount)
		VALUES ('P000000000000005', 'G1', 'unknown_type', 100)`); err == nil {
		t.Fatal("unknown anomaly type must be rejected")
	}
}
