package main

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// collectorConfig 資金歸集程序的設定，全部由環境變數注入。
// TRON_DEPOSIT_XPRV 是唯一需要在此程序（而非 API 服務）的私鑰材料。
type collectorConfig struct {
	// DatabaseURL PostgreSQL 連線字串（與 API 服務共用同一個 DB）。
	DatabaseURL string
	// TronGridURL TronGrid API 基底網址（例如 https://nile.trongrid.io）。
	TronGridURL string
	// TronGridAPIKey TronGrid API 金鑰（選用）。
	TronGridAPIKey string
	// USDTContractAddress USDT TRC-20 合約地址。
	USDTContractAddress string
	// HotWalletAddress 歸集目標熱錢包地址（TRON Base58）。
	HotWalletAddress string
	// GasWalletAddress 補充 TRX gas 的來源地址。
	GasWalletAddress string
	// GasWalletPrivateKey 補充 gas 錢包的私鑰（32 位元組十六進位）。
	GasWalletPrivateKey string
	// DepositXPrv 帳戶層擴充私鑰（xprv），用於派生充值地址的簽章私鑰。
	// 此程序是系統中唯一持有該值的元件；不得傳遞給 API 服務。
	DepositXPrv string
	// ConfirmationBlocks 等待確認的區塊數（預設 6）。
	ConfirmationBlocks int
	// PollIntervalSeconds 輪詢 fund_collection_requests 的間隔秒數（預設 30）。
	PollIntervalSeconds int
	// ScheduleHourUTC 每日自動歸集的 UTC 小時（預設 16，即台灣凌晨 0 時）。
	ScheduleHourUTC int
}

func loadConfig() (*collectorConfig, error) {
	c := &collectorConfig{
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		TronGridURL:         os.Getenv("TRON_GRID_URL"),
		TronGridAPIKey:      os.Getenv("TRON_GRID_API_KEY"),
		USDTContractAddress: envOrDefault("TRON_USDT_CONTRACT_ADDRESS", "TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"),
		HotWalletAddress:    os.Getenv("TRON_HOT_WALLET_ADDRESS"),
		GasWalletAddress:    os.Getenv("TRON_GAS_WALLET_ADDRESS"),
		GasWalletPrivateKey: os.Getenv("TRON_GAS_WALLET_PRIVATE_KEY"),
		DepositXPrv:         os.Getenv("TRON_DEPOSIT_XPRV"),
		ConfirmationBlocks:  envIntOrDefault("COLLECTOR_CONFIRMATION_BLOCKS", 6),
		PollIntervalSeconds: envIntOrDefault("COLLECTOR_POLL_INTERVAL_SECONDS", 30),
		ScheduleHourUTC:     envIntOrDefault("COLLECTOR_SCHEDULE_HOUR_UTC", 16),
	}
	return c, c.validate()
}

func (c *collectorConfig) validate() error {
	var errs []string
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}
	if c.TronGridURL == "" {
		errs = append(errs, "TRON_GRID_URL is required")
	}
	if c.HotWalletAddress == "" {
		errs = append(errs, "TRON_HOT_WALLET_ADDRESS is required")
	}
	if c.GasWalletAddress == "" {
		errs = append(errs, "TRON_GAS_WALLET_ADDRESS is required")
	}
	if c.GasWalletPrivateKey == "" {
		errs = append(errs, "TRON_GAS_WALLET_PRIVATE_KEY is required")
	}
	if c.DepositXPrv == "" {
		errs = append(errs, "TRON_DEPOSIT_XPRV is required")
	}
	if len(errs) > 0 {
		return errors.New("collector config: " + strings.Join(errs, "; "))
	}
	return nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envIntOrDefault(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
