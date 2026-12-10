// Package paymentanomaly_service 提供後台查詢需人工處理的付款紀錄（逾期付款、金額不符等），並將其標記為已處理。
// 標記處理只記錄處理人、時間與說明，不動任何錢包、訂單或充值訂單。
package paymentanomaly_service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	perm "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100

	// resolveNoteMaxLength 處理說明上限（字元數，去除前後空白後計算）。
	resolveNoteMaxLength = 200
)

var (
	// ErrStatusFilterInvalid 列表的處理狀態篩選不正確。
	ErrStatusFilterInvalid = apierrors.New(400, "status 須為 pending 或 resolved")
	// ErrTypeFilterInvalid 列表的異常類型篩選不正確。
	ErrTypeFilterInvalid = apierrors.New(400, "type 須為 late_payment、amount_mismatch、wrong_payment_type 或 callback_missing")
	// ErrResolveNoteInvalid 處理說明去除前後空白後須為 1-200 字（超過不截斷）。
	ErrResolveNoteInvalid = apierrors.New(400, "處理說明須為 1-200 字")
	// ErrNotPending 異常已是已處理（已被處理或並發處理的另一方先完成）。
	ErrNotPending = apierrors.New(409, "付款異常已非待處理狀態")
)

var validStatuses = map[string]bool{
	entity.PaymentAnomalyStatusPending:  true,
	entity.PaymentAnomalyStatusResolved: true,
}

var validTypes = map[string]bool{
	entity.PaymentAnomalyLatePayment:      true,
	entity.PaymentAnomalyAmountMismatch:   true,
	entity.PaymentAnomalyWrongPaymentType: true,
	entity.PaymentAnomalyCallbackMissing:  true,
}

// PaymentAnomalyService 後台付款異常查詢與標記處理。處理人與角色一律由呼叫端自授權中介層取得後傳入。
type PaymentAnomalyService interface {
	// List 依處理狀態與類型篩選（空字串為不篩選，其他不合法的值回 400），建立時間新到舊分頁查詢；
	// limit 不在 1 到 100 之間時使用 20，offset 小於 0 時使用 0。Total 為符合篩選條件的總筆數。
	List(ctx context.Context, req backend_interface.BackendListPaymentAnomaliesRequest) (*backend_interface.BackendListPaymentAnomaliesResponse, error)
	// Resolve 將待處理的異常標記為已處理並記錄說明；已處理的不會改回待處理。
	// 說明不合規定回 400；異常不存在回 404；角色無權處理該筆回 403（信用卡充值的異常另需 wallet full）；
	// 並發或重複處理只有一筆生效，其餘回 409。
	Resolve(ctx context.Context, operatorID int64, role perm.Role, anomalyID int64, note string) error
}

type paymentAnomalyService struct {
	repo      paymentanomalyrepo.PaymentAnomalyRepository
	publisher mq.Publisher
	now       func() time.Time
}

func New(repo paymentanomalyrepo.PaymentAnomalyRepository, publisher mq.Publisher) PaymentAnomalyService {
	return &paymentAnomalyService{repo: repo, publisher: publisher, now: time.Now}
}

// CanResolve 角色是否可處理此異常：一律需 orders full；沒有訂單（信用卡充值）的異常另需 wallet full。
func CanResolve(role perm.Role, a *entity.PaymentAnomaly) bool {
	if perm.LevelOf(role, perm.ModuleOrders) < perm.LevelFull {
		return false
	}
	if a.OrderID == nil {
		return perm.LevelOf(role, perm.ModuleWallet) >= perm.LevelFull
	}
	return true
}

func (s *paymentAnomalyService) List(ctx context.Context, req backend_interface.BackendListPaymentAnomaliesRequest) (*backend_interface.BackendListPaymentAnomaliesResponse, error) {
	if req.Status != "" && !validStatuses[req.Status] {
		return nil, ErrStatusFilterInvalid
	}
	if req.Type != "" && !validTypes[req.Type] {
		return nil, ErrTypeFilterInvalid
	}
	limit, offset := req.Limit, req.Offset
	if limit <= 0 || limit > maxPageSize {
		limit = defaultPageSize
	}
	if offset < 0 {
		offset = 0
	}
	filter := paymentanomalyrepo.ListFilter{Status: req.Status, Type: req.Type}
	rows, err := s.repo.List(ctx, filter, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[payment-anomaly] list status=%s type=%s: %v", req.Status, req.Type, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.Count(ctx, filter)
	if err != nil {
		logx.WithContext(ctx).Errorf("[payment-anomaly] count status=%s type=%s: %v", req.Status, req.Type, err)
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.PaymentAnomalyItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toItem(r))
	}
	return &backend_interface.BackendListPaymentAnomaliesResponse{List: items, Total: total}, nil
}

func (s *paymentAnomalyService) Resolve(ctx context.Context, operatorID int64, role perm.Role, anomalyID int64, note string) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	note = strings.TrimSpace(note)
	if n := utf8.RuneCountInString(note); n == 0 || n > resolveNoteMaxLength {
		return ErrResolveNoteInvalid
	}
	anomaly, err := s.repo.FindByID(ctx, anomalyID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return apierrors.ErrNotFound
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[payment-anomaly] resolve id=%d find: %v", anomalyID, err)
		return apierrors.ErrInternal
	}
	if !CanResolve(role, anomaly) {
		return apierrors.ErrForbidden
	}
	if err := s.repo.Resolve(ctx, anomalyID, operatorID, note, s.now()); err != nil {
		return s.resolveError(ctx, operatorID, anomalyID, err)
	}
	appevent.BackendChanged(s.publisher, pkgws.EventPaymentAnomalyChanged)
	logx.WithContext(ctx).Infof("[payment-anomaly] resolved id=%d operator=%d", anomalyID, operatorID)
	return nil
}

// resolveError 條件式 UPDATE 沒有命中時，依異常是否仍存在回 404 或 409；其餘錯誤收斂為 500。
func (s *paymentAnomalyService) resolveError(ctx context.Context, operatorID, anomalyID int64, err error) error {
	if errors.Is(err, sqlx.ErrNotFound) {
		_, findErr := s.repo.FindByID(ctx, anomalyID)
		if errors.Is(findErr, sqlx.ErrNotFound) {
			return apierrors.ErrNotFound
		}
		if findErr != nil {
			logx.WithContext(ctx).Errorf("[payment-anomaly] resolve id=%d exists check: %v", anomalyID, findErr)
			return apierrors.ErrInternal
		}
		return ErrNotPending
	}
	logx.WithContext(ctx).Errorf("[payment-anomaly] resolve id=%d operator=%d: %v", anomalyID, operatorID, err)
	return apierrors.ErrInternal
}

func toItem(r *entity.PaymentAnomalyRow) backend_interface.PaymentAnomalyItem {
	item := backend_interface.PaymentAnomalyItem{
		ID:              r.ID,
		OrderID:         r.OrderID,
		MerchantTradeNo: r.MerchantTradeNo,
		GatewayTradeNo:  r.GatewayTradeNo,
		Type:            r.Type,
		Amount:          r.Amount,
		Status:          r.Status,
		ResolvedByName:  r.ResolvedByName,
		ResolveNote:     r.ResolveNote,
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if r.ResolvedAt != nil {
		resolvedAt := r.ResolvedAt.UTC().Format(time.RFC3339)
		item.ResolvedAt = &resolvedAt
	}
	return item
}
