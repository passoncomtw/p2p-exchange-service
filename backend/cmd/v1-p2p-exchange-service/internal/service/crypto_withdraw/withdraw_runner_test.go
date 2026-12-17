package cryptowithdraw_service

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// testPrivateKeyHex 測試專用私鑰（不對應任何實際資產）。
const testPrivateKeyHex = "0101010101010101010101010101010101010101010101010101010101010101"

// fakeConn 只實作 TransactCtx（直接執行 fn），其餘方法沿用內嵌的 nil 介面：
// 測試若不小心走到未預期的路徑會直接 panic，不會靜默通過。
type fakeConn struct {
	sqlx.SqlConn
}

func (c fakeConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return fn(ctx, fakeSession{})
}

type fakeSession struct {
	sqlx.Session
}

// fakeWithdrawRepo 以互斥鎖保護的欄位模擬 DB 的條件式 UPDATE 語意：
// 只有看到期望狀態的呼叫才會「異動 1 列」，其餘一律 0 列。
type fakeWithdrawRepo struct {
	cryptowithdrawrepo.CryptoWithdrawRepository

	mu           sync.Mutex
	status       string
	txHash       *string
	txExpiration *time.Time

	claimCalls   int
	recordCalls  int
	failedCalls  int
	confirmCalls int

	recordErr      error
	recordAffected *int64
	confirmErr     error
}

func (r *fakeWithdrawRepo) ClaimForSendingInTx(_ context.Context, _ sqlx.Session, _ int64) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claimCalls++
	if r.status != "approved" {
		return 0, nil
	}
	r.status = "sending"
	return 1, nil
}

// inFlight 已認領、等待鏈上結果的狀態（sending 與既有的 broadcasting）。
func inFlight(status string) bool {
	return status == "sending" || status == "broadcasting"
}

func (r *fakeWithdrawRepo) RecordSignedTxInTx(_ context.Context, _ sqlx.Session, _ int64, txHash string, expiration, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recordCalls++
	if r.recordErr != nil {
		return 0, r.recordErr
	}
	if r.recordAffected != nil {
		return *r.recordAffected, nil
	}
	if r.status != "sending" || r.txHash != nil {
		return 0, nil
	}
	r.txHash = &txHash
	r.txExpiration = &expiration
	return 1, nil
}

func (r *fakeWithdrawRepo) UpdateFailedInTx(_ context.Context, _ sqlx.Session, _ int64, _ *string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failedCalls++
	if !inFlight(r.status) {
		return 0, nil
	}
	r.status = "failed"
	return 1, nil
}

func (r *fakeWithdrawRepo) ConfirmInTx(_ context.Context, _ sqlx.Session, _ int64, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.confirmCalls++
	if r.confirmErr != nil {
		return 0, r.confirmErr
	}
	if !inFlight(r.status) {
		return 0, nil
	}
	r.status = "confirmed"
	return 1, nil
}

// snapshot 以 repo 目前的狀態組出記錄（模擬 ListBroadcasting 讀回的列）。
func (r *fakeWithdrawRepo) snapshot() *entity.CryptoWithdrawal {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := newWithdrawal()
	w.Status = r.status
	w.TxHash = r.txHash
	w.TxExpiration = r.txExpiration
	return w
}

// fakeWalletRepo 記錄扣除與解除鎖定被呼叫幾次與參數，用來驗證「不重複扣除／不重複解除鎖定」與金額拆分。
type fakeWalletRepo struct {
	walletrepo.WalletRepository

	mu            sync.Mutex
	deductCalls   int
	unfreezeCalls int

	deductReceive    decimal.Decimal
	deductFee        decimal.Decimal
	deductNetworkFee decimal.Decimal
	deductRef        string
	deductTxHash     string
	unfreezeAmount   decimal.Decimal
	unfreezeRef      string
}

func (r *fakeWalletRepo) DeductFrozenForWithdrawalInTx(_ context.Context, _ sqlx.Session, _ int64, _ string, receive, fee, networkFee decimal.Decimal, ref, txHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deductCalls++
	r.deductReceive, r.deductFee, r.deductNetworkFee, r.deductRef, r.deductTxHash = receive, fee, networkFee, ref, txHash
	return nil
}

func (r *fakeWalletRepo) UnfreezeInTx(_ context.Context, _ sqlx.Session, _ int64, _ string, amount decimal.Decimal, ref string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unfreezeCalls++
	r.unfreezeAmount, r.unfreezeRef = amount, ref
	return nil
}

var (
	hotWalletBytes, hotWalletAddr = trontest.Address(0x01)
	usdtBytes, usdtAddr           = trontest.Address(0xc0)
	recipientBytes, recipientAddr = trontest.Address(0x02)
	strangerBytes, _              = trontest.Address(0x03)
)

type harness struct {
	repo      *fakeWithdrawRepo
	wallet    *fakeWalletRepo
	runner    *TronWithdrawRunner
	node      *trontest.Node
	client    *tron.Client
	signCalls int
	mu        sync.Mutex
}

func newHarness(t *testing.T, status string) *harness {
	t.Helper()
	h := &harness{
		repo:   &fakeWithdrawRepo{status: status},
		wallet: &fakeWalletRepo{},
		node:   trontest.NewNode(),
	}
	t.Cleanup(h.node.Close)
	h.client = tron.NewClientWithHTTP(h.node.URL, "", &http.Client{Timeout: 300 * time.Millisecond})
	h.runner = &TronWithdrawRunner{
		db:           fakeConn{},
		withdrawRepo: h.repo,
		walletRepo:   h.wallet,
		cfg: &config.Config{Tron: config.TronConf{
			HotWalletAddress:    hotWalletAddr,
			HotWalletPrivateKey: testPrivateKeyHex,
			USDTContractAddress: usdtAddr,
		}},
		sign: func(rawDataHex, key string) (string, error) {
			h.mu.Lock()
			h.signCalls++
			h.mu.Unlock()
			return tron.SignRawDataHex(rawDataHex, key)
		},
		now: time.Now,
	}
	return h
}

const testOrderNo = "CW20261209000000000007"

// newWithdrawal 已通過的提幣：鎖定 25、手續費 1、網路費 0，鏈上應送出 24。
func newWithdrawal() *entity.CryptoWithdrawal {
	return &entity.CryptoWithdrawal{
		ID: 7, OrderNo: testOrderNo, UserID: 1001, Currency: usdtCurrency,
		Amount: "25.000000000000000000", Fee: "1.000000000000000000", NetworkFee: "0.000000000000000000",
		ToAddress: recipientAddr, Status: "approved",
	}
}

func (h *harness) process() {
	h.runner.processWithdrawal(context.Background(), h.client, newWithdrawal())
}

func (h *harness) settle() {
	h.runner.settleSending(context.Background(), h.client, h.repo.snapshot())
}

// assertNotSent 驗證：未簽章、未廣播、未寫入 tx_hash。
func (h *harness) assertNotSent(t *testing.T) {
	t.Helper()
	if h.signCalls != 0 {
		t.Fatalf("expected no signature, got %d", h.signCalls)
	}
	if n := h.node.CallCount(trontest.PathBroadcast); n != 0 {
		t.Fatalf("expected no broadcast, got %d", n)
	}
	if h.repo.txHash != nil {
		t.Fatalf("expected no tx_hash, got %s", *h.repo.txHash)
	}
}

// TestProcessWithdrawalHappyPath 合法流程：鏈上送出 amount - fee；簽章一次、先寫入 tx_hash 與 expiration 再廣播一次；
// 固化收據成功後扣除恰一次（送出數量與手續費分開、帶訂單編號與 tx_hash），重複確認不再扣除。
func TestProcessWithdrawalHappyPath(t *testing.T) {
	h := newHarness(t, "approved")
	var sent *big.Int
	h.node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		sent = req.Amount
		spec := trontest.LegitSpec(req, time.Now())
		return trontest.TriggerReply(spec, spec)
	})
	var broadcastTxID string
	h.node.SetBroadcast(func(body map[string]json.RawMessage) trontest.Reply {
		_ = json.Unmarshal(body["txID"], &broadcastTxID)
		if h.repo.snapshot().TxHash == nil {
			t.Error("broadcast before tx_hash was recorded")
		}
		return trontest.JSON(`{"result":true}`)
	})

	h.process()

	if h.signCalls != 1 || h.node.CallCount(trontest.PathBroadcast) != 1 {
		t.Fatalf("sign=%d broadcast=%d", h.signCalls, h.node.CallCount(trontest.PathBroadcast))
	}
	if h.repo.txHash == nil || *h.repo.txHash != broadcastTxID || h.repo.txExpiration == nil {
		t.Fatalf("recorded tx_hash=%v expiration=%v broadcast=%s", h.repo.txHash, h.repo.txExpiration, broadcastTxID)
	}
	if sent == nil || sent.Cmp(mustSun(t, "24")) != 0 {
		t.Fatalf("sent amount = %v, want 24 USDT (amount - fee)", sent)
	}
	if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 {
		t.Fatalf("status=%s unfreeze=%d", h.repo.status, h.wallet.unfreezeCalls)
	}

	h.settle() // 尚未固化
	if h.repo.status != "sending" || h.wallet.deductCalls != 0 {
		t.Fatalf("before solidified: status=%s deduct=%d", h.repo.status, h.wallet.deductCalls)
	}

	h.node.SetTxInfo(broadcastTxID, trontest.JSON(trontest.SuccessInfoJSON(broadcastTxID,
		trontest.TransferLog(usdtBytes, hotWalletBytes, recipientBytes, mustSun(t, "24")))))
	h.settle()
	_ = h.runner.confirmAndDeduct(context.Background(), newWithdrawal(), broadcastTxID, time.Now()) // 重複觸發
	if h.repo.status != "confirmed" || h.wallet.deductCalls != 1 || h.wallet.unfreezeCalls != 0 {
		t.Fatalf("status=%s deduct=%d unfreeze=%d", h.repo.status, h.wallet.deductCalls, h.wallet.unfreezeCalls)
	}
	if !h.wallet.deductReceive.Equal(decimal.NewFromInt(24)) || !h.wallet.deductFee.Equal(decimal.NewFromInt(1)) ||
		!h.wallet.deductNetworkFee.IsZero() || h.wallet.deductRef != testOrderNo || h.wallet.deductTxHash != broadcastTxID {
		t.Fatalf("deduct receive=%s fee=%s ref=%s txHash=%s", h.wallet.deductReceive, h.wallet.deductFee, h.wallet.deductRef, h.wallet.deductTxHash)
	}
}

// TestProcessWithdrawalWithNetworkFee 網路費 0.5：鏈上送出 amount - fee - networkFee = 23.5；
// 完成時扣除拆成送出數量、手續費與網路費三部分，合計等於鎖定的 25。
func TestProcessWithdrawalWithNetworkFee(t *testing.T) {
	h := newHarness(t, "approved")
	var sent *big.Int
	h.node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		sent = req.Amount
		spec := trontest.LegitSpec(req, time.Now())
		return trontest.TriggerReply(spec, spec)
	})
	withNetworkFee := func() *entity.CryptoWithdrawal {
		w := h.repo.snapshot()
		w.NetworkFee = "0.5"
		return w
	}

	w := newWithdrawal()
	w.NetworkFee = "0.5"
	h.runner.processWithdrawal(context.Background(), h.client, w)
	if sent == nil || sent.Cmp(mustSun(t, "23.5")) != 0 {
		t.Fatalf("sent amount = %v, want 23.5 USDT (amount - fee - networkFee)", sent)
	}

	txHash := *h.repo.txHash
	h.node.SetTxInfo(txHash, trontest.JSON(trontest.SuccessInfoJSON(txHash)))
	h.runner.settleSending(context.Background(), h.client, withNetworkFee())
	if h.repo.status != "confirmed" || h.wallet.deductCalls != 1 {
		t.Fatalf("status=%s deduct=%d", h.repo.status, h.wallet.deductCalls)
	}
	if !h.wallet.deductReceive.Equal(decimal.RequireFromString("23.5")) || !h.wallet.deductFee.Equal(decimal.NewFromInt(1)) ||
		!h.wallet.deductNetworkFee.Equal(decimal.RequireFromString("0.5")) {
		t.Fatalf("deduct receive=%s fee=%s networkFee=%s", h.wallet.deductReceive, h.wallet.deductFee, h.wallet.deductNetworkFee)
	}
}

// TestProcessWithdrawalSkipsUnapproved 待審核、已駁回或其他未通過的提幣：認領失敗，完全不呼叫鏈上 API、不簽章。
func TestProcessWithdrawalSkipsUnapproved(t *testing.T) {
	for _, status := range []string{"pending_review", "rejected", "pending", "confirmed", "failed"} {
		t.Run(status, func(t *testing.T) {
			h := newHarness(t, status)
			h.process()
			if calls := h.node.Calls(); len(calls) != 0 {
				t.Fatalf("expected no node calls, got %v", calls)
			}
			h.assertNotSent(t)
			if h.repo.status != status || h.wallet.unfreezeCalls != 0 {
				t.Fatalf("status=%s unfreeze=%d", h.repo.status, h.wallet.unfreezeCalls)
			}
		})
	}
}

func mustSun(t *testing.T, usdt string) *big.Int {
	t.Helper()
	v, err := tron.USDTToSun(usdt)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// TestClaimForSendingAllowsSingleWinner 同一筆已通過的提幣被兩個執行緒同時處理時，
// 條件式 UPDATE 只讓一個執行緒認領成功，鏈上廣播必定只發生一次。
func TestClaimForSendingAllowsSingleWinner(t *testing.T) {
	h := newHarness(t, "approved")

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			h.process()
		}()
	}
	close(start)
	wg.Wait()

	if h.repo.claimCalls != 2 {
		t.Fatalf("expected 2 claim attempts, got %d", h.repo.claimCalls)
	}
	if n := h.node.CallCount(trontest.PathBroadcast); n != 1 {
		t.Fatalf("double broadcast: expected exactly 1 on-chain broadcast, got %d", n)
	}
	if h.repo.recordCalls != 1 || h.signCalls != 1 {
		t.Fatalf("expected 1 record and 1 signature, got %d and %d", h.repo.recordCalls, h.signCalls)
	}
}

// TestProcessWithdrawalSkipsChainCallWhenAlreadyClaimed 認領不到時必須完全不碰鏈上 API。
func TestProcessWithdrawalSkipsChainCallWhenAlreadyClaimed(t *testing.T) {
	h := newHarness(t, "sending")
	h.process()
	if calls := h.node.Calls(); len(calls) != 0 {
		t.Fatalf("expected no node calls, got %v", calls)
	}
	h.assertNotSent(t)
}

// TestBroadcastErrorsKeepSending tx_hash 寫入後，廣播的任何錯誤都維持 sending、不解除鎖定。
func TestBroadcastErrorsKeepSending(t *testing.T) {
	tests := []struct {
		name  string
		reply trontest.Reply
	}{
		{"逾時", trontest.Reply{Body: `{"result":true}`, Delay: time.Second}},
		{"非 JSON", trontest.JSON(`<html>bad gateway</html>`)},
		{"result:false", trontest.JSON(`{"code":"SIGERROR","message":"76616c6964617465207369676e6174757265206572726f72"}`)},
		{"HTTP 500", trontest.Status(http.StatusInternalServerError)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, "approved")
			h.node.SetBroadcast(func(map[string]json.RawMessage) trontest.Reply { return tt.reply })

			h.process()

			if h.node.CallCount(trontest.PathBroadcast) != 1 {
				t.Fatalf("expected 1 broadcast attempt, got %d", h.node.CallCount(trontest.PathBroadcast))
			}
			if h.repo.status != "sending" || h.repo.txHash == nil {
				t.Fatalf("status=%s tx_hash=%v", h.repo.status, h.repo.txHash)
			}
			if h.wallet.unfreezeCalls != 0 || h.repo.failedCalls != 0 {
				t.Fatalf("unfreeze=%d failed=%d", h.wallet.unfreezeCalls, h.repo.failedCalls)
			}
		})
	}
}

// TestUnsignedTxMismatchIsNotSigned 節點回傳的未簽章交易內容或 txID 不符時：不簽、不播、不寫 tx_hash，
// 轉 failed 並解凍恰一次（尚未產生任何簽章）。
func TestUnsignedTxMismatchIsNotSigned(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(req trontest.TriggerRequest) trontest.Reply
	}{
		{"txID 不符", func(req trontest.TriggerRequest) trontest.Reply {
			spec := trontest.LegitSpec(req, time.Now())
			tx := trontest.TransactionJSON(spec, spec)
			tx["txID"] = trontest.TxID("forged")
			return trontest.TriggerReplyWith(tx)
		}},
		{"raw_data_hex 收款方被竄改（JSON 正確、txID 相符）", func(req trontest.TriggerRequest) trontest.Reply {
			spec := trontest.LegitSpec(req, time.Now())
			forged := spec
			forged.To = strangerBytes
			return trontest.TriggerReply(spec, forged)
		}},
		{"raw_data_hex 金額被竄改（JSON 正確、txID 相符）", func(req trontest.TriggerRequest) trontest.Reply {
			spec := trontest.LegitSpec(req, time.Now())
			forged := spec
			forged.Amount = mustSun(t, "2500")
			return trontest.TriggerReply(spec, forged)
		}},
		{"JSON 與 raw_data_hex 皆為其他收款方", func(req trontest.TriggerRequest) trontest.Reply {
			spec := trontest.LegitSpec(req, time.Now())
			spec.To = strangerBytes
			return trontest.TriggerReply(spec, spec)
		}},
		{"節點拒絕建立交易", func(trontest.TriggerRequest) trontest.Reply {
			return trontest.JSON(`{"result":{"code":"CONTRACT_VALIDATE_ERROR","message":"6572726f72"}}`)
		}},
		{"節點 HTTP 503", func(trontest.TriggerRequest) trontest.Reply {
			return trontest.Status(http.StatusServiceUnavailable)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, "approved")
			h.node.SetTrigger(tt.tamper)

			h.process()

			h.assertNotSent(t)
			if h.repo.recordCalls != 0 {
				t.Fatalf("expected no tx_hash write, got %d", h.repo.recordCalls)
			}
			if h.repo.status != "failed" || h.wallet.unfreezeCalls != 1 {
				t.Fatalf("status=%s unfreeze=%d", h.repo.status, h.wallet.unfreezeCalls)
			}
			// 失敗退回全額（含手續費），流水帶訂單編號。
			if !h.wallet.unfreezeAmount.Equal(decimal.NewFromInt(25)) || h.wallet.unfreezeRef != testOrderNo {
				t.Fatalf("unfreeze amount=%s ref=%s", h.wallet.unfreezeAmount, h.wallet.unfreezeRef)
			}
		})
	}
}

// TestRecordSignedTxFailureDoesNotBroadcast tx_hash 未確定寫入時不廣播，也不解凍。
func TestRecordSignedTxFailureDoesNotBroadcast(t *testing.T) {
	zero := int64(0)
	for name, setup := range map[string]func(*fakeWithdrawRepo){
		"寫入錯誤":   func(r *fakeWithdrawRepo) { r.recordErr = errors.New("db down") },
		"異動 0 列": func(r *fakeWithdrawRepo) { r.recordAffected = &zero },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "approved")
			setup(h.repo)

			h.process()

			if n := h.node.CallCount(trontest.PathBroadcast); n != 0 {
				t.Fatalf("expected no broadcast, got %d", n)
			}
			if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 {
				t.Fatalf("status=%s unfreeze=%d", h.repo.status, h.wallet.unfreezeCalls)
			}
		})
	}
}

// broadcastingWith 組出已寫入 tx_hash 與 expiration 的已認領記錄。
func broadcastingWith(h *harness, expiration time.Time) string {
	txHash := trontest.TxID("withdraw-7")
	h.repo.txHash = &txHash
	h.repo.txExpiration = &expiration
	return txHash
}

// TestSettleExpiredAndMissingUnfreezesOnce 過期加緩衝、固化區塊時間已晚於 expiration 且固化節點查無交易：
// 轉 failed 並解凍恰一次；先取固化區塊再查交易。
func TestSettleExpiredAndMissingUnfreezesOnce(t *testing.T) {
	h := newHarness(t, "sending")
	expiration := time.Now().Add(-10 * time.Minute)
	broadcastingWith(h, expiration)
	h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now().Add(-time.Minute))))

	h.settle()
	h.settle()
	h.runner.markFailedAndUnfreeze(context.Background(), newWithdrawal(), "測試失敗")

	if h.repo.status != "failed" || h.wallet.unfreezeCalls != 1 || h.wallet.deductCalls != 0 {
		t.Fatalf("status=%s unfreeze=%d deduct=%d", h.repo.status, h.wallet.unfreezeCalls, h.wallet.deductCalls)
	}
	calls := h.node.Calls()
	if len(calls) < 2 || calls[0] != trontest.PathSolidHead || calls[1] != trontest.PathInfo {
		t.Fatalf("expected solid head before tx lookup, got %v", calls)
	}
}

// TestSettleKeepsBroadcastingUntilProvablyExpired 未滿足「過期加緩衝」與「固化區塊晚於 expiration」任一條件時維持原狀。
func TestSettleKeepsBroadcastingUntilProvablyExpired(t *testing.T) {
	tests := []struct {
		name       string
		expiration time.Time
		solidAt    time.Time
	}{
		{"尚未過期", time.Now().Add(time.Minute), time.Now()},
		{"過期但未滿緩衝", time.Now().Add(-2 * time.Minute), time.Now()},
		{"固化區塊時間未晚於 expiration", time.Now().Add(-10 * time.Minute), time.Now().Add(-10 * time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, "sending")
			broadcastingWith(h, tt.expiration)
			h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, tt.solidAt)))

			h.settle()

			if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 || h.wallet.deductCalls != 0 {
				t.Fatalf("status=%s unfreeze=%d deduct=%d", h.repo.status, h.wallet.unfreezeCalls, h.wallet.deductCalls)
			}
		})
	}
}

// TestSettleQueryErrorsKeepState 任何查詢錯誤都維持原狀。
func TestSettleQueryErrorsKeepState(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
		h := newHarness(t, "sending")
		txHash := broadcastingWith(h, time.Now().Add(-10*time.Minute))
		h.node.SetSolidHead(trontest.JSON(trontest.SolidHeadJSON(500, time.Now())))
		h.node.SetTxInfo(txHash, trontest.Status(code))

		h.settle()

		if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 {
			t.Fatalf("status %d: status=%s unfreeze=%d", code, h.repo.status, h.wallet.unfreezeCalls)
		}

		h.node.SetTxInfo(txHash, trontest.JSON(`{}`))
		h.node.SetSolidHead(trontest.Status(code))
		h.settle()
		if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 {
			t.Fatalf("solid head status %d: status=%s unfreeze=%d", code, h.repo.status, h.wallet.unfreezeCalls)
		}
	}
}

// TestSettleRevertedReceiptUnfreezesWithoutDeduct 固化收據失敗（REVERT）：轉 failed 並解凍，不扣款。
func TestSettleRevertedReceiptUnfreezesWithoutDeduct(t *testing.T) {
	h := newHarness(t, "sending")
	txHash := broadcastingWith(h, time.Now().Add(time.Minute))
	h.node.SetTxInfo(txHash, trontest.JSON(trontest.FailedInfoJSON(txHash, "REVERT")))

	h.settle()
	h.settle()

	if h.repo.status != "failed" || h.wallet.unfreezeCalls != 1 || h.wallet.deductCalls != 0 {
		t.Fatalf("status=%s unfreeze=%d deduct=%d", h.repo.status, h.wallet.unfreezeCalls, h.wallet.deductCalls)
	}
}

// TestSettleWithoutTxHashIsLeftForManualCheck 已認領但沒有 tx_hash 的記錄不自動判定、不查詢節點。
func TestSettleWithoutTxHashIsLeftForManualCheck(t *testing.T) {
	h := newHarness(t, "sending")
	h.settle()
	if calls := h.node.Calls(); len(calls) != 0 {
		t.Fatalf("expected no node calls, got %v", calls)
	}
	if h.repo.status != "sending" || h.wallet.unfreezeCalls != 0 {
		t.Fatalf("status=%s unfreeze=%d", h.repo.status, h.wallet.unfreezeCalls)
	}
}

// TestMarkFailedDoesNotUnfreezeTwice 失敗處理被重複觸發時不得重複解凍（第二次的條件式 UPDATE 異動 0 列）。
func TestMarkFailedDoesNotUnfreezeTwice(t *testing.T) {
	h := newHarness(t, "sending")
	h.runner.markFailedAndUnfreeze(context.Background(), newWithdrawal(), "測試失敗")
	h.runner.markFailedAndUnfreeze(context.Background(), newWithdrawal(), "測試失敗")
	if h.wallet.unfreezeCalls != 1 {
		t.Fatalf("double unfreeze: expected 1 unfreeze call, got %d", h.wallet.unfreezeCalls)
	}
}

// TestConfirmAndDeductSkipsDeductWhenAlreadyConfirmed 同一筆已認領記錄的確認流程被觸發兩次時，
// 第二次的條件式 UPDATE 不會異動任何列，不得重複扣款。
func TestConfirmAndDeductSkipsDeductWhenAlreadyConfirmed(t *testing.T) {
	h := newHarness(t, "sending")
	for i := 0; i < 2; i++ {
		if err := h.runner.confirmAndDeduct(context.Background(), newWithdrawal(), trontest.TxID("withdraw-7"), time.Now()); err != nil {
			t.Fatalf("confirmAndDeduct #%d: %v", i+1, err)
		}
	}
	if h.repo.confirmCalls != 2 || h.wallet.deductCalls != 1 {
		t.Fatalf("confirm=%d deduct=%d", h.repo.confirmCalls, h.wallet.deductCalls)
	}
}

// TestConfirmAndDeductPropagatesConfirmError 狀態轉換失敗時不得扣款，錯誤要往上拋讓交易回滾。
func TestConfirmAndDeductPropagatesConfirmError(t *testing.T) {
	h := newHarness(t, "sending")
	h.repo.confirmErr = errors.New("update failed")
	if err := h.runner.confirmAndDeduct(context.Background(), newWithdrawal(), trontest.TxID("withdraw-7"), time.Now()); !errors.Is(err, h.repo.confirmErr) {
		t.Fatalf("expected confirm error to propagate, got: %v", err)
	}
	if h.wallet.deductCalls != 0 {
		t.Fatalf("expected no deduct when confirm failed, got %d", h.wallet.deductCalls)
	}
}

// TestPrepareRejectsAmountBeyondSixDecimals 送出數量超過 6 位小數時不建立交易（避免實際轉出數量與鎖定不符）。
func TestPrepareRejectsAmountBeyondSixDecimals(t *testing.T) {
	h := newHarness(t, "approved")
	w := newWithdrawal()
	w.Amount = "11.0000001"
	if _, err := h.runner.prepareSignedTx(context.Background(), h.client, w); err == nil || !strings.Contains(err.Error(), "0.000001") {
		t.Fatalf("expected amount precision error, got %v", err)
	}
	if h.node.CallCount(trontest.PathTrigger) != 0 || h.signCalls != 0 {
		t.Fatal("expected no trigger and no signature")
	}
}

// TestSettleLegacyBroadcastingDeductsWithoutFee 升級前已認領的 broadcasting 提幣（手續費 0）：固化收據成功後扣除全額、不寫手續費。
func TestSettleLegacyBroadcastingDeductsWithoutFee(t *testing.T) {
	h := newHarness(t, "broadcasting")
	txHash := broadcastingWith(h, time.Now().Add(time.Minute))
	h.node.SetTxInfo(txHash, trontest.JSON(trontest.SuccessInfoJSON(txHash)))
	w := h.repo.snapshot()
	w.Fee = "0"

	h.runner.settleSending(context.Background(), h.client, w)

	if h.repo.status != "confirmed" || h.wallet.deductCalls != 1 {
		t.Fatalf("status=%s deduct=%d", h.repo.status, h.wallet.deductCalls)
	}
	if !h.wallet.deductReceive.Equal(decimal.NewFromInt(25)) || !h.wallet.deductFee.IsZero() || h.wallet.deductTxHash != txHash {
		t.Fatalf("deduct receive=%s fee=%s txHash=%s", h.wallet.deductReceive, h.wallet.deductFee, h.wallet.deductTxHash)
	}
}
