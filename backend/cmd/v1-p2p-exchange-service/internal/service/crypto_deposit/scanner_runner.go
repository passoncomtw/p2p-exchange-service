package cryptodeposit_service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/tron"
)

const (
	// hotWalletCursorName 熱錢包 memo 掃描在 crypto_deposit_scan_cursors 的游標名稱。
	hotWalletCursorName = "tron:hot_wallet"
	// legacyHotWalletCursorKey 先前存放熱錢包掃描游標的 Redis key；DB 尚無熱錢包游標時沿用其值一次。
	legacyHotWalletCursorKey = "tron:scanner:last_ts"
	// hotWalletInitialLookback DB 與 Redis 皆無熱錢包游標時的回看區間。
	hotWalletInitialLookback = 24 * time.Hour
	// scanOverlap 每次查詢清單時自游標再往前回看的固定區間，涵蓋清單索引延遲；重疊部分以 DB 去重。
	scanOverlap = 10 * time.Minute

	// scannerLockKey 限制同一時間只有一個實例執行掃描的 Redis 鎖（正確性仍由 DB 唯一鍵保證）。
	scannerLockKey = "lock:tron-scanner"
	// scannerLockTTL 掃描鎖的存活時間，須長於單輪掃描時間。
	scannerLockTTL = 10 * time.Minute

	// defaultScanInterval 設定檔未給有效掃描間隔時的預設值。
	defaultScanInterval = 60 * time.Second
	// defaultAddressScanBatch 設定檔未給有效批次上限時，每輪掃描的專屬地址數。
	defaultAddressScanBatch = 100
	// pendingBatchSize 單輪最多處理的 pending 筆數。
	pendingBatchSize = 100

	usdtCurrency = "USDT"
	// ledgerTypeCryptoDeposit 鏈上充值的帳本類型。
	ledgerTypeCryptoDeposit = "crypto_deposit"

	statusConfirmed = "confirmed"

	// depositOrderNoPrefix 充值訂單編號前綴；編號為前綴 + 日期（UTC，YYYYMMDD）+ 12 位亂數。
	depositOrderNoPrefix = "CD"
	// depositOrderNoSuffixRange 充值訂單編號亂數後綴的範圍（12 位）。
	depositOrderNoSuffixRange = 1_000_000_000_000
)

// 無法自動入帳的原因（crypto_deposit_anomalies.reason）。
const (
	anomalyInvalidMemo      = "invalid_memo"
	anomalyUnknownUser      = "unknown_user"
	anomalyAmountOutOfRange = "amount_out_of_range"
)

// TronScannerRunner 定時掃描鏈上 USDT 轉入並入帳：
//  1. scanHotWallet：熱錢包以 memo 對應使用者的轉入（過渡用途）。
//  2. scanDepositAddresses：使用者專屬地址的轉入，每輪依最後掃描時間由舊到新取一批地址。
//  3. confirmPendingDeposits：以同樣的驗證處理既有的 pending 記錄。
//
// 入帳依據只有固化節點的交易收據：合約執行成功、由設定的 USDT 合約發出、
// 收款方為該收款地址的 Transfer 事件，金額取事件 data。清單欄位只用來發現交易雜湊。
//
// 資金完整性：建立充值訂單、增加可用額度與寫帳本在同一個 DB 交易內完成；
// 以 UNIQUE(tx_hash, deposit_address) 或條件式 UPDATE 的 RowsAffected 作為唯一入帳依據，
// 重複觸發或多個實例並發處理同一筆時只會入帳一次。
type TronScannerRunner struct {
	db          sqlx.SqlConn
	rdb         *rdb.Client
	depositRepo cryptodepositrepo.CryptoDepositRepository
	addressRepo cryptodepositaddressrepo.CryptoDepositAddressRepository
	walletRepo  walletrepo.WalletRepository
	userRepo    userrepo.UserRepository
	allocator   *DepositAddressAllocator
	cfg         *config.Config
	publisher   mq.Publisher

	// hotWalletCursor 熱錢包掃描游標名稱；legacyCursorKey 首次沿用的 Redis 游標 key；lockKey 掃描鎖 key。
	hotWalletCursor string
	legacyCursorKey string
	lockKey         string
	// addressBatch 每輪掃描的專屬地址數上限。
	addressBatch int
	now          func() time.Time
}

func NewTronScannerRunner(
	db sqlx.SqlConn,
	rdbClient *rdb.Client,
	depositRepo cryptodepositrepo.CryptoDepositRepository,
	addressRepo cryptodepositaddressrepo.CryptoDepositAddressRepository,
	walletRepo walletrepo.WalletRepository,
	userRepo userrepo.UserRepository,
	allocator *DepositAddressAllocator,
	cfg *config.Config,
	publisher mq.Publisher,
) *TronScannerRunner {
	batch := cfg.Tron.DepositAddressScanBatch
	if batch <= 0 {
		batch = defaultAddressScanBatch
	}
	return &TronScannerRunner{
		db:              db,
		rdb:             rdbClient,
		depositRepo:     depositRepo,
		addressRepo:     addressRepo,
		walletRepo:      walletRepo,
		userRepo:        userRepo,
		allocator:       allocator,
		cfg:             cfg,
		publisher:       publisher,
		hotWalletCursor: hotWalletCursorName,
		legacyCursorKey: legacyHotWalletCursorKey,
		lockKey:         scannerLockKey,
		addressBatch:    batch,
		now:             time.Now,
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
			r.runRound(ctx, client)
		}
	}
}

// runRound 取得掃描鎖後執行一輪掃描；鎖被其他實例持有時略過本輪。
// Redis 故障時 AcquireLock 降級為不加鎖，正確性由 DB 唯一鍵保證。
func (r *TronScannerRunner) runRound(ctx context.Context, client *tron.Client) {
	if r.rdb != nil {
		unlock, err := r.rdb.AcquireLock(ctx, r.lockKey, scannerLockTTL)
		if err != nil {
			logx.Infof("[tron-scanner] another instance is scanning, skip this round")
			return
		}
		defer unlock()
	}
	r.scanHotWallet(ctx, client)
	r.scanDepositAddresses(ctx, client)
	r.confirmPendingDeposits(ctx, client)
}

// nextScanCursor 逐筆處理清單（同一交易雜湊只處理一次），回傳新的游標：
// 全部處理完成時為 max(cursor, 最大區塊時間 + 1)；有未完成的筆時為其中最小的區塊時間（下輪會再取到該筆）。
func nextScanCursor(cursor int64, transfers []tron.TRC20Transfer, process func(tron.TRC20Transfer) error) int64 {
	results := map[string]error{}
	maxTs := cursor - 1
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

// scanQueryStart 清單查詢起點：游標往前回看固定重疊區間，不小於 0。
func scanQueryStart(cursorMs int64) int64 {
	start := cursorMs - scanOverlap.Milliseconds()
	if start < 0 {
		return 0
	}
	return start
}

// ---------- 熱錢包 memo 掃描（過渡） ----------

// scanHotWallet 從熱錢包游標起取完所有分頁的入帳清單，逐筆處理後推進 DB 游標。
func (r *TronScannerRunner) scanHotWallet(ctx context.Context, client *tron.Client) {
	targets, err := r.platformTargets()
	if err != nil {
		logx.Errorf("[tron-scanner] invalid tron config: %v", err)
		return
	}
	cursor, err := r.hotWalletCursorMs(ctx)
	if err != nil {
		logx.Errorf("[tron-scanner] read hot wallet cursor: %v", err)
		return
	}

	transfers, err := client.GetIncomingTRC20Transfers(ctx, r.cfg.Tron.HotWalletAddress, "", scanQueryStart(cursor))
	if err != nil {
		logx.Errorf("[tron-scanner] hot wallet transfer list: %v", err)
		return
	}
	logx.Infof("[tron-scanner] hot wallet scan: cursor=%d count=%d", cursor, len(transfers))

	next := nextScanCursor(cursor, transfers, func(tx tron.TRC20Transfer) error {
		return r.processHotWalletTransfer(ctx, client, targets, tx.TransactionID)
	})
	if err := r.depositRepo.SaveScanCursor(ctx, r.hotWalletCursor, next); err != nil {
		logx.Errorf("[tron-scanner] save hot wallet cursor: %v", err)
	}
}

// hotWalletCursorMs 讀取熱錢包游標：DB 優先；DB 尚無游標時沿用先前 Redis 游標的值，兩者皆無時回看固定區間。
// 查詢失敗回傳錯誤（本輪不掃描），避免以錯誤的起點略過交易。
func (r *TronScannerRunner) hotWalletCursorMs(ctx context.Context) (int64, error) {
	cursor, found, err := r.depositRepo.GetScanCursor(ctx, r.hotWalletCursor)
	if err != nil {
		return 0, err
	}
	if found {
		return cursor, nil
	}
	fallback := r.now().Add(-hotWalletInitialLookback).UnixMilli()
	if r.rdb == nil {
		return fallback, nil
	}
	val, found, err := r.rdb.Get(ctx, r.legacyCursorKey)
	if err != nil {
		return 0, fmt.Errorf("read legacy cursor: %w", err)
	}
	if !found {
		return fallback, nil
	}
	legacy, err := strconv.ParseInt(val, 10, 64)
	if err != nil || legacy < 0 || legacy > r.now().UnixMilli() {
		return fallback, nil
	}
	return legacy, nil
}

// platformTargets 解析設定的 USDT 合約與熱錢包地址（21 位元組）。
func (r *TronScannerRunner) platformTargets() (platformTargets, error) {
	contract, err := tron.ParseAddress(r.cfg.Tron.USDTContractAddress)
	if err != nil {
		return platformTargets{}, fmt.Errorf("USDTContractAddress: %w", err)
	}
	hot, err := tron.ParseAddress(r.cfg.Tron.HotWalletAddress)
	if err != nil {
		return platformTargets{}, fmt.Errorf("HotWalletAddress: %w", err)
	}
	trusted, err := parseTrustedContracts(r.cfg.Tron.TrustedDepositContracts, contract)
	if err != nil {
		return platformTargets{}, fmt.Errorf("TrustedDepositContracts: %w", err)
	}
	return platformTargets{contract: contract, hotWallet: hot, trustedContracts: trusted}, nil
}

// parseTrustedContracts 解析信任合約清單；未設定時回傳 fallback（即 USDTContractAddress）。
func parseTrustedContracts(addrs []string, fallback []byte) ([][]byte, error) {
	if len(addrs) == 0 {
		return [][]byte{fallback}, nil
	}
	result := make([][]byte, 0, len(addrs))
	for _, addr := range addrs {
		b, err := tron.ParseAddress(addr)
		if err != nil {
			return nil, fmt.Errorf("parse %q: %w", addr, err)
		}
		result = append(result, b)
	}
	return result, nil
}

type platformTargets struct {
	contract         []byte
	hotWallet        []byte
	trustedContracts [][]byte
}

// verifiedDeposit 固化收據驗證通過、可入帳的充值。
type verifiedDeposit struct {
	userID int64
	amount string
	from   string
	memo   string
}

// errSkipDeposit 交易已確定不入帳（非本平台的轉入、執行失敗、平台地址轉入等），視為已處理。
var errSkipDeposit = errors.New("not creditable")

// errNotSolidified 交易尚未固化，下輪重試。
var errNotSolidified = errors.New("transaction not solidified yet")

// anomalyError 交易已確定發生但無法自動入帳，須寫入 crypto_deposit_anomalies 後視為已處理。
type anomalyError struct {
	reason    string
	amountRaw string
}

func (e *anomalyError) Error() string { return "not creditable: " + e.reason }

// maxDepositSun 單筆充值金額上限（最小單位），對應 NUMERIC(38,18) 可存放的整數位數。
var maxDepositSun = new(big.Int).Exp(big.NewInt(10), big.NewInt(26), nil)

// solidCredit 取固化收據中由任一信任合約發出、收款方為 to 的 Transfer 事件合計。
// 尚未固化或查詢失敗回傳需重試的錯誤；執行失敗或沒有符合事件回傳 errSkipDeposit；
// 金額超出可存範圍回傳 anomalyError。
func solidCredit(ctx context.Context, client *tron.Client, contracts [][]byte, to []byte, txID string) (tron.TRC20Credit, error) {
	info, found, err := client.GetSolidTransactionInfo(ctx, txID)
	if err != nil {
		return tron.TRC20Credit{}, fmt.Errorf("GetSolidTransactionInfo: %w", err)
	}
	if !found {
		return tron.TRC20Credit{}, errNotSolidified
	}
	if !info.Succeeded() {
		logx.Infof("[tron-scanner] tx %s: execution not successful (result=%q receipt=%q), skip", txID, info.Result, info.Receipt.Result)
		return tron.TRC20Credit{}, errSkipDeposit
	}
	for _, contract := range contracts {
		credit := info.TRC20TransfersTo(contract, to)
		if credit.Events > 0 {
			if credit.Amount.Cmp(maxDepositSun) > 0 {
				return tron.TRC20Credit{}, &anomalyError{reason: anomalyAmountOutOfRange, amountRaw: credit.Amount.String()}
			}
			return credit, nil
		}
	}
	logx.Infof("[tron-scanner] tx %s: no trusted TRC20 Transfer to the deposit address, skip", txID)
	return tron.TRC20Credit{}, errSkipDeposit
}

// verifyHotWalletDeposit 以固化節點的收據與交易本體驗證一筆熱錢包 memo 充值。
// 回傳 errSkipDeposit 代表確定不入帳；anomalyError 代表確定不入帳且須記錄；其他錯誤代表需於下輪重試。
func (r *TronScannerRunner) verifyHotWalletDeposit(ctx context.Context, client *tron.Client, targets platformTargets, txID string) (*verifiedDeposit, error) {
	credit, err := solidCredit(ctx, client, targets.trustedContracts, targets.hotWallet, txID)
	if err != nil {
		return nil, err
	}
	fromPlatform, err := r.fromPlatformAddress(ctx, credit.Senders, targets.hotWallet)
	if err != nil {
		return nil, err
	}
	if fromPlatform {
		logx.Infof("[tron-scanner] tx %s: transfer from a platform address, skip", txID)
		return nil, errSkipDeposit
	}

	tx, found, err := client.GetSolidTransaction(ctx, txID)
	if err != nil {
		return nil, fmt.Errorf("GetSolidTransaction: %w", err)
	}
	if !found {
		return nil, errNotSolidified
	}
	amountRaw := credit.Amount.String()
	memo, err := tx.Memo()
	if err != nil {
		return nil, &anomalyError{reason: anomalyInvalidMemo, amountRaw: amountRaw}
	}
	userID, err := parseMemoToUserID(memo)
	if err != nil {
		return nil, &anomalyError{reason: anomalyInvalidMemo, amountRaw: amountRaw}
	}
	if _, err := r.userRepo.FindByID(ctx, userID); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, &anomalyError{reason: anomalyUnknownUser, amountRaw: amountRaw}
		}
		return nil, fmt.Errorf("FindByID: %w", err)
	}

	return &verifiedDeposit{
		userID: userID,
		amount: tron.USDTFromSunInt(credit.Amount).StringFixed(money.Scale),
		from:   encodeAddress(credit.From),
		memo:   memo,
	}, nil
}

// fromPlatformAddress 任一符合事件的轉出方為熱錢包或已配發的專屬地址時回傳 true（平台內部轉帳不入帳）。
func (r *TronScannerRunner) fromPlatformAddress(ctx context.Context, senders [][]byte, hotWallet []byte) (bool, error) {
	for _, sender := range senders {
		if bytes.Equal(sender, hotWallet) {
			return true, nil
		}
		encoded, err := tron.BytesToTronBase58(sender)
		if err != nil {
			continue
		}
		allocated, err := r.addressRepo.IsAllocated(ctx, encoded)
		if err != nil {
			return false, fmt.Errorf("IsAllocated: %w", err)
		}
		if allocated {
			return true, nil
		}
	}
	return false, nil
}

// processHotWalletTransfer 處理單筆熱錢包轉入：去重、驗證固化收據與 memo、建檔並入帳。
// 回傳 nil 代表已處理完成（已入帳、已存在、確定不入帳或已記錄為無法入帳）。
func (r *TronScannerRunner) processHotWalletTransfer(ctx context.Context, client *tron.Client, targets platformTargets, txID string) error {
	if !tron.IsTxID(txID) {
		logx.Errorf("[tron-scanner] invalid transaction id %q in list, skip", txID)
		return nil
	}
	if done, err := r.alreadyRecorded(ctx, txID, ""); err != nil || done {
		return err
	}

	v, err := r.verifyHotWalletDeposit(ctx, client, targets, txID)
	if err != nil {
		return r.resolveUncreditable(ctx, txID, r.cfg.Tron.HotWalletAddress, err)
	}
	memo := v.memo
	return r.recordAndCredit(ctx, &entity.CryptoDeposit{
		UserID:      v.userID,
		Currency:    usdtCurrency,
		Amount:      v.amount,
		TxHash:      txID,
		FromAddress: v.from,
		Memo:        &memo,
	})
}

// ---------- 專屬地址掃描 ----------

// scanDepositAddresses 依最後掃描時間由舊到新取一批專屬地址逐一掃描；單一地址失敗不影響其他地址。
// 地址配發未啟用時不掃描。
func (r *TronScannerRunner) scanDepositAddresses(ctx context.Context, client *tron.Client) {
	if r.allocator == nil || !r.allocator.Enabled() {
		return
	}
	contract, err := tron.ParseAddress(r.cfg.Tron.USDTContractAddress)
	if err != nil {
		logx.Errorf("[tron-scanner] invalid tron config: USDTContractAddress: %v", err)
		return
	}
	rows, err := r.addressRepo.ListForScan(ctx, r.addressBatch)
	if err != nil {
		logx.Errorf("[tron-scanner] list deposit addresses: %v", err)
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		r.scanDepositAddress(ctx, client, contract, row)
	}
}

// scanDepositAddress 掃描單一專屬地址：先以目前 xpub 重新派生核對地址列，不符則略過且不入帳；
// 核對通過後自游標（尚未掃描時為配發時間）回看重疊區間取完清單，逐筆處理後推進該地址的游標。
func (r *TronScannerRunner) scanDepositAddress(ctx context.Context, client *tron.Client, contract []byte, row *entity.CryptoDepositAddressScan) {
	if err := r.allocator.verifyRow(row.AddressRow()); err != nil {
		logx.Errorf("[tron-scanner] MANUAL CHECK: deposit address row id=%d index=%d does not match the configured xpub, skipped",
			row.ID, row.DerivationIndex)
		r.markAddressScanned(ctx, row.ID, nil)
		return
	}
	to, err := tron.ParseAddress(row.Address)
	if err != nil {
		logx.Errorf("[tron-scanner] MANUAL CHECK: deposit address row id=%d is not a valid address, skipped", row.ID)
		r.markAddressScanned(ctx, row.ID, nil)
		return
	}

	cursor := row.CreatedAt.UnixMilli()
	if row.ScanCursorMs != nil {
		cursor = *row.ScanCursorMs
	}
	transfers, err := client.GetIncomingTRC20Transfers(ctx, row.Address, r.cfg.Tron.USDTContractAddress, scanQueryStart(cursor))
	if err != nil {
		logx.Errorf("[tron-scanner] deposit address id=%d transfer list: %v", row.ID, err)
		r.markAddressScanned(ctx, row.ID, nil)
		return
	}

	next := nextScanCursor(cursor, transfers, func(tx tron.TRC20Transfer) error {
		return r.processAddressTransfer(ctx, client, contract, to, row, tx.TransactionID)
	})
	r.markAddressScanned(ctx, row.ID, &next)
}

func (r *TronScannerRunner) markAddressScanned(ctx context.Context, id int64, cursorMs *int64) {
	if err := r.addressRepo.MarkScanned(ctx, id, cursorMs); err != nil {
		logx.Errorf("[tron-scanner] save deposit address id=%d scan state: %v", id, err)
	}
}

// processAddressTransfer 處理單筆專屬地址轉入：去重、驗證固化收據、建檔並入帳給該地址的使用者。
func (r *TronScannerRunner) processAddressTransfer(ctx context.Context, client *tron.Client, contract, to []byte, row *entity.CryptoDepositAddressScan, txID string) error {
	if !tron.IsTxID(txID) {
		logx.Errorf("[tron-scanner] invalid transaction id %q in list, skip", txID)
		return nil
	}
	if done, err := r.alreadyRecorded(ctx, txID, row.Address); err != nil || done {
		return err
	}

	credit, err := solidCredit(ctx, client, [][]byte{contract}, to, txID)
	if err != nil {
		return r.resolveUncreditable(ctx, txID, row.Address, err)
	}
	return r.recordAndCredit(ctx, &entity.CryptoDeposit{
		UserID:         row.UserID,
		Currency:       usdtCurrency,
		Amount:         tron.USDTFromSunInt(credit.Amount).StringFixed(money.Scale),
		TxHash:         txID,
		DepositAddress: row.Address,
		FromAddress:    encodeAddress(credit.From),
	})
}

// ---------- 共用：去重、建檔入帳、無法入帳處理 ----------

// alreadyRecorded 寫入前先查既有記錄（DB 的 UNIQUE(tx_hash, deposit_address) 是最後一道防線）。
func (r *TronScannerRunner) alreadyRecorded(ctx context.Context, txID, depositAddress string) (bool, error) {
	_, err := r.depositRepo.FindByTxHashAndAddress(ctx, txID, depositAddress)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sqlx.ErrNotFound) {
		return false, nil
	}
	return false, fmt.Errorf("FindByTxHashAndAddress: %w", err)
}

// resolveUncreditable 依驗證錯誤決定處理結果：確定不入帳回傳 nil；無法入帳者寫入紀錄後回傳 nil
// （寫入失敗回傳錯誤，下輪重試）；其他錯誤原樣回傳（下輪重試）。
func (r *TronScannerRunner) resolveUncreditable(ctx context.Context, txID, toAddress string, err error) error {
	if errors.Is(err, errSkipDeposit) {
		return nil
	}
	var anomaly *anomalyError
	if !errors.As(err, &anomaly) {
		return err
	}
	logx.Errorf("[tron-scanner] MANUAL CHECK: tx %s to %s not creditable: %s", txID, toAddress, anomaly.reason)
	if recErr := r.depositRepo.RecordAnomaly(ctx, &entity.CryptoDepositAnomaly{
		TxHash:    txID,
		ToAddress: toAddress,
		Reason:    anomaly.reason,
		AmountRaw: anomaly.amountRaw,
	}); recErr != nil {
		return fmt.Errorf("record anomaly: %w", recErr)
	}
	return nil
}

// recordAndCredit 建立已確認的充值訂單並入帳；同一筆已存在（撞唯一鍵）時整筆回滾並視為已處理。
func (r *TronScannerRunner) recordAndCredit(ctx context.Context, deposit *entity.CryptoDeposit) error {
	now := r.now()
	deposit.OrderNo = newDepositOrderNo(now)
	deposit.Status = statusConfirmed
	deposit.ConfirmedAt = &now

	created, err := r.createConfirmedDeposit(ctx, deposit)
	if err != nil {
		if errors.Is(err, cryptodepositrepo.ErrDuplicateTxHash) {
			logx.Infof("[tron-scanner] tx %s to %q already recorded, skip", deposit.TxHash, deposit.DepositAddress)
			return nil
		}
		return fmt.Errorf("create and credit deposit: %w", err)
	}
	r.notifyCredited(created)
	logx.Infof("[tron-scanner] recorded deposit id=%d order=%s user=%d amount=%s",
		created.ID, created.OrderNo, created.UserID, created.Amount)
	return nil
}

// createConfirmedDeposit 在同一個交易內建立「已確認」的充值訂單並入帳；
// 帳本的 ref_order_no 為充值訂單編號、tx_hash 為鏈上交易雜湊。
func (r *TronScannerRunner) createConfirmedDeposit(ctx context.Context, deposit *entity.CryptoDeposit) (*entity.CryptoDeposit, error) {
	var created *entity.CryptoDeposit
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		row, err := r.depositRepo.CreateInTx(ctx, session, deposit)
		if err != nil {
			return err
		}
		created = row
		return r.walletRepo.DepositWithTxHashInTx(ctx, session,
			row.UserID, row.Currency, row.Amount, ledgerTypeCryptoDeposit, row.OrderNo, row.TxHash)
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// newDepositOrderNo 產生充值訂單編號："CD" + 日期（UTC，YYYYMMDD）+ 12 位亂數。
func newDepositOrderNo(now time.Time) string {
	return fmt.Sprintf("%s%s%012d", depositOrderNoPrefix, now.UTC().Format("20060102"), rand.Int64N(depositOrderNoSuffixRange))
}

func encodeAddress(addr []byte) string {
	encoded, err := tron.BytesToTronBase58(addr)
	if err != nil {
		return ""
	}
	return encoded
}

// ---------- 既有 pending 記錄 ----------

// confirmPendingDeposits 以固化收據重新驗證既有的 pending 記錄（皆為熱錢包 memo 充值）：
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
	targets, err := r.platformTargets()
	if err != nil {
		logx.Errorf("[tron-scanner] invalid tron config: %v", err)
		return
	}

	for _, d := range pending {
		if d.DepositAddress != "" {
			logx.Errorf("[tron-scanner] MANUAL CHECK: pending deposit %d has a deposit address", d.ID)
			continue
		}
		v, err := r.verifyHotWalletDeposit(ctx, client, targets, d.TxHash)
		var anomaly *anomalyError
		if errors.Is(err, errSkipDeposit) || errors.As(err, &anomaly) {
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

		if err := r.confirmAndCredit(ctx, d, r.now()); err != nil {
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
// 確認流程被重複觸發時，第二次的 affected 為 0，直接冪等結束，不會重複入帳；
// 狀態轉換與入帳同屬一個交易，也不會有只成功一半的中間態。
func (r *TronScannerRunner) confirmAndCredit(ctx context.Context, d *entity.CryptoDeposit, confirmedAt time.Time) error {
	credited := false
	err := r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		affected, err := r.depositRepo.ConfirmInTx(ctx, session, d.ID, confirmedAt)
		if err != nil {
			return err
		}
		if affected == 0 {
			return nil
		}
		credited = true
		return r.walletRepo.DepositWithTxHashInTx(ctx, session,
			d.UserID, d.Currency, d.Amount, ledgerTypeCryptoDeposit, d.OrderNo, d.TxHash)
	})
	if err == nil && credited {
		r.notifyCredited(d)
	}
	return err
}

// notifyCredited 通知使用者鏈上充值已入帳。
func (r *TronScannerRunner) notifyCredited(d *entity.CryptoDeposit) {
	appevent.WalletChangedWithPush(r.publisher, d.UserID, d.Currency, "充值已入帳", "充值訂單 "+d.OrderNo+" 已入帳")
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
