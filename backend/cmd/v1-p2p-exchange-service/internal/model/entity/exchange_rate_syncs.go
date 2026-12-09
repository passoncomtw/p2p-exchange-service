package entity

import (
	"database/sql"
	"time"

	"github.com/shopspring/decimal"
)

// ExchangeRateSync 一次匯率同步的結果（exchange_rate_syncs），只新增不修改。
// 成功列有 Rate（1 USDT 可換多少 TWD）與 RawRate（端點原始值）；失敗列只有 ErrorMessage。
type ExchangeRateSync struct {
	ID           int64               `db:"id"`
	Source       string              `db:"source"`
	Success      bool                `db:"success"`
	Rate         decimal.NullDecimal `db:"rate"`
	RawRate      decimal.NullDecimal `db:"raw_rate"`
	ErrorMessage sql.NullString      `db:"error_message"`
	FetchedAt    time.Time           `db:"fetched_at"`
}
