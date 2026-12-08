// Package paymentanomalyrepo 存取 payment_anomalies 表（需人工處理的付款紀錄）。
package paymentanomalyrepo

import (
	"context"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// PaymentAnomalyRepository 新增與查詢付款異常紀錄（應用層只新增）。
type PaymentAnomalyRepository interface {
	// Create 新增一筆異常；同一交易號、類型與綠界交易編號已存在時不重複新增。
	// session 可為連線（sqlx.SqlConn）或交易 session。
	Create(ctx context.Context, session sqlx.Session, a *entity.PaymentAnomaly) error
	// List 依建立時間新到舊分頁查詢。
	List(ctx context.Context, limit, offset int64) ([]*entity.PaymentAnomaly, error)
	// Count 回傳總筆數。
	Count(ctx context.Context) (int64, error)
}

type paymentAnomalyRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) PaymentAnomalyRepository {
	return &paymentAnomalyRepository{db: db}
}

func (r *paymentAnomalyRepository) Create(ctx context.Context, session sqlx.Session, a *entity.PaymentAnomaly) error {
	_, err := session.ExecCtx(ctx,
		`INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT ON CONSTRAINT payment_anomalies_dedup DO NOTHING`,
		a.OrderID, a.MerchantTradeNo, a.GatewayTradeNo, a.Type, a.Amount,
	)
	return err
}

func (r *paymentAnomalyRepository) List(ctx context.Context, limit, offset int64) ([]*entity.PaymentAnomaly, error) {
	var rows []*entity.PaymentAnomaly
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT id, order_id, merchant_trade_no, gateway_trade_no, type, amount, created_at
		 FROM payment_anomalies ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	return rows, err
}

func (r *paymentAnomalyRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM payment_anomalies`)
	return n, err
}
