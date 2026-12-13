package ecpaywebhook_service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/pkg/ecpay"
)

// 綠界官方 Sandbox 測試金鑰（與 pkg/ecpay/ecpay_test.go 使用同一組向量）。
const (
	testMerchantID = "2000132"
	testHashKey    = "5294y06JbISpM5x9"
	testHashIV     = "v77hoKGq4kWxNNIS"

	testTradeNo        = "P000123456789012"
	testGatewayTradeNo = "2608211500123456"
	testUserID         = int64(1001)
	testAmount         = "1000"
)

// fakeDepositRepo 模擬 fiat_deposits 的查詢與付款未成功通知的記錄；其餘方法沿用內嵌的 nil 介面，
// 測試若走到未預期的 DB 路徑會直接 panic，不會靜默通過。
type fakeDepositRepo struct {
	fiatdepositrepo.FiatDepositRepository

	mu sync.Mutex

	deposit *entity.FiatDeposit
	findErr error

	notifiedCalls int
}

func (r *fakeDepositRepo) FindByMerchantTradeNo(_ context.Context, tradeNo string) (*entity.FiatDeposit, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if r.deposit == nil || r.deposit.MerchantTradeNo != tradeNo {
		return nil, sqlx.ErrNotFound
	}
	d := *r.deposit
	return &d, nil
}

func (r *fakeDepositRepo) MarkNotified(_ context.Context, _ int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notifiedCalls++
	return nil
}

// fakeSettler 記錄交給入帳元件的綠界確認內容（入帳、冪等與鎖序由整合測試以真實資料庫驗證）。
type fakeSettler struct {
	mu    sync.Mutex
	infos []ecpay.TradeInfo
}

func (f *fakeSettler) SettleConfirmedPayment(_ context.Context, _ *entity.FiatDeposit, info *ecpay.TradeInfo) (fiatdeposit_service.SettleOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.infos = append(f.infos, *info)
	return fiatdeposit_service.OutcomeCredited, nil
}

func (f *fakeSettler) ExpireUnpaid(context.Context, *entity.FiatDeposit) (bool, error) {
	panic("webhook must never expire deposits")
}

func (f *fakeSettler) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.infos)
}

// fakeQuerier 模擬綠界查詢訂單：預設回已付款、金額 testAmount、交易編號與 signedNotify 相同。
type fakeQuerier struct {
	mu    sync.Mutex
	info  *ecpay.TradeInfo
	err   error
	calls int
}

func (q *fakeQuerier) QueryTradeInfo(_ context.Context, merchantTradeNo string) (*ecpay.TradeInfo, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls++
	if q.err != nil {
		return nil, q.err
	}
	info := *q.info
	info.MerchantTradeNo = merchantTradeNo
	return &info, nil
}

func paidQuerier() *fakeQuerier {
	return &fakeQuerier{info: &ecpay.TradeInfo{
		MerchantID:  testMerchantID,
		TradeNo:     testGatewayTradeNo,
		TradeAmt:    1000,
		TradeStatus: ecpay.TradeStatusPaid,
		PaymentType: "Credit_CreditCard",
	}}
}

func testDeposit() *entity.FiatDeposit {
	return &entity.FiatDeposit{
		ID:              7,
		UserID:          testUserID,
		Currency:        "TWD",
		Amount:          testAmount,
		MerchantTradeNo: testTradeNo,
		Status:          "pending",
	}
}

func newTestService(cfg config.ECPayConf, repo *fakeDepositRepo, settler *fakeSettler) *ecpayWebhookService {
	return newTestServiceWith(cfg, repo, settler, paidQuerier())
}

func newTestServiceWith(cfg config.ECPayConf, repo *fakeDepositRepo, settler *fakeSettler, q *fakeQuerier) *ecpayWebhookService {
	full := &config.Config{}
	full.ECPay = cfg
	return &ecpayWebhookService{cfg: full, repo: repo, depositSettler: settler, querier: q, now: time.Now}
}

func enabledConf() config.ECPayConf {
	return config.ECPayConf{MerchantID: testMerchantID, HashKey: testHashKey, HashIV: testHashIV}
}

// signedNotify 組出一份 ECPay 通知參數，並用官方演算法補上正確的 CheckMacValue。
// 這條路徑同時驗證了「handler 端把所有欄位放進 map」的驗簽前提：
// 任何欄位增減或竄改都會讓 VerifyCheckMacValue 失敗。
func signedNotify(rtnCode string) map[string]string {
	params := map[string]string{
		"MerchantID":           testMerchantID,
		"MerchantTradeNo":      testTradeNo,
		"PaymentDate":          "2026/08/21 15:04:05",
		"PaymentType":          "Credit_CreditCard",
		"PaymentTypeChargeFee": "10",
		"RtnCode":              rtnCode,
		"RtnMsg":               "Succeeded",
		"SimulatePaid":         "0",
		"TradeAmt":             testAmount,
		"TradeDate":            "2026/08/21 15:00:00",
		"TradeNo":              testGatewayTradeNo,
	}
	params["CheckMacValue"] = ecpay.CheckMacValue(params, testHashKey, testHashIV)
	return params
}

// TestHandleNotifySignedVectorSettlesConfirmedPayment 端到端正常路徑：以官方演算法產生的合法簽章通過驗證、
// 綠界查詢確認已付款後，交給入帳元件一次，內容為查詢確認的交易。
func TestHandleNotifySignedVectorSettlesConfirmedPayment(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit()}
	settler := &fakeSettler{}
	svc := newTestService(enabledConf(), repo, settler)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
	if !ok || msg != "OK" {
		t.Fatalf("expected (true, OK), got (%v, %q)", ok, msg)
	}
	if settler.calls() != 1 || settler.infos[0].TradeNo != testGatewayTradeNo || settler.infos[0].PaymentType != "Credit_CreditCard" {
		t.Fatalf("settle calls = %+v", settler.infos)
	}
}

// TestHandleNotifyIgnoresNotifiedAmount 通知帶的 TradeAmt 不參與入帳：交給入帳元件的是綠界查詢確認的金額。
func TestHandleNotifyIgnoresNotifiedAmount(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit()}
	settler := &fakeSettler{}
	svc := newTestService(enabledConf(), repo, settler)

	params := signedNotify("1")
	params["TradeAmt"] = "999999"
	params["CheckMacValue"] = ecpay.CheckMacValue(params, testHashKey, testHashIV)

	if ok, _ := svc.HandleNotify(context.Background(), params); !ok {
		t.Fatal("expected notify to be accepted")
	}
	if settler.calls() != 1 || settler.infos[0].TradeAmt != 1000 {
		t.Fatalf("expected the queried amount 1000, got %+v", settler.infos)
	}
}

// TestHandleNotifyRequiresGatewayConfirmation 查詢失敗或查詢結果不能確認付款時回 0|，不入帳。
func TestHandleNotifyRequiresGatewayConfirmation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(q *fakeQuerier)
	}{
		{name: "查詢失敗", mutate: func(q *fakeQuerier) { q.err = context.DeadlineExceeded }},
		{name: "尚未付款", mutate: func(q *fakeQuerier) { q.info.TradeStatus = "0" }},
		{name: "交易失敗", mutate: func(q *fakeQuerier) { q.info.TradeStatus = "10200095" }},
		{name: "商店代號不符", mutate: func(q *fakeQuerier) { q.info.MerchantID = "3002607" }},
		{name: "綠界交易編號不符", mutate: func(q *fakeQuerier) { q.info.TradeNo = "2608211500999999" }},
		{name: "缺綠界交易編號", mutate: func(q *fakeQuerier) { q.info.TradeNo = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeDepositRepo{deposit: testDeposit()}
			settler := &fakeSettler{}
			q := paidQuerier()
			tt.mutate(q)
			svc := newTestServiceWith(enabledConf(), repo, settler, q)

			ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
			if ok || msg != "payment not confirmed" {
				t.Fatalf("expected (false, payment not confirmed), got (%v, %q)", ok, msg)
			}
			if settler.calls() != 0 {
				t.Fatalf("unconfirmed payment settled: %+v", settler.infos)
			}
		})
	}
}

// TestHandleNotifyMerchantMismatch 簽章正確但 MerchantID 不是本服務：不查詢、不入帳。
func TestHandleNotifyMerchantMismatch(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit()}
	settler := &fakeSettler{}
	q := paidQuerier()
	svc := newTestServiceWith(enabledConf(), repo, settler, q)

	params := signedNotify("1")
	params["MerchantID"] = "3002607"
	params["CheckMacValue"] = ecpay.CheckMacValue(params, testHashKey, testHashIV)

	ok, msg := svc.HandleNotify(context.Background(), params)
	if ok || msg != "merchant mismatch" {
		t.Fatalf("expected (false, merchant mismatch), got (%v, %q)", ok, msg)
	}
	if q.calls != 0 || settler.calls() != 0 {
		t.Fatalf("queries=%d settle=%d", q.calls, settler.calls())
	}
}

// TestHandleNotifySimulatedPayment 模擬付款（SimulatePaid=1）：設定未開放時不查詢、不入帳並回 1|OK；
// 開放時與一般付款相同，仍須綠界查詢確認。
func TestHandleNotifySimulatedPayment(t *testing.T) {
	simulated := signedNotify("1")
	simulated["SimulatePaid"] = "1"
	simulated["CheckMacValue"] = ecpay.CheckMacValue(simulated, testHashKey, testHashIV)

	repo := &fakeDepositRepo{deposit: testDeposit()}
	settler := &fakeSettler{}
	q := paidQuerier()
	svc := newTestServiceWith(enabledConf(), repo, settler, q)
	ok, msg := svc.HandleNotify(context.Background(), simulated)
	if !ok || msg != "OK" || q.calls != 0 || settler.calls() != 0 {
		t.Fatalf("flag off: ok=%v msg=%q queries=%d settle=%d", ok, msg, q.calls, settler.calls())
	}

	conf := enabledConf()
	conf.AllowSimulatedPaid = true
	q = paidQuerier()
	q.info.TradeStatus = "0"
	svc = newTestServiceWith(conf, repo, settler, q)
	if ok, _ := svc.HandleNotify(context.Background(), simulated); ok || q.calls != 1 || settler.calls() != 0 {
		t.Fatalf("flag on, unconfirmed: ok=%v queries=%d settle=%d", ok, q.calls, settler.calls())
	}
	q.info.TradeStatus = ecpay.TradeStatusPaid
	if ok, _ := svc.HandleNotify(context.Background(), simulated); !ok || settler.calls() != 1 {
		t.Fatalf("flag on, confirmed: ok=%v settle=%d", ok, settler.calls())
	}
}

// TestHandleNotifyRejectsWhenECPayDisabled 是本 slice 風險最高的單點迴歸測試。
//
// HashKey/HashIV 未注入（空字串）時，任何人都能用空金鑰自算出合法的 CheckMacValue，
// 驗簽形同虛設。IsEnabled() gate 必須在驗簽之前就攔下請求，且不得入帳。
func TestHandleNotifyRejectsWhenECPayDisabled(t *testing.T) {
	tests := []struct {
		name string
		conf config.ECPayConf
	}{
		{name: "全部未設定", conf: config.ECPayConf{}},
		{name: "HashKey 為空", conf: config.ECPayConf{MerchantID: testMerchantID, HashIV: testHashIV}},
		{name: "HashIV 為空", conf: config.ECPayConf{MerchantID: testMerchantID, HashKey: testHashKey}},
		{name: "MerchantID 為空", conf: config.ECPayConf{HashKey: testHashKey, HashIV: testHashIV}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeDepositRepo{deposit: testDeposit()}
			settler := &fakeSettler{}
			svc := newTestService(tt.conf, repo, settler)

			// 以「空金鑰」自算簽章：未設定時這組簽章對空 HashKey/HashIV 是合法的。
			params := map[string]string{
				"MerchantTradeNo": testTradeNo,
				"RtnCode":         "1",
				"TradeNo":         "forged",
				"TradeAmt":        testAmount,
			}
			params["CheckMacValue"] = ecpay.CheckMacValue(params, tt.conf.HashKey, tt.conf.HashIV)

			ok, msg := svc.HandleNotify(context.Background(), params)
			if ok {
				t.Fatal("forged notify accepted while ECPay is not configured")
			}
			if msg != "ECPay not configured" {
				t.Fatalf("expected %q, got %q", "ECPay not configured", msg)
			}
			if settler.calls() != 0 || repo.notifiedCalls != 0 {
				t.Fatalf("expected no DB/settle activity, got settle=%d notified=%d", settler.calls(), repo.notifiedCalls)
			}
		})
	}
}

// TestHandleNotifyRejectsBadSignature 簽章不符必須直接拒絕，且不碰任何資金。
func TestHandleNotifyRejectsBadSignature(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{name: "簽章錯誤", mutate: func(p map[string]string) { p["CheckMacValue"] = "WRONG" }},
		{name: "缺 CheckMacValue", mutate: func(p map[string]string) { delete(p, "CheckMacValue") }},
		{name: "簽章後竄改金額", mutate: func(p map[string]string) { p["TradeAmt"] = "999999" }},
		{name: "簽章後竄改交易號", mutate: func(p map[string]string) { p["MerchantTradeNo"] = "P999999999999999" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeDepositRepo{deposit: testDeposit()}
			settler := &fakeSettler{}
			svc := newTestService(enabledConf(), repo, settler)

			params := signedNotify("1")
			tt.mutate(params)

			ok, msg := svc.HandleNotify(context.Background(), params)
			if ok || msg != "signature mismatch" {
				t.Fatalf("expected (false, signature mismatch), got (%v, %q)", ok, msg)
			}
			if settler.calls() != 0 {
				t.Fatalf("expected no settle on signature mismatch, got %d", settler.calls())
			}
		})
	}
}

// TestHandleNotifyDepositNotFound 查無對應充值訂單時回 0|deposit not found，不入帳。
func TestHandleNotifyDepositNotFound(t *testing.T) {
	repo := &fakeDepositRepo{} // 沒有任何記錄
	settler := &fakeSettler{}
	svc := newTestService(enabledConf(), repo, settler)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
	if ok || msg != "deposit not found" {
		t.Fatalf("expected (false, deposit not found), got (%v, %q)", ok, msg)
	}
	if settler.calls() != 0 {
		t.Fatalf("expected no settle, got %d", settler.calls())
	}
}

// TestHandleNotifyPaymentFailed 付款未成功：只記錄通知時間並回 1|OK（避免 ECPay 無限重送），不查詢、不結案、不入帳。
func TestHandleNotifyPaymentFailed(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit()}
	settler := &fakeSettler{}
	q := paidQuerier()
	svc := newTestServiceWith(enabledConf(), repo, settler, q)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("0"))
	if !ok || msg != "OK" {
		t.Fatalf("expected (true, OK) for failed payment, got (%v, %q)", ok, msg)
	}
	if repo.notifiedCalls != 1 || q.calls != 0 || settler.calls() != 0 {
		t.Fatalf("notified=%d queries=%d settle=%d", repo.notifiedCalls, q.calls, settler.calls())
	}
}

// TestTradeAmtEquals 取號通知的 TradeAmt 須為整數元且等於訂單金額；缺漏、小數、負號、空白與非數字一律視為不符。
func TestTradeAmtEquals(t *testing.T) {
	cases := []struct {
		notified, order string
		want            bool
	}{
		{"1000", "1000", true},
		{"1000", "1000.00", true},
		{"0001000", "1000", true},
		{"999", "1000", false},
		{"1000.0", "1000", false},
		{"-1000", "-1000", false},
		{" 1000", "1000", false},
		{"", "1000", false},
		{"1e3", "1000", false},
		{"1000", "not-a-number", false},
	}
	for _, tc := range cases {
		if got := tradeAmtEquals(tc.notified, tc.order); got != tc.want {
			t.Errorf("tradeAmtEquals(%q, %q) = %v, want %v", tc.notified, tc.order, got, tc.want)
		}
	}
}
