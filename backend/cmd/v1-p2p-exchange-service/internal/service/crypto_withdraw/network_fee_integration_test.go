package cryptowithdraw_service

// 提幣網路費（v1.0.0 B5）的 PostgreSQL 整合測試，沿用 withdraw_integration_test.go 的 dbHarness（暫存資料庫）。

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/pkg/tron/trontest"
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
	if item.NetworkFee != "0.5" || item.ReceiveAmount != "18.5" {
		t.Fatalf("app item: networkFee=%s receiveAmount=%s", item.NetworkFee, item.ReceiveAmount)
	}
	review, err := h.review.List(context.Background(), backend_interface.ListCryptoWithdrawalsRequest{Tab: "all", Limit: 20})
	if err != nil || len(review.List) != 1 || review.List[0].NetworkFee != "0.5" || review.List[0].ReceiveAmount != "18.5" {
		t.Fatalf("review item: %+v %v", review, err)
	}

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

// createWithNetworkFee 以目前的網路費設定建立提幣並回傳 DB 記錄。
func (h *dbHarness) createWithNetworkFee(t *testing.T, uid int64, amount, networkFee string) *entity.CryptoWithdrawal {
	t.Helper()
	item, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, amount, "", networkFee)
	if err != nil {
		t.Fatalf("RequestWithdraw %s: %v", amount, err)
	}
	return h.find(t, item.ID)
}

// networkFeeDeducts 使用者錢包的 network_fee_deduct 流水筆數。
func (h *dbHarness) networkFeeDeducts(t *testing.T, uid int64) int64 {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND l.type = 'network_fee_deduct'`, uid)
}

// TestNetworkFeeConfirmDeductsThreeLedgers 手續費 1、網路費 0.5、數量 25：鏈上送出 23.5；
// 確認後三筆流水（-23.5、-1、-0.5）合計 -25，皆帶訂單編號與 tx_hash；重複確認仍只有三筆。
func TestNetworkFeeConfirmDeductsThreeLedgers(t *testing.T) {
	h := newDBHarness(t)
	h.setNetworkFee(t, "0.5")
	uid := h.newUser(t, "25")
	w := h.createWithNetworkFee(t, uid, "25", "0.5")
	sent := h.captureTrigger()

	h.process(w)
	if got := sent.Load(); got == nil || got.Cmp(mustSun(t, "23.5")) != 0 {
		t.Fatalf("sent = %v, want 23.5 (amount - fee - networkFee)", got)
	}
	r := h.row(w)
	h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.SuccessInfoJSON(*r.TxHash)))
	h.settle(w)
	if err := h.runner.confirmAndDeduct(context.Background(), h.find(t, w.ID), *r.TxHash, time.Now()); err != nil {
		t.Fatalf("repeated confirmAndDeduct: %v", err)
	}

	r = h.row(w)
	if r.Status != "confirmed" || r.Deducts != 1 || r.FeeDeducts != 1 || r.Unfreezes != 0 || h.networkFeeDeducts(t, uid) != 1 {
		t.Fatalf("after confirm: %+v networkFeeDeducts=%d", r, h.networkFeeDeducts(t, uid))
	}
	assertBalances(t, r, "0", "0")

	want := []struct{ typ, amount, balanceAfter string }{
		{"freeze", "-25", "0"},
		{"crypto_withdraw", "-23.5", "1.5"},
		{"fee_deduct", "-1", "0.5"},
		{"network_fee_deduct", "-0.5", "0"},
	}
	ledgers := h.ledgers(t, uid)
	if len(ledgers) != len(want) {
		t.Fatalf("ledgers = %+v", ledgers)
	}
	total := decimal.Zero
	for i, l := range ledgers {
		if l.Type != want[i].typ || !sameAmount(t, l.Amount, want[i].amount) || !sameAmount(t, l.BalanceAfter, want[i].balanceAfter) ||
			l.RefOrderNo == nil || *l.RefOrderNo != w.OrderNo {
			t.Fatalf("ledger %d = %+v, want %+v ref %s", i, l, want[i], w.OrderNo)
		}
		if i > 0 {
			if l.TxHash == nil || *l.TxHash != *r.TxHash {
				t.Fatalf("ledger %d tx_hash = %v, want %s", i, l.TxHash, *r.TxHash)
			}
			total = total.Add(decimal.RequireFromString(l.Amount))
		}
	}
	if !total.Equal(decimal.NewFromInt(-25)) {
		t.Fatalf("deduct total = %s, want -25", total)
	}
}

// TestNetworkFeeRefundsFullAmount 駁回、鏈上失敗與逾時未上鏈：全額退回可用，不寫手續費與網路費流水。
func TestNetworkFeeRefundsFullAmount(t *testing.T) {
	h := newDBHarness(t)
	h.setNetworkFee(t, "0.5")

	t.Run("駁回", func(t *testing.T) {
		uid := h.newUser(t, "500")
		w := h.createWithNetworkFee(t, uid, "300", "0.5")
		if err := h.review.Reject(context.Background(), h.admins["finance"], w.ID, "收款地址有誤"); err != nil {
			t.Fatal(err)
		}
		r := h.row(w)
		if r.Status != "rejected" || r.Unfreezes != 1 || r.Deducts != 0 || r.FeeDeducts != 0 || h.networkFeeDeducts(t, uid) != 0 {
			t.Fatalf("after reject: %+v", r)
		}
		assertBalances(t, r, "500", "0")
	})

	t.Run("鏈上失敗", func(t *testing.T) {
		uid := h.newUser(t, "25")
		w := h.createWithNetworkFee(t, uid, "25", "0.5")
		h.process(w)
		r := h.row(w)
		h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.FailedInfoJSON(*r.TxHash, "REVERT")))
		h.settle(w)
		r = h.row(w)
		if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 || r.FeeDeducts != 0 || h.networkFeeDeducts(t, uid) != 0 {
			t.Fatalf("after revert: %+v", r)
		}
		assertBalances(t, r, "25", "0")
	})

	t.Run("逾時未上鏈", func(t *testing.T) {
		uid := h.newUser(t, "25")
		w := h.createWithNetworkFee(t, uid, "25", "0.5")
		h.process(w)
		h.exec(t, `UPDATE crypto_withdrawals SET tx_expiration = NOW() - INTERVAL '10 minutes' WHERE id = $1`, w.ID)
		h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now())))
		h.settle(w)
		r := h.row(w)
		if r.Status != "failed" || r.Unfreezes != 1 || r.Deducts != 0 || r.FeeDeducts != 0 || h.networkFeeDeducts(t, uid) != 0 {
			t.Fatalf("after expiry: %+v", r)
		}
		assertBalances(t, r, "25", "0")
	})
}

// TestNetworkFeeZeroKeepsTwoLedgers 網路費為 0（含改版前的既有列）：完成時只寫送出數量與手續費兩筆，不寫網路費流水。
func TestNetworkFeeZeroKeepsTwoLedgers(t *testing.T) {
	h := newDBHarness(t)
	w := h.newApprovedWithdrawal()
	if !sameAmount(t, w.NetworkFee, "0") {
		t.Fatalf("network fee = %s, want 0", w.NetworkFee)
	}
	h.process(w)
	r := h.row(w)
	h.node.SetTxInfo(*r.TxHash, trontest.JSON(trontest.SuccessInfoJSON(*r.TxHash)))
	h.settle(w)
	r = h.row(w)
	if r.Status != "confirmed" || r.Deducts != 1 || r.FeeDeducts != 1 || h.networkFeeDeducts(t, w.UserID) != 0 {
		t.Fatalf("after confirm: %+v", r)
	}
	assertBalances(t, r, "0", "0")
}

// TestDeductRejectsInvalidNetworkFee 扣除時網路費為負或超出可儲存精度回 400，不異動錢包與流水。
func TestDeductRejectsInvalidNetworkFee(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "0")
	h.exec(t, `UPDATE wallets SET frozen_balance = 25 WHERE user_id = $1`, uid)
	for name, networkFee := range map[string]string{
		"負數":   "-0.5",
		"超過精度": "0.0000000000000000001",
	} {
		t.Run(name, func(t *testing.T) {
			err := h.conn.TransactCtx(context.Background(), func(ctx context.Context, s sqlx.Session) error {
				return h.wallets.DeductFrozenForWithdrawalInTx(ctx, s, uid, usdtCurrency,
					decimal.RequireFromString("23.5"), decimal.NewFromInt(1), decimal.RequireFromString(networkFee), "CW-test", "tx")
			})
			if appErrorCode(err) != 400 {
				t.Fatalf("expected 400, got %v", err)
			}
			if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id WHERE w.user_id = $1`, uid); n != 0 {
				t.Fatalf("ledgers written: %d", n)
			}
			if n := h.count(t, `SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND frozen_balance = 25`, uid); n != 1 {
				t.Fatal("frozen balance changed")
			}
		})
	}
}
