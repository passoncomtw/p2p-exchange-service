package cryptowithdraw_service

// 提幣網路費（v1.0.0 B5）的 PostgreSQL 整合測試，沿用 withdraw_integration_test.go 的 dbHarness（暫存資料庫）。

import (
	"context"
	"testing"
)

func (h *dbHarness) setNetworkFee(t *testing.T, networkFee string) {
	t.Helper()
	h.exec(t, `UPDATE system_settings SET withdraw_network_fee = $1 WHERE id = 1`, networkFee)
}

// TestNetworkFeeCreateFreezesInputAmount 建立：鎖定總額為輸入數量，手續費與網路費寫入提幣列；
// 之後修改設定不影響既有列，帶舊網路費建立回 409；數量不大於兩費用合計回 400；被拒時不建單也不鎖定。
func TestNetworkFeeCreateFreezesInputAmount(t *testing.T) {
	h := newDBHarness(t)
	h.setNetworkFee(t, "0.5")
	uid := h.newUser(t, "100")

	item, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "20", "1", "0.5")
	if err != nil {
		t.Fatal(err)
	}
	w := h.find(t, item.ID)
	if !sameAmount(t, w.Amount, "20") || !sameAmount(t, w.Fee, "1") || !sameAmount(t, w.NetworkFee, "0.5") {
		t.Fatalf("created: amount=%s fee=%s networkFee=%s", w.Amount, w.Fee, w.NetworkFee)
	}
	assertBalances(t, h.row(w), "80", "20")

	h.setFee(t, "2", "100")
	h.setNetworkFee(t, "0.7")
	if got := h.find(t, w.ID); !sameAmount(t, got.Fee, "1") || !sameAmount(t, got.NetworkFee, "0.5") {
		t.Fatalf("settings change altered existing row: fee=%s networkFee=%s", got.Fee, got.NetworkFee)
	}

	if _, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "20", "2", "0.5"); appErrorCode(err) != 409 {
		t.Fatalf("stale expectedNetworkFee: %v", err)
	}
	h.setFee(t, "9", "100")
	h.setNetworkFee(t, "1.5")
	if _, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "10.5", "9", "1.5"); appErrorCode(err) != 400 {
		t.Fatalf("amount equal to both fees: %v", err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`, uid); n != 1 {
		t.Fatalf("rejected requests created withdrawals: %d", n)
	}
	assertBalances(t, h.row(w), "80", "20")
}
