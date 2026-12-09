// Package orderpaymentrepo 存取 order_payments 表（購買訂單的綠界付款嘗試）。
package orderpaymentrepo

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const orderPaymentColumns = `id, order_id, method, merchant_trade_no, amount, status, gateway_trade_no,
  bank_code, virtual_account, expire_at, paid_at, created_at, updated_at`

// OrderPaymentRepository 存取訂單的綠界付款嘗試。查無資料時回傳 sqlx.ErrNotFound。
//
// 鎖序：須先以 FOR UPDATE 鎖訂單列，再鎖付款嘗試列。
type OrderPaymentRepository interface {
	// CreateInTx 新增一筆 pending 付款嘗試，回填 ID 與建立時間。
	CreateInTx(ctx context.Context, session sqlx.Session, p *entity.OrderPayment) error
	// FindPendingByOrderForUpdateInTx 鎖定並回傳訂單目前的 pending 付款嘗試。
	FindPendingByOrderForUpdateInTx(ctx context.Context, session sqlx.Session, orderID int64) (*entity.OrderPayment, error)
	// FindByIDForUpdateInTx 鎖定並回傳付款嘗試。
	FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.OrderPayment, error)
	// FindByID 依 ID 查詢（不加鎖）。
	FindByID(ctx context.Context, id int64) (*entity.OrderPayment, error)
	// FindByMerchantTradeNo 依交易號查詢（不加鎖）。
	FindByMerchantTradeNo(ctx context.Context, merchantTradeNo string) (*entity.OrderPayment, error)
	// FindLatestByOrder 回傳訂單最新的一筆付款嘗試（不加鎖）。
	FindLatestByOrder(ctx context.Context, orderID int64) (*entity.OrderPayment, error)
	// FindSettledOrLatestByOrder 回傳訂單已確認付款（paid）的付款嘗試；沒有時回傳最新的一筆（不加鎖）。
	FindSettledOrLatestByOrder(ctx context.Context, orderID int64) (*entity.OrderPayment, error)
	// VoidPendingInTx 把訂單的 pending 付款嘗試（排除 exceptID）改為 void，回傳影響列數。
	VoidPendingInTx(ctx context.Context, session sqlx.Session, orderID, exceptID int64) (int64, error)
	// MarkPaidInTx 把 pending 或 void 的付款嘗試改為 paid 並記錄綠界交易編號，回傳影響列數。
	MarkPaidInTx(ctx context.Context, session sqlx.Session, id int64, gatewayTradeNo string, paidAt time.Time) (int64, error)
	// UpdateATMInfo 寫入 pending ATM 付款嘗試的取號結果，回傳影響列數。
	UpdateATMInfo(ctx context.Context, id int64, bankCode, virtualAccount string, expireAt *time.Time) (int64, error)
}

type orderPaymentRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) OrderPaymentRepository {
	return &orderPaymentRepository{db: db}
}

func (r *orderPaymentRepository) CreateInTx(ctx context.Context, session sqlx.Session, p *entity.OrderPayment) error {
	var row struct {
		ID        int64     `db:"id"`
		CreatedAt time.Time `db:"created_at"`
	}
	err := session.QueryRowCtx(ctx, &row,
		`INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status)
		 VALUES ($1, $2, $3, $4, 'pending')
		 RETURNING id, created_at`,
		p.OrderID, p.Method, p.MerchantTradeNo, p.Amount,
	)
	if err != nil {
		return err
	}
	p.ID, p.CreatedAt, p.UpdatedAt, p.Status = row.ID, row.CreatedAt, row.CreatedAt, entity.OrderPaymentStatusPending
	return nil
}

func (r *orderPaymentRepository) FindPendingByOrderForUpdateInTx(ctx context.Context, session sqlx.Session, orderID int64) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := session.QueryRowCtx(ctx, &p,
		`SELECT `+orderPaymentColumns+` FROM order_payments WHERE order_id = $1 AND status = 'pending' FOR UPDATE`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := session.QueryRowCtx(ctx, &p,
		`SELECT `+orderPaymentColumns+` FROM order_payments WHERE id = $1 FOR UPDATE`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) FindByID(ctx context.Context, id int64) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := r.db.QueryRowCtx(ctx, &p, `SELECT `+orderPaymentColumns+` FROM order_payments WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) FindByMerchantTradeNo(ctx context.Context, merchantTradeNo string) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := r.db.QueryRowCtx(ctx, &p,
		`SELECT `+orderPaymentColumns+` FROM order_payments WHERE merchant_trade_no = $1`,
		merchantTradeNo,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) FindLatestByOrder(ctx context.Context, orderID int64) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := r.db.QueryRowCtx(ctx, &p,
		`SELECT `+orderPaymentColumns+` FROM order_payments WHERE order_id = $1 ORDER BY id DESC LIMIT 1`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) FindSettledOrLatestByOrder(ctx context.Context, orderID int64) (*entity.OrderPayment, error) {
	var p entity.OrderPayment
	err := r.db.QueryRowCtx(ctx, &p,
		`SELECT `+orderPaymentColumns+` FROM order_payments WHERE order_id = $1
		 ORDER BY (status = 'paid') DESC, id DESC LIMIT 1`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *orderPaymentRepository) VoidPendingInTx(ctx context.Context, session sqlx.Session, orderID, exceptID int64) (int64, error) {
	res, err := session.ExecCtx(ctx,
		`UPDATE order_payments SET status = 'void', updated_at = NOW()
		 WHERE order_id = $1 AND id <> $2 AND status = 'pending'`,
		orderID, exceptID,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *orderPaymentRepository) MarkPaidInTx(ctx context.Context, session sqlx.Session, id int64, gatewayTradeNo string, paidAt time.Time) (int64, error) {
	res, err := session.ExecCtx(ctx,
		`UPDATE order_payments SET status = 'paid', gateway_trade_no = $2, paid_at = $3, updated_at = NOW()
		 WHERE id = $1 AND status IN ('pending', 'void')`,
		id, gatewayTradeNo, paidAt,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *orderPaymentRepository) UpdateATMInfo(ctx context.Context, id int64, bankCode, virtualAccount string, expireAt *time.Time) (int64, error) {
	res, err := r.db.ExecCtx(ctx,
		`UPDATE order_payments SET bank_code = $2, virtual_account = $3, expire_at = $4, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending' AND method = 'atm'`,
		id, bankCode, virtualAccount, expireAt,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
