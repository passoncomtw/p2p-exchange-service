package cryptodeposit_service

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/tron"
)

const (
	// tronScannerLastTsKey 掃描游標（毫秒時間戳）的 Redis key。
	// 刻意與 legacy job 使用完全相同的 key：兩邊共用同一組游標，
	// 部署上任一時刻只會有一邊在跑，切換時不會重掃或漏掃。
	tronScannerLastTsKey = "tron:scanner:last_ts"
	// tronScannerLookbackMs 游標不存在時的回溯區間（5 分鐘）。
	tronScannerLookbackMs = int64(5 * 60 * 1000)
	// tronScannerCursorTTL 游標的保存期限。
	tronScannerCursorTTL = 30 * 24 * time.Hour

	// defaultScanInterval 設定檔未給有效掃描間隔時的預設值。
	defaultScanInterval = 30 * time.Second
	// pendingBatchSize 單輪最多處理的 pending 筆數。
	pendingBatchSize = 100

	usdtCurrency = "USDT"
	// ledgerTypeCryptoDeposit 鏈上充值的帳本類型（與 legacy 相同）。
	ledgerTypeCryptoDeposit = "crypto_deposit"

	statusConfirmed = "confirmed"
)

// TronScannerRunner 定時掃描平台熱錢包的 TRC-20 入帳交易：
//  1. scanDeposits：以清單發現交易雜湊，逐筆向固化節點取收據驗證後建檔並入帳。
//  2. confirmPendingDeposits：以同樣的驗證處理既有的 pending 記錄。
//
// 入帳依據只有固化節點的交易收據：合約執行成功、由設定的 USDT 合約發出、
// 收款方為平台地址的 Transfer 事件，金額取事件 data。清單欄位只用來發現交易雜湊。
//
// 資金完整性：任何「狀態轉換 + 入帳」都在同一個 DB 交易內完成，
// 並以條件式 UPDATE 的 RowsAffected 或 tx_hash UNIQUE 作為唯一入帳依據，重複觸發不會重複入帳。
type TronScannerRunner struct {
	db          sqlx.SqlConn
	rdb         *rdb.Client
	depositRepo cryptodepositrepo.CryptoDepositRepository
	walletRepo  walletrepo.WalletRepository
	userRepo    userrepo.UserRepository
	cfg         *config.Config
	// cursorKey 掃描游標的 Redis key。
	cursorKey string
}

func NewTronScannerRunner(
	db sqlx.SqlConn,
	rdbClient *rdb.Client,
	depositRepo cryptodepositrepo.CryptoDepositRepository,
	walletRepo walletrepo.WalletRepository,
	userRepo userrepo.UserRepository,
	cfg *config.Config,
) *TronScannerRunner {
	return &TronScannerRunner{
		db:          db,
		rdb:         rdbClient,
		depositRepo: depositRepo,
		walletRepo:  walletRepo,
		userRepo:    userRepo,
		cfg:         cfg,
		cursorKey:   tronScannerLastTsKey,
	}
}

func (r *TronScannerRunner) Name() string { return "tron-scanner" }

// Run 依設定的間隔輪詢鏈上交易，直到 ctx 結束。
// Tron 未設定時直接返回，不會留下空轉的 loop。
func (r *TronScannerRunner) Run(ctx context.Context) {
	conf := r.cfg.Tron
	if !conf.IsEnabled() {
		logx.Info("[tron-scanner] disabled: hot wallet not configured")
		return
	}

	client := tron.NewClient(conf.TronGridURL, conf.TronGridAPIKey)
	interval := time.Duration(conf.ScanIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = defaultScanInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.scanDeposits(ctx, client)
			r.confirmPendingDeposits(ctx, client)
		}
	}
}

// scanDeposits 從游標時間起取完所有分頁的入帳清單，逐筆處理後推進游標。
// 任何一筆未處理完成（查詢錯誤、尚未固化、DB 錯誤）時，游標不越過該筆的區塊時間。
func (r *TronScannerRunner) scanDeposits(ctx context.Context, client *tron.Client) {
	conf := r.cfg.Tron
	targets, err := r.depositTargets()
	if err != nil {
		logx.Errorf("[tron-scanner] invalid tron config: %v", err)
		return
	}
	minTs := r.lastScanTsMs(ctx)

	transfers, err := client.GetIncomingTRC20Transfers(ctx, conf.HotWalletAddress, conf.USDTContractAddress, minTs)
	if err != nil {
		logx.Errorf("[tron-scanner] GetIncomingTRC20Transfers error: %v", err)
		return
	}

	next := nextScanCursor(minTs, transfers, func(tx tron.TRC20Transfer) error {
		return r.processTransfer(ctx, client, targets, tx.TransactionID)
	})
	if next > minTs {
		r.setLastScanTs(ctx, next)
	}
}

// nextScanCursor 逐筆處理清單（同一交易雜湊只處理一次），回傳新的游標：
// 全部處理完成時為最大區塊時間 + 1；有未完成的筆時為其中最小的區塊時間（下輪會再取到該筆）。
func nextScanCursor(minTs int64, transfers []tron.TRC20Transfer, process func(tron.TRC20Transfer) error) int64 {
	results := map[string]error{}
	maxTs := minTs - 1
	blockedTs := int64(-1)
	for _, tx := range transfers {
		err, done := results[tx.TransactionID]
		if !done {
			err = process(tx)
			results[tx.TransactionID] = err
			if err != nil {
				logx.Errorf("[tron-scanner] tx %s not processed, will retry: %v", tx.TransactionID, err)
			}
		}
		if err != nil {
			if blockedTs < 0 || tx.BlockTimestamp < blockedTs {
				blockedTs = tx.BlockTimestamp
			}
			continue
		}
		if tx.BlockTimestamp > maxTs {
			maxTs = tx.BlockTimestamp
		}
	}
	if blockedTs >= 0 {
		return blockedTs
	}
	return maxTs + 1
}

// depositTargets 解析設定的 USDT 合約與平台收款地址（21 位元組）。
func (r *TronScannerRunner) depositTargets() (depositTargets, error) {
	contract, err := tron.ParseAddress(r.cfg.Tron.USDTContractAddress)
	if err != nil {
		return depositTargets{}, fmt.Errorf("USDTContractAddress: %w", err)
	}
	to, err := tron.ParseAddress(r.cfg.Tron.HotWalletAddress)
	if err != nil {
		return depositTargets{}, fmt.Errorf("HotWalletAddress: %w", err)
	}
	return depositTargets{contract: contract, to: to}, nil
}

type depositTargets struct {
	contract []byte
	to       []byte
}

// verifiedDeposit 固化收據驗證通過、可入帳的充值。
type verifiedDeposit struct {
	userID int64
	amount string
	from   string
	memo   string
}

// errSkipDeposit 交易已確定不入帳（非本平台的轉入、執行失敗、無有效 memo 等），視為已處理。
var errSkipDeposit = errors.New("not creditable")

// verifyDeposit 以固化節點的收據與交易本體驗證一筆充值。
// 回傳 errSkipDeposit 代表確定不入帳；其他錯誤代表需於下輪重試。
func (r *TronScannerRunner) verifyDeposit(ctx context.Context, client *tron.Client, targets depositTargets, txID string) (*verifiedDeposit, error) {
	info, found, err := client.GetSolidTransactionInfo(ctx, txID)
	if err != nil {
		return nil, fmt.Errorf("GetSolidTransactionInfo: %w", err)
	}
	if !found {
		return nil, errNotSolidified
	}
	if !info.Succeeded() {
		logx.Infof("[tron-scanner] tx %s: execution not successful (result=%q receipt=%q), skip", txID, info.Result, info.Receipt.Result)
		return nil, errSkipDeposit
	}
	credit := info.TRC20TransfersTo(targets.contract, targets.to)
	if credit.Events == 0 {
		logx.Infof("[tron-scanner] tx %s: no USDT Transfer to platform address, skip", txID)
		return nil, errSkipDeposit
	}
	if credit.Amount.Cmp(maxDepositSun) > 0 {
		logx.Errorf("[tron-scanner] MANUAL CHECK: tx %s amount %s exceeds storable range", txID, credit.Amount)
		return nil, errSkipDeposit
	}

	tx, found, err := client.GetSolidTransaction(ctx, txID)
	if err != nil {
		return nil, fmt.Errorf("GetSolidTransaction: %w", err)
	}
	if !found {
		return nil, errNotSolidified
	}
	memo, err := tx.Memo()
	if err != nil {
		logx.Infof("[tron-scanner] tx %s: %v, skip", txID, err)
		return nil, errSkipDeposit
	}

	// memo 無法對應到使用者時只記錄不入帳（人工處理），不建立無主的充值記錄。
	userID, err := parseMemoToUserID(memo)
	if err != nil {
		logx.Infof("[tron-scanner] tx %s: unmatched memo %q, skip", txID, memo)
		return nil, errSkipDeposit
	}
	if _, err := r.userRepo.FindByID(ctx, userID); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			logx.Infof("[tron-scanner] tx %s: user %d not found, skip", txID, userID)
			return nil, errSkipDeposit
		}
		return nil, fmt.Errorf("FindByID: %w", err)
	}

	from := ""
	if addr, err := tron.BytesToTronBase58(credit.From); err == nil {
		from = addr
	}
	return &verifiedDeposit{
		userID: userID,
		amount: tron.USDTFromSunInt(credit.Amount).StringFixed(money.Scale),
		from:   from,
		memo:   memo,
	}, nil
}

// errNotSolidified 交易尚未固化，下輪重試。
var errNotSolidified = errors.New("transaction not solidified yet")

// maxDepositSun 單筆充值金額上限（最小單位），對應 NUMERIC(38,18) 可存放的整數位數。
var maxDepositSun = new(big.Int).Exp(big.NewInt(10), big.NewInt(26), nil)

// processTransfer 處理單筆鏈上交易：去重、驗證固化收據、建檔並入帳。
// 回傳 nil 代表已處理完成（已入帳、已存在或確定不入帳）。
func (r *TronScannerRunner) processTransfer(ctx context.Context, client *tron.Client, targets depositTargets, txID string) error {
	if !tron.IsTxID(txID) {
		logx.Errorf("[tron-scanner] invalid transaction id %q in list, skip", txID)
		return nil
	}
	// 主要去重路徑：寫入前先查既有記錄（DB 的 tx_hash UNIQUE 是最後一道防線）。
	existing, err := r.depositRepo.FindByTxHash(ctx, txID)
	if err != nil && !errors.Is(err, sqlx.ErrNotFound) {
		return fmt.Errorf("FindByTxHash: %w", err)
	}
	if existing != nil {
		return nil
	}

	v, err := r.verifyDeposit(ctx, client, targets, txID)
	if errors.Is(err, errSkipDeposit) {
		return nil
	}
	if err != nil {
		return err
	}

	confirmedAt := time.Now()
	memo := v.memo
	createdID, err := r.createConfirmedDeposit(ctx, &entity.CryptoDeposit{
		UserID:      v.userID,
		Currency:    usdtCurrency,
		Amount:      v.amount,
		TxHash:      txID,
		FromAddress: v.from,
		Memo:        &memo,
		Status:      statusConfirmed,
		ConfirmedAt: &confirmedAt,
	})
	if err != nil {
		// tx_hash 撞 UNIQUE：同一筆鏈上交易已被處理過，整筆交易已回滾（沒有重複入帳）。
		if errors.Is(err, cryptodepositrepo.ErrDuplicateTxHash) {
			logx.Infof("[tron-scanner] tx %s already recorded, skip", txID)
			return nil
		}
		return fmt.Errorf("create and credit deposit: %w", err)
	}

	logx.Infof("[tron-scanner] recorded deposit id=%d user=%d amount=%s status=%s",
		createdID, v.userID, v.amount, statusConfirmed)
	return nil
}

// createConfirmedDeposit 在同一個交易內建立「已確認」的充值記錄並入帳。
// 拆成單一交易是為了避免 legacy 的缺陷模式：建檔成功後才在交易外入帳，
// 中途失敗會留下已確認卻未入帳的記錄，重跑時又會重複入帳。
func (r *TronScannerRunner) createConfirmedDeposit(ctx context.Context, deposit *entity.CryptoDeposit) (int64, error) {
	var createdID int64
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		created, err := r.depositRepo.CreateInTx(ctx, session, deposit)
		if err != nil {
			return err
		}
		createdID = created.ID
		return r.walletRepo.DepositWithLedgerTypeInTx(ctx, session,
			created.UserID, created.Currency, created.Amount, ledgerTypeCryptoDeposit, "")
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}

// confirmPendingDeposits 以固化收據重新驗證既有的 pending 記錄：
// 驗證結果與記錄的使用者、金額一致才轉為 confirmed 並入帳；不一致時只記錄，留待人工處理。
func (r *TronScannerRunner) confirmPendingDeposits(ctx context.Context, client *tron.Client) {
	pending, err := r.depositRepo.ListPending(ctx, pendingBatchSize)
	if err != nil {
		logx.Errorf("[tron-scanner] ListPending: %v", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	targets, err := r.depositTargets()
	if err != nil {
		logx.Errorf("[tron-scanner] invalid tron config: %v", err)
		return
	}

	for _, d := range pending {
		v, err := r.verifyDeposit(ctx, client, targets, d.TxHash)
		if errors.Is(err, errSkipDeposit) {
			logx.Errorf("[tron-scanner] MANUAL CHECK: pending deposit %d tx %s is not creditable", d.ID, d.TxHash)
			continue
		}
		if err != nil {
			continue
		}
		if !sameDeposit(d, v) {
			logx.Errorf("[tron-scanner] MANUAL CHECK: pending deposit %d differs from chain receipt (user=%d amount=%s)",
				d.ID, v.userID, v.amount)
			continue
		}

		if err := r.confirmAndCredit(ctx, d, time.Now()); err != nil {
			logx.Errorf("[tron-scanner] confirm+credit deposit %d: %v", d.ID, err)
			continue
		}
		logx.Infof("[tron-scanner] confirmed deposit id=%d user=%d amount=%s", d.ID, d.UserID, d.Amount)
	}
}

// sameDeposit 比對 pending 記錄與固化收據驗證結果的使用者與金額。
func sameDeposit(d *entity.CryptoDeposit, v *verifiedDeposit) bool {
	recorded, err := decimal.NewFromString(d.Amount)
	if err != nil {
		return false
	}
	verified, err := decimal.NewFromString(v.amount)
	if err != nil {
		return false
	}
	return d.UserID == v.userID && recorded.Equal(verified)
}

// confirmAndCredit 在同一個交易內完成 pending → confirmed 的狀態轉換與入帳。
//
// 條件式 UPDATE（WHERE status='pending'）的 RowsAffected 是唯一的入帳依據：
// 確認流程被重複觸發（Job 重啟、重複輪詢、legacy/v1 併行）時，第二次的 affected 為 0，
// 直接冪等結束，不會重複入帳；狀態轉換與入帳同屬一個交易，也不會有只成功一半的中間態。
func (r *TronScannerRunner) confirmAndCredit(ctx context.Context, d *entity.CryptoDeposit, confirmedAt time.Time) error {
	return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		affected, err := r.depositRepo.ConfirmInTx(ctx, session, d.ID, confirmedAt)
		if err != nil {
			return err
		}
		if affected == 0 {
			return nil
		}
		return r.walletRepo.DepositWithLedgerTypeInTx(ctx, session,
			d.UserID, d.Currency, d.Amount, ledgerTypeCryptoDeposit, "")
	})
}

// lastScanTsMs 讀取掃描游標；Redis 未設定或游標不存在時回溯固定區間。
func (r *TronScannerRunner) lastScanTsMs(ctx context.Context) int64 {
	fallback := time.Now().UnixMilli() - tronScannerLookbackMs
	if r.rdb == nil {
		return fallback
	}
	val, found, err := r.rdb.Get(ctx, r.cursorKey)
	if err != nil || !found {
		return fallback
	}
	ts, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return fallback
	}
	return ts
}

// setLastScanTs 推進掃描游標。
func (r *TronScannerRunner) setLastScanTs(ctx context.Context, tsMs int64) {
	if r.rdb == nil {
		return
	}
	if err := r.rdb.Set(ctx, r.cursorKey, strconv.FormatInt(tsMs, 10), tronScannerCursorTTL); err != nil {
		logx.Errorf("[tron-scanner] set cursor: %v", err)
	}
}

// parseMemoToUserID 把鏈上 memo（8 位十六進位）解析回 userID，與 depositMemo 對應。
func parseMemoToUserID(memo string) (int64, error) {
	memo = strings.TrimSpace(memo)
	if memo == "" {
		return 0, fmt.Errorf("empty memo")
	}
	userID, err := strconv.ParseInt(memo, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid hex memo %q: %w", memo, err)
	}
	if userID <= 0 {
		return 0, fmt.Errorf("memo %q parsed to non-positive userID %d", memo, userID)
	}
	return userID, nil
}
