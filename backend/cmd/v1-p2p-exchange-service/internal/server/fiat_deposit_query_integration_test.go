package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// appFiatDepositKeys App 充值訂單回應（列表與單筆）的欄位。
var appFiatDepositKeys = []string{"id", "currency", "amount", "merchantTradeNo", "status", "exchangeRate", "lockedUsdt", "creditedUsdt",
	"paidAmount", "paymentType", "expiresAt", "paidAt", "createdAt", "paymentMethod", "bankCode", "virtualAccount", "paymentExpireAt"}

// TestFiatDepositGet 單筆查詢：本人 200 且含付款方式與 ATM 取號欄位；非本人與不存在回完全相同的 404；id 非正整數回 400。
func TestFiatDepositGet(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	owner := h.depositUser(t)
	stranger := h.depositUser(t)
	d := h.createDeposit(t, owner, "1000")
	path := fmt.Sprintf("/app/wallets/fiat/deposits/%d", d.ID)

	res := h.want(t, "owner credit", http.StatusOK, http.MethodGet, path, owner.token, "")
	requireKeys(t, "credit deposit", res.data, appFiatDepositKeys...)
	var item struct {
		ID              int64   `json:"id"`
		MerchantTradeNo string  `json:"merchantTradeNo"`
		Status          string  `json:"status"`
		LockedUSDT      *string `json:"lockedUsdt"`
		PaymentMethod   string  `json:"paymentMethod"`
		BankCode        *string `json:"bankCode"`
		VirtualAccount  *string `json:"virtualAccount"`
		PaymentExpireAt *string `json:"paymentExpireAt"`
	}
	if err := json.Unmarshal(res.data, &item); err != nil || item.ID != d.ID || item.MerchantTradeNo != d.MerchantTradeNo ||
		item.Status != "pending" || item.LockedUSDT == nil || *item.LockedUSDT != depositLocked || item.PaymentMethod != "credit" ||
		item.BankCode != nil || item.VirtualAccount != nil || item.PaymentExpireAt != nil {
		t.Fatalf("credit deposit = %s", res.raw)
	}

	// ATM 取號後（測試直接寫入取號欄位）：本人看得到銀行代碼、虛擬帳號與繳費期限，列表同樣含新欄位。
	if _, err := h.db.Exec(ctx, `UPDATE fiat_deposits SET payment_method = 'atm', bank_code = '812', virtual_account = '9103522175887271',
		payment_expire_at = '2026-12-13T15:59:59Z' WHERE id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	res = h.want(t, "owner atm", http.StatusOK, http.MethodGet, path, owner.token, "")
	if err := json.Unmarshal(res.data, &item); err != nil || item.PaymentMethod != "atm" || item.BankCode == nil || *item.BankCode != "812" ||
		item.VirtualAccount == nil || *item.VirtualAccount != "9103522175887271" ||
		item.PaymentExpireAt == nil || *item.PaymentExpireAt != "2026-12-13T15:59:59Z" {
		t.Fatalf("atm deposit = %s", res.raw)
	}
	list := h.want(t, "list", http.StatusOK, http.MethodGet, "/app/wallets/fiat/deposits", owner.token, "")
	var page struct {
		List []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(list.data, &page); err != nil || len(page.List) != 1 {
		t.Fatalf("list = %s", list.raw)
	}
	requireKeys(t, "list item", page.List[0], appFiatDepositKeys...)
	if err := json.Unmarshal(page.List[0], &item); err != nil || item.VirtualAccount == nil || *item.VirtualAccount != "9103522175887271" {
		t.Fatalf("list item = %s", page.List[0])
	}

	// 非本人與不存在：同一 404，回應完全相同；他人的列表不含此筆。
	notOwner := h.want(t, "stranger", http.StatusNotFound, http.MethodGet, path, stranger.token, "")
	missing := h.want(t, "missing", http.StatusNotFound, http.MethodGet, "/app/wallets/fiat/deposits/987654321", stranger.token, "")
	if notOwner.raw != missing.raw {
		t.Fatalf("not-owner and missing responses differ: %q vs %q", notOwner.raw, missing.raw)
	}
	if other := h.want(t, "stranger list", http.StatusOK, http.MethodGet, "/app/wallets/fiat/deposits", stranger.token, ""); json.Unmarshal(other.data, &page) != nil || len(page.List) != 0 {
		t.Fatalf("stranger list = %s", other.raw)
	}

	// id 格式錯誤。
	for _, bad := range []string{"abc", "1.5", "0", "-1", "99999999999999999999"} {
		h.want(t, "bad id "+bad, http.StatusBadRequest, http.MethodGet, "/app/wallets/fiat/deposits/"+bad, owner.token, "")
	}
	// 未登入。
	h.want(t, "no token", http.StatusUnauthorized, http.MethodGet, path, "", "")
}
