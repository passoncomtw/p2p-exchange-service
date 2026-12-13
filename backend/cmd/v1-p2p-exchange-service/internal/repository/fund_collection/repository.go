// Package fundcollectionrepo 提供資金歸集請求與記錄的查詢（唯讀）。
package fundcollectionrepo

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const requestColumns = `id, trigger_type, triggered_by, status, total_count, completed_count, failed_count, started_at, completed_at, created_at`
const logColumns = `id, request_id, address_id, status, usdt_balance, collection_amount, gas_tx_id, collection_tx_id, retry_count, error_message, created_at, updated_at`

// FundCollectionRepository 查詢 fund_collection_requests 與 fund_collection_logs（唯讀）。
type FundCollectionRepository interface {
	// ListRequests 依建立時間倒序分頁列出歸集請求。
	ListRequests(ctx context.Context, limit, offset int64) ([]*entity.FundCollectionRequest, error)
	// CountRequests 回傳歸集請求總數。
	CountRequests(ctx context.Context) (int64, error)
	// GetRequest 以 id 查詢單筆歸集請求；查無資料時回傳 sqlx.ErrNotFound。
	GetRequest(ctx context.Context, id int64) (*entity.FundCollectionRequest, error)
	// ListLogs 查詢指定請求的所有地址歸集記錄。
	ListLogs(ctx context.Context, requestID int64) ([]*FundCollectionLogWithAddress, error)
	// CreateManualRequest 建立手動觸發的歸集請求，回傳新 id。
	CreateManualRequest(ctx context.Context, triggeredBy int64) (int64, error)
}

// FundCollectionLogWithAddress 歸集記錄含地址字串（JOIN crypto_deposit_addresses）。
type FundCollectionLogWithAddress struct {
	entity.FundCollectionLog
	Address string `db:"address"`
}

type fundCollectionRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) FundCollectionRepository {
	return &fundCollectionRepository{db: db}
}

func (r *fundCollectionRepository) ListRequests(ctx context.Context, limit, offset int64) ([]*entity.FundCollectionRequest, error) {
	var rows []*entity.FundCollectionRequest
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+requestColumns+` FROM fund_collection_requests ORDER BY created_at DESC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *fundCollectionRepository) CountRequests(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM fund_collection_requests`)
	return n, err
}

func (r *fundCollectionRepository) GetRequest(ctx context.Context, id int64) (*entity.FundCollectionRequest, error) {
	var row entity.FundCollectionRequest
	err := r.db.QueryRowCtx(ctx, &row,
		`SELECT `+requestColumns+` FROM fund_collection_requests WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *fundCollectionRepository) ListLogs(ctx context.Context, requestID int64) ([]*FundCollectionLogWithAddress, error) {
	var rows []*FundCollectionLogWithAddress
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT l.`+logColumns+`, a.address
		 FROM fund_collection_logs l
		 JOIN crypto_deposit_addresses a ON a.id = l.address_id
		 WHERE l.request_id = $1
		 ORDER BY l.id`,
		requestID,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *fundCollectionRepository) CreateManualRequest(ctx context.Context, triggeredBy int64) (int64, error) {
	var id int64
	err := r.db.QueryRowCtx(ctx, &id,
		`INSERT INTO fund_collection_requests (trigger_type, triggered_by, status, created_at)
		 VALUES ('manual', $1, 'pending', $2)
		 RETURNING id`,
		triggeredBy, time.Now().UTC(),
	)
	return id, err
}
