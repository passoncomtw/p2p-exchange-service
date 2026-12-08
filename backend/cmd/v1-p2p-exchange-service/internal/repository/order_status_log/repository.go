package orderstatuslogrepo

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type OrderStatusLog struct {
	OrderID      int64
	FromStatus   *string
	ToStatus     string
	OperatorType string
	OperatorID   *int64
	Remark       *string
}

// OrderStatusLogEntry 已寫入的訂單狀態紀錄（查詢用）。
type OrderStatusLogEntry struct {
	ID           int64     `db:"id"`
	FromStatus   *string   `db:"from_status"`
	ToStatus     string    `db:"to_status"`
	OperatorType string    `db:"operator_type"`
	Remark       *string   `db:"remark"`
	CreatedAt    time.Time `db:"created_at"`
}

type OrderStatusLogRepository interface {
	Append(ctx context.Context, log *OrderStatusLog) error
	AppendInTx(ctx context.Context, session sqlx.Session, log *OrderStatusLog) error
	// ListByOrder 依寫入順序（舊到新）回傳訂單的狀態紀錄，不含操作人 ID。
	ListByOrder(ctx context.Context, orderID int64) ([]OrderStatusLogEntry, error)
}

type orderStatusLogRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) OrderStatusLogRepository {
	return &orderStatusLogRepository{db: db}
}

func (r *orderStatusLogRepository) Append(ctx context.Context, log *OrderStatusLog) error {
	_, err := r.db.ExecCtx(ctx,
		`INSERT INTO order_status_logs (order_id, from_status, to_status, operator_type, operator_id, remark, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
		log.OrderID, log.FromStatus, log.ToStatus, log.OperatorType, log.OperatorID, log.Remark,
	)
	return err
}

func (r *orderStatusLogRepository) AppendInTx(ctx context.Context, session sqlx.Session, log *OrderStatusLog) error {
	_, err := session.ExecCtx(ctx,
		`INSERT INTO order_status_logs (order_id, from_status, to_status, operator_type, operator_id, remark, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
		log.OrderID, log.FromStatus, log.ToStatus, log.OperatorType, log.OperatorID, log.Remark,
	)
	return err
}

func (r *orderStatusLogRepository) ListByOrder(ctx context.Context, orderID int64) ([]OrderStatusLogEntry, error) {
	var rows []OrderStatusLogEntry
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT id, from_status, to_status, operator_type, remark, created_at
		 FROM order_status_logs WHERE order_id = $1 ORDER BY created_at, id`,
		orderID,
	)
	return rows, err
}
