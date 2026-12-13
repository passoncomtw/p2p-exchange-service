package entity

import (
	"time"

	"github.com/shopspring/decimal"
)

// FundCollectionRequest 一次資金歸集觸發（排程或後台手動），對應 fund_collection_requests 表。
type FundCollectionRequest struct {
	ID             int64      `db:"id"`
	TriggerType    string     `db:"trigger_type"`
	TriggeredBy    *int64     `db:"triggered_by"`
	Status         string     `db:"status"`
	TotalCount     int64      `db:"total_count"`
	CompletedCount int64      `db:"completed_count"`
	FailedCount    int64      `db:"failed_count"`
	StartedAt      *time.Time `db:"started_at"`
	CompletedAt    *time.Time `db:"completed_at"`
	CreatedAt      time.Time  `db:"created_at"`
}

// FundCollectionLog 單筆充值地址的歸集記錄，對應 fund_collection_logs 表。
// Status 流程：pending → collecting → completed | failed | abnormal。
// abnormal 表示已達最大重試次數。
type FundCollectionLog struct {
	ID               int64            `db:"id"`
	RequestID        int64            `db:"request_id"`
	AddressID        int64            `db:"address_id"`
	Status           string           `db:"status"`
	USDTBalance      *decimal.Decimal `db:"usdt_balance"`
	CollectionAmount *decimal.Decimal `db:"collection_amount"`
	GasTxID          *string          `db:"gas_tx_id"`
	CollectionTxID   *string          `db:"collection_tx_id"`
	RetryCount       int64            `db:"retry_count"`
	ErrorMessage     *string          `db:"error_message"`
	CreatedAt        time.Time        `db:"created_at"`
	UpdatedAt        time.Time        `db:"updated_at"`
}
