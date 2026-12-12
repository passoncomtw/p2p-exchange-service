package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/pkg/ecpay"
)

// depositPaymentInfoURL 充值 ATM 取號結果通知網址（以 PublicBaseURL 組出）。
const depositPaymentInfoURL = payTestPublicBase + "/webhook/ecpay/deposit-payment-info"

// createDepositWith 以指定付款方式建立充值訂單（method 為空時不帶 method 欄位）。
func (h *payHarness) createDepositWith(t *testing.T, u kycUser, amount, method string) depositCreated {
	t.Helper()
	body := fmt.Sprintf(`{"amount":%q}`, amount)
	if method != "" {
		body = fmt.Sprintf(`{"amount":%q,"method":%q}`, amount, method)
	}
	res := h.want(t, "create deposit "+method, http.StatusOK, http.MethodPost, "/app/wallets/fiat/deposit", u.token, body)
	var out depositCreated
	if err := json.Unmarshal(res.data, &out); err != nil || out.MerchantTradeNo == "" {
		t.Fatalf("decode deposit %s: %v", res.raw, err)
	}
	want := method
	if want == "" {
		want = "credit"
	}
	if out.PaymentMethod != want {
		t.Fatalf("paymentMethod = %q, want %q (%s)", out.PaymentMethod, want, res.raw)
	}
	return out
}

func (h *payHarness) depositMethod(t *testing.T, tradeNo string) string {
	t.Helper()
	var m string
	if err := h.db.QueryRow(context.Background(), `SELECT payment_method FROM fiat_deposits WHERE merchant_trade_no = $1`, tradeNo).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestFiatDepositCreateATM 建立 ATM 充值：付款方式寫入 atm，付款期限仍為 30 分鐘，金額上下限與信用卡共用；
// 付款頁表單為 ChoosePayment=ATM、ExpireDate=1、PaymentInfoURL 以 PublicBaseURL 組出（不受 ECPAY_RETURN_URL 影響）；
// 不帶 method 或 method=credit 仍為信用卡且表單不含 ATM 欄位；其他 method 回 400 且無任何異動。
func TestFiatDepositCreateATM(t *testing.T) {
	h := newPayHarness(t)

	bad := h.depositUser(t)
	for _, method := range []string{"foo", "ATM", "Credit", " atm", "cvs"} {
		h.want(t, "method "+method, http.StatusBadRequest, http.MethodPost, "/app/wallets/fiat/deposit", bad.token,
			fmt.Sprintf(`{"amount":"1000","method":%q}`, method))
	}
	for _, amount := range []string{"99", "50001"} {
		h.want(t, "atm amount "+amount, http.StatusBadRequest, http.MethodPost, "/app/wallets/fiat/deposit", bad.token,
			fmt.Sprintf(`{"amount":%q,"method":"atm"}`, amount))
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE user_id = $1`, bad.id); n != 0 {
		t.Fatalf("rejected requests created %d deposits", n)
	}
	h.assertUSDT(t, "rejected", bad, "1000", "0")

	// ATM：鎖定與流水同信用卡，付款期限 30 分鐘。
	u := h.depositUser(t)
	d := h.createDepositWith(t, u, "1000", "atm")
	if d.Status != "pending" || d.ExpectedUSDT != depositLocked || !strings.HasPrefix(d.PaymentURL, payTestPublicBase+fiatdeposit_service.DepositPagePathPrefix) {
		t.Fatalf("atm deposit = %+v", d)
	}
	expiresAt, err := time.Parse(time.RFC3339, d.ExpiresAt)
	if err != nil || time.Until(expiresAt) < 29*time.Minute || time.Until(expiresAt) > 31*time.Minute {
		t.Fatalf("expiresAt = %s", d.ExpiresAt)
	}
	if m := h.depositMethod(t, d.MerchantTradeNo); m != "atm" {
		t.Fatalf("payment_method = %s", m)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE id = $1 AND bank_code IS NULL AND virtual_account IS NULL
		AND payment_expire_at IS NULL AND page_opened_at IS NULL AND expires_at BETWEEN NOW() + interval '29 minutes' AND NOW() + interval '31 minutes'`, d.ID); n != 1 {
		t.Fatal("atm deposit row columns mismatch")
	}
	h.assertUSDT(t, "atm created", u, "1000", depositLocked)
	h.assertLedgers(t, "atm created", d.MerchantTradeNo, 1, 0, 0)

	// ECPAY_RETURN_URL 只覆寫付款結果通知網址，不影響取號結果通知網址。
	h.cfg.ECPay.ReturnURL = "https://override.example.test/notify"
	t.Cleanup(func() { h.cfg.ECPay.ReturnURL = "" })
	page := h.openPage(t, http.MethodGet, d.PaymentURL[len(payTestPublicBase):])
	if !strings.Contains(page.body, "付款方式：ATM 轉帳") {
		t.Fatalf("atm page label missing:\n%s", page.body)
	}
	fields := h.parsePageFormWith(t, page, depositPageNotice)
	if fields["MerchantTradeNo"] != d.MerchantTradeNo || fields["TotalAmount"] != "1000" || fields["ChoosePayment"] != "ATM" ||
		fields["ExpireDate"] != "1" || fields["PaymentInfoURL"] != depositPaymentInfoURL ||
		fields["ReturnURL"] != "https://override.example.test/notify" || fields["MerchantID"] != payTestMerchantID ||
		!ecpay.VerifyCheckMacValue(fields, payTestHashKey, payTestHashIV) {
		t.Fatalf("atm form = %v", fields)
	}
	h.cfg.ECPay.ReturnURL = ""

	// 不帶 method 與 method=credit：信用卡，表單不含 ATM 欄位。
	for _, method := range []string{"", "credit"} {
		c := h.depositUser(t)
		cd := h.createDepositWith(t, c, "1000", method)
		if m := h.depositMethod(t, cd.MerchantTradeNo); m != "credit" {
			t.Fatalf("method %q stored as %s", method, m)
		}
		cf := h.parsePageFormWith(t, h.openPage(t, http.MethodGet, cd.PaymentURL[len(payTestPublicBase):]), depositPageNotice)
		if cf["ChoosePayment"] != "Credit" || cf["ReturnURL"] != payTestPublicBase+"/webhook/ecpay/notify" {
			t.Fatalf("credit form = %v", cf)
		}
		if _, ok := cf["ExpireDate"]; ok {
			t.Fatalf("credit form has ExpireDate: %v", cf)
		}
		if _, ok := cf["PaymentInfoURL"]; ok {
			t.Fatalf("credit form has PaymentInfoURL: %v", cf)
		}
	}
	h.assertFrozenAccounted(t, bad, u)
}

// atmPaidNotify ATM 付款成功通知（通知內容只是線索，入帳以綠界查詢為準）。
func atmPaidNotify(tradeNo, gatewayTradeNo string, amount int64) map[string]string {
	n := paidNotify(tradeNo, gatewayTradeNo, amount)
	n["PaymentType"] = "ATM_TAISHIN"
	return n
}

// TestFiatDepositATMSettlement ATM 付款：綠界確認 PaymentType=ATM_ 後入帳恰一次並解除鎖定（重送不重複），
// 金額只採查詢結果；付款方式與訂單不符（ATM 訂單收到 Credit_、信用卡訂單收到 ATM_）一律不入帳、轉 failed、
// 解除鎖定並記 wrong_payment_type。
func TestFiatDepositATMSettlement(t *testing.T) {
	h := newPayHarness(t)

	u := h.depositUser(t)
	d := h.createDepositWith(t, u, "1000", "atm")
	gw := "2612120000001001"
	h.setPaid(d.MerchantTradeNo, gw, 1000, "ATM_TAISHIN")
	for i := 0; i < 3; i++ {
		// 通知的金額與查詢不同：一律以查詢的 TradeAmt 為準。
		if body := h.notifyDeposit(t, atmPaidNotify(d.MerchantTradeNo, gw, 999999)); body != "1|OK" {
			t.Fatalf("atm notify #%d = %q", i, body)
		}
	}
	if s := h.depositStatus(t, d.MerchantTradeNo); s != "paid" {
		t.Fatalf("atm status = %s", s)
	}
	h.assertUSDT(t, "atm paid", u, "1031.25", "0")
	h.assertLedgers(t, "atm paid", d.MerchantTradeNo, 1, 1, 1)
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND payment_type = 'ATM_TAISHIN'
		AND paid_amount = 1000 AND credited_usdt = 31.25 AND ecpay_order_no = $2`, d.MerchantTradeNo, gw); n != 1 {
		t.Fatal("atm paid columns mismatch")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1`, d.MerchantTradeNo); n != 0 {
		t.Fatalf("atm paid anomalies = %d", n)
	}

	mismatch := []struct {
		name, method, paymentType string
	}{
		{"ATM 訂單收到信用卡", "atm", "Credit_CreditCard"},
		{"信用卡訂單收到 ATM", "credit", "ATM_TAISHIN"},
	}
	users := []kycUser{u}
	for i, tc := range mismatch {
		v := h.depositUser(t)
		users = append(users, v)
		vd := h.createDepositWith(t, v, "1000", tc.method)
		vgw := fmt.Sprintf("26121200000020%02d", i)
		h.setPaid(vd.MerchantTradeNo, vgw, 1000, tc.paymentType)
		notify := atmPaidNotify(vd.MerchantTradeNo, vgw, 1000)
		notify["PaymentType"] = tc.paymentType
		for r := 0; r < 2; r++ {
			if body := h.notifyDeposit(t, notify); body != "1|OK" {
				t.Fatalf("%s notify = %q", tc.name, body)
			}
		}
		if s := h.depositStatus(t, vd.MerchantTradeNo); s != "failed" {
			t.Fatalf("%s status = %s", tc.name, s)
		}
		h.assertUSDT(t, tc.name, v, "1000", "0")
		h.assertLedgers(t, tc.name, vd.MerchantTradeNo, 1, 0, 1)
		if n := h.anomalyCount(t, vd.MerchantTradeNo, entity.PaymentAnomalyWrongPaymentType); n != 1 {
			t.Fatalf("%s wrong_payment_type anomalies = %d", tc.name, n)
		}
	}
	h.assertFrozenAccounted(t, users...)
}
