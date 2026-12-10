// Package dashboardrepo 彙總後台總覽指標（唯讀，跨 orders、payment_anomalies、crypto_withdrawals、fiat_withdrawals）。
package dashboardrepo

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// Metrics 後台總覽的資料庫指標。TodayTradeAmount 為新台幣金額字串（orders.fiat_amount 加總）。
type Metrics struct {
	TodayTradeAmount           string `db:"today_trade_amount"`
	TodayTradeCount            int64  `db:"today_trade_count"`
	ActiveOrderCount           int64  `db:"active_order_count"`
	PendingAnomalyCount        int64  `db:"pending_anomaly_count"`
	PendingWithdrawalCount     int64  `db:"pending_withdrawal_count"`
	PendingFiatWithdrawalCount int64  `db:"pending_fiat_withdrawal_count"`
}

// DashboardRepository 查詢後台總覽指標。
type DashboardRepository interface {
	// Metrics 以單一查詢（同一快照）取得全部指標。
	// 成交口徑：orders.status = 'completed' 且 completed_at 落在 [from, to)。
	// 進行中訂單：status 為 matched、paid、releasing（含放行逾時的 paid）。
	// 待處理異常：payment_anomalies.status = 'pending'（尚未標記為已處理）。
	// 待審核下發：crypto_withdrawals.status = 'pending_review'。
	// 待審核法幣提領：fiat_withdrawals.status = 'pending'。
	Metrics(ctx context.Context, from, to time.Time) (*Metrics, error)
}

type dashboardRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) DashboardRepository {
	return &dashboardRepository{db: db}
}

func (r *dashboardRepository) Metrics(ctx context.Context, from, to time.Time) (*Metrics, error) {
	var m Metrics
	err := r.db.QueryRowCtx(ctx, &m,
		`SELECT
		   COALESCE((SELECT SUM(fiat_amount) FROM orders WHERE status = 'completed' AND completed_at >= $1 AND completed_at < $2), 0)::text AS today_trade_amount,
		   (SELECT COUNT(*) FROM orders WHERE status = 'completed' AND completed_at >= $1 AND completed_at < $2) AS today_trade_count,
		   (SELECT COUNT(*) FROM orders WHERE status IN ('matched', 'paid', 'releasing')) AS active_order_count,
		   (SELECT COUNT(*) FROM payment_anomalies WHERE status = 'pending') AS pending_anomaly_count,
		   (SELECT COUNT(*) FROM crypto_withdrawals WHERE status = 'pending_review') AS pending_withdrawal_count,
		   (SELECT COUNT(*) FROM fiat_withdrawals WHERE status = 'pending') AS pending_fiat_withdrawal_count`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}
