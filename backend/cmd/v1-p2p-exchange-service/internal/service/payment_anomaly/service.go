// Package paymentanomaly_service 提供後台查詢需人工處理的付款紀錄（逾期付款、金額不符）。
package paymentanomaly_service

import (
	"context"
	"time"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	apierrors "p2p-exchange/internal/errors"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// PaymentAnomalyService 後台付款異常查詢。
type PaymentAnomalyService interface {
	// List 依建立時間新到舊分頁查詢；limit 不在 1 到 100 之間時使用 20，offset 小於 0 時使用 0。
	List(ctx context.Context, limit, offset int64) (*backend_interface.BackendListPaymentAnomaliesResponse, error)
}

type paymentAnomalyService struct {
	repo paymentanomalyrepo.PaymentAnomalyRepository
}

func New(repo paymentanomalyrepo.PaymentAnomalyRepository) PaymentAnomalyService {
	return &paymentAnomalyService{repo: repo}
}

func (s *paymentAnomalyService) List(ctx context.Context, limit, offset int64) (*backend_interface.BackendListPaymentAnomaliesResponse, error) {
	if limit <= 0 || limit > maxPageSize {
		limit = defaultPageSize
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.Count(ctx)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.PaymentAnomalyItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, backend_interface.PaymentAnomalyItem{
			ID:              r.ID,
			OrderID:         r.OrderID,
			MerchantTradeNo: r.MerchantTradeNo,
			GatewayTradeNo:  r.GatewayTradeNo,
			Type:            r.Type,
			Amount:          r.Amount,
			CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &backend_interface.BackendListPaymentAnomaliesResponse{List: items, Total: total}, nil
}
