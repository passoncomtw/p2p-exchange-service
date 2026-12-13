// Package systemsettingrepo 存取後台系統設定（system_settings 單列）與其變更紀錄（system_setting_changes）。
package systemsettingrepo

import (
	"context"
	"encoding/json"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

type SystemSettingRepository interface {
	// Get 讀取目前的設定；設定列不存在時回傳 sqlx.ErrNotFound。
	Get(ctx context.Context) (*entity.SystemSettings, error)
	// GetInTx 在交易內讀取目前的設定（不加鎖）；設定列不存在時回傳 sqlx.ErrNotFound。
	GetInTx(ctx context.Context, session sqlx.Session) (*entity.SystemSettings, error)
	// GetForUpdateInTx 在交易內以 FOR UPDATE 鎖定並讀取設定列，讓並發的修改依序寫入變更紀錄。
	GetForUpdateInTx(ctx context.Context, session sqlx.Session) (*entity.SystemSettings, error)
	// UpdateInTx 以整份新值取代設定並記錄操作人與時間；資料庫 CHECK 約束為最後防線。
	UpdateInTx(ctx context.Context, session sqlx.Session, s *entity.SystemSettings, operatorID int64) error
	// AppendChangeInTx 新增一筆變更紀錄（修改前後的完整設定）；應用層只新增不修改。
	AppendChangeInTx(ctx context.Context, session sqlx.Session, operatorID int64, before, after *entity.SystemSettings) error
}

const (
	settingsColumns = `payment_time_limit_minutes, release_timeout_minutes, order_min_fiat, order_max_fiat,
		max_active_orders, max_daily_cancellations, withdraw_fee, withdraw_network_fee, withdraw_auto_approve_threshold,
		card_deposit_min_fiat, card_deposit_max_fiat, rate_source,
		collection_min_usdt, collection_gas_refill_trx, collection_max_retries,
		updated_by, updated_at`

	getQuery          = `SELECT ` + settingsColumns + ` FROM system_settings WHERE id = 1`
	getForUpdateQuery = getQuery + ` FOR UPDATE`

	updateQuery = `UPDATE system_settings SET
		payment_time_limit_minutes = $1, release_timeout_minutes = $2, order_min_fiat = $3, order_max_fiat = $4,
		max_active_orders = $5, max_daily_cancellations = $6, withdraw_fee = $7, withdraw_network_fee = $8,
		withdraw_auto_approve_threshold = $9, card_deposit_min_fiat = $10, card_deposit_max_fiat = $11, rate_source = $12,
		collection_min_usdt = $13, collection_gas_refill_trx = $14, collection_max_retries = $15,
		updated_by = $16, updated_at = NOW()
		WHERE id = 1`

	appendChangeQuery = `INSERT INTO system_setting_changes (operator_id, old_values, new_values) VALUES ($1, $2::jsonb, $3::jsonb)`
)

type systemSettingRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) SystemSettingRepository {
	return &systemSettingRepository{db: db}
}

func (r *systemSettingRepository) Get(ctx context.Context) (*entity.SystemSettings, error) {
	var s entity.SystemSettings
	if err := r.db.QueryRowCtx(ctx, &s, getQuery); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *systemSettingRepository) GetInTx(ctx context.Context, session sqlx.Session) (*entity.SystemSettings, error) {
	return querySettings(ctx, session, getQuery)
}

func (r *systemSettingRepository) GetForUpdateInTx(ctx context.Context, session sqlx.Session) (*entity.SystemSettings, error) {
	return querySettings(ctx, session, getForUpdateQuery)
}

func querySettings(ctx context.Context, session sqlx.Session, query string) (*entity.SystemSettings, error) {
	var s entity.SystemSettings
	if err := session.QueryRowCtx(ctx, &s, query); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *systemSettingRepository) UpdateInTx(ctx context.Context, session sqlx.Session, s *entity.SystemSettings, operatorID int64) error {
	result, err := session.ExecCtx(ctx, updateQuery,
		s.PaymentTimeLimitMinutes, s.ReleaseTimeoutMinutes, s.OrderMinFiat, s.OrderMaxFiat,
		s.MaxActiveOrders, s.MaxDailyCancellations, s.WithdrawFee, s.WithdrawNetworkFee, s.WithdrawAutoApproveThreshold,
		s.CardDepositMinFiat, s.CardDepositMaxFiat, s.RateSource,
		s.CollectionMinUsdt, s.CollectionGasRefillTrx, s.CollectionMaxRetries,
		operatorID,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return sqlx.ErrNotFound
	}
	return nil
}

func (r *systemSettingRepository) AppendChangeInTx(ctx context.Context, session sqlx.Session, operatorID int64, before, after *entity.SystemSettings) error {
	oldValues, err := json.Marshal(before)
	if err != nil {
		return err
	}
	newValues, err := json.Marshal(after)
	if err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx, appendChangeQuery, operatorID, string(oldValues), string(newValues))
	return err
}
