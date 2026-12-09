package cryptowithdraw_service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
)

// validTronAddress 一個通過 Base58Check 檢查碼的 Tron 地址（測試網格式相同）。
const validTronAddress = "TLa2f6VPqDgRE67v1736s7bJ8Ray5wYjU7"

type createSpyRepo struct {
	cryptowithdrawrepo.CryptoWithdrawRepository

	pendingReview int64
	created       *entity.CryptoWithdrawal
	autoApprove   bool
	calls         int
	countCalls    int
}

func (r *createSpyRepo) CountPendingReviewByUserInTx(context.Context, sqlx.Session, int64) (int64, error) {
	r.countCalls++
	return r.pendingReview, nil
}

func (r *createSpyRepo) CreateInTx(_ context.Context, _ sqlx.Session, w *entity.CryptoWithdrawal, autoApprove bool) (*entity.CryptoWithdrawal, error) {
	r.calls++
	created := *w
	created.ID = 99
	created.OrderNo = "CW20261209000000000099"
	created.Status = entity.CryptoWithdrawStatusPendingReview
	if autoApprove {
		created.Status = entity.CryptoWithdrawStatusApproved
	}
	r.created = &created
	r.autoApprove = autoApprove
	return &created, nil
}

type freezeSpyWallet struct {
	walletrepo.WalletRepository

	lockCalls    int
	frozenAmount string
	frozenRef    string
	calls        int
	err          error
}

func (w *freezeSpyWallet) LockInTx(context.Context, sqlx.Session, int64, string) error {
	w.lockCalls++
	return nil
}

func (w *freezeSpyWallet) FreezeInTx(_ context.Context, _ sqlx.Session, _ int64, _ string, amount string, ref string) error {
	w.calls++
	w.frozenAmount = amount
	w.frozenRef = ref
	return w.err
}

type fakeSettings struct {
	systemsettingrepo.SystemSettingRepository
	fee, threshold string
}

func (f fakeSettings) GetInTx(context.Context, sqlx.Session) (*entity.SystemSettings, error) {
	return &entity.SystemSettings{
		WithdrawFee:                  decimal.RequireFromString(f.fee),
		WithdrawAutoApproveThreshold: decimal.RequireFromString(f.threshold),
	}, nil
}

func newTestService(repo *createSpyRepo, wallet *freezeSpyWallet) CryptoWithdrawService {
	return &cryptoWithdrawService{db: fakeConn{}, walletRepo: wallet, repo: repo,
		settingRepo: fakeSettings{fee: "1", threshold: "100"}}
}

func requireAppError(t *testing.T, err error, code int) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("expected %d AppError, got %v", code, err)
	}
}

// TestRequestWithdrawRejectsInvalidInput 無效輸入必須在動到資金之前就被擋下。
func TestRequestWithdrawRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		toAddress   string
		amount      string
		expectedFee string
	}{
		{name: "空地址", toAddress: "", amount: "50"},
		{name: "空金額", toAddress: validTronAddress, amount: ""},
		{name: "非法地址", toAddress: "not-a-tron-address", amount: "50"},
		{name: "金額為零", toAddress: validTronAddress, amount: "0"},
		{name: "負數金額", toAddress: validTronAddress, amount: "-50"},
		{name: "科學記號", toAddress: validTronAddress, amount: "1e3"},
		{name: "低於最低額", toAddress: validTronAddress, amount: "9.99"},
		{name: "超過 6 位小數", toAddress: validTronAddress, amount: "10.0000001"},
		{name: "expectedFee 格式錯誤", toAddress: validTronAddress, amount: "50", expectedFee: "abc"},
		{name: "expectedFee 為負", toAddress: validTronAddress, amount: "50", expectedFee: "-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &createSpyRepo{}
			wallet := &freezeSpyWallet{}
			svc := newTestService(repo, wallet)

			_, err := svc.RequestWithdraw(context.Background(), 1001, tt.toAddress, tt.amount, tt.expectedFee)
			requireAppError(t, err, 400)
			if wallet.lockCalls != 0 || wallet.calls != 0 || repo.calls != 0 {
				t.Fatalf("expected no lock/freeze/create on invalid input, got lock=%d freeze=%d create=%d",
					wallet.lockCalls, wallet.calls, repo.calls)
			}
		})
	}
}

// TestRequestWithdrawLocksWalletAndCreatesWithFee 正常路徑：先鎖錢包、以正規化數量建單並保存手續費，
// 鎖定流水的 ref 為提幣訂單編號，回應帶預估到帳。
func TestRequestWithdrawLocksWalletAndCreatesWithFee(t *testing.T) {
	repo := &createSpyRepo{}
	wallet := &freezeSpyWallet{}
	svc := newTestService(repo, wallet)

	resp, err := svc.RequestWithdraw(context.Background(), 1001, "  "+validTronAddress+"  ", " 25.50 ", "1.0")
	if err != nil {
		t.Fatalf("RequestWithdraw: %v", err)
	}
	if wallet.lockCalls != 1 || wallet.calls != 1 || repo.calls != 1 {
		t.Fatalf("lock=%d freeze=%d create=%d", wallet.lockCalls, wallet.calls, repo.calls)
	}
	if wallet.frozenAmount != "25.5" || repo.created.Amount != "25.5" || repo.created.Fee != "1" {
		t.Fatalf("frozen=%q created amount=%q fee=%q", wallet.frozenAmount, repo.created.Amount, repo.created.Fee)
	}
	if wallet.frozenRef != repo.created.OrderNo || repo.created.ToAddress != validTronAddress || repo.created.Currency != usdtCurrency {
		t.Fatalf("ref=%q created=%+v", wallet.frozenRef, repo.created)
	}
	if resp.ID != 99 || resp.OrderNo != repo.created.OrderNo || resp.Status != "processing" ||
		resp.Amount != "25.5" || resp.Fee != "1" || resp.ReceiveAmount != "24.5" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// TestRequestWithdrawThresholdBoundary 數量等於門檻自動通過；超過門檻（即使只多 0.000001）待審核。
func TestRequestWithdrawThresholdBoundary(t *testing.T) {
	tests := []struct {
		amount      string
		autoApprove bool
		status      string
	}{
		{"99.999999", true, "processing"},
		{"100", true, "processing"},
		{"100.000001", false, "reviewing"},
		{"5000", false, "reviewing"},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			repo := &createSpyRepo{}
			svc := newTestService(repo, &freezeSpyWallet{})
			resp, err := svc.RequestWithdraw(context.Background(), 1001, validTronAddress, tt.amount, "")
			if err != nil {
				t.Fatal(err)
			}
			if repo.autoApprove != tt.autoApprove || resp.Status != tt.status {
				t.Fatalf("autoApprove=%v status=%s, want %v %s", repo.autoApprove, resp.Status, tt.autoApprove, tt.status)
			}
			// 只有需要審核時才計算待審核筆數。
			if (repo.countCalls == 1) == tt.autoApprove {
				t.Fatalf("countCalls=%d autoApprove=%v", repo.countCalls, tt.autoApprove)
			}
		})
	}
}

// TestRequestWithdrawPendingReviewLimit 待審核已達 3 筆時，需審核的提幣被拒絕且不鎖定；自動通過的不受限。
func TestRequestWithdrawPendingReviewLimit(t *testing.T) {
	repo := &createSpyRepo{pendingReview: maxPendingReviewPerUser}
	wallet := &freezeSpyWallet{}
	svc := newTestService(repo, wallet)

	_, err := svc.RequestWithdraw(context.Background(), 1001, validTronAddress, "150", "")
	requireAppError(t, err, 400)
	if wallet.calls != 0 || repo.calls != 0 {
		t.Fatalf("freeze=%d create=%d", wallet.calls, repo.calls)
	}

	if _, err := svc.RequestWithdraw(context.Background(), 1001, validTronAddress, "50", ""); err != nil {
		t.Fatalf("auto-approved withdrawal should not be limited: %v", err)
	}
}

// TestRequestWithdrawFeeChecks 手續費與預期不符回 409；數量不大於手續費回 400；兩者都不建單也不鎖定。
func TestRequestWithdrawFeeChecks(t *testing.T) {
	for name, tc := range map[string]struct {
		fee, amount, expectedFee string
		code                     int
	}{
		"手續費已變更":  {fee: "1", amount: "50", expectedFee: "2", code: 409},
		"數量等於手續費": {fee: "10", amount: "10", code: 400},
		"數量小於手續費": {fee: "12", amount: "11", code: 400},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &createSpyRepo{}
			wallet := &freezeSpyWallet{}
			svc := &cryptoWithdrawService{db: fakeConn{}, walletRepo: wallet, repo: repo,
				settingRepo: fakeSettings{fee: tc.fee, threshold: "100"}}
			_, err := svc.RequestWithdraw(context.Background(), 1001, validTronAddress, tc.amount, tc.expectedFee)
			requireAppError(t, err, tc.code)
			if wallet.calls != 0 || repo.calls != 0 {
				t.Fatalf("freeze=%d create=%d", wallet.calls, repo.calls)
			}
		})
	}
}

// TestRequestWithdrawPropagatesFreezeError 餘額不足時錯誤語意要保留（整筆交易回滾，提幣不成立）。
func TestRequestWithdrawPropagatesFreezeError(t *testing.T) {
	repo := &createSpyRepo{}
	wallet := &freezeSpyWallet{err: apierrors.New(400, "insufficient balance")}
	svc := newTestService(repo, wallet)

	_, err := svc.RequestWithdraw(context.Background(), 1001, validTronAddress, "50", "")
	requireAppError(t, err, 400)
}

// TestPublicStatusMapping 內部狀態對外只呈現審核中、處理中、已完成、已駁回、失敗。
func TestPublicStatusMapping(t *testing.T) {
	for internal, want := range map[string]string{
		"pending_review": "reviewing",
		"approved":       "processing",
		"sending":        "processing",
		"broadcasting":   "processing",
		"confirmed":      "completed",
		"rejected":       "rejected",
		"failed":         "failed",
	} {
		if got := publicStatus(internal); got != want {
			t.Errorf("publicStatus(%s) = %s, want %s", internal, got, want)
		}
	}
}
