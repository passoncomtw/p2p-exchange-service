package server

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	"p2p-exchange/pkg/ecpay/ecpaytest"
)

const (
	depositPaymentInfoPath = "/webhook/ecpay/deposit-payment-info"
	depositBankCode        = "812"
	depositVirtualAccount  = "9103522175887271"
)

// taipeiTZ 綠界日期欄位的時區（UTC+8）。
var taipeiTZ = time.FixedZone("Asia/Taipei", 8*60*60)

// atmInfoNotify 充值 ATM 取號成功通知（RtnCode=2），ExpireDate 由呼叫端指定。
func atmInfoNotify(tradeNo string, amount int64, expireDate string) map[string]string {
	return map[string]string{
		"MerchantID":      payTestMerchantID,
		"MerchantTradeNo": tradeNo,
		"RtnCode":         "2",
		"RtnMsg":          "Get VirtualAccount Succeeded",
		"TradeNo":         "2612120000009001",
		"TradeAmt":        fmt.Sprintf("%d", amount),
		"PaymentType":     "ATM_TAISHIN",
		"TradeDate":       "2026/12/12 10:00:00",
		"BankCode":        depositBankCode,
		"vAccount":        depositVirtualAccount,
		"ExpireDate":      expireDate,
	}
}

// tomorrowTaipei 台灣時間明天的日期（yyyy/MM/dd）。
func tomorrowTaipei() string {
	return time.Now().In(taipeiTZ).AddDate(0, 0, 1).Format("2006/01/02")
}

func (h *payHarness) postPaymentInfo(t *testing.T, fields map[string]string) string {
	t.Helper()
	return h.postWebhook(t, depositPaymentInfoPath, fields, true)
}

// atmInfoRow 充值訂單的取號欄位與付款期限（文字比較用）。
type atmInfoRow struct {
	bankCode, account, paymentExpireAt *string
	expiresAt                          string
	status                             string
}

func (h *payHarness) atmInfo(t *testing.T, tradeNo string) atmInfoRow {
	t.Helper()
	var r atmInfoRow
	if err := h.db.QueryRow(context.Background(), `SELECT bank_code, virtual_account, payment_expire_at::text, expires_at::text, status
		FROM fiat_deposits WHERE merchant_trade_no = $1`, tradeNo).Scan(&r.bankCode, &r.account, &r.paymentExpireAt, &r.expiresAt, &r.status); err != nil {
		t.Fatal(err)
	}
	return r
}

func (h *payHarness) assertNoATMInfo(t *testing.T, label, tradeNo, wantExpiresAt string) {
	t.Helper()
	r := h.atmInfo(t, tradeNo)
	if r.bankCode != nil || r.account != nil || r.paymentExpireAt != nil || r.expiresAt != wantExpiresAt || r.status != "pending" {
		t.Fatalf("%s: atm info written or deadline changed: %+v (expires_at want %s)", label, r, wantExpiresAt)
	}
}

// TestFiatDepositPaymentInfo 充值取號通知：驗章錯誤與查無訂單回 0|；RtnCode≠2、信用卡訂單、格式不合、金額不符一律不寫入並回 1|OK；
// 合法通知只寫入一次（重送不變）並把付款期限延長為繳費期限加 60 分鐘（上限現在加 3 天）；已付款與已逾期的訂單不被改；
// 整個取號流程不改訂單狀態與錢包；所有日誌（含 go-zero 框架的 SQL 日誌）不含銀行代碼、虛擬帳號與簽章。
func TestFiatDepositPaymentInfo(t *testing.T) {
	h := newPayHarness(t)
	logs := captureLogs(t)
	u := h.depositUser(t)
	d := h.createDepositWith(t, u, "1000", "atm")
	original := h.atmInfo(t, d.MerchantTradeNo).expiresAt
	expireDate := tomorrowTaipei()

	// post 送出已簽章的取號通知，並保留簽章供最後的日誌斷言。
	var signatures []string
	post := func(fields map[string]string) string {
		body := h.postPaymentInfo(t, fields)
		signatures = append(signatures, fields["CheckMacValue"])
		return body
	}

	bad := atmInfoNotify(d.MerchantTradeNo, 1000, expireDate)
	bad["CheckMacValue"] = strings.Repeat("0", 64)
	if body := h.postWebhook(t, depositPaymentInfoPath, bad, false); body != "0|signature mismatch" {
		t.Fatalf("bad signature = %q", body)
	}
	other := atmInfoNotify(d.MerchantTradeNo, 1000, expireDate)
	other["MerchantID"] = "3002607"
	if body := post(other); body != "0|merchant mismatch" {
		t.Fatalf("merchant mismatch = %q", body)
	}
	if body := post(atmInfoNotify("P999999999999998", 1000, expireDate)); body != "0|deposit not found" {
		t.Fatalf("not found = %q", body)
	}

	rejected := map[string]func(map[string]string){
		"RtnCode 非 2": func(n map[string]string) { n["RtnCode"] = "10100050" },
		"RtnCode 為 1": func(n map[string]string) { n["RtnCode"] = "1" },
		"銀行代碼缺漏":      func(n map[string]string) { delete(n, "BankCode") },
		"銀行代碼兩位":      func(n map[string]string) { n["BankCode"] = "81" },
		"銀行代碼含字母":     func(n map[string]string) { n["BankCode"] = "8A2" },
		"虛擬帳號缺漏":      func(n map[string]string) { delete(n, "vAccount") },
		"虛擬帳號過長":      func(n map[string]string) { n["vAccount"] = "91035221758872710" },
		"虛擬帳號含符號":     func(n map[string]string) { n["vAccount"] = "9103-5221" },
		"繳費期限缺漏":      func(n map[string]string) { delete(n, "ExpireDate") },
		"繳費期限空字串":     func(n map[string]string) { n["ExpireDate"] = "" },
		"繳費期限非日期":     func(n map[string]string) { n["ExpireDate"] = "tomorrow" },
		"繳費期限格式錯":     func(n map[string]string) { n["ExpireDate"] = "2026-12-13" },
		"金額不符":        func(n map[string]string) { n["TradeAmt"] = "999" },
		"金額缺漏":        func(n map[string]string) { delete(n, "TradeAmt") },
		"金額含小數":       func(n map[string]string) { n["TradeAmt"] = "1000.5" },
	}
	for name, mutate := range rejected {
		n := atmInfoNotify(d.MerchantTradeNo, 1000, expireDate)
		mutate(n)
		if body := post(n); body != "1|OK" {
			t.Fatalf("%s = %q", name, body)
		}
		h.assertNoATMInfo(t, name, d.MerchantTradeNo, original)
	}

	// 信用卡訂單收到取號通知：不寫入。
	c := h.depositUser(t)
	cd := h.createDepositWith(t, c, "1000", "credit")
	creditOriginal := h.atmInfo(t, cd.MerchantTradeNo).expiresAt
	if body := post(atmInfoNotify(cd.MerchantTradeNo, 1000, expireDate)); body != "1|OK" {
		t.Fatalf("credit deposit = %q", body)
	}
	h.assertNoATMInfo(t, "credit deposit", cd.MerchantTradeNo, creditOriginal)
	h.assertUSDT(t, "before valid info", u, "1000", depositLocked)

	// 合法通知：寫入取號結果，付款期限延長為繳費期限（台灣時間當日 23:59:59）加 60 分鐘；狀態與錢包不變。
	if body := post(atmInfoNotify(d.MerchantTradeNo, 1000, expireDate)); body != "1|OK" {
		t.Fatalf("valid info = %q", body)
	}
	day, err := time.ParseInLocation("2006/01/02", expireDate, taipeiTZ)
	if err != nil {
		t.Fatal(err)
	}
	wantExpire := day.Add(24*time.Hour - time.Second)
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND status = 'pending'
		AND bank_code = $2 AND virtual_account = $3 AND payment_expire_at = $4
		AND expires_at = payment_expire_at + interval '60 minutes'`, d.MerchantTradeNo, depositBankCode, depositVirtualAccount, wantExpire); n != 1 {
		t.Fatalf("valid info not recorded as expected: %+v", h.atmInfo(t, d.MerchantTradeNo))
	}
	h.assertUSDT(t, "after valid info", u, "1000", depositLocked)
	h.assertLedgers(t, "after valid info", d.MerchantTradeNo, 1, 0, 0)
	recorded := h.atmInfo(t, d.MerchantTradeNo)

	// 重送相同通知與不同帳號的通知：只寫入一次，不覆寫。
	again := atmInfoNotify(d.MerchantTradeNo, 1000, time.Now().In(taipeiTZ).AddDate(0, 0, 2).Format("2006/01/02"))
	again["vAccount"] = "1234567890"
	for _, n := range []map[string]string{atmInfoNotify(d.MerchantTradeNo, 1000, expireDate), again} {
		if body := post(n); body != "1|OK" {
			t.Fatalf("resend = %q", body)
		}
		if got := h.atmInfo(t, d.MerchantTradeNo); *got.account != *recorded.account || got.expiresAt != recorded.expiresAt ||
			*got.paymentExpireAt != *recorded.paymentExpireAt {
			t.Fatalf("resend changed atm info: %+v -> %+v", recorded, got)
		}
	}
	h.assertUSDT(t, "after resend", u, "1000", depositLocked)

	// 繳費期限很遠：付款期限上限為現在加 3 天。
	far := h.depositUser(t)
	fd := h.createDepositWith(t, far, "1000", "atm")
	if body := post(atmInfoNotify(fd.MerchantTradeNo, 1000, time.Now().In(taipeiTZ).AddDate(0, 0, 10).Format("2006/01/02"))); body != "1|OK" {
		t.Fatalf("far info = %q", body)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND virtual_account IS NOT NULL
		AND expires_at BETWEEN NOW() + interval '3 days' - interval '1 minute' AND NOW() + interval '3 days'`, fd.MerchantTradeNo); n != 1 {
		t.Fatalf("far deadline not capped: %+v", h.atmInfo(t, fd.MerchantTradeNo))
	}

	// 已付款的 ATM 訂單：取號通知不改。
	paid := h.depositUser(t)
	pd := h.createDepositWith(t, paid, "1000", "atm")
	h.setPaid(pd.MerchantTradeNo, "2612120000003001", 1000, "ATM_TAISHIN")
	if body := h.notifyDeposit(t, atmPaidNotify(pd.MerchantTradeNo, "2612120000003001", 1000)); body != "1|OK" {
		t.Fatalf("paid notify = %q", body)
	}
	paidBefore := h.atmInfo(t, pd.MerchantTradeNo)
	if body := post(atmInfoNotify(pd.MerchantTradeNo, 1000, expireDate)); body != "1|OK" {
		t.Fatalf("paid info = %q", body)
	}
	if got := h.atmInfo(t, pd.MerchantTradeNo); got.status != "paid" || got.account != nil || got.expiresAt != paidBefore.expiresAt {
		t.Fatalf("paid deposit changed by payment info: %+v", got)
	}
	h.assertUSDT(t, "paid", paid, "1031.25", "0")

	// 已逾期的 ATM 訂單：取號通知不改。
	gone := h.depositUser(t)
	gd := h.createDepositWith(t, gone, "1000", "atm")
	h.pastDue(t, gd.MerchantTradeNo, "1 second")
	h.unpaidRunner(t).RunOnce(context.Background())
	goneBefore := h.atmInfo(t, gd.MerchantTradeNo)
	if goneBefore.status != "expired" {
		t.Fatalf("expired setup status = %s", goneBefore.status)
	}
	if body := post(atmInfoNotify(gd.MerchantTradeNo, 1000, expireDate)); body != "1|OK" {
		t.Fatalf("expired info = %q", body)
	}
	if got := h.atmInfo(t, gd.MerchantTradeNo); got.status != "expired" || got.account != nil || got.expiresAt != goneBefore.expiresAt {
		t.Fatalf("expired deposit changed by payment info: %+v", got)
	}
	h.assertUSDT(t, "expired", gone, "1000", "0")
	h.assertFrozenAccounted(t, u, c, far, paid, gone)

	// 全部日誌（不排除任何來源，含 go-zero sqlx 的 SQL 語句日誌）都不含虛擬帳號、銀行代碼、簽章或整包通知。
	// 取號流程自己寫的日誌只記訂單 ID 與交易號；取號寫入不經 go-zero sqlx，SQL 日誌不會帶出參數值。
	out := logs.String()
	if !strings.Contains(out, "[ecpay-deposit-payment-info] invalid payment info format") ||
		!strings.Contains(out, "[ecpay-deposit-payment-info] payment info recorded") {
		t.Fatalf("payment info logs not captured:\n%s", out)
	}
	if !strings.Contains(out, `"caller":"sqlx/`) {
		t.Fatalf("go-zero sqlx logs not captured, assertion would be vacuous:\n%s", out)
	}
	secrets := []string{depositVirtualAccount, "91035221758872710", "9103-5221", "1234567890", "vAccount", "BankCode"}
	// 銀行代碼只有 3 碼，以參數被寫出時的形式比對（SQL 字串常值 '812'、JSON 字串 "812"），避免與 ID 或時間戳記的數字誤判。
	for _, code := range []string{depositBankCode, "8A2"} {
		secrets = append(secrets, "'"+code+"'", `"`+code+`"`)
	}
	secrets = append(secrets, bad["CheckMacValue"])
	for _, s := range signatures {
		if s == "" {
			t.Fatal("payment info notification was not signed")
		}
		secrets = append(secrets, s)
	}
	for _, secret := range secrets {
		if strings.Contains(out, secret) {
			t.Fatalf("logs contain %q:\n%s", secret, out)
		}
	}
}

// TestFiatDepositPaymentInfoKeepsLongerDeadline 驗章正確、ExpireDate 為過去日期的取號通知：照常寫入取號結果與繳費期限，
// 但付款期限 expires_at 只延長不縮短，維持建單時較晚的 30 分鐘期限；狀態與錢包不變。
func TestFiatDepositPaymentInfoKeepsLongerDeadline(t *testing.T) {
	h := newPayHarness(t)
	u := h.depositUser(t)
	d := h.createDepositWith(t, u, "1000", "atm")
	original := h.atmInfo(t, d.MerchantTradeNo).expiresAt

	// 兩天前：繳費期限加 60 分鐘必早於現在，也就早於原本的期限。
	pastDate := time.Now().In(taipeiTZ).AddDate(0, 0, -2).Format("2006/01/02")
	if body := h.postPaymentInfo(t, atmInfoNotify(d.MerchantTradeNo, 1000, pastDate)); body != "1|OK" {
		t.Fatalf("past expire date info = %q", body)
	}
	day, err := time.ParseInLocation("2006/01/02", pastDate, taipeiTZ)
	if err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND status = 'pending'
		AND bank_code = $2 AND virtual_account = $3 AND payment_expire_at = $4`,
		d.MerchantTradeNo, depositBankCode, depositVirtualAccount, day.Add(24*time.Hour-time.Second)); n != 1 {
		t.Fatalf("past expire date info not recorded: %+v", h.atmInfo(t, d.MerchantTradeNo))
	}
	if got := h.atmInfo(t, d.MerchantTradeNo); got.expiresAt != original {
		t.Fatalf("expires_at shortened: %s -> %s", original, got.expiresAt)
	}
	h.assertUSDT(t, "past expire date", u, "1000", depositLocked)
}

// TestFiatDepositATMExpiry 逾期掃描：未取號的 ATM 訂單在原 30 分鐘期限後逾期並解除鎖定；已取號者在延長後的期限內不被逾期；
// 取號通知的 ExpireDate 為空字串或非日期時不寫入、付款期限維持原本的 30 分鐘（不為 NULL），期限過後照常逾期。
func TestFiatDepositATMExpiry(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	runner := h.expiryRunner(h.gateway.Client(t))

	// 未取號：原期限過後逾期解鎖。
	u := h.depositUser(t)
	d := h.createDepositWith(t, u, "1000", "atm")
	h.gateway.SetTrade(d.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
	h.pastDue(t, d.MerchantTradeNo, "1 second")
	runner.RunOnce(ctx)
	if s := h.depositStatus(t, d.MerchantTradeNo); s != "expired" {
		t.Fatalf("unissued atm status = %s", s)
	}
	h.assertUSDT(t, "unissued expired", u, "1000", "0")
	h.assertLedgers(t, "unissued expired", d.MerchantTradeNo, 1, 0, 1)

	// 已取號：延長後的期限內，逾期程序與直接逾期都不處理。
	issued := h.depositUser(t)
	id := h.createDepositWith(t, issued, "1000", "atm")
	if body := h.postPaymentInfo(t, atmInfoNotify(id.MerchantTradeNo, 1000, tomorrowTaipei())); body != "1|OK" {
		t.Fatalf("info = %q", body)
	}
	h.gateway.SetTrade(id.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
	runner.RunOnce(ctx)
	row, err := fiatdepositrepo.New(h.conn).FindByMerchantTradeNo(ctx, id.MerchantTradeNo)
	if err != nil {
		t.Fatal(err)
	}
	if expired, err := h.settler.ExpireUnpaid(ctx, row); err != nil || expired {
		t.Fatalf("issued deposit expired within extended deadline: %v %v", expired, err)
	}
	if s := h.depositStatus(t, id.MerchantTradeNo); s != "pending" {
		t.Fatalf("issued atm status = %s", s)
	}
	h.assertUSDT(t, "issued pending", issued, "1000", depositLocked)

	// ExpireDate 為空字串或非日期：不寫入，付款期限維持原本的 30 分鐘；期限過後照常逾期解鎖。
	for _, expireDate := range []string{"", "not-a-date"} {
		v := h.depositUser(t)
		vd := h.createDepositWith(t, v, "1000", "atm")
		before := h.atmInfo(t, vd.MerchantTradeNo).expiresAt
		if body := h.postPaymentInfo(t, atmInfoNotify(vd.MerchantTradeNo, 1000, expireDate)); body != "1|OK" {
			t.Fatalf("expireDate %q = %q", expireDate, body)
		}
		h.assertNoATMInfo(t, "invalid expire date "+expireDate, vd.MerchantTradeNo, before)
		if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND expires_at IS NOT NULL
			AND expires_at BETWEEN NOW() + interval '29 minutes' AND NOW() + interval '31 minutes'`, vd.MerchantTradeNo); n != 1 {
			t.Fatalf("expires_at not kept at 30 minutes: %+v", h.atmInfo(t, vd.MerchantTradeNo))
		}
		h.gateway.SetTrade(vd.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
		h.pastDue(t, vd.MerchantTradeNo, "1 second")
		runner.RunOnce(ctx)
		if s := h.depositStatus(t, vd.MerchantTradeNo); s != "expired" {
			t.Fatalf("invalid expire date %q status = %s", expireDate, s)
		}
		h.assertUSDT(t, "invalid expire date expired", v, "1000", "0")
	}
	h.assertFrozenAccounted(t, u, issued)
}

// TestFiatDepositPaymentInfoRacesExpiry 取號通知與逾期：
//   - 原期限已過但逾期程序尚未處理（仍為 pending）時收到合法取號通知：寫入並延長，之後逾期程序（綠界回未付款）不逾期、鎖定不變。
//   - 逾期先提交（含逾期交易持有列鎖時通知等待）：之後的取號通知影響 0 列、回 1|OK；逾期後收到 ATM 付款記 late_payment、不入帳。
//   - 取號先提交：之後的逾期（ExpireInTx）影響 0 列。
//   - 兩者同時執行（多輪）：只有一個成立，鎖定至多解除一次。
func TestFiatDepositPaymentInfoRacesExpiry(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	repo := fiatdepositrepo.New(h.conn)
	runner := h.expiryRunner(h.gateway.Client(t))

	// 原期限已過、仍為 pending：取號通知照常寫入並延長。
	late := h.depositUser(t)
	ld := h.createDepositWith(t, late, "1000", "atm")
	h.pastDue(t, ld.MerchantTradeNo, "5 minutes")
	if body := h.postPaymentInfo(t, atmInfoNotify(ld.MerchantTradeNo, 1000, tomorrowTaipei())); body != "1|OK" {
		t.Fatalf("late info = %q", body)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND status = 'pending'
		AND virtual_account IS NOT NULL AND expires_at > NOW() + interval '1 hour'`, ld.MerchantTradeNo); n != 1 {
		t.Fatalf("late info not extended: %+v", h.atmInfo(t, ld.MerchantTradeNo))
	}
	h.gateway.SetTrade(ld.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
	runner.RunOnce(ctx)
	if s := h.depositStatus(t, ld.MerchantTradeNo); s != "pending" {
		t.Fatalf("extended deposit expired by runner: %s", s)
	}
	h.assertUSDT(t, "late info", late, "1000", depositLocked)

	// 取號先提交：之後執行的 ExpireInTx 影響 0 列（對同一筆，直接以先前讀到的期限已過的資料呼叫）。
	var n int64
	if err := h.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		n, err = repo.ExpireInTx(ctx, session, mustDepositID(t, h, ld.MerchantTradeNo))
		return err
	}); err != nil || n != 0 {
		t.Fatalf("ExpireInTx after payment info: n=%d err=%v", n, err)
	}

	// 逾期先提交：之後的取號通知影響 0 列並回 1|OK；之後的付款記 late_payment 不入帳。
	first := h.depositUser(t)
	fd := h.createDepositWith(t, first, "1000", "atm")
	h.gateway.SetTrade(fd.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
	h.pastDue(t, fd.MerchantTradeNo, "1 second")
	runner.RunOnce(ctx)
	if s := h.depositStatus(t, fd.MerchantTradeNo); s != "expired" {
		t.Fatalf("expire-first status = %s", s)
	}
	if body := h.postPaymentInfo(t, atmInfoNotify(fd.MerchantTradeNo, 1000, tomorrowTaipei())); body != "1|OK" {
		t.Fatalf("info after expiry = %q", body)
	}
	if got := h.atmInfo(t, fd.MerchantTradeNo); got.account != nil || got.status != "expired" {
		t.Fatalf("info after expiry written: %+v", got)
	}
	h.setPaid(fd.MerchantTradeNo, "2612120000004001", 1000, "ATM_TAISHIN")
	if body := h.notifyDeposit(t, atmPaidNotify(fd.MerchantTradeNo, "2612120000004001", 1000)); body != "1|OK" {
		t.Fatalf("late atm payment = %q", body)
	}
	if n := h.anomalyCount(t, fd.MerchantTradeNo, entity.PaymentAnomalyLatePayment); n != 1 {
		t.Fatalf("late payment anomalies = %d", n)
	}
	h.assertUSDT(t, "expire first", first, "1000", "0")
	h.assertLedgers(t, "expire first", fd.MerchantTradeNo, 1, 0, 1)

	// 逾期交易持有列鎖未提交時收到取號通知：通知等待列鎖，逾期提交後對新版本重新評估條件而影響 0 列、回 1|OK。
	held := h.depositUser(t)
	hd := h.createDepositWith(t, held, "1000", "atm")
	h.pastDue(t, hd.MerchantTradeNo, "1 second")
	hid := mustDepositID(t, h, hd.MerchantTradeNo)
	locked := make(chan struct{})
	release := make(chan struct{})
	txDone := make(chan error, 1)
	go func() {
		txDone <- h.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			n, err := repo.ExpireInTx(ctx, session, hid)
			if err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("ExpireInTx affected %d rows", n)
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	infoDone := make(chan string, 1)
	go func() { infoDone <- h.postPaymentInfo(t, atmInfoNotify(hd.MerchantTradeNo, 1000, tomorrowTaipei())) }()
	select {
	case body := <-infoDone:
		t.Fatalf("payment info did not wait for the row lock: %q", body)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-txDone; err != nil {
		t.Fatal(err)
	}
	if body := <-infoDone; body != "1|OK" {
		t.Fatalf("payment info after held expiry = %q", body)
	}
	if got := h.atmInfo(t, hd.MerchantTradeNo); got.status != "expired" || got.account != nil {
		t.Fatalf("payment info written after held expiry: %+v", got)
	}

	// 同時執行：只有一個成立。
	racer := h.depositUser(t)
	outcomes := map[string]int{}
	for round := 0; round < 12; round++ {
		rd := h.createDepositWith(t, racer, "1000", "atm")
		h.pastDue(t, rd.MerchantTradeNo, "1 second")
		row, err := repo.FindByMerchantTradeNo(ctx, rd.MerchantTradeNo)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var body string
		var expireErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			body = h.postPaymentInfo(t, atmInfoNotify(rd.MerchantTradeNo, 1000, tomorrowTaipei()))
		}()
		go func() {
			defer wg.Done()
			<-start
			time.Sleep(time.Duration(round%4) * 2 * time.Millisecond)
			_, expireErr = h.settler.ExpireUnpaid(ctx, row)
		}()
		close(start)
		wg.Wait()
		if body != "1|OK" || expireErr != nil {
			t.Fatalf("round %d: info=%q expire err=%v", round, body, expireErr)
		}
		got := h.atmInfo(t, rd.MerchantTradeNo)
		switch {
		case got.status == "pending" && got.account != nil:
			outcomes["recorded"]++
			h.assertLedgers(t, "recorded round", rd.MerchantTradeNo, 1, 0, 0)
			h.assertUSDT(t, fmt.Sprintf("round %d", round), racer, "1000", depositLocked)
			// 每位使用者同時只能有一筆待付款：下一輪前把此筆的期限改到過去後逾期，解除鎖定。
			if _, err := h.db.Exec(ctx, `UPDATE fiat_deposits SET expires_at = NOW() - interval '1 second' WHERE id = $1`, row.ID); err != nil {
				t.Fatal(err)
			}
			if expired, err := h.settler.ExpireUnpaid(ctx, row); err != nil || !expired {
				t.Fatalf("round %d cleanup expire: %v %v", round, expired, err)
			}
		case got.status == "expired" && got.account == nil:
			outcomes["expired"]++
			h.assertLedgers(t, "expired round", rd.MerchantTradeNo, 1, 0, 1)
		default:
			t.Fatalf("round %d: inconsistent state %+v", round, got)
		}
		h.assertUSDT(t, fmt.Sprintf("round %d end", round), racer, "1000", "0")
	}
	t.Logf("payment info race outcomes: %v", outcomes)
	h.assertFrozenAccounted(t, late, first, racer)
}

func mustDepositID(t *testing.T, h *payHarness, tradeNo string) int64 {
	t.Helper()
	var id int64
	if err := h.db.QueryRow(context.Background(), `SELECT id FROM fiat_deposits WHERE merchant_trade_no = $1`, tradeNo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
