package walletrepo

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	apierrors "p2p-exchange/internal/errors"
)

// noSQLSession 內嵌 nil 的 sqlx.Session：只要有任何 SQL 被送出就會 panic，
// 用來證明「金額驗證失敗時不會碰到資料庫」。
type noSQLSession struct {
	sqlx.Session
}

// TestFreezeInTxRejectsInvalidAmount 迴歸測試：FreezeInTx 必須在送出任何 SQL 之前擋下非法金額。
// 若少了 validateAmount，負數金額會讓 `available_balance - $amount` 反向增加可用餘額，
// 同時把負數寫進 frozen_balance，等同無中生有的提領額度。
func TestFreezeInTxRejectsInvalidAmount(t *testing.T) {
	r := &walletRepository{}
	ctx := context.Background()

	// 負數、零、正號、科學記號等一律在進入交易前被拒絕（測試通過的前提是完全沒有 SQL 被執行）。
	for _, amount := range []string{"", "0", "-1", "-0.01", "+100", "1e5", "abc"} {
		if err := r.FreezeInTx(ctx, noSQLSession{}, 1, "TWD", amount, "L1"); err == nil {
			t.Errorf("FreezeInTx(amount=%q) = nil, want error", amount)
		}
	}
}

// invalidDecimalAmounts 為 decimal 版錢包操作必須拒絕的金額：非正數、超過 18 位小數、超出 NUMERIC(38, 18) 範圍。
var invalidDecimalAmounts = []string{"-1", "-0.000001", "0", "-0", "0.0000000000000000001", "123456789012345678901"}

// TestUnfreezeAndTransferRejectInvalidAmount 迴歸測試：UnfreezeInTx 與 TransferInTx 必須在送出任何 SQL 之前
// 拒絕非正數與無法精確儲存的金額。負數金額會讓 `frozen_balance >= $amount` 的條件形同虛設，
// 解除鎖定變成扣可用額度、加鎖定額度，轉移變成從買方扣款。
func TestUnfreezeAndTransferRejectInvalidAmount(t *testing.T) {
	r := &walletRepository{}
	ctx := context.Background()

	for _, input := range invalidDecimalAmounts {
		amount := decimal.RequireFromString(input)
		requireBadRequest(t, "UnfreezeInTx("+input+")", r.UnfreezeInTx(ctx, noSQLSession{}, 1, "USDT", amount, "L1"))
		requireBadRequest(t, "TransferInTx("+input+")", r.TransferInTx(ctx, noSQLSession{}, 1, 2, "USDT", amount, "P2P1"))
	}
}

func requireBadRequest(t *testing.T, name string, err error) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != 400 {
		t.Errorf("%s = %v, want 400 AppError", name, err)
	}
}

// TestListingRef 掛單造成的鎖定流水以 "L{listingID}" 標示來源，與訂單編號（P2P 開頭）不會混淆。
func TestListingRef(t *testing.T) {
	if got := ListingRef(42); got != "L42" {
		t.Fatalf("ListingRef(42) = %q, want L42", got)
	}
}
