// Package backendfundcollection_service 提供營運後台的資金歸集查詢與手動觸發。
package backendfundcollection_service

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fundcollectionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fund_collection"
	apierrors "p2p-exchange/internal/errors"
)

const (
	listDefaultLimit = 20
	listMaxLimit     = 100
)

// ErrRequestNotFound 歸集請求不存在。
var ErrRequestNotFound = apierrors.New(404, "歸集請求不存在")

// FundCollectionAdminService 後台資金歸集服務。
type FundCollectionAdminService interface {
	// Trigger 建立一筆手動觸發的歸集請求；collector 程序輪詢後執行。
	Trigger(ctx context.Context, adminID int64) (*backend_interface.TriggerFundCollectionResponse, error)
	// List 分頁列出歸集請求（依建立時間倒序）。
	List(ctx context.Context, req backend_interface.ListFundCollectionRequest) (*backend_interface.ListFundCollectionResponse, error)
	// Get 取得歸集請求詳情，含每筆地址的歸集記錄。
	Get(ctx context.Context, id int64) (*backend_interface.GetFundCollectionResponse, error)
}

type fundCollectionAdminService struct {
	repo fundcollectionrepo.FundCollectionRepository
}

func New(repo fundcollectionrepo.FundCollectionRepository) FundCollectionAdminService {
	return &fundCollectionAdminService{repo: repo}
}

func (s *fundCollectionAdminService) Trigger(ctx context.Context, adminID int64) (*backend_interface.TriggerFundCollectionResponse, error) {
	id, err := s.repo.CreateManualRequest(ctx, adminID)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fund-collection] create manual request by admin %d: %v", adminID, err)
		return nil, apierrors.ErrInternal
	}
	return &backend_interface.TriggerFundCollectionResponse{RequestID: id}, nil
}

func (s *fundCollectionAdminService) List(ctx context.Context, req backend_interface.ListFundCollectionRequest) (*backend_interface.ListFundCollectionResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = listDefaultLimit
	}
	if limit > listMaxLimit {
		limit = listMaxLimit
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.repo.ListRequests(ctx, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fund-collection] list requests: %v", err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.CountRequests(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fund-collection] count requests: %v", err)
		return nil, apierrors.ErrInternal
	}

	items := make([]backend_interface.FundCollectionRequestItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, requestToItem(r))
	}
	return &backend_interface.ListFundCollectionResponse{List: items, Total: total}, nil
}

func (s *fundCollectionAdminService) Get(ctx context.Context, id int64) (*backend_interface.GetFundCollectionResponse, error) {
	req, err := s.repo.GetRequest(ctx, id)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return nil, ErrRequestNotFound
		}
		logx.WithContext(ctx).Errorf("[fund-collection] get request %d: %v", id, err)
		return nil, apierrors.ErrInternal
	}

	logs, err := s.repo.ListLogs(ctx, id)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fund-collection] list logs for request %d: %v", id, err)
		return nil, apierrors.ErrInternal
	}

	logItems := make([]backend_interface.FundCollectionLogItem, 0, len(logs))
	for _, l := range logs {
		item := backend_interface.FundCollectionLogItem{
			ID:         l.ID,
			AddressID:  l.AddressID,
			Address:    l.Address,
			Status:     l.Status,
			RetryCount: l.RetryCount,
			GasTxID:    l.GasTxID,
			CollectionTxID: l.CollectionTxID,
			ErrorMessage:   l.ErrorMessage,
			CreatedAt:  l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt:  l.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
		if l.USDTBalance != nil {
			v := l.USDTBalance.String()
			item.USDTBalance = &v
		}
		if l.CollectionAmount != nil {
			v := l.CollectionAmount.String()
			item.CollectionAmount = &v
		}
		logItems = append(logItems, item)
	}

	return &backend_interface.GetFundCollectionResponse{
		FundCollectionRequestItem: requestToItem(req),
		Logs:                      logItems,
	}, nil
}

func requestToItem(r *entity.FundCollectionRequest) backend_interface.FundCollectionRequestItem {
	item := backend_interface.FundCollectionRequestItem{
		ID:             r.ID,
		TriggerType:    r.TriggerType,
		TriggeredBy:    r.TriggeredBy,
		Status:         r.Status,
		TotalCount:     r.TotalCount,
		CompletedCount: r.CompletedCount,
		FailedCount:    r.FailedCount,
		CreatedAt:      r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if r.StartedAt != nil {
		s := r.StartedAt.UTC().Format("2006-01-02T15:04:05Z")
		item.StartedAt = &s
	}
	if r.CompletedAt != nil {
		s := r.CompletedAt.UTC().Format("2006-01-02T15:04:05Z")
		item.CompletedAt = &s
	}
	return item
}
