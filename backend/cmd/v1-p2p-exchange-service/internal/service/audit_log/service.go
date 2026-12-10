// Package auditlog_service 提供超級管理員唯讀分頁檢視七張稽核紀錄表；不寫入任何資料。
// 每次查詢以 logx 記錄查詢人、來源與分頁參數。
package auditlog_service

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	auditlogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/audit_log"
	apierrors "p2p-exchange/internal/errors"
)

const (
	minPageSize = 1
	maxPageSize = 100
	maxOffset   = 10000
)

var (
	// ErrSourceInvalid 來源不在白名單內。
	ErrSourceInvalid = apierrors.New(400, "source 不正確")
	// ErrLimitInvalid 每頁筆數超出範圍。
	ErrLimitInvalid = apierrors.New(400, "limit 須為 1-100")
	// ErrOffsetInvalid 起始位置超出範圍。
	ErrOffsetInvalid = apierrors.New(400, "offset 須為 0-10000")
)

// AuditLogService 稽核紀錄唯讀查詢。
type AuditLogService interface {
	// List 依來源分頁查詢（建立時間新到舊）。來源不合法、limit 不在 1-100、offset 不在 0-10000 時回 400；
	// adminID 為目前登入的管理員，只用於記錄查詢日誌。
	List(ctx context.Context, adminID int64, req backend_interface.BackendListAuditLogsRequest) (*backend_interface.BackendListAuditLogsResponse, error)
}

type auditLogService struct {
	repo auditlogrepo.AuditLogRepository
}

func New(repo auditlogrepo.AuditLogRepository) AuditLogService {
	return &auditLogService{repo: repo}
}

func (s *auditLogService) List(ctx context.Context, adminID int64, req backend_interface.BackendListAuditLogsRequest) (*backend_interface.BackendListAuditLogsResponse, error) {
	if !auditlogrepo.IsValidSource(req.Source) {
		return nil, ErrSourceInvalid
	}
	if req.Limit < minPageSize || req.Limit > maxPageSize {
		return nil, ErrLimitInvalid
	}
	if req.Offset < 0 || req.Offset > maxOffset {
		return nil, ErrOffsetInvalid
	}
	source := auditlogrepo.Source(req.Source)
	logx.WithContext(ctx).Infof("[audit-log] view admin=%d source=%s limit=%d offset=%d", adminID, source, req.Limit, req.Offset)

	items, err := s.listItems(ctx, source, req.Limit, req.Offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[audit-log] list source=%s: %v", source, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.Count(ctx, source)
	if err != nil {
		logx.WithContext(ctx).Errorf("[audit-log] count source=%s: %v", source, err)
		return nil, apierrors.ErrInternal
	}
	return &backend_interface.BackendListAuditLogsResponse{Source: string(source), List: items, Total: total}, nil
}

// listItems 依來源查詢並轉成對外欄位；每個來源只輸出其白名單欄位。
func (s *auditLogService) listItems(ctx context.Context, source auditlogrepo.Source, limit, offset int64) (any, error) {
	switch source {
	case auditlogrepo.SourceOrderStatus:
		rows, err := s.repo.ListOrderStatus(ctx, limit, offset)
		return mapRows(rows, toOrderStatusLog), err
	case auditlogrepo.SourceBackendLogin:
		rows, err := s.repo.ListBackendLogin(ctx, limit, offset)
		return mapRows(rows, toBackendLoginLog), err
	case auditlogrepo.SourceListingOperation:
		rows, err := s.repo.ListListingOperation(ctx, limit, offset)
		return mapRows(rows, toListingOperationLog), err
	case auditlogrepo.SourceMerchantOperation:
		rows, err := s.repo.ListMerchantOperation(ctx, limit, offset)
		return mapRows(rows, toMerchantOperationLog), err
	case auditlogrepo.SourceKYCAccess:
		rows, err := s.repo.ListKYCAccess(ctx, limit, offset)
		return mapRows(rows, toKYCAccessLog), err
	case auditlogrepo.SourceKYCReview:
		rows, err := s.repo.ListKYCReview(ctx, limit, offset)
		return mapRows(rows, toKYCReviewLog), err
	case auditlogrepo.SourceOrderSuspension:
		rows, err := s.repo.ListOrderSuspension(ctx, limit, offset)
		return mapRows(rows, toOrderSuspensionLog), err
	default:
		return nil, auditlogrepo.ErrUnknownSource
	}
}

// mapRows 轉換每一筆；沒有資料時回傳空陣列而非 null。
func mapRows[R, T any](rows []R, convert func(R) T) []T {
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		out = append(out, convert(r))
	}
	return out
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func toOrderStatusLog(r auditlogrepo.OrderStatusRow) backend_interface.AuditOrderStatusLog {
	item := backend_interface.AuditOrderStatusLog{
		ID:           r.ID,
		OrderID:      r.OrderID,
		FromStatus:   r.FromStatus,
		ToStatus:     r.ToStatus,
		OperatorType: r.OperatorType,
		OperatorID:   r.OperatorID,
		Remark:       r.Remark,
		CreatedAt:    formatTime(r.CreatedAt),
	}
	// 查詢已只對 admin 關聯管理員；此處再確認一次，避免買賣方的 App 使用者 ID 帶出管理員名稱。
	if r.OperatorType == "admin" {
		item.OperatorName = r.OperatorName
	}
	return item
}

func toBackendLoginLog(r auditlogrepo.BackendLoginRow) backend_interface.AuditBackendLoginLog {
	return backend_interface.AuditBackendLoginLog{
		ID:           r.ID,
		AdminID:      r.BackendUserID,
		Username:     r.Username,
		Success:      r.Success,
		Reason:       r.Reason,
		IP:           r.IP,
		ForwardedFor: r.ForwardedFor,
		UserAgent:    r.UserAgent,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func toListingOperationLog(r auditlogrepo.OperationRow) backend_interface.AuditListingOperationLog {
	return backend_interface.AuditListingOperationLog{
		ID:           r.ID,
		ListingID:    r.TargetID,
		Action:       r.Action,
		StatusBefore: r.StatusBefore,
		StatusAfter:  r.StatusAfter,
		OperatorID:   r.OperatorID,
		OperatorName: r.OperatorName,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func toMerchantOperationLog(r auditlogrepo.OperationRow) backend_interface.AuditMerchantOperationLog {
	return backend_interface.AuditMerchantOperationLog{
		ID:           r.ID,
		MerchantID:   r.TargetID,
		Action:       r.Action,
		StatusBefore: r.StatusBefore,
		StatusAfter:  r.StatusAfter,
		OperatorID:   r.OperatorID,
		OperatorName: r.OperatorName,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func toKYCAccessLog(r auditlogrepo.KYCAccessRow) backend_interface.AuditKYCAccessLog {
	return backend_interface.AuditKYCAccessLog{
		ID:           r.ID,
		UserID:       r.UserID,
		Resource:     r.Resource,
		OperatorID:   r.OperatorID,
		OperatorName: r.OperatorName,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func toKYCReviewLog(r auditlogrepo.UserActionRow) backend_interface.AuditKYCReviewLog {
	return backend_interface.AuditKYCReviewLog{
		ID:           r.ID,
		UserID:       r.UserID,
		Action:       r.Action,
		Reason:       r.Reason,
		OperatorID:   r.OperatorID,
		OperatorName: r.OperatorName,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func toOrderSuspensionLog(r auditlogrepo.UserActionRow) backend_interface.AuditOrderSuspensionLog {
	return backend_interface.AuditOrderSuspensionLog{
		ID:           r.ID,
		UserID:       r.UserID,
		Action:       r.Action,
		Reason:       r.Reason,
		OperatorID:   r.OperatorID,
		OperatorName: r.OperatorName,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}
