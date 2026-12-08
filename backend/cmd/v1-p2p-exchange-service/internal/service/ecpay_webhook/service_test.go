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
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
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

// fakeConn 只實作 TransactCtx（直接執行 fn），其餘方法沿用內嵌的 nil 介面：
// 測試若走到未預期的 DB 路徑會直接 panic，不會靜默通過。
type fakeConn struct {
	sqlx.SqlConn
}

func (c fakeConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return fn(ctx, fakeSession{})
}

type fakeSession struct {
	sqlx.Session
}

// fakeDepositRepo 模擬 fiat_deposits：以 status 欄位模擬條件式 UPDATE 的 RowsAffected 語意。
// mu 讓併發測試可以真正模擬「兩個通知同時進來」——只有第一個能把 pending 轉成 paid。
type fakeDepositRepo struct {
	fiatdepositrepo.FiatDepositRepository

	mu sync.Mutex

	deposit  *entity.FiatDeposit
	findErr  error
	statusDB string

	confirmCalls int
	failedCalls  int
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

// ConfirmPaidInTx 模擬 `UPDATE ... WHERE id=$1 AND status='pending'`：
// 只有目前狀態確實是 pending 才回傳 1，其餘回 0（代表已被處理過）。
func (r *fakeDepositRepo) ConfirmPaidInTx(_ context.Context, _ sqlx.Session, _ int64, _, _ string, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.confirmCalls++
	if r.statusDB != "pending" {
		return 0, nil
	}
	r.statusDB = "paid"
	return 1, nil
}

func (r *fakeDepositRepo) UpdateFailed(_ context.Context, _ int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failedCalls++
	if r.statusDB == "pending" {
		r.statusDB = "failed"
	}
	return nil
}

// fakeWalletRepo 記錄入帳次數與金額，用來驗證「不重複入帳」與「金額取自 DB」。
type fakeWalletRepo struct {
	walletrepo.WalletRepository

	mu sync.Mutex

	creditCalls   int
	creditAmounts []string
	ledgerTypes   []string
}

func (w *fakeWalletRepo) DepositWithLedgerTypeInTx(_ context.Context, _ sqlx.Session, _ int64, _ string, amount string, ledgerType string, _ string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.creditCalls++
	w.creditAmounts = append(w.creditAmounts, amount)
	w.ledgerTypes = append(w.ledgerTypes, ledgerType)
	return nil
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

// fakeAnomalyRepo 記錄寫入的付款異常（同 key 只記一筆，模擬 ON CONFLICT DO NOTHING）。
type fakeAnomalyRepo struct {
	paymentanomalyrepo.PaymentAnomalyRepository
	mu   sync.Mutex
	rows map[string]entity.PaymentAnomaly
}

func (r *fakeAnomalyRepo) Create(_ context.Context, _ sqlx.Session, a *entity.PaymentAnomaly) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rows == nil {
		r.rows = map[string]entity.PaymentAnomaly{}
	}
	key := a.MerchantTradeNo + "|" + a.Type + "|" + a.GatewayTradeNo
	if _, ok := r.rows[key]; !ok {
		r.rows[key] = *a
	}
	return nil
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

func newTestService(cfg config.ECPayConf, repo *fakeDepositRepo, wallet *fakeWalletRepo) *ecpayWebhookService {
	return newTestServiceWith(cfg, repo, wallet, paidQuerier(), &fakeAnomalyRepo{})
}

func newTestServiceWith(cfg config.ECPayConf, repo *fakeDepositRepo, wallet *fakeWalletRepo, q *fakeQuerier, anomalies *fakeAnomalyRepo) *ecpayWebhookService {
	full := &config.Config{}
	full.ECPay = cfg
	return &ecpayWebhookService{cfg: full, db: fakeConn{}, repo: repo, walletRepo: wallet, querier: q, anomalyRepo: anomalies, now: time.Now}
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

// TestHandleNotifySignedVectorCreditsOnce 端到端正常路徑：
// 以官方演算法產生的合法簽章通過驗證後，pending → paid 轉換成功才入帳一次。
func TestHandleNotifySignedVectorCreditsOnce(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
	if !ok || msg != "OK" {
		t.Fatalf("expected (true, OK), got (%v, %q)", ok, msg)
	}
	if wallet.creditCalls != 1 {
		t.Fatalf("expected exactly 1 credit, got %d", wallet.creditCalls)
	}
	if wallet.ledgerTypes[0] != ledgerTypeFiatDeposit {
		t.Fatalf("expected ledger type %q, got %q", ledgerTypeFiatDeposit, wallet.ledgerTypes[0])
	}
}

// TestHandleNotifyIgnoresNotifiedAmount 通知帶的 TradeAmt 不參與入帳：綠界查詢金額與記錄相同時，
// 即使通知的 TradeAmt 不同，仍以 DB 記錄金額入帳一次。
func TestHandleNotifyIgnoresNotifiedAmount(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	params := signedNotify("1")
	params["TradeAmt"] = "999999"
	params["CheckMacValue"] = ecpay.CheckMacValue(params, testHashKey, testHashIV)

	ok, _ := svc.HandleNotify(context.Background(), params)
	if !ok {
		t.Fatal("expected notify to be accepted")
	}
	if len(wallet.creditAmounts) != 1 || wallet.creditAmounts[0] != testAmount {
		t.Fatalf("expected credit of DB amount %q, got %v", testAmount, wallet.creditAmounts)
	}
}

// TestHandleNotifyAmountMismatchRecordsAnomaly 綠界查詢確認的金額與入金記錄不同：不入帳、狀態不變，
// 記一筆 order_id 為空的金額不符異常並回 1|OK；重送不重複記錄。
func TestHandleNotifyAmountMismatchRecordsAnomaly(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	q := paidQuerier()
	q.info.TradeAmt = 999
	anomalies := &fakeAnomalyRepo{}
	svc := newTestServiceWith(enabledConf(), repo, wallet, q, anomalies)

	for i := 0; i < 2; i++ {
		ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
		if !ok || msg != "OK" {
			t.Fatalf("expected (true, OK), got (%v, %q)", ok, msg)
		}
	}
	if wallet.creditCalls != 0 || repo.confirmCalls != 0 || repo.statusDB != "pending" {
		t.Fatalf("mismatch must not credit: credit=%d confirm=%d status=%s", wallet.creditCalls, repo.confirmCalls, repo.statusDB)
	}
	if len(anomalies.rows) != 1 {
		t.Fatalf("anomalies = %v", anomalies.rows)
	}
	for _, a := range anomalies.rows {
		if a.OrderID != nil || a.Type != entity.PaymentAnomalyAmountMismatch || a.Amount != 999 ||
			a.MerchantTradeNo != testTradeNo || a.GatewayTradeNo != testGatewayTradeNo {
			t.Fatalf("anomaly = %+v", a)
		}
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
			repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
			wallet := &fakeWalletRepo{}
			q := paidQuerier()
			tt.mutate(q)
			svc := newTestServiceWith(enabledConf(), repo, wallet, q, &fakeAnomalyRepo{})

			ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
			if ok || msg != "payment not confirmed" {
				t.Fatalf("expected (false, payment not confirmed), got (%v, %q)", ok, msg)
			}
			if wallet.creditCalls != 0 || repo.confirmCalls != 0 {
				t.Fatalf("unconfirmed payment credited: credit=%d confirm=%d", wallet.creditCalls, repo.confirmCalls)
			}
		})
	}
}

// TestHandleNotifyMerchantMismatch 簽章正確但 MerchantID 不是本服務：不查詢、不入帳。
func TestHandleNotifyMerchantMismatch(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	q := paidQuerier()
	svc := newTestServiceWith(enabledConf(), repo, wallet, q, &fakeAnomalyRepo{})

	params := signedNotify("1")
	params["MerchantID"] = "3002607"
	params["CheckMacValue"] = ecpay.CheckMacValue(params, testHashKey, testHashIV)

	ok, msg := svc.HandleNotify(context.Background(), params)
	if ok || msg != "merchant mismatch" {
		t.Fatalf("expected (false, merchant mismatch), got (%v, %q)", ok, msg)
	}
	if q.calls != 0 || wallet.creditCalls != 0 {
		t.Fatalf("queries=%d credit=%d", q.calls, wallet.creditCalls)
	}
}

// TestHandleNotifySimulatedPayment 模擬付款（SimulatePaid=1）：設定未開放時不查詢、不入帳並回 1|OK；
// 開放時與一般付款相同，仍須綠界查詢確認。
func TestHandleNotifySimulatedPayment(t *testing.T) {
	simulated := signedNotify("1")
	simulated["SimulatePaid"] = "1"
	simulated["CheckMacValue"] = ecpay.CheckMacValue(simulated, testHashKey, testHashIV)

	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	q := paidQuerier()
	svc := newTestServiceWith(enabledConf(), repo, wallet, q, &fakeAnomalyRepo{})
	ok, msg := svc.HandleNotify(context.Background(), simulated)
	if !ok || msg != "OK" || q.calls != 0 || wallet.creditCalls != 0 || repo.statusDB != "pending" {
		t.Fatalf("flag off: ok=%v msg=%q queries=%d credit=%d status=%s", ok, msg, q.calls, wallet.creditCalls, repo.statusDB)
	}

	conf := enabledConf()
	conf.AllowSimulatedPaid = true
	q = paidQuerier()
	q.info.TradeStatus = "0"
	svc = newTestServiceWith(conf, repo, wallet, q, &fakeAnomalyRepo{})
	if ok, _ := svc.HandleNotify(context.Background(), simulated); ok || q.calls != 1 || wallet.creditCalls != 0 {
		t.Fatalf("flag on, unconfirmed: ok=%v queries=%d credit=%d", ok, q.calls, wallet.creditCalls)
	}
	q.info.TradeStatus = ecpay.TradeStatusPaid
	if ok, _ := svc.HandleNotify(context.Background(), simulated); !ok || wallet.creditCalls != 1 {
		t.Fatalf("flag on, confirmed: ok=%v credit=%d", ok, wallet.creditCalls)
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
			repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
			wallet := &fakeWalletRepo{}
			svc := newTestService(tt.conf, repo, wallet)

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
			if repo.confirmCalls != 0 || wallet.creditCalls != 0 {
				t.Fatalf("expected no DB/credit activity, got confirm=%d credit=%d", repo.confirmCalls, wallet.creditCalls)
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
			repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
			wallet := &fakeWalletRepo{}
			svc := newTestService(enabledConf(), repo, wallet)

			params := signedNotify("1")
			tt.mutate(params)

			ok, msg := svc.HandleNotify(context.Background(), params)
			if ok || msg != "signature mismatch" {
				t.Fatalf("expected (false, signature mismatch), got (%v, %q)", ok, msg)
			}
			if wallet.creditCalls != 0 {
				t.Fatalf("expected no credit on signature mismatch, got %d", wallet.creditCalls)
			}
		})
	}
}

// TestHandleNotifyDepositNotFound 查無對應入金記錄時回 0|deposit not found，不入帳。
func TestHandleNotifyDepositNotFound(t *testing.T) {
	repo := &fakeDepositRepo{} // 沒有任何記錄
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
	if ok || msg != "deposit not found" {
		t.Fatalf("expected (false, deposit not found), got (%v, %q)", ok, msg)
	}
	if wallet.creditCalls != 0 {
		t.Fatalf("expected no credit, got %d", wallet.creditCalls)
	}
}

// TestHandleNotifyPaymentFailed 付款失敗：標記 failed 但仍回 1|OK（避免 ECPay 無限重送），且不入帳。
func TestHandleNotifyPaymentFailed(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	ok, msg := svc.HandleNotify(context.Background(), signedNotify("0"))
	if !ok || msg != "OK" {
		t.Fatalf("expected (true, OK) for failed payment, got (%v, %q)", ok, msg)
	}
	if repo.failedCalls != 1 {
		t.Fatalf("expected UpdateFailed once, got %d", repo.failedCalls)
	}
	if wallet.creditCalls != 0 {
		t.Fatalf("expected no credit on failed payment, got %d", wallet.creditCalls)
	}
}

// TestHandleNotifyIsIdempotentOnResend 重複通知（序列）：第二次的條件式 UPDATE 影響 0 列，
// 必須冪等回 1|OK 且不再入帳。legacy 的 check-then-act + 交易外入帳在這裡會重複入帳。
func TestHandleNotifyIsIdempotentOnResend(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	for i := 0; i < 3; i++ {
		ok, msg := svc.HandleNotify(context.Background(), signedNotify("1"))
		if !ok || msg != "OK" {
			t.Fatalf("resend #%d: expected (true, OK), got (%v, %q)", i, ok, msg)
		}
	}
	if wallet.creditCalls != 1 {
		t.Fatalf("double credit on resend: expected 1 credit, got %d", wallet.creditCalls)
	}
}

// TestHandleNotifyConcurrentResendCreditsOnce 是 P0-2 的併發迴歸測試。
//
// 重現場景：ECPay 在收到 1|OK 前重送通知，兩份通知幾乎同時抵達。
// legacy 先無鎖讀狀態再 check-then-act，兩邊都會讀到 pending 而各入帳一次；
// 修正後入帳依據只有條件式 UPDATE 的 RowsAffected，兩個併發呼叫合計只能入帳一次。
func TestHandleNotifyConcurrentResendCreditsOnce(t *testing.T) {
	repo := &fakeDepositRepo{deposit: testDeposit(), statusDB: "pending"}
	wallet := &fakeWalletRepo{}
	svc := newTestService(enabledConf(), repo, wallet)

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]bool, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			ok, _ := svc.HandleNotify(context.Background(), signedNotify("1"))
			results[idx] = ok
		}(i)
	}
	close(start)
	wg.Wait()

	if !results[0] || !results[1] {
		t.Fatalf("both concurrent notifies should be acknowledged, got %v", results)
	}
	if wallet.creditCalls != 1 {
		t.Fatalf("double credit under concurrent resend: expected exactly 1 credit, got %d", wallet.creditCalls)
	}
	if repo.confirmCalls != 2 {
		t.Fatalf("expected both notifies to attempt the guarded UPDATE, got %d", repo.confirmCalls)
	}
}
