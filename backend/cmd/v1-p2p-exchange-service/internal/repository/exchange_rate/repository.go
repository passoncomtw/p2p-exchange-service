// Package exchangeraterepo 存取匯率同步紀錄（exchange_rate_syncs）。紀錄只新增不修改；時間一律為資料庫時間。
package exchangeraterepo

import (
	"context"
	"database/sql"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// ActiveRate 使用中來源與其在期限內的最近一筆成功紀錄；沒有符合的紀錄時 RecordID 無效。
type ActiveRate struct {
	Source    string              `db:"active_source"`
	RecordID  sql.NullInt64       `db:"id"`
	Rate      decimal.NullDecimal `db:"rate"`
	FetchedAt *time.Time          `db:"fetched_at"`
}

type ExchangeRateRepository interface {
	// Append 新增一筆同步紀錄；fetched_at 由資料庫填入。成功列需有 Rate 與 RawRate，失敗列需有 ErrorMessage。
	Append(ctx context.Context, rec *entity.ExchangeRateSync) error
	// ActiveRate 讀取 system_settings.rate_source 與該來源最近一筆成功紀錄；
	// 該紀錄早於資料庫目前時間減 maxAgeMinutes 分鐘時視為沒有紀錄（不改用較舊或其他來源的紀錄）。
	ActiveRate(ctx context.Context, q sqlx.Session, maxAgeMinutes int) (*ActiveRate, error)
	// LatestAttempts 每個來源最近一筆紀錄（不論成敗）。
	LatestAttempts(ctx context.Context, q sqlx.Session) ([]entity.ExchangeRateSync, error)
	// LatestSuccesses 每個來源最近一筆成功紀錄。
	LatestSuccesses(ctx context.Context, q sqlx.Session) ([]entity.ExchangeRateSync, error)
}

const (
	syncColumns = `id, source, success, rate, raw_rate, error_message, fetched_at`

	appendQuery = `INSERT INTO exchange_rate_syncs (source, success, rate, raw_rate, error_message) VALUES ($1, $2, $3, $4, $5)`

	activeRateQuery = `SELECT s.rate_source AS active_source, r.id, r.rate, r.fetched_at
		FROM system_settings s
		LEFT JOIN LATERAL (
			SELECT e.id, e.rate, e.fetched_at FROM exchange_rate_syncs e
			WHERE e.source = s.rate_source AND e.success
			ORDER BY e.fetched_at DESC, e.id DESC
			LIMIT 1
		) r ON r.fetched_at >= NOW() - make_interval(mins => $1)
		WHERE s.id = 1`

	latestAttemptsQuery = `SELECT DISTINCT ON (source) ` + syncColumns + `
		FROM exchange_rate_syncs ORDER BY source, fetched_at DESC, id DESC`

	latestSuccessesQuery = `SELECT DISTINCT ON (source) ` + syncColumns + `
		FROM exchange_rate_syncs WHERE success ORDER BY source, fetched_at DESC, id DESC`
)

type exchangeRateRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) ExchangeRateRepository {
	return &exchangeRateRepository{db: db}
}

func (r *exchangeRateRepository) Append(ctx context.Context, rec *entity.ExchangeRateSync) error {
	var rate, rawRate, errorMessage any
	if rec.Rate.Valid {
		rate = rec.Rate.Decimal
	}
	if rec.RawRate.Valid {
		rawRate = rec.RawRate.Decimal
	}
	if rec.ErrorMessage.Valid {
		errorMessage = rec.ErrorMessage.String
	}
	_, err := r.db.ExecCtx(ctx, appendQuery, rec.Source, rec.Success, rate, rawRate, errorMessage)
	return err
}

func (r *exchangeRateRepository) ActiveRate(ctx context.Context, q sqlx.Session, maxAgeMinutes int) (*ActiveRate, error) {
	var row ActiveRate
	if err := q.QueryRowCtx(ctx, &row, activeRateQuery, maxAgeMinutes); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *exchangeRateRepository) LatestAttempts(ctx context.Context, q sqlx.Session) ([]entity.ExchangeRateSync, error) {
	var rows []entity.ExchangeRateSync
	if err := q.QueryRowsCtx(ctx, &rows, latestAttemptsQuery); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *exchangeRateRepository) LatestSuccesses(ctx context.Context, q sqlx.Session) ([]entity.ExchangeRateSync, error) {
	var rows []entity.ExchangeRateSync
	if err := q.QueryRowsCtx(ctx, &rows, latestSuccessesQuery); err != nil {
		return nil, err
	}
	return rows, nil
}
