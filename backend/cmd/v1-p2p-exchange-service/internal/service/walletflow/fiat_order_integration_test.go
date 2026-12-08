package walletflow

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
)

type orderAmounts struct {
	Crypto            string `db:"crypto_amount"`
	Price             string `db:"price"`
	Fiat              string `db:"fiat_amount"`
	PlatformFeeBase   string `db:"platform_fee_base"`
	PlatformFeeAmount string `db:"platform_fee_amount"`
	PaymentFeeBase    string `db:"payment_fee_base"`
	PaymentFeeAmount  string `db:"payment_fee_amount"`
	TotalFee          string `db:"total_fee"`
	Total             string `db:"total_amount"`
}

func (h *harness) amountsOf(t *testing.T, o placedOrder) orderAmounts {
	t.Helper()
	var a orderAmounts
	if err := h.conn.QueryRowCtx(context.Background(), &a, `SELECT crypto_amount::text, price::text, fiat_amount::text,
		platform_fee_base::text, platform_fee_amount::text, payment_fee_base::text, payment_fee_amount::text,
		total_fee::text, total_amount::text FROM orders WHERE id = $1`, o.id); err != nil {
		t.Fatalf("read order %d: %v", o.id, err)
	}
	return a
}

// requireFiatOrder 訂單存入輸入的法幣金額、換算數量為 fiat / price 無條件捨去、乘回單價不大於法幣金額、
// 各項手續費為 0 且應付總額等於法幣金額。
func (h *harness) requireFiatOrder(t *testing.T, label string, o placedOrder, fiat, wantCrypto string) {
	t.Helper()
	a := h.amountsOf(t, o)
	d := decimal.RequireFromString
	if !d(a.Crypto).Equal(d(wantCrypto)) || !d(a.Fiat).Equal(d(fiat)) || !d(a.Total).Equal(d(fiat)) {
		t.Fatalf("%s: crypto/fiat/total = %s/%s/%s, want %s/%s/%s", label, a.Crypto, a.Fiat, a.Total, wantCrypto, fiat, fiat)
	}
	if d(a.Crypto).Mul(d(a.Price)).GreaterThan(d(fiat)) {
		t.Fatalf("%s: crypto %s x price %s exceeds fiat %s", label, a.Crypto, a.Price, fiat)
	}
	for name, fee := range map[string]string{
		"platform_fee_base": a.PlatformFeeBase, "platform_fee_amount": a.PlatformFeeAmount,
		"payment_fee_base": a.PaymentFeeBase, "payment_fee_amount": a.PaymentFeeAmount, "total_fee": a.TotalFee,
	} {
		if !d(fee).IsZero() {
			t.Fatalf("%s: %s = %s, want 0", label, name, fee)
		}
	}
}

// TestFiatOrderConversion 以新台幣金額下單（單價 30）：整除與除不盡（無條件捨去至 18 位小數）兩種換算，
// 掛單剩餘量扣減換算後的數量，賣方鎖定維持不變。
func TestFiatOrderConversion(t *testing.T) {
	h := newHarness(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")

	exact := h.placeOrder(t, buyer, listingID, "300")
	h.requireFiatOrder(t, "exact", exact, "300", "10")
	truncated := h.placeOrder(t, buyer, listingID, "100")
	h.requireFiatOrder(t, "truncated", truncated, "100", "3.333333333333333333")

	h.requireListing(t, "after orders", listingID, "active", "86.666666666666666667")
	h.requireBalance(t, "seller after orders", seller, "0", "100")
	h.requireConsistent(t, "after fiat orders", seller, buyer)
}

// TestFiatOrderRejections 含小數、零、負數、低於或高於掛單單筆上下限、換算後超過剩餘量的金額一律拒絕，
// 掛單剩餘量與雙方錢包、流水、訂單筆數皆不變。
func TestFiatOrderRejections(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")
	if err := h.listingSvc.UpdateTerms(ctx, seller.id, listingID, listing_service.Terms{
		Price:        decimal.RequireFromString("30"),
		MinOrderFiat: decimal.RequireFromString("100"),
		MaxOrderFiat: decimal.RequireFromString("2000"),
	}, h.merchantGuard(seller.id)); err != nil {
		t.Fatalf("update terms: %v", err)
	}
	// 剩餘 80（可成交額 2400），單筆上限 2000 不受剩餘量影響。
	h.placeOrder(t, buyer, listingID, "600")
	h.requireListing(t, "before rejections", listingID, "active", "80")

	sellerBefore, buyerBefore := h.snapshotOf(t, seller), h.snapshotOf(t, buyer)
	for _, tc := range []struct{ label, fiat, message string }{
		{"decimal", "300.5", "fiatAmount must be a positive whole number"},
		{"zero", "0", "fiatAmount must be a positive whole number"},
		{"negative", "-300", "fiatAmount must be a positive whole number"},
		{"below listing minimum", "99", "order amount below minimum"},
		{"above listing maximum", "2001", "order amount above maximum"},
	} {
		requireAppError(t, tc.label, h.tryOrder(buyer, listingID, tc.fiat), 400, tc.message)
	}
	h.requireListing(t, "after amount rejections", listingID, "active", "80")
	h.requireUnchanged(t, "seller after amount rejections", seller, sellerBefore)
	h.requireUnchanged(t, "buyer after amount rejections", buyer, buyerBefore)

	// 換算後超過剩餘量：2000 與 399 TWD 吃到剩 0.033333333333333334，再以 100 TWD（3.333333333333333333）下單。
	h.placeOrder(t, buyer, listingID, "2000")
	h.placeOrder(t, buyer, listingID, "399")
	h.requireListing(t, "before remaining check", listingID, "active", "0.033333333333333334")
	sellerBefore, buyerBefore = h.snapshotOf(t, seller), h.snapshotOf(t, buyer)
	requireAppError(t, "above remaining", h.tryOrder(buyer, listingID, "100"), 400, "insufficient remaining amount in listing")

	h.requireListing(t, "after remaining rejection", listingID, "active", "0.033333333333333334")
	h.requireUnchanged(t, "seller after remaining rejection", seller, sellerBefore)
	h.requireUnchanged(t, "buyer after remaining rejection", buyer, buyerBefore)
	h.requireConsistent(t, "after rejections", seller, buyer)
}

// TestFiatOrderReleaseConserves 以除不盡的金額下單後付款、放行：買方收到換算數量，
// 賣方鎖定減少同一數量，總額守恆、流水與錢包一致，訂單手續費為 0。
func TestFiatOrderReleaseConserves(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")

	o := h.placeOrder(t, buyer, listingID, "1000")
	h.mustPay(t, buyer, o)
	if err := h.orderSvc.Confirm(ctx, seller.id, o.id); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	h.requireFiatOrder(t, "released order", o, "1000", "33.333333333333333333")
	h.requireBalance(t, "buyer after release", buyer, "33.333333333333333333", "0")
	h.requireBalance(t, "seller after release", seller, "0", "66.666666666666666667")
	h.requireListing(t, "after release", listingID, "active", "66.666666666666666667")
	h.requireConsistent(t, "after release", seller, buyer)
}
