package cryptowithdraw_service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/tron"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	// defaultWithdrawInterval 設定檔未給有效輪詢間隔時的預設值。
	defaultWithdrawInterval = 10 * time.Second
	// withdrawBatchSize 單輪最多處理的筆數（legacy 固定 50，這裡沿用保守上限）。
	withdrawBatchSize = 50

	// withdrawLockPrefix Redis 鎖前綴（與 legacy 相同的 key，兩邊併行時可互相排擠）。
	// 這個鎖只是減少多副本間無謂的重複嘗試，不是併發防線：
	// 真正的防線是 ClaimForBroadcastInTx 的條件式 UPDATE。
	withdrawLockPrefix = "lock:crypto_withdraw:"
	withdrawLockTTL    = 60 * time.Second

	// maxTxExpirationAhead 簽章前允許的交易有效期上限（expiration 距今不得超過此值）。
	maxTxExpirationAhead = 10 * time.Minute
	// expiredGracePeriod 交易過期後至少再等待這段時間，才以固化節點查無交易判定未上鏈。
	expiredGracePeriod = 5 * time.Minute
	// solidPastExpirationMargin 固化區塊時間須晚於 expiration 至少這段時間（涵蓋產塊間隔），
	// 才代表任何可能包含此交易的區塊都已固化。
	solidPastExpirationMargin = time.Minute
)

// TronWithdrawRunner 定時處理鏈上 USDT 提幣：
//  1. sendApproved：只認領已通過（approved）的提幣，建立並驗證交易、簽章、先寫入 tx_hash 再廣播；
//     鏈上送出數量為 amount - fee - network_fee。待審核、已駁回的提幣不會被認領，也不會觸發任何鏈上 API。
//  2. confirmSending：依固化節點的交易收據完成扣除（sending 與既有的 broadcasting），或判定失敗後全額解除鎖定。
//
// 資金完整性：
//   - 廣播前一定先用 DB 條件式 UPDATE 認領（approved → sending）並檢查 RowsAffected，
//     認領不到就完全不碰鏈上 API。鏈上轉帳不可回滾，重複廣播等於熱錢包真實多付一次錢。
//   - 簽章的位元組（raw_data_hex）必須先通過內容驗證；簽章後先持久化 tx_hash 與 expiration，
//     持久化成功才廣播。廣播之後的任何錯誤都維持 sending，由確認流程依鏈上結果決定。
//   - 只有簽章前失敗、固化收據失敗、或交易確定已過期且未上鏈時才全額解除鎖定（不收手續費與網路費）；
//     狀態轉換與解除鎖定／扣除都在同一個 DB 交易內，以條件式 UPDATE 的 RowsAffected 為唯一依據。
type TronWithdrawRunner struct {
	db           sqlx.SqlConn
	rdb          *rdb.Client
	withdrawRepo cryptowithdrawrepo.CryptoWithdrawRepository
	walletRepo   walletrepo.WalletRepository
	cfg          *config.Config
	publisher    mq.Publisher

	// sign 以熱錢包私鑰簽署 raw_data_hex；獨立成欄位讓測試能確認驗證失敗時不會簽章。
	sign func(rawDataHex, privateKeyHex string) (string, error)
	now  func() time.Time
}

func NewTronWithdrawRunner(
	db sqlx.SqlConn,
	rdbClient *rdb.Client,
	withdrawRepo cryptowithdrawrepo.CryptoWithdrawRepository,
	walletRepo walletrepo.WalletRepository,
	cfg *config.Config,
	publisher mq.Publisher,
) *TronWithdrawRunner {
	return &TronWithdrawRunner{
		db:           db,
		rdb:          rdbClient,
		withdrawRepo: withdrawRepo,
		walletRepo:   walletRepo,
		cfg:          cfg,
		publisher:    publisher,
		sign:         tron.SignRawDataHex,
		now:          time.Now,
	}
}

func (r *TronWithdrawRunner) Name() string { return "tron-withdraw" }

// Run 依設定的間隔輪詢提領佇列，直到 ctx 結束。
// Tron 未設定時直接返回，不會留下空轉的 loop。
func (r *TronWithdrawRunner) Run(ctx context.Context) {
	conf := r.cfg.Tron
	if !conf.IsEnabled() {
		logx.Info("[tron-withdraw] disabled: hot wallet not configured")
		return
	}

	client := tron.NewClient(conf.TronGridURL, conf.TronGridAPIKey)
	interval := time.Duration(conf.WithdrawIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = defaultWithdrawInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.sendApproved(ctx, client)
			r.confirmSending(ctx, client)
		}
	}
}

// sendApproved 逐筆認領並送出已通過的提幣。
// 批次開始前先查熱錢包 USDT 餘額，餘額不足的筆數直接跳過（維持 approved），下輪或熱錢包補充後自動重試。
func (r *TronWithdrawRunner) sendApproved(ctx context.Context, client *tron.Client) {
	approved, err := r.withdrawRepo.ListApproved(ctx, withdrawBatchSize)
	if err != nil {
		logx.Errorf("[tron-withdraw] ListApproved: %v", err)
		return
	}
	if len(approved) == 0 {
		return
	}

	conf := r.cfg.Tron
	hotBalStr, err := client.GetTRC20Balance(ctx, conf.HotWalletAddress, conf.USDTContractAddress)
	if err != nil {
		logx.Errorf("[tron-withdraw] get hot wallet balance: %v", err)
		return
	}
	hotBal, err := decimal.NewFromString(hotBalStr)
	if err != nil {
		logx.Errorf("[tron-withdraw] parse hot wallet balance %s: %v", hotBalStr, err)
		return
	}
	logx.Infof("[tron-withdraw] hot wallet balance %s USDT, pending %d withdrawal(s)", hotBal.StringFixed(6), len(approved))

	for _, w := range approved {
		_, _, _, receive, err := withdrawalAmounts(w)
		if err != nil {
			logx.Errorf("[tron-withdraw] id=%d parse amount: %v", w.ID, err)
			continue
		}
		if hotBal.LessThan(receive) {
			logx.Errorf("[tron-withdraw] id=%d skip: hot wallet %s USDT < required %s USDT",
				w.ID, hotBal.StringFixed(6), receive.StringFixed(6))
			continue
		}
		r.processWithdrawal(ctx, client, w)
		hotBal = hotBal.Sub(receive)
	}
}

// processWithdrawal 處理單筆提領：認領 → 建立並驗證交易、簽章 → 寫入 tx_hash → 廣播。
//
// 順序不可顛倒：DB 認領必須在任何鏈上呼叫之前完成；tx_hash 必須在廣播之前寫入。
func (r *TronWithdrawRunner) processWithdrawal(ctx context.Context, client *tron.Client, w *entity.CryptoWithdrawal) {
	// Redis 鎖僅為效能最佳化（減少多副本同時撞同一筆的無謂嘗試），
	// 取不到就讓別人處理；取得與否都不影響下面的 DB 認領是唯一防線這件事。
	if r.rdb != nil {
		unlock, err := r.rdb.AcquireLock(ctx, fmt.Sprintf("%s%d", withdrawLockPrefix, w.ID), withdrawLockTTL)
		if err != nil {
			return
		}
		defer unlock()
	}

	claimed, err := r.claimForSending(ctx, w.ID)
	if err != nil {
		logx.Errorf("[tron-withdraw] claim id=%d: %v", w.ID, err)
		return
	}
	if !claimed {
		// 已被其他流程（其他副本／上一輪）認領，或不是已通過狀態：絕不廣播。
		logx.Infof("[tron-withdraw] id=%d not claimable, skip", w.ID)
		return
	}

	signed, err := r.prepareSignedTx(ctx, client, w)
	if err != nil {
		// 尚未產生任何簽章：交易不可能上鏈，轉 failed 並解凍。
		logx.Errorf("[tron-withdraw] prepare id=%d: %v", w.ID, err)
		r.markFailedAndUnfreeze(ctx, w, fmt.Sprintf("出金準備失敗：%v", err))
		return
	}

	affected, err := r.recordSignedTx(ctx, w.ID, signed.verified, r.now())
	if err != nil || affected != 1 {
		// tx_hash 未確定寫入：不廣播。記錄維持 sending，由人工確認後處理。
		logx.Errorf("[tron-withdraw] MANUAL ACTION REQUIRED: record signed tx failed id=%d txHash=%s affected=%d: %v",
			w.ID, signed.verified.TxID, affected, err)
		return
	}

	if err := client.BroadcastTransaction(ctx, signed.tx.JSON, signed.signature); err != nil {
		// 節點可能已收到交易：維持 sending，由確認流程依固化節點結果決定扣除或解除鎖定。
		logx.Errorf("[tron-withdraw] broadcast id=%d txHash=%s: %v", w.ID, signed.verified.TxID, err)
		return
	}
	logx.Infof("[tron-withdraw] broadcast id=%d txHash=%s", w.ID, signed.verified.TxID)
}

// signedTx 通過驗證並完成簽章、尚未廣播的交易。
type signedTx struct {
	tx        *tron.UnsignedTx
	verified  *tron.VerifiedTRC20Transfer
	signature string
}

// prepareSignedTx 請節點建立交易，驗證實際被簽章的位元組內容後才簽章。
// 鏈上送出數量為 amount - fee - network_fee（使用者鎖定的總額扣除平台手續費與網路費）。回傳錯誤時保證沒有產生簽章。
func (r *TronWithdrawRunner) prepareSignedTx(ctx context.Context, client *tron.Client, w *entity.CryptoWithdrawal) (*signedTx, error) {
	conf := r.cfg.Tron

	_, _, _, receive, err := withdrawalAmounts(w)
	if err != nil {
		return nil, fmt.Errorf("parse amount %s fee %s network fee %s: %w", w.Amount, w.Fee, w.NetworkFee, err)
	}
	sunAmount, err := tron.USDTToSun(receive.String())
	if err != nil {
		return nil, fmt.Errorf("USDTToSun: %w", err)
	}
	if !tron.USDTFromSunInt(sunAmount).Equal(receive) || sunAmount.Sign() <= 0 {
		return nil, fmt.Errorf("send amount %s is not a positive multiple of 0.000001", receive)
	}
	owner, err := tron.ParseAddress(conf.HotWalletAddress)
	if err != nil {
		return nil, fmt.Errorf("hot wallet address: %w", err)
	}
	contract, err := tron.ParseAddress(conf.USDTContractAddress)
	if err != nil {
		return nil, fmt.Errorf("contract address: %w", err)
	}
	to, err := tron.ParseAddress(w.ToAddress)
	if err != nil {
		return nil, fmt.Errorf("to address: %w", err)
	}

	tx, err := client.TriggerTRC20Transfer(ctx, conf.HotWalletAddress, w.ToAddress, conf.USDTContractAddress, sunAmount)
	if err != nil {
		return nil, fmt.Errorf("TriggerTRC20Transfer: %w", err)
	}
	verified, err := tron.VerifyUnsignedTRC20Transfer(tx, tron.TRC20TransferExpectation{
		Owner:              owner,
		Contract:           contract,
		To:                 to,
		Amount:             sunAmount,
		MaxFeeLimit:        tron.TRC20TransferFeeLimitSun,
		Now:                r.now(),
		MaxExpirationAhead: maxTxExpirationAhead,
	})
	if err != nil {
		return nil, fmt.Errorf("verify unsigned tx: %w", err)
	}

	signature, err := r.sign(verified.RawDataHex, conf.HotWalletPrivateKey)
	if err != nil {
		// 不輸出底層錯誤，避免任何私鑰內容進入日誌。
		return nil, errors.New("sign raw data failed")
	}
	return &signedTx{tx: tx, verified: verified, signature: signature}, nil
}

// claimForSending 以條件式 UPDATE（WHERE status='approved'）原子認領一筆已通過的提幣。
// 回傳 true 才代表本執行緒取得了「唯一一次」送出該筆提幣的授權。
func (r *TronWithdrawRunner) claimForSending(ctx context.Context, id int64) (bool, error) {
	var affected int64
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		affected, err = r.withdrawRepo.ClaimForSendingInTx(ctx, session, id)
		return err
	})
	if err != nil {
		return false, err
	}
	if affected != 1 {
		return false, nil
	}
	appevent.BackendChanged(r.publisher, pkgws.EventCryptoWithdrawalChanged)
	return true, nil
}

// recordSignedTx 在廣播前寫入 tx_hash、tx_expiration 與 broadcast_at，回傳異動筆數。
func (r *TronWithdrawRunner) recordSignedTx(ctx context.Context, id int64, v *tron.VerifiedTRC20Transfer, at time.Time) (int64, error) {
	var affected int64
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		affected, err = r.withdrawRepo.RecordSignedTxInTx(ctx, session, id, v.TxID, v.Expiration, at)
		return err
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

// markFailedAndUnfreeze 在同一個交易內把 sending（或既有的 broadcasting）轉為 failed，並把全額鎖定退回可用（不收手續費與網路費）。
//
// 轉 failed 帶目前狀態守衛並檢查 RowsAffected：
// 只有真的完成轉換的執行緒才會解除鎖定，避免重複解除鎖定憑空放大可用餘額；
// 解除鎖定失敗時整筆回滾，記錄維持原狀態。
func (r *TronWithdrawRunner) markFailedAndUnfreeze(ctx context.Context, w *entity.CryptoWithdrawal, reason string) {
	unfrozen := false
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		amount, _, _, _, err := withdrawalAmounts(w)
		if err != nil {
			return err
		}
		affected, err := r.withdrawRepo.UpdateFailedInTx(ctx, session, w.ID, &reason)
		if err != nil || affected == 0 {
			return err
		}
		if err := r.walletRepo.UnfreezeInTx(ctx, session, w.UserID, w.Currency, amount, w.OrderNo); err != nil {
			return err
		}
		unfrozen = true
		return nil
	})
	if err != nil {
		logx.Errorf("[tron-withdraw] MANUAL ACTION REQUIRED: mark failed and unfreeze id=%d user=%d amount=%s: %v",
			w.ID, w.UserID, w.Amount, err)
		return
	}
	if !unfrozen {
		logx.Infof("[tron-withdraw] id=%d not in sending, skip unfreeze", w.ID)
		return
	}
	appevent.WalletChangedWithPush(r.publisher, w.UserID, w.Currency, "提幣失敗", "提幣訂單 "+w.OrderNo+" 失敗，款項已退回可用餘額")
	appevent.BackendChanged(r.publisher, pkgws.EventCryptoWithdrawalChanged)
	logx.Infof("[tron-withdraw] failed id=%d user=%d amount=%s unfrozen", w.ID, w.UserID, w.Amount)
}

// confirmSending 依固化節點結果處理已認領（sending 與既有的 broadcasting）的提幣。
func (r *TronWithdrawRunner) confirmSending(ctx context.Context, client *tron.Client) {
	sending, err := r.withdrawRepo.ListSending(ctx, withdrawBatchSize)
	if err != nil {
		logx.Errorf("[tron-withdraw] ListSending: %v", err)
		return
	}
	for _, w := range sending {
		r.settleSending(ctx, client, w)
	}
}

// settleSending 單筆已認領提幣的判定：
//   - 固化收據成功 → confirmed 並自鎖定額度扣除（送出數量、手續費與網路費各一筆流水）；
//   - 固化收據失敗 → failed 並全額解除鎖定；
//   - 固化節點查無交易，且已超過 expiration 加緩衝、最新固化區塊時間已晚於 expiration → failed 並全額解除鎖定；
//   - 其他情況（含任何查詢錯誤）維持原狀，下輪再判定。
func (r *TronWithdrawRunner) settleSending(ctx context.Context, client *tron.Client, w *entity.CryptoWithdrawal) {
	if w.TxHash == nil || *w.TxHash == "" {
		// 認領後尚未寫入 tx_hash（處理中或寫入失敗）：不自動判定，留待人工確認。
		logx.Errorf("[tron-withdraw] MANUAL CHECK: id=%d is %s without tx_hash", w.ID, w.Status)
		return
	}
	txHash := *w.TxHash

	// 先取固化區塊再查交易：之後才固化的區塊時間必定更晚，不會把稍後才固化的交易誤判為不存在。
	var solidHead *tron.BlockHead
	if w.TxExpiration != nil && r.now().After(w.TxExpiration.Add(expiredGracePeriod)) {
		head, err := client.GetSolidNowBlock(ctx)
		if err != nil {
			logx.Errorf("[tron-withdraw] GetSolidNowBlock id=%d: %v", w.ID, err)
			return
		}
		solidHead = head
	}

	info, found, err := client.GetSolidTransactionInfo(ctx, txHash)
	if err != nil {
		logx.Errorf("[tron-withdraw] GetSolidTransactionInfo id=%d txHash=%s: %v", w.ID, txHash, err)
		return
	}
	if found {
		switch {
		case info.Succeeded():
			if err := r.confirmAndDeduct(ctx, w, txHash, r.now()); err != nil {
				logx.Errorf("[tron-withdraw] confirm+deduct id=%d: %v", w.ID, err)
				return
			}
			logx.Infof("[tron-withdraw] confirmed id=%d user=%d amount=%s", w.ID, w.UserID, w.Amount)
		case info.Failed():
			logx.Errorf("[tron-withdraw] id=%d txHash=%s failed on chain: result=%s receipt=%s",
				w.ID, txHash, info.Result, info.Receipt.Result)
			r.markFailedAndUnfreeze(ctx, w, fmt.Sprintf("鏈上失敗：%s", info.Receipt.Result))
		default:
			logx.Errorf("[tron-withdraw] MANUAL CHECK: id=%d txHash=%s has no receipt result", w.ID, txHash)
		}
		return
	}

	if w.TxExpiration == nil {
		logx.Errorf("[tron-withdraw] MANUAL CHECK: id=%d txHash=%s not solidified and has no recorded expiration", w.ID, txHash)
		return
	}
	if solidHead == nil {
		return
	}
	solidTime := time.UnixMilli(solidHead.Timestamp)
	if !solidTime.After(w.TxExpiration.Add(solidPastExpirationMargin)) {
		return
	}
	logx.Errorf("[tron-withdraw] id=%d txHash=%s expired at %s and not on chain (solid block %d at %s)",
		w.ID, txHash, w.TxExpiration.UTC().Format(time.RFC3339), solidHead.Number, solidTime.UTC().Format(time.RFC3339))
	r.markFailedAndUnfreeze(ctx, w, "交易已過期")
}

// confirmAndDeduct 在同一個交易內完成已認領 → confirmed 的狀態轉換與鎖定額度扣除。
// 扣除總額為 amount：送出數量（amount - fee - network_fee）寫 crypto_withdraw 流水、手續費寫 fee_deduct 流水、
// 網路費寫 network_fee_deduct 流水（費用為 0 時不寫），每筆都帶提幣訂單編號與 tx_hash。
// 扣除前斷言 receive + fee + networkFee == amount，不符時整筆交易回滾（狀態維持原樣）。
//
// 條件式 UPDATE 的 RowsAffected 是唯一的扣除依據：確認流程被重複觸發（重啟、重複輪詢、多副本）時，
// 第二次的 affected 為 0，直接冪等結束，不會重複扣除；狀態轉換與扣除同屬一個交易，也不會有只成功一半的中間態。
func (r *TronWithdrawRunner) confirmAndDeduct(ctx context.Context, w *entity.CryptoWithdrawal, txHash string, confirmedAt time.Time) error {
	amount, fee, networkFee, receive, err := withdrawalAmounts(w)
	if err != nil {
		return err
	}
	deducted := false
	err = r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		affected, err := r.withdrawRepo.ConfirmInTx(ctx, session, w.ID, confirmedAt)
		if err != nil {
			return err
		}
		if affected == 0 {
			return nil
		}
		// 三筆扣除合計必須等於鎖定的 amount，否則回滾，避免多扣或少扣鎖定額度。
		if !receive.Add(fee).Add(networkFee).Equal(amount) {
			return fmt.Errorf("deduction %s + %s + %s does not equal amount %s", receive, fee, networkFee, amount)
		}
		deducted = true
		return r.walletRepo.DeductFrozenForWithdrawalInTx(ctx, session,
			w.UserID, w.Currency, receive, fee, networkFee, w.OrderNo, txHash)
	})
	if err == nil && deducted {
		appevent.WalletChangedWithPush(r.publisher, w.UserID, w.Currency, "提幣完成", "提幣訂單 "+w.OrderNo+" 已完成")
		appevent.BackendChanged(r.publisher, pkgws.EventCryptoWithdrawalChanged)
	}
	return err
}
