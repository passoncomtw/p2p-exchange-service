package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"p2p-exchange/pkg/tron"
)

const (
	triggerTypeScheduled = "scheduled"
	triggerTypeManual    = "manual"

	statusPending    = "pending"
	statusRunning    = "running"
	statusCompleted  = "completed"
	statusFailed     = "failed"
	statusCollecting = "collecting"
	statusAbnormal   = "abnormal"

	// minGasTRXSun 補 gas 的最小 TRX 餘額閾值（sun）。低於此值才補充。
	minGasTRXSun = int64(5_000_000) // 5 TRX
	// confirmPollInterval 等待交易確認的輪詢間隔。
	confirmPollInterval = 10 * time.Second
	// confirmTimeout 等待交易確認的逾時時間。
	confirmTimeout = 5 * time.Minute
)

// collector 資金歸集程序的核心元件。
type collector struct {
	db          *pgx.Conn
	tronClient  *tron.Client
	xprvAccount *tron.AccountExtendedPrivateKey
	cfg         *collectorConfig
}

func newCollector(ctx context.Context, cfg *collectorConfig) (*collector, error) {
	db, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect db: %w", err)
	}
	xprvAccount, err := tron.ParseAccountExtendedPrivateKey(cfg.DepositXPrv)
	if err != nil {
		return nil, fmt.Errorf("parse TRON_DEPOSIT_XPRV: %w", err)
	}
	return &collector{
		db:          db,
		tronClient:  tron.NewClient(cfg.TronGridURL, cfg.TronGridAPIKey),
		xprvAccount: xprvAccount,
		cfg:         cfg,
	}, nil
}

func (c *collector) close() {
	c.db.Close(context.Background())
}

// runScheduled 建立一筆 scheduled 請求並執行歸集。
func (c *collector) runScheduled(ctx context.Context) error {
	requestID, err := c.createRequest(ctx, triggerTypeScheduled, nil)
	if err != nil {
		return err
	}
	return c.processRequest(ctx, requestID)
}

// runManual 由後台手動觸發，以現有 requestID 執行歸集。
func (c *collector) runManual(ctx context.Context, requestID int64) error {
	return c.processRequest(ctx, requestID)
}

// processRequest 執行一次完整的資金歸集流程。
func (c *collector) processRequest(ctx context.Context, requestID int64) error {
	settings, err := c.loadSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	if err := c.updateRequestStatus(ctx, requestID, statusRunning, nil); err != nil {
		return err
	}

	addresses, err := c.loadEligibleAddresses(ctx)
	if err != nil {
		_ = c.updateRequestStatus(ctx, requestID, statusFailed, nil)
		return fmt.Errorf("load addresses: %w", err)
	}

	if err := c.updateRequestTotal(ctx, requestID, len(addresses)); err != nil {
		return err
	}

	now := time.Now()
	var completed, failed int
	for _, addr := range addresses {
		logID, logErr := c.createLog(ctx, requestID, addr.id)
		if logErr != nil {
			slog.Error("create log", "addressID", addr.id, "err", logErr)
			failed++
			continue
		}
		if collectErr := c.collectAddress(ctx, logID, addr, settings); collectErr != nil {
			slog.Error("collect address", "address", addr.address, "err", collectErr)
			failed++
		} else {
			completed++
		}
	}

	finalStatus := statusCompleted
	if failed > 0 && completed == 0 {
		finalStatus = statusFailed
	}
	_ = c.updateRequestCounts(ctx, requestID, finalStatus, completed, failed, now)
	return nil
}

type addressRow struct {
	id              int64
	address         string
	derivationIndex int64
}

type settingsRow struct {
	minUsdt        decimal.Decimal
	gasRefillTrx   decimal.Decimal
	maxRetries     int
}

func (c *collector) loadSettings(ctx context.Context) (settingsRow, error) {
	var s settingsRow
	err := c.db.QueryRow(ctx,
		`SELECT collection_min_usdt, collection_gas_refill_trx, collection_max_retries FROM system_settings WHERE id=1`,
	).Scan(&s.minUsdt, &s.gasRefillTrx, &s.maxRetries)
	return s, err
}

func (c *collector) loadEligibleAddresses(ctx context.Context) ([]addressRow, error) {
	rows, err := c.db.Query(ctx,
		`SELECT id, address, derivation_index FROM crypto_deposit_addresses WHERE chain='TRON' ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []addressRow
	for rows.Next() {
		var r addressRow
		if err := rows.Scan(&r.id, &r.address, &r.derivationIndex); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (c *collector) collectAddress(ctx context.Context, logID int64, addr addressRow, settings settingsRow) error {
	balStr, err := c.tronClient.GetTRC20Balance(ctx, addr.address, c.cfg.USDTContractAddress)
	if err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("get balance: %v", err), settings.maxRetries)
	}
	bal, err := decimal.NewFromString(balStr)
	if err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("parse balance: %v", err), settings.maxRetries)
	}

	if bal.LessThan(settings.minUsdt) {
		// 餘額不足，標記完成（無需歸集）
		return c.updateLogCompleted(ctx, logID, bal, decimal.Zero, "", "")
	}

	if err := c.updateLogBalance(ctx, logID, bal, statusCollecting); err != nil {
		return err
	}

	// 補 TRX gas
	gasTxID, err := c.ensureGas(ctx, addr.address, settings.gasRefillTrx)
	if err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("ensure gas: %v", err), settings.maxRetries)
	}
	if gasTxID != "" {
		if err := c.waitConfirmed(ctx, gasTxID); err != nil {
			return c.failLog(ctx, logID, 0, fmt.Sprintf("wait gas confirmation: %v", err), settings.maxRetries)
		}
	}

	// 派生私鑰並歸集 USDT
	privHex, err := c.xprvAccount.PrivateKeyHex(tron.ExternalBranch, uint32(addr.derivationIndex))
	if err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("derive private key: %v", err), settings.maxRetries)
	}

	amountSun, _ := tron.USDTToSun(balStr)
	collectionTxID, err := c.buildSignBroadcast(ctx, addr.address, c.cfg.HotWalletAddress, amountSun, privHex)
	if err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("build/sign/broadcast: %v", err), settings.maxRetries)
	}

	if err := c.waitConfirmed(ctx, collectionTxID); err != nil {
		return c.failLog(ctx, logID, 0, fmt.Sprintf("wait collection confirmation: %v", err), settings.maxRetries)
	}

	return c.updateLogCompleted(ctx, logID, bal, bal, gasTxID, collectionTxID)
}

func (c *collector) ensureGas(ctx context.Context, depositAddr string, refillTRX decimal.Decimal) (string, error) {
	trxBal, err := c.tronClient.GetTRXBalance(ctx, depositAddr)
	if err != nil {
		return "", fmt.Errorf("get TRX balance: %w", err)
	}
	if trxBal >= minGasTRXSun {
		return "", nil // 餘額已足
	}
	refillSun := refillTRX.Mul(decimal.NewFromInt(1_000_000)).BigInt().Int64()
	unsignedTx, err := c.tronClient.TriggerTRXTransfer(ctx, c.cfg.GasWalletAddress, depositAddr, refillSun)
	if err != nil {
		return "", fmt.Errorf("trigger TRX transfer: %w", err)
	}
	var envelope struct {
		RawDataHex string `json:"raw_data_hex"`
		TxID       string `json:"txID"`
	}
	if err := json.Unmarshal(unsignedTx.JSON, &envelope); err != nil {
		return "", fmt.Errorf("parse gas tx: %w", err)
	}
	sig, err := tron.SignRawDataHex(envelope.RawDataHex, c.cfg.GasWalletPrivateKey)
	if err != nil {
		return "", fmt.Errorf("sign gas tx: %w", err)
	}
	if err := c.tronClient.BroadcastTransaction(ctx, unsignedTx.JSON, sig); err != nil {
		return "", fmt.Errorf("broadcast gas tx: %w", err)
	}
	return envelope.TxID, nil
}

func (c *collector) buildSignBroadcast(ctx context.Context, from, to string, amountSun *big.Int, privHex string) (string, error) {
	fromAddr, err := tron.ParseAddress(from)
	if err != nil {
		return "", err
	}
	toAddr, err := tron.ParseAddress(to)
	if err != nil {
		return "", err
	}

	unsignedTx, err := c.tronClient.TriggerTRC20Transfer(ctx, from, to, c.cfg.USDTContractAddress, amountSun)
	if err != nil {
		return "", fmt.Errorf("trigger TRC20 transfer: %w", err)
	}

	want := tron.TRC20TransferExpectation{
		Owner:              fromAddr,
		Contract:           mustParseAddress(c.cfg.USDTContractAddress),
		To:                 toAddr,
		Amount:             amountSun,
		MaxFeeLimit:        tron.TRC20TransferFeeLimitSun,
		Now:                time.Now(),
		MaxExpirationAhead: 10 * time.Minute,
	}
	verified, err := tron.VerifyUnsignedTRC20Transfer(unsignedTx, want)
	if err != nil {
		return "", fmt.Errorf("verify tx: %w", err)
	}

	sig, err := tron.SignRawDataHex(verified.RawDataHex, privHex)
	if err != nil {
		return "", fmt.Errorf("sign tx: %w", err)
	}
	if err := c.tronClient.BroadcastTransaction(ctx, unsignedTx.JSON, sig); err != nil {
		return "", fmt.Errorf("broadcast tx: %w", err)
	}
	return verified.TxID, nil
}

func mustParseAddress(s string) []byte {
	b, err := tron.ParseAddress(s)
	if err != nil {
		panic("mustParseAddress: " + err.Error())
	}
	return b
}

func (c *collector) waitConfirmed(ctx context.Context, txID string) error {
	deadline := time.Now().Add(confirmTimeout)
	for time.Now().Before(deadline) {
		_, found, err := c.tronClient.GetSolidTransactionInfo(ctx, txID)
		if err != nil {
			return err
		}
		if found {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(confirmPollInterval):
		}
	}
	return fmt.Errorf("tx %s not confirmed within %s", txID, confirmTimeout)
}

// --- DB helpers ---

func (c *collector) createRequest(ctx context.Context, triggerType string, triggeredBy *int64) (int64, error) {
	var id int64
	err := c.db.QueryRow(ctx,
		`INSERT INTO fund_collection_requests (trigger_type, triggered_by, status)
		 VALUES ($1, $2, 'pending') RETURNING id`,
		triggerType, triggeredBy,
	).Scan(&id)
	return id, err
}

func (c *collector) updateRequestStatus(ctx context.Context, id int64, status string, startedAt *time.Time) error {
	if startedAt != nil {
		_, err := c.db.Exec(ctx,
			`UPDATE fund_collection_requests SET status=$1, started_at=$2 WHERE id=$3`,
			status, startedAt, id)
		return err
	}
	now := time.Now()
	_, err := c.db.Exec(ctx,
		`UPDATE fund_collection_requests SET status=$1, started_at=$2 WHERE id=$3`,
		status, now, id)
	return err
}

func (c *collector) updateRequestTotal(ctx context.Context, id int64, total int) error {
	_, err := c.db.Exec(ctx,
		`UPDATE fund_collection_requests SET total_count=$1 WHERE id=$2`, total, id)
	return err
}

func (c *collector) updateRequestCounts(ctx context.Context, id int64, status string, completed, failed int, startedAt time.Time) error {
	_, err := c.db.Exec(ctx,
		`UPDATE fund_collection_requests
		 SET status=$1, completed_count=$2, failed_count=$3, completed_at=NOW(), started_at=$4 WHERE id=$5`,
		status, completed, failed, startedAt, id)
	return err
}

func (c *collector) createLog(ctx context.Context, requestID, addressID int64) (int64, error) {
	var id int64
	err := c.db.QueryRow(ctx,
		`INSERT INTO fund_collection_logs (request_id, address_id, status) VALUES ($1,$2,'pending') RETURNING id`,
		requestID, addressID,
	).Scan(&id)
	return id, err
}

func (c *collector) updateLogBalance(ctx context.Context, logID int64, balance decimal.Decimal, status string) error {
	_, err := c.db.Exec(ctx,
		`UPDATE fund_collection_logs SET status=$1, usdt_balance=$2, updated_at=NOW() WHERE id=$3`,
		status, balance, logID)
	return err
}

func (c *collector) updateLogCompleted(ctx context.Context, logID int64, balance, amount decimal.Decimal, gasTxID, collectionTxID string) error {
	var gasPtr, colPtr *string
	if gasTxID != "" {
		gasPtr = &gasTxID
	}
	if collectionTxID != "" {
		colPtr = &collectionTxID
	}
	_, err := c.db.Exec(ctx,
		`UPDATE fund_collection_logs
		 SET status='completed', usdt_balance=$1, collection_amount=$2, gas_tx_id=$3, collection_tx_id=$4, updated_at=NOW()
		 WHERE id=$5`,
		balance, amount, gasPtr, colPtr, logID)
	return err
}

func (c *collector) failLog(ctx context.Context, logID int64, retryCount int, errMsg string, maxRetries int) error {
	finalStatus := statusFailed
	if retryCount >= maxRetries {
		finalStatus = statusAbnormal
	}
	_, dbErr := c.db.Exec(ctx,
		`UPDATE fund_collection_logs
		 SET status=$1, error_message=$2, retry_count=$3, updated_at=NOW()
		 WHERE id=$4`,
		finalStatus, errMsg, retryCount, logID)
	if dbErr != nil {
		return dbErr
	}
	return fmt.Errorf("%s", errMsg)
}
