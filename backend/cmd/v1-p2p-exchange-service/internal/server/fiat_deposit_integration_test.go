package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

// 測試匯率 32（kycHarness 寫入的使用中來源同步紀錄）：1000 TWD 鎖定 31.25 USDT。
const (
	depositPageNotice = "充值：付款成功後依實付金額與建立訂單時的匯率換算 USDT 入帳"
	depositLocked     = "31.25"
)

type depositCreated struct {
	ID              int64  `json:"id"`
	MerchantTradeNo string `json:"merchantTradeNo"`
	PaymentMethod   string `json:"paymentMethod"`
	Status          string `json:"status"`
	Amount          string `json:"amount"`
	ExchangeRate    string `json:"exchangeRate"`
	RateSource      string `json:"rateSource"`
	ExpectedUSDT    string `json:"expectedUsdt"`
	ExpiresAt       string `json:"expiresAt"`
	PaymentURL      string `json:"paymentUrl"`
}

// depositUser 已通過實名的使用者（USDT、TWD 各 1000 可用）。
func (h *payHarness) depositUser(t *testing.T) kycUser {
	t.Helper()
	u := h.newUser(t)
	if _, err := h.db.Exec(context.Background(), approvedKYCFixture, u.id); err != nil {
		t.Fatal(err)
	}
	return u
}

func (h *payHarness) createDeposit(t *testing.T, u kycUser, amount string) depositCreated {
	t.Helper()
	res := h.want(t, "create deposit", http.StatusOK, http.MethodPost, "/app/wallets/fiat/deposit", u.token,
		fmt.Sprintf(`{"amount":%q}`, amount))
	var out depositCreated
	if err := json.Unmarshal(res.data, &out); err != nil || out.MerchantTradeNo == "" {
		t.Fatalf("decode deposit %s: %v", res.raw, err)
	}
	return out
}

// assertUSDT 檢查使用者 USDT 錢包的可用與鎖定額度。
func (h *payHarness) assertUSDT(t *testing.T, label string, u kycUser, avail, frozen string) {
	t.Helper()
	a, f := h.usdt(t, u)
	if !a.Equal(decimal.RequireFromString(avail)) || !f.Equal(decimal.RequireFromString(frozen)) {
		t.Fatalf("%s: USDT available/frozen = %s/%s, want %s/%s", label, a, f, avail, frozen)
	}
}

func (h *payHarness) depositStatus(t *testing.T, tradeNo string) string {
	t.Helper()
	var s string
	if err := h.db.QueryRow(context.Background(), `SELECT status FROM fiat_deposits WHERE merchant_trade_no = $1`, tradeNo).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// ledgers 回傳某充值訂單三種流水的筆數（lock / credit / release）。
func (h *payHarness) ledgers(t *testing.T, tradeNo string) [3]int64 {
	t.Helper()
	var out [3]int64
	for i, kind := range []string{fiatdeposit_service.LedgerTypeLock, fiatdeposit_service.LedgerTypeCredit, fiatdeposit_service.LedgerTypeRelease} {
		out[i] = h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND type = $2`, tradeNo, kind)
	}
	return out
}

func (h *payHarness) assertLedgers(t *testing.T, label, tradeNo string, lock, credit, release int64) {
	t.Helper()
	if got := h.ledgers(t, tradeNo); got != [3]int64{lock, credit, release} {
		t.Fatalf("%s: ledgers lock/credit/release = %v, want [%d %d %d]", label, got, lock, credit, release)
	}
}

// creditNotify 信用卡付款成功通知（通知內容只是線索，入帳以綠界查詢為準）。
func creditNotify(tradeNo, gatewayTradeNo string, amount int64) map[string]string {
	n := paidNotify(tradeNo, gatewayTradeNo, amount)
	n["PaymentType"] = "Credit_CreditCard"
	return n
}

func (h *payHarness) setPaid(tradeNo, gatewayTradeNo string, amount int64, paymentType string) {
	h.gateway.SetTrade(tradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: amount, TradeStatus: ecpay.TradeStatusPaid, PaymentType: paymentType})
}

func (h *payHarness) notifyDeposit(t *testing.T, fields map[string]string) string {
	t.Helper()
	return h.postWebhook(t, "/webhook/ecpay/notify", fields, true)
}

// anomalySignals 記錄逾期處理程序發出的後台付款異常事件次數。
type anomalySignals struct{ count int }

func (s *anomalySignals) Publish(context.Context, string, []byte) error { return nil }

func (s *anomalySignals) PublishAsync(_ string, data []byte) {
	if strings.Contains(string(data), pkgws.EventPaymentAnomalyChanged) {
		s.count++
	}
}

// expiryRunner 以指定的綠界查詢客戶端建立逾期處理程序。
func (h *payHarness) expiryRunner(q ecpay.TradeInfoQuerier, publisher ...mq.Publisher) *fiatdeposit_service.ExpiryRunner {
	var signals mq.Publisher
	if len(publisher) > 0 {
		signals = publisher[0]
	}
	return fiatdeposit_service.NewExpiryRunner(fiatdeposit_service.ExpiryRunnerParams{
		Publisher:   signals,
		Config:      h.cfg,
		DB:          h.conn,
		Repo:        fiatdepositrepo.New(h.conn),
		Settler:     h.settler,
		AnomalyRepo: paymentanomalyrepo.New(h.conn),
		Querier:     q,
	})
}

// unpaidRunner 查詢一律回「交易未成立」的逾期處理程序（另一個假綠界，不影響回調用的查詢結果）。
func (h *payHarness) unpaidRunner(t *testing.T) *fiatdeposit_service.ExpiryRunner {
	t.Helper()
	return h.expiryRunner(ecpaytest.NewServer(t, payTestMerchantID, payTestHashKey, payTestHashIV).Client(t))
}

// pastDue 將充值訂單的付款期限改為 ago 之前。
func (h *payHarness) pastDue(t *testing.T, tradeNo, ago string) {
	t.Helper()
	if _, err := h.db.Exec(context.Background(), `UPDATE fiat_deposits SET expires_at = NOW() - $2::interval WHERE merchant_trade_no = $1`, tradeNo, ago); err != nil {
		t.Fatal(err)
	}
}

// assertFrozenAccounted 測試建立的使用者：每個 USDT 錢包的鎖定額度 = 進行中掛單剩餘量 + 賣方進行中訂單 + 未結案提幣
// + 待付款充值的鎖定數量，且可用與鎖定皆不為負（migration 種子資料不在檢查範圍）。
func (h *payHarness) assertFrozenAccounted(t *testing.T, users ...kycUser) {
	t.Helper()
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.id)
	}
	if len(ids) == 0 {
		t.Fatal("assertFrozenAccounted needs users")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM wallets w WHERE w.currency = 'USDT' AND w.user_id = ANY($1) AND (
		w.available_balance < 0 OR w.frozen_balance < 0 OR w.frozen_balance <>
		  COALESCE((SELECT SUM(remaining_amount) FROM listings WHERE user_id = w.user_id AND crypto_currency = 'USDT'
		            AND status IN ('active', 'paused')), 0)
		+ COALESCE((SELECT SUM(crypto_amount) FROM orders WHERE seller_id = w.user_id
		            AND status IN ('matched', 'paid', 'releasing')), 0)
		+ COALESCE((SELECT SUM(amount) FROM crypto_withdrawals WHERE user_id = w.user_id
		            AND status IN ('pending_review', 'approved', 'sending', 'broadcasting')), 0)
		+ COALESCE((SELECT SUM(locked_usdt) FROM fiat_deposits WHERE user_id = w.user_id AND status = 'pending'), 0))`, ids); n != 0 {
		t.Fatalf("%d USDT wallets have frozen balance not explained by listings, orders, withdrawals and pending deposits", n)
	}
}

// TestFiatDepositCreate 建立充值：驗證與拒絕都不留任何異動；成功時固定匯率、鎖定 L、寫 fiat_dep_lock 流水。
func TestFiatDepositCreate(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()

	unverified := h.newUser(t)
	res := h.want(t, "unverified", http.StatusForbidden, http.MethodPost, "/app/wallets/fiat/deposit", unverified.token, `{"amount":"1000"}`)
	if res.code != 40303 {
		t.Fatalf("unverified code = %d", res.code)
	}

	u := h.depositUser(t)
	for _, amount := range []string{"99", "50001", "100.5", "0100", "-100", "1e3", " 1000", "", "99999999999999999999"} {
		h.want(t, "amount "+amount, http.StatusBadRequest, http.MethodPost, "/app/wallets/fiat/deposit", u.token, fmt.Sprintf(`{"amount":%q}`, amount))
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE user_id = ANY($1)`, []int64{u.id, unverified.id}); n != 0 {
		t.Fatalf("rejected requests created %d deposits", n)
	}
	h.assertUSDT(t, "after rejected", u, "1000", "0")

	// 客戶端帶的匯率與 USDT 數量一律忽略。
	d := h.createDeposit(t, u, "1000")
	if d.Status != "pending" || d.Amount != "1000" || d.ExchangeRate != "32" || d.RateSource != "binance_fiat_price" ||
		d.ExpectedUSDT != depositLocked || !strings.HasPrefix(d.PaymentURL, payTestPublicBase+fiatdeposit_service.DepositPagePathPrefix) {
		t.Fatalf("created = %+v", d)
	}
	expiresAt, err := time.Parse(time.RFC3339, d.ExpiresAt)
	if err != nil || expiresAt.Sub(time.Now()) < 29*time.Minute || expiresAt.Sub(time.Now()) > 31*time.Minute {
		t.Fatalf("expiresAt = %s", d.ExpiresAt)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits d JOIN exchange_rate_syncs s ON s.id = d.rate_record_id
		WHERE d.id = $1 AND d.user_id = $2 AND d.status = 'pending' AND d.exchange_rate = 32 AND d.rate_source = s.source
		AND d.locked_usdt = 31.25 AND d.credited_usdt IS NULL AND d.paid_amount IS NULL AND d.amount = 1000`, d.ID, u.id); n != 1 {
		t.Fatal("deposit row does not hold the fixed rate and locked amount")
	}
	h.assertUSDT(t, "after create", u, "1000", depositLocked)
	h.assertLedgers(t, "after create", d.MerchantTradeNo, 1, 0, 0)
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE l.ref_order_no = $1 AND l.type = 'fiat_dep_lock' AND l.amount = 31.25 AND l.balance_after = w.frozen_balance
		AND w.user_id = $2 AND w.currency = 'USDT'`, d.MerchantTradeNo, u.id); n != 1 {
		t.Fatal("lock ledger amount or balance_after mismatch")
	}

	// 已有待付款：409，不新增、不再鎖定。
	h.want(t, "second pending", http.StatusConflict, http.MethodPost, "/app/wallets/fiat/deposit", u.token, `{"amount":"500"}`)
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE user_id = $1`, u.id); n != 1 {
		t.Fatalf("deposits = %d", n)
	}
	h.assertUSDT(t, "after conflict", u, "1000", depositLocked)

	// 同一使用者並發建立：只有一筆成立。
	racer := h.depositUser(t)
	var wg sync.WaitGroup
	statuses := make([]int, 6)
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i] = h.call(t, http.MethodPost, "/app/wallets/fiat/deposit", racer.token, `{"amount":"1000"}`).status
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Fatalf("concurrent create statuses = %v", statuses)
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent create statuses = %v", statuses)
	}
	h.assertUSDT(t, "concurrent create", racer, "1000", depositLocked)

	// 匯率不可用：503，無任何異動。
	noRate := h.depositUser(t)
	if _, err := h.db.Exec(ctx, `UPDATE exchange_rate_syncs SET fetched_at = NOW() - INTERVAL '181 minutes'`); err != nil {
		t.Fatal(err)
	}
	h.want(t, "rate unavailable", http.StatusServiceUnavailable, http.MethodPost, "/app/wallets/fiat/deposit", noRate.token, `{"amount":"1000"}`)
	if _, err := h.db.Exec(ctx, `UPDATE exchange_rate_syncs SET fetched_at = NOW()`); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE user_id = $1`, noRate.id); n != 0 {
		t.Fatal("rate unavailable created a deposit")
	}
	h.assertUSDT(t, "rate unavailable", noRate, "1000", "0")

	// 寫入訂單與鎖定之後才失敗（付款頁連結無法保存）：整筆回滾，不留訂單、鎖定與流水。
	broken := rdb.NewFromConfig(rdb.Config{Addr: fmt.Sprintf("127.0.0.1:%d", freePort(t))})
	t.Cleanup(func() { _ = broken.Close() })
	brokenSvc := fiatdeposit_service.New(fiatdeposit_service.Params{
		Config:      h.cfg,
		DB:          h.conn,
		Repo:        fiatdepositrepo.New(h.conn),
		WalletRepo:  h.wallets,
		SettingRepo: systemsettingrepo.New(h.conn),
		Rates:       exchangerate_service.New(h.conn, exchangeraterepo.New(h.conn)),
		RDB:         broken,
	})
	_, err = brokenSvc.CreateDeposit(ctx, noRate.id, "1000", "")
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != http.StatusServiceUnavailable {
		t.Fatalf("broken redis create err = %v", err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE user_id = $1`, noRate.id); n != 0 {
		t.Fatal("failed create left a deposit row")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id WHERE w.user_id = $1
		AND l.type LIKE 'fiat_dep_%'`, noRate.id); n != 0 {
		t.Fatal("failed create left ledgers")
	}
	h.assertUSDT(t, "broken redis", noRate, "1000", "0")
	h.createDeposit(t, noRate, "1000")

	// 查詢充值訂單。
	list := h.want(t, "list", http.StatusOK, http.MethodGet, "/app/wallets/fiat/deposits", u.token, "")
	var out struct {
		List []struct {
			MerchantTradeNo string  `json:"merchantTradeNo"`
			Status          string  `json:"status"`
			LockedUSDT      *string `json:"lockedUsdt"`
			CreditedUSDT    *string `json:"creditedUsdt"`
			ExpiresAt       *string `json:"expiresAt"`
		} `json:"list"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(list.data, &out); err != nil || out.Total != 1 || len(out.List) != 1 ||
		out.List[0].MerchantTradeNo != d.MerchantTradeNo || out.List[0].LockedUSDT == nil || *out.List[0].LockedUSDT != depositLocked ||
		out.List[0].CreditedUSDT != nil || out.List[0].ExpiresAt == nil {
		t.Fatalf("list = %s", list.raw)
	}
	h.assertFrozenAccounted(t, u, unverified, racer, noRate)
}

// TestFiatDepositPage 充值付款頁：表單來自充值訂單（ChoosePayment=Credit、簽章正確）；連結只能開一次；
// 與訂單付款頁的連結代碼互不相通（即使兩者的資料列 ID 相同）；逾期或非待付款時 404。
func TestFiatDepositPage(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	path := d.PaymentURL[len(payTestPublicBase):]
	token := strings.TrimPrefix(path, fiatdeposit_service.DepositPagePathPrefix)

	rc := pageRedis(t)
	depositKey := "fiat_deposit:page:" + strings.TrimPrefix(pageKey(token), "order_payment:page:")
	if ttl, err := rc.TTL(ctx, depositKey).Result(); err != nil || ttl <= 0 || ttl > 5*time.Minute {
		t.Fatalf("deposit page key ttl = %v, %v", ttl, err)
	}
	if v, _ := rc.Get(ctx, depositKey).Result(); v != fmt.Sprint(d.ID) {
		t.Fatalf("deposit page key value = %q, want deposit id %d", v, d.ID)
	}
	if n, _ := rc.Exists(ctx, pageKey(token)).Result(); n != 0 {
		t.Fatal("deposit token must not be stored under the order payment page prefix")
	}

	fields := h.parsePageFormWith(t, h.openPage(t, http.MethodGet, path), depositPageNotice)
	if fields["MerchantTradeNo"] != d.MerchantTradeNo || fields["TotalAmount"] != "1000" || fields["ChoosePayment"] != "Credit" ||
		fields["MerchantID"] != payTestMerchantID || fields["ReturnURL"] != payTestPublicBase+"/webhook/ecpay/notify" ||
		!ecpay.VerifyCheckMacValue(fields, payTestHashKey, payTestHashIV) {
		t.Fatalf("deposit form = %v", fields)
	}
	if res := h.openPage(t, http.MethodGet, path); res.status != http.StatusNotFound {
		t.Fatalf("second open = %d", res.status)
	}
	for _, p := range []string{path + "/x", fiatdeposit_service.DepositPagePathPrefix, fiatdeposit_service.DepositPagePathPrefix + "bad"} {
		if res := h.openPage(t, http.MethodGet, p); res.status != http.StatusNotFound {
			t.Fatalf("%s = %d", p, res.status)
		}
	}

	// 充值訂單與訂單付款嘗試的 ID 相同時，兩種連結代碼仍互不相通，且錯用不會耗掉代碼。
	for _, table := range []string{"order_payments", "fiat_deposits"} {
		if _, err := h.db.Exec(ctx, fmt.Sprintf(`SELECT setval(pg_get_serial_sequence('%s', 'id'), 4999)`, table)); err != nil {
			t.Fatal(err)
		}
	}
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	pay := h.startPayment(t, p, orderID, "credit")
	other := h.depositUser(t)
	od := h.createDeposit(t, other, "500")
	var paymentID int64
	if err := h.db.QueryRow(ctx, `SELECT id FROM order_payments WHERE merchant_trade_no = $1`, pay.MerchantTradeNo).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	if paymentID != od.ID {
		t.Fatalf("order payment id %d != deposit id %d", paymentID, od.ID)
	}
	orderPath, orderToken := pagePath(t, pay.PageURL)
	odPath := od.PaymentURL[len(payTestPublicBase):]
	odToken := strings.TrimPrefix(odPath, fiatdeposit_service.DepositPagePathPrefix)
	if res := h.openPage(t, http.MethodGet, "/pay/ecpay/"+odToken); res.status != http.StatusNotFound {
		t.Fatalf("deposit token on order route = %d", res.status)
	}
	if res := h.openPage(t, http.MethodGet, fiatdeposit_service.DepositPagePathPrefix+orderToken); res.status != http.StatusNotFound {
		t.Fatalf("order token on deposit route = %d", res.status)
	}
	if f := h.parsePageForm(t, h.openPage(t, http.MethodGet, orderPath)); f["MerchantTradeNo"] != pay.MerchantTradeNo {
		t.Fatalf("order form = %v", f)
	}
	if f := h.parsePageFormWith(t, h.openPage(t, http.MethodGet, odPath), depositPageNotice); f["MerchantTradeNo"] != od.MerchantTradeNo ||
		f["TotalAmount"] != "500" {
		t.Fatalf("deposit form = %v", f)
	}

	// 已逾付款期限（仍為 pending）：404。
	late := h.depositUser(t)
	ld := h.createDeposit(t, late, "1000")
	h.pastDue(t, ld.MerchantTradeNo, "1 second")
	if res := h.openPage(t, http.MethodGet, ld.PaymentURL[len(payTestPublicBase):]); res.status != http.StatusNotFound {
		t.Fatalf("past due page = %d", res.status)
	}

	// 已付款（非 pending）：404。
	paid := h.depositUser(t)
	pd := h.createDeposit(t, paid, "1000")
	h.setPaid(pd.MerchantTradeNo, "2612090000005001", 1000, "Credit_CreditCard")
	if body := h.notifyDeposit(t, creditNotify(pd.MerchantTradeNo, "2612090000005001", 1000)); body != "1|OK" {
		t.Fatalf("notify = %q", body)
	}
	if res := h.openPage(t, http.MethodGet, pd.PaymentURL[len(payTestPublicBase):]); res.status != http.StatusNotFound {
		t.Fatalf("paid deposit page = %d", res.status)
	}
}

// TestFiatDepositSettlement 付款確認結案：足額、少付、多付、實付為 0、付款方式不是信用卡；重送通知不重複異動。
func TestFiatDepositSettlement(t *testing.T) {
	h := newPayHarness(t)
	cases := []struct {
		name        string
		paid        int64
		paymentType string
		status      string
		avail       string
		credit      int64
		anomaly     string
		credited    string
	}{
		{name: "足額", paid: 1000, paymentType: "Credit_CreditCard", status: "paid", avail: "1031.25", credit: 1, credited: "31.25"},
		{name: "少付", paid: 500, paymentType: "Credit_CreditCard", status: "paid", avail: "1015.625", credit: 1, credited: "15.625"},
		{name: "多付", paid: 1200, paymentType: "Credit_CreditCard", status: "paid", avail: "1031.25", credit: 1, credited: "31.25",
			anomaly: entity.PaymentAnomalyAmountMismatch},
		{name: "實付為0", paid: 0, paymentType: "Credit_CreditCard", status: "failed", avail: "1000",
			anomaly: entity.PaymentAnomalyAmountMismatch},
		{name: "非信用卡", paid: 1000, paymentType: "ATM_TAISHIN", status: "failed", avail: "1000",
			anomaly: entity.PaymentAnomalyWrongPaymentType},
	}
	var users []kycUser
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := h.depositUser(t)
			users = append(users, u)
			d := h.createDeposit(t, u, "1000")
			gw := fmt.Sprintf("26120900000010%02d", i)
			h.setPaid(d.MerchantTradeNo, gw, tc.paid, tc.paymentType)
			for r := 0; r < 3; r++ {
				if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, gw, 1000)); body != "1|OK" {
					t.Fatalf("notify #%d = %q", r, body)
				}
			}
			if s := h.depositStatus(t, d.MerchantTradeNo); s != tc.status {
				t.Fatalf("status = %s, want %s", s, tc.status)
			}
			h.assertUSDT(t, tc.name, u, tc.avail, "0")
			h.assertLedgers(t, tc.name, d.MerchantTradeNo, 1, tc.credit, 1)
			if tc.credit == 1 {
				if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = $1 AND type = 'fiat_dep_credit' AND amount = $2::numeric`,
					d.MerchantTradeNo, tc.credited); n != 1 {
					t.Fatal("credit ledger amount mismatch")
				}
				if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND credited_usdt = $2::numeric
					AND paid_amount = $3 AND ecpay_order_no = $4 AND payment_type = $5 AND paid_at IS NOT NULL`,
					d.MerchantTradeNo, tc.credited, tc.paid, gw, tc.paymentType); n != 1 {
					t.Fatal("paid deposit columns mismatch")
				}
			} else if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND credited_usdt IS NULL
				AND paid_amount = $2 AND ecpay_order_no = $3 AND payment_type = $4`, d.MerchantTradeNo, tc.paid, gw, tc.paymentType); n != 1 {
				t.Fatal("failed deposit columns mismatch")
			}
			total := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1`, d.MerchantTradeNo)
			if tc.anomaly == "" {
				if total != 0 {
					t.Fatalf("unexpected anomalies: %d", total)
				}
			} else if total != 1 || h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND type = $2
				AND order_id IS NULL AND amount = $3 AND gateway_trade_no = $4`, d.MerchantTradeNo, tc.anomaly, tc.paid, gw) != 1 {
				t.Fatalf("anomalies = %d, want one %s", total, tc.anomaly)
			}
		})
	}
	h.assertFrozenAccounted(t, users...)

	// 後台付款異常列表沿用既有路由，可看到充值訂單的異常（不含訂單 ID）。
	list := h.want(t, "anomaly list", http.StatusOK, http.MethodGet, "/backend/payment-anomalies", h.tokens["super"], "")
	if !strings.Contains(list.raw, entity.PaymentAnomalyWrongPaymentType) || !strings.Contains(list.raw, entity.PaymentAnomalyAmountMismatch) {
		t.Fatalf("anomaly list = %s", list.raw)
	}
}

// TestFiatDepositConcurrentCallbacks 10 個相同的付款通知同時抵達：只入帳一次、流水各一筆。
func TestFiatDepositConcurrentCallbacks(t *testing.T) {
	h := newPayHarness(t)
	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	h.setPaid(d.MerchantTradeNo, "2612090000002001", 1000, "Credit_CreditCard")
	var wg sync.WaitGroup
	bodies := make([]string, 10)
	for i := range bodies {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bodies[i] = h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, "2612090000002001", 1000))
		}(i)
	}
	wg.Wait()
	for _, b := range bodies {
		if b != "1|OK" {
			t.Fatalf("bodies = %v", bodies)
		}
	}
	h.assertUSDT(t, "concurrent", u, "1031.25", "0")
	h.assertLedgers(t, "concurrent", d.MerchantTradeNo, 1, 1, 1)
	h.assertFrozenAccounted(t, u)
}

// TestFiatDepositCallbackRacesExpiry 付款通知與逾期同時處理同一筆（多輪）：只有一個終態，
// 入帳與移除鎖定各至多一次，不發生死鎖（雙方都成功回應）。
func TestFiatDepositCallbackRacesExpiry(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	u := h.depositUser(t)
	repo := fiatdepositrepo.New(h.conn)
	avail := decimal.NewFromInt(1000)
	outcomes := map[string]int{}
	for round := 0; round < 12; round++ {
		d := h.createDeposit(t, u, "1000")
		gw := fmt.Sprintf("26120900000030%02d", round)
		h.setPaid(d.MerchantTradeNo, gw, 1000, "Credit_CreditCard")
		h.pastDue(t, d.MerchantTradeNo, "1 second")
		row, err := repo.FindByMerchantTradeNo(ctx, d.MerchantTradeNo)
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
			body = h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, gw, 1000))
		}()
		go func() {
			defer wg.Done()
			<-start
			// 逐輪錯開起跑時間，讓付款確認與逾期輪流先取得錢包列鎖。
			time.Sleep(time.Duration(round%4) * 3 * time.Millisecond)
			_, expireErr = h.settler.ExpireUnpaid(ctx, row)
		}()
		close(start)
		wg.Wait()
		if body != "1|OK" || expireErr != nil {
			t.Fatalf("round %d: notify=%q expire err=%v", round, body, expireErr)
		}

		status := h.depositStatus(t, d.MerchantTradeNo)
		outcomes[status]++
		late := h.anomalyCount(t, d.MerchantTradeNo, entity.PaymentAnomalyLatePayment)
		switch status {
		case "paid":
			avail = avail.Add(decimal.RequireFromString(depositLocked))
			h.assertLedgers(t, "paid round", d.MerchantTradeNo, 1, 1, 1)
			if late != 0 {
				t.Fatalf("round %d: paid with late anomaly", round)
			}
		case "expired":
			h.assertLedgers(t, "expired round", d.MerchantTradeNo, 1, 0, 1)
			if late != 1 {
				t.Fatalf("round %d: expired without late payment anomaly", round)
			}
		default:
			t.Fatalf("round %d: status %s", round, status)
		}
		h.assertUSDT(t, fmt.Sprintf("round %d", round), u, avail.String(), "0")
	}
	t.Logf("race outcomes: %v", outcomes)
	h.assertFrozenAccounted(t, u)
}

// TestFiatDepositExpiry 逾期處理：綠界確認未付款或查無交易才逾期並移除鎖定（可用不變）；
// 查詢失敗或回應不符保持原狀；已付款但未收到通知時不逾期，超過寬限記 callback_missing，不入帳不移除鎖定；
// 逾期後才付款：不入帳、記 late_payment、回 1|OK。
func TestFiatDepositExpiry(t *testing.T) {
	h := newPayHarness(t)
	runner := h.expiryRunner(h.gateway.Client(t))

	// 從未開啟付款頁，綠界查無交易（10200047）：逾期。
	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	h.pastDue(t, d.MerchantTradeNo, "1 second")
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, d.MerchantTradeNo); s != "expired" {
		t.Fatalf("status = %s", s)
	}
	h.assertUSDT(t, "expired", u, "1000", "0")
	h.assertLedgers(t, "expired", d.MerchantTradeNo, 1, 0, 1)
	runner.RunOnce(context.Background())
	h.assertLedgers(t, "expired rerun", d.MerchantTradeNo, 1, 0, 1)

	// 逾期後才付款：不入帳、記逾期付款異常，回 1|OK；重送不重複記錄。
	h.setPaid(d.MerchantTradeNo, "2612090000004001", 1000, "Credit_CreditCard")
	for i := 0; i < 2; i++ {
		if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, "2612090000004001", 1000)); body != "1|OK" {
			t.Fatalf("late notify = %q", body)
		}
	}
	h.assertUSDT(t, "late payment", u, "1000", "0")
	h.assertLedgers(t, "late payment", d.MerchantTradeNo, 1, 0, 1)
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE merchant_trade_no = $1 AND type = 'late_payment'
		AND order_id IS NULL AND amount = 1000`, d.MerchantTradeNo); n != 1 {
		t.Fatalf("late payment anomalies = %d", n)
	}

	// 未逾期：不處理。
	fresh := h.depositUser(t)
	fd := h.createDeposit(t, fresh, "1000")
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, fd.MerchantTradeNo); s != "pending" {
		t.Fatalf("not yet due status = %s", s)
	}

	// TradeStatus=0（未付款）：逾期。
	h.gateway.SetTrade(fd.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "0"})
	h.pastDue(t, fd.MerchantTradeNo, "1 second")
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, fd.MerchantTradeNo); s != "expired" {
		t.Fatalf("unpaid status = %s", s)
	}
	h.assertUSDT(t, "unpaid expired", fresh, "1000", "0")

	// TradeStatus=10200095（交易未成立）：逾期。
	abandoned := h.depositUser(t)
	ad := h.createDeposit(t, abandoned, "1000")
	h.gateway.SetTrade(ad.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "10200095"})
	h.pastDue(t, ad.MerchantTradeNo, "1 second")
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, ad.MerchantTradeNo); s != "expired" {
		t.Fatalf("abandoned status = %s", s)
	}
	h.assertUSDT(t, "abandoned expired", abandoned, "1000", "0")

	// 付款失敗：查詢回傳銀行的失敗代碼；未收到失敗通知時保持 pending，收到後逾期，不入帳。
	failed := h.depositUser(t)
	xd := h.createDeposit(t, failed, "1000")
	h.gateway.SetTrade(xd.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "10100058"})
	h.pastDue(t, xd.MerchantTradeNo, "1 second")
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, xd.MerchantTradeNo); s != "pending" {
		t.Fatalf("failed payment without notify status = %s", s)
	}
	failure := creditNotify(xd.MerchantTradeNo, "2612090000004003", 1000)
	failure["RtnCode"] = "10100058"
	if body := h.notifyDeposit(t, failure); body != "1|OK" {
		t.Fatalf("failure notify = %q", body)
	}
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, xd.MerchantTradeNo); s != "expired" {
		t.Fatalf("failed payment status = %s", s)
	}
	h.assertUSDT(t, "failed payment expired", failed, "1000", "0")
	h.assertLedgers(t, "failed payment expired", xd.MerchantTradeNo, 1, 0, 1)

	// 查詢失敗、商店代號不符、狀態不明：保持 pending 與鎖定。
	keep := h.depositUser(t)
	kd := h.createDeposit(t, keep, "1000")
	h.pastDue(t, kd.MerchantTradeNo, "1 second")
	h.gateway.FailWith(http.StatusInternalServerError)
	runner.RunOnce(context.Background())
	h.gateway.FailWith(0)
	h.gateway.SetTrade(kd.MerchantTradeNo, ecpaytest.Trade{MerchantID: "3002607", TradeStatus: "0"})
	runner.RunOnce(context.Background())
	h.gateway.SetTrade(kd.MerchantTradeNo, ecpaytest.Trade{TradeStatus: "99999999"})
	runner.RunOnce(context.Background())
	if s := h.depositStatus(t, kd.MerchantTradeNo); s != "pending" {
		t.Fatalf("query failure status = %s", s)
	}
	h.assertUSDT(t, "query failure", keep, "1000", depositLocked)

	// 綠界為已付款但未收到通知：寬限內不動；超過寬限記 callback_missing，不入帳、不移除鎖定。
	h.setPaid(kd.MerchantTradeNo, "2612090000004002", 1000, "Credit_CreditCard")
	runner.RunOnce(context.Background())
	if n := h.anomalyCount(t, kd.MerchantTradeNo, entity.PaymentAnomalyCallbackMissing); n != 0 {
		t.Fatal("callback missing recorded within grace")
	}
	h.pastDue(t, kd.MerchantTradeNo, "11 minutes")
	signals := &anomalySignals{}
	notifying := h.expiryRunner(h.gateway.Client(t), signals)
	notifying.RunOnce(context.Background())
	notifying.RunOnce(context.Background())
	if n := h.anomalyCount(t, kd.MerchantTradeNo, entity.PaymentAnomalyCallbackMissing); n != 1 {
		t.Fatalf("callback missing anomalies = %d", n)
	}
	if signals.count != 1 {
		t.Fatalf("anomaly signals = %d, want 1", signals.count)
	}
	if s := h.depositStatus(t, kd.MerchantTradeNo); s != "pending" {
		t.Fatalf("paid-without-callback status = %s", s)
	}
	h.assertUSDT(t, "paid without callback", keep, "1000", depositLocked)
	h.assertLedgers(t, "paid without callback", kd.MerchantTradeNo, 1, 0, 0)

	// 之後通知抵達：正常入帳。
	if body := h.notifyDeposit(t, creditNotify(kd.MerchantTradeNo, "2612090000004002", 1000)); body != "1|OK" {
		t.Fatalf("delayed notify = %q", body)
	}
	h.assertUSDT(t, "delayed notify", keep, "1031.25", "0")
	h.assertFrozenAccounted(t, u, fresh, keep)
}

// TestFiatDepositFailedNotification 付款未成功的通知：只記錄通知時間、回 1|OK，鎖定保留；
// 之後同一訂單付款成功仍入帳；未再付款則逾期移除鎖定、可用不變。
func TestFiatDepositFailedNotification(t *testing.T) {
	h := newPayHarness(t)
	failed := func(tradeNo string) map[string]string {
		n := creditNotify(tradeNo, "", 1000)
		n["RtnCode"] = "10100058"
		n["RtnMsg"] = "付款失敗"
		return n
	}

	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	if body := h.notifyDeposit(t, failed(d.MerchantTradeNo)); body != "1|OK" {
		t.Fatalf("failed notify = %q", body)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND status = 'pending' AND notified_at IS NOT NULL`,
		d.MerchantTradeNo); n != 1 {
		t.Fatal("failed notification must keep pending and record notified_at")
	}
	h.assertUSDT(t, "after failed notify", u, "1000", depositLocked)
	if q := h.gateway.Queries(d.MerchantTradeNo); q != 0 {
		t.Fatalf("failed notification queried gateway %d times", q)
	}
	h.setPaid(d.MerchantTradeNo, "2612090000006001", 1000, "Credit_CreditCard")
	if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, "2612090000006001", 1000)); body != "1|OK" {
		t.Fatalf("success notify = %q", body)
	}
	h.assertUSDT(t, "retry paid", u, "1031.25", "0")
	h.assertLedgers(t, "retry paid", d.MerchantTradeNo, 1, 1, 1)

	v := h.depositUser(t)
	vd := h.createDeposit(t, v, "1000")
	if body := h.notifyDeposit(t, failed(vd.MerchantTradeNo)); body != "1|OK" {
		t.Fatalf("failed notify = %q", body)
	}
	h.pastDue(t, vd.MerchantTradeNo, "1 second")
	h.unpaidRunner(t).RunOnce(context.Background())
	if s := h.depositStatus(t, vd.MerchantTradeNo); s != "expired" {
		t.Fatalf("status = %s", s)
	}
	h.assertUSDT(t, "failed then expired", v, "1000", "0")
	h.assertLedgers(t, "failed then expired", vd.MerchantTradeNo, 1, 0, 1)
	h.assertFrozenAccounted(t, u, v)
}

// TestFiatDepositRejectsUnverifiedCallbacks 簽章錯誤、商店代號不符、查無訂單、綠界未確認：回 0|，無任何異動。
func TestFiatDepositRejectsUnverifiedCallbacks(t *testing.T) {
	h := newPayHarness(t)
	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	gw := "2612090000007001"

	bad := creditNotify(d.MerchantTradeNo, gw, 1000)
	bad["CheckMacValue"] = strings.Repeat("0", 64)
	if body := h.postWebhook(t, "/webhook/ecpay/notify", bad, false); body != "0|signature mismatch" {
		t.Fatalf("bad signature = %q", body)
	}
	other := creditNotify(d.MerchantTradeNo, gw, 1000)
	other["MerchantID"] = "3002607"
	if body := h.notifyDeposit(t, other); body != "0|merchant mismatch" {
		t.Fatalf("merchant mismatch = %q", body)
	}
	if body := h.notifyDeposit(t, creditNotify("P999999999999999", gw, 1000)); body != "0|deposit not found" {
		t.Fatalf("not found = %q", body)
	}
	if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, gw, 1000)); body != "0|payment not confirmed" {
		t.Fatalf("unconfirmed = %q", body)
	}
	// 查詢結果與通知的綠界交易編號不符：未確認。
	h.setPaid(d.MerchantTradeNo, "2612090000007999", 1000, "Credit_CreditCard")
	if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, gw, 1000)); body != "0|payment not confirmed" {
		t.Fatalf("gateway trade no mismatch = %q", body)
	}
	if s := h.depositStatus(t, d.MerchantTradeNo); s != "pending" {
		t.Fatalf("status = %s", s)
	}
	h.assertUSDT(t, "rejected callbacks", u, "1000", depositLocked)
	h.assertLedgers(t, "rejected callbacks", d.MerchantTradeNo, 1, 0, 0)
	if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies`); n != 0 {
		t.Fatalf("anomalies = %d", n)
	}
}

// TestFiatDepositSimulatedAndLegacy 正式模式（不接受模擬付款）：模擬付款通知不入帳；逾期程序也不因查詢為已付款而入帳。
// 改版前的舊單（無匯率與鎖定，例如 ChoosePayment=ALL）付款確認後不入帳，記異常。
func TestFiatDepositSimulatedAndLegacy(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	if h.cfg.AcceptsSimulatedPayment() {
		t.Fatal("harness must run in production mode")
	}
	u := h.depositUser(t)
	d := h.createDeposit(t, u, "1000")
	gw := "2612090000008001"
	h.setPaid(d.MerchantTradeNo, gw, 1000, "Credit_CreditCard")
	simulated := creditNotify(d.MerchantTradeNo, gw, 1000)
	simulated["SimulatePaid"] = "1"
	if body := h.notifyDeposit(t, simulated); body != "1|OK" {
		t.Fatalf("simulated = %q", body)
	}
	if q := h.gateway.Queries(d.MerchantTradeNo); q != 0 {
		t.Fatalf("simulated payment queried gateway %d times", q)
	}
	h.pastDue(t, d.MerchantTradeNo, "11 minutes")
	h.expiryRunner(h.gateway.Client(t)).RunOnce(ctx)
	if s := h.depositStatus(t, d.MerchantTradeNo); s != "pending" {
		t.Fatalf("status = %s", s)
	}
	h.assertUSDT(t, "simulated", u, "1000", depositLocked)
	h.assertLedgers(t, "simulated", d.MerchantTradeNo, 1, 0, 0)
	if n := h.anomalyCount(t, d.MerchantTradeNo, entity.PaymentAnomalyCallbackMissing); n != 1 {
		t.Fatalf("callback missing anomalies = %d", n)
	}

	// 改版前的舊單：pending（測試直接寫入；正式環境已由 migration 轉為 failed）與 failed。
	legacy := h.depositUser(t)
	for _, row := range []struct{ tradeNo, status string }{{"P000000000009001", "pending"}, {"P000000000009002", "failed"}} {
		if _, err := h.db.Exec(ctx, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status)
			VALUES ($1, 'TWD', 1000, $2, $3)`, legacy.id, row.tradeNo, row.status); err != nil {
			t.Fatal(err)
		}
		gw := "26120900000090" + row.tradeNo[len(row.tradeNo)-2:]
		h.setPaid(row.tradeNo, gw, 1000, "Credit_CreditCard")
		if body := h.notifyDeposit(t, creditNotify(row.tradeNo, gw, 1000)); body != "1|OK" {
			t.Fatalf("legacy %s notify = %q", row.status, body)
		}
		if s := h.depositStatus(t, row.tradeNo); s != row.status {
			t.Fatalf("legacy status %s -> %s", row.status, s)
		}
		if n := h.anomalyCount(t, row.tradeNo, entity.PaymentAnomalyLatePayment); n != 1 {
			t.Fatalf("legacy %s anomalies = %d", row.status, n)
		}
		h.assertLedgers(t, "legacy", row.tradeNo, 0, 0, 0)
	}
	h.assertUSDT(t, "legacy", legacy, "1000", "0")
	var twd string
	if err := h.db.QueryRow(ctx, `SELECT available_balance::text FROM wallets WHERE user_id = $1 AND currency = 'TWD'`, legacy.id).Scan(&twd); err != nil {
		t.Fatal(err)
	}
	if !decimal.RequireFromString(twd).Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("legacy TWD balance = %s", twd)
	}
}

// TestFiatDepositLockedNotSpendable 鎖定中的充值數量不可用於掛單或提幣；錢包鎖定額度可完整歸因。
func TestFiatDepositLockedNotSpendable(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	u := h.depositUser(t)
	h.promoteToMerchant(t, u)
	d := h.createDeposit(t, u, "1000")
	guard := func(context.Context, sqlx.Session) error { return nil }
	listingInput := func(total string) listing_service.CreateInput {
		return listing_service.CreateInput{
			CryptoCurrency: "USDT",
			FiatCurrency:   "TWD",
			TotalAmount:    decimal.RequireFromString(total),
			Terms: listing_service.Terms{
				Price:        decimal.RequireFromString("30"),
				MinOrderFiat: decimal.RequireFromString("1"),
				MaxOrderFiat: decimal.RequireFromString("100000000"),
			},
		}
	}
	withdraws := cryptowithdraw_service.New(h.conn, h.wallets, cryptowithdrawrepo.New(h.conn), systemsettingrepo.New(h.conn), nil)

	if _, err := h.listings.Create(ctx, u.id, listingInput("1000.5"), guard); err == nil {
		t.Fatal("listing must not use locked deposit amount")
	}
	if _, err := withdraws.RequestWithdraw(ctx, u.id, bizTronAddress, "1000.5", "", "0"); err == nil {
		t.Fatal("withdraw must not use locked deposit amount")
	}
	h.assertUSDT(t, "after rejected spend", u, "1000", depositLocked)

	if _, err := h.listings.Create(ctx, u.id, listingInput("500"), guard); err != nil {
		t.Fatalf("listing within available: %v", err)
	}
	if _, err := withdraws.RequestWithdraw(ctx, u.id, bizTronAddress, "100", "", "0"); err != nil {
		t.Fatalf("withdraw within available: %v", err)
	}
	h.assertUSDT(t, "listing and withdraw", u, "400", "631.25")
	h.assertFrozenAccounted(t, u)

	h.setPaid(d.MerchantTradeNo, "2612090000010001", 1000, "Credit_CreditCard")
	if body := h.notifyDeposit(t, creditNotify(d.MerchantTradeNo, "2612090000010001", 1000)); body != "1|OK" {
		t.Fatalf("notify = %q", body)
	}
	h.assertUSDT(t, "after credit", u, "431.25", "600")
	h.assertFrozenAccounted(t, u)
}
