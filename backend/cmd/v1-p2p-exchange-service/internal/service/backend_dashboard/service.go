// Package backenddashboard_service 提供後台總覽的營運指標（唯讀）。
package backenddashboard_service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	dashboardrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/dashboard"
	apierrors "p2p-exchange/internal/errors"
)

// taipei 「今日」以台北時間（UTC+8，無日光節約）計算。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

// Metrics 後台總覽的營運指標；TodayTradeAmount 為新台幣整數或小數字串。
type Metrics struct {
	TodayTradeAmount       string
	TodayTradeCount        int64
	ActiveOrderCount       int64
	PendingAnomalyCount    int64
	PendingWithdrawalCount int64
}

// DashboardService 後台總覽指標。
type DashboardService interface {
	// Metrics 回傳台北時間今日（00:00 起算 24 小時）的成交額與成交筆數，以及目前的進行中訂單、待處理異常與待審核下發數。
	Metrics(ctx context.Context) (*Metrics, error)
}

type dashboardService struct {
	repo dashboardrepo.DashboardRepository
	now  func() time.Time
}

func New(repo dashboardrepo.DashboardRepository) DashboardService {
	return &dashboardService{repo: repo, now: time.Now}
}

// NewWithClock 以指定時鐘建立服務，供測試固定「今日」。
func NewWithClock(repo dashboardrepo.DashboardRepository, now func() time.Time) DashboardService {
	return &dashboardService{repo: repo, now: now}
}

// taipeiDayRange 回傳 now 所在的台北日期 [00:00, 次日 00:00)。
func taipeiDayRange(now time.Time) (time.Time, time.Time) {
	local := now.In(taipei)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, taipei)
	return start, start.AddDate(0, 0, 1)
}

func (s *dashboardService) Metrics(ctx context.Context) (*Metrics, error) {
	from, to := taipeiDayRange(s.now())
	m, err := s.repo.Metrics(ctx, from, to)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-dashboard] metrics failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	amount := m.TodayTradeAmount
	if d, err := decimal.NewFromString(amount); err == nil {
		amount = d.String()
	}
	return &Metrics{
		TodayTradeAmount:       amount,
		TodayTradeCount:        m.TodayTradeCount,
		ActiveOrderCount:       m.ActiveOrderCount,
		PendingAnomalyCount:    m.PendingAnomalyCount,
		PendingWithdrawalCount: m.PendingWithdrawalCount,
	}, nil
}
