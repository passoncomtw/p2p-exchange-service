package entity

import (
	"time"

	"github.com/shopspring/decimal"
)

// SystemSettings 後台系統設定（system_settings 單列）。
// 法幣金額為 TWD；提幣手續費、網路費與自動通過門檻為 USDT。RateSource 為使用中的匯率來源（pkg/exchangerate.Source）。
// json tag 決定變更紀錄（system_setting_changes）保存的欄位。
type SystemSettings struct {
	PaymentTimeLimitMinutes      int64           `db:"payment_time_limit_minutes" json:"paymentTimeLimitMinutes"`
	ReleaseTimeoutMinutes        int64           `db:"release_timeout_minutes" json:"releaseTimeoutMinutes"`
	OrderMinFiat                 decimal.Decimal `db:"order_min_fiat" json:"orderMinFiat"`
	OrderMaxFiat                 decimal.Decimal `db:"order_max_fiat" json:"orderMaxFiat"`
	MaxActiveOrders              int64           `db:"max_active_orders" json:"maxActiveOrders"`
	MaxDailyCancellations        int64           `db:"max_daily_cancellations" json:"maxDailyCancellations"`
	WithdrawFee                  decimal.Decimal `db:"withdraw_fee" json:"withdrawFee"`
	WithdrawNetworkFee           decimal.Decimal `db:"withdraw_network_fee" json:"withdrawNetworkFee"`
	WithdrawAutoApproveThreshold decimal.Decimal `db:"withdraw_auto_approve_threshold" json:"withdrawAutoApproveThreshold"`
	CardDepositMinFiat           decimal.Decimal `db:"card_deposit_min_fiat" json:"cardDepositMinFiat"`
	CardDepositMaxFiat           decimal.Decimal `db:"card_deposit_max_fiat" json:"cardDepositMaxFiat"`
	RateSource                   string          `db:"rate_source" json:"rateSource"`
	CollectionMinUsdt            decimal.Decimal `db:"collection_min_usdt" json:"collectionMinUsdt"`
	CollectionGasRefillTrx       decimal.Decimal `db:"collection_gas_refill_trx" json:"collectionGasRefillTrx"`
	CollectionMaxRetries         int64           `db:"collection_max_retries" json:"collectionMaxRetries"`
	UpdatedBy                    *int64          `db:"updated_by" json:"-"`
	UpdatedAt                    time.Time       `db:"updated_at" json:"-"`
}
