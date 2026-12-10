// Package paymentanomalyrepo 存取 payment_anomalies 表（需人工處理的付款紀錄）。
package paymentanomalyrepo

import (
	"context"
	"fmt"
	"strings"
	"time"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// ListFilter 列表篩選條件；欄位為空字串時不篩選。值須由呼叫端先驗證為合法列舉。
type ListFilter struct {
	Status string
	Type   string
}

// PaymentAnomalyRepository 新增、查詢付款異常，以及將待處理的異常標記為已處理。
type PaymentAnomalyRepository interface {
	// Create 新增一筆異常；同一交易號、類型與綠界交易編號已存在時不重複新增。
	// session 可為連線（sqlx.SqlConn）或交易 session；回傳是否由本次新增。
	Create(ctx context.Context, session sqlx.Session, a *entity.PaymentAnomaly) (bool, error)
	// List 依篩選條件、建立時間新到舊分頁查詢，含處理人名稱。
	List(ctx context.Context, filter ListFilter, limit, offset int64) ([]*entity.PaymentAnomalyRow, error)
	// Count 回傳符合篩選條件的總筆數。
	Count(ctx context.Context, filter ListFilter) (int64, error)
	// FindByID 查詢單筆；不存在時回 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.PaymentAnomaly, error)
	// Resolve 以條件式 UPDATE 將待處理（pending）的異常標記為已處理；
	// 不存在或已非待處理時回 sqlx.ErrNotFound，由呼叫端再判斷是哪一種。
	Resolve(ctx context.Context, id, operatorID int64, note string, resolvedAt time.Time) error
}

type paymentAnomalyRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) PaymentAnomalyRepository {
	return &paymentAnomalyRepository{db: db}
}

const paymentAnomalyColumns = `a.id, a.order_id, a.merchant_trade_no, a.gateway_trade_no, a.type, a.amount,
	a.status, a.resolved_by, a.resolved_at, a.resolve_note, a.created_at`

func (r *paymentAnomalyRepository) Create(ctx context.Context, session sqlx.Session, a *entity.PaymentAnomaly) (bool, error) {
	res, err := session.ExecCtx(ctx,
		`INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT ON CONSTRAINT payment_anomalies_dedup DO NOTHING`,
		a.OrderID, a.MerchantTradeNo, a.GatewayTradeNo, a.Type, a.Amount,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// whereClause 依篩選條件組出 WHERE 子句與參數（一律以參數綁定）。
func whereClause(filter ListFilter) (string, []any) {
	var conds []string
	var args []any
	if filter.Status != "" {
		args = append(args, filter.Status)
		conds = append(conds, fmt.Sprintf("a.status = $%d", len(args)))
	}
	if filter.Type != "" {
		args = append(args, filter.Type)
		conds = append(conds, fmt.Sprintf("a.type = $%d", len(args)))
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (r *paymentAnomalyRepository) List(ctx context.Context, filter ListFilter, limit, offset int64) ([]*entity.PaymentAnomalyRow, error) {
	where, args := whereClause(filter)
	args = append(args, limit, offset)
	query := `SELECT ` + paymentAnomalyColumns + `, COALESCE(NULLIF(b.name, ''), b.username) AS resolved_by_name
		FROM payment_anomalies a LEFT JOIN backend_users b ON b.id = a.resolved_by` + where +
		fmt.Sprintf(` ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	var rows []*entity.PaymentAnomalyRow
	err := r.db.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (r *paymentAnomalyRepository) Count(ctx context.Context, filter ListFilter) (int64, error) {
	where, args := whereClause(filter)
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM payment_anomalies a`+where, args...)
	return n, err
}

func (r *paymentAnomalyRepository) FindByID(ctx context.Context, id int64) (*entity.PaymentAnomaly, error) {
	var row entity.PaymentAnomaly
	err := r.db.QueryRowCtx(ctx, &row, `SELECT `+paymentAnomalyColumns+` FROM payment_anomalies a WHERE a.id = $1`, id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *paymentAnomalyRepository) Resolve(ctx context.Context, id, operatorID int64, note string, resolvedAt time.Time) error {
	result, err := r.db.ExecCtx(ctx,
		`UPDATE payment_anomalies
		 SET status = 'resolved', resolved_by = $2, resolved_at = $3, resolve_note = $4
		 WHERE id = $1 AND status = 'pending'`,
		id, operatorID, resolvedAt, note,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sqlx.ErrNotFound
	}
	return nil
}
