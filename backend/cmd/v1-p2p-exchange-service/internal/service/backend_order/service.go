// Package backend_order_service 營運後台的訂單管理：列表（分頁與放行逾時）、詳情、催辦放行與強制取消待付款訂單。
//
// 操作人（operatorID）一律由 handler 從授權中介層取得，絕不可來自 request body。
// 詳情不含虛擬帳號、銀行代碼、付款連結、收款帳號與實名資料。
package backend_order_service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/orderallocation"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/mask"
	"p2p-exchange/pkg/mq"
)

const (
	// RemindCooldown 同一訂單兩次催辦的最短間隔。
	RemindCooldown = 5 * time.Minute
	// forceCancelReasonMaxLength 強制取消原因去除前後空白後的字數上限。
	forceCancelReasonMaxLength = 100
	maxListLimit               = 100
)

var (
	errInvalidTab        = apierrors.New(http.StatusBadRequest, "tab must be one of matched, paid, overdue, completed, cancelled, timeout")
	errInvalidPage       = apierrors.New(http.StatusBadRequest, "limit must be 1-100 and offset must not be negative")
	errReasonInvalid     = apierrors.New(http.StatusBadRequest, "請填寫取消原因（1 至 100 字）")
	errNotRemindable     = apierrors.New(http.StatusConflict, "訂單尚未放行逾時，或 5 分鐘內已催辦過")
	errNotCancellable    = apierrors.New(http.StatusConflict, "只有待付款的訂單可以強制取消")
	errPaymentInProgress = apierrors.New(http.StatusConflict, "訂單有進行中的付款，將依付款期限處理")
)

type BackendOrderService interface {
	// List 訂單列表（新到舊）與符合條件的總筆數。tab 只接受伺服器白名單，limit 1-100、offset >= 0。
	List(ctx context.Context, req backend_interface.BackendListOrdersRequest) (*backend_interface.BackendListOrdersResponse, error)
	// Get 訂單詳情、付款方式、綠界交易編號、處理紀錄與催辦紀錄；不存在回 404。
	Get(ctx context.Context, orderID int64) (*backend_interface.BackendOrderDetailResponse, error)
	// Remind 催辦放行逾時的訂單：單一條件式 UPDATE（matched 或 paid、已逾期、未催辦或上次催辦超過冷卻時間）與催辦紀錄同一交易寫入。
	// 不存在回 404，不符條件回 409。
	Remind(ctx context.Context, operatorID, orderID int64) error
	// ForceCancel 強制取消待付款（matched）訂單並釋放佔用的額度；存在待付款的綠界付款嘗試時回 409。
	// reason 去除前後空白後須為 1-100 字，寫入訂單的取消原因（買賣雙方可見）。不寫入取消人，不計入買方的每日取消次數。
	ForceCancel(ctx context.Context, operatorID, orderID int64, reason string) error
	// CountReleaseOverdue 放行逾時的訂單數。
	CountReleaseOverdue(ctx context.Context) (int64, error)
}

type Params struct {
	fx.In

	DB            sqlx.SqlConn
	OrderRepo     orderrepo.OrderRepository
	ListingRepo   listingrepo.ListingRepository
	WalletRepo    walletrepo.WalletRepository
	PaymentRepo   orderpaymentrepo.OrderPaymentRepository
	StatusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	MQPublisher   mq.Publisher `optional:"true"`
}

type backendOrderService struct {
	db            sqlx.SqlConn
	orderRepo     orderrepo.OrderRepository
	listingRepo   listingrepo.ListingRepository
	walletRepo    walletrepo.WalletRepository
	paymentRepo   orderpaymentrepo.OrderPaymentRepository
	statusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	publisher     mq.Publisher
}

func New(p Params) BackendOrderService {
	return &backendOrderService{
		db:            p.DB,
		orderRepo:     p.OrderRepo,
		listingRepo:   p.ListingRepo,
		walletRepo:    p.WalletRepo,
		paymentRepo:   p.PaymentRepo,
		statusLogRepo: p.StatusLogRepo,
		publisher:     p.MQPublisher,
	}
}

func (s *backendOrderService) List(ctx context.Context, req backend_interface.BackendListOrdersRequest) (*backend_interface.BackendListOrdersResponse, error) {
	if req.Tab != "" && !orderrepo.IsBackendOrderTab(req.Tab) {
		return nil, errInvalidTab
	}
	if req.Limit < 1 || req.Limit > maxListLimit || req.Offset < 0 {
		return nil, errInvalidPage
	}
	filter := orderrepo.BackendListFilter{Status: req.Status, Tab: req.Tab}
	rows, err := s.orderRepo.BackendList(ctx, filter, req.Limit, req.Offset)
	if err != nil {
		return nil, internal(ctx, "list orders", err)
	}
	total, err := s.orderRepo.BackendCount(ctx, filter)
	if err != nil {
		return nil, internal(ctx, "count orders", err)
	}
	items, err := s.toBackendOrderItems(ctx, rows)
	if err != nil {
		return nil, err
	}
	return &backend_interface.BackendListOrdersResponse{List: items, Total: total}, nil
}

// toBackendOrderItems 轉成後台列表項目並補上買賣雙方的顯示名稱（單一查詢）。
func (s *backendOrderService) toBackendOrderItems(ctx context.Context, rows []*entity.Order) ([]backend_interface.BackendOrderItem, error) {
	ids := make([]int64, 0, len(rows)*2)
	for _, o := range rows {
		ids = append(ids, o.SellerID, o.BuyerID)
	}
	names, err := s.orderRepo.UserNames(ctx, ids)
	if err != nil {
		return nil, internal(ctx, "load user names", err)
	}
	items := make([]backend_interface.BackendOrderItem, 0, len(rows))
	for _, o := range rows {
		items = append(items, backend_interface.BackendOrderItem{
			OrderItem:  order_service.ToOrderItem(o),
			SellerName: displayName(names, o.SellerID),
			BuyerName:  displayName(names, o.BuyerID),
			RemindedAt: order_service.FormatOptionalTime(o.RemindedAt),
		})
	}
	return items, nil
}

func displayName(names map[int64]orderrepo.UserName, id int64) string {
	u, ok := names[id]
	if !ok {
		return ""
	}
	return mask.NameOrPhone(u.Name, u.Phone)
}

func (s *backendOrderService) Get(ctx context.Context, orderID int64) (*backend_interface.BackendOrderDetailResponse, error) {
	order, err := s.findOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	items, err := s.toBackendOrderItems(ctx, []*entity.Order{order})
	if err != nil {
		return nil, err
	}
	resp := &backend_interface.BackendOrderDetailResponse{
		BackendOrderItem: items[0],
		Logs:             []backend_interface.BackendOrderLogItem{},
		Reminders:        []backend_interface.BackendOrderReminderItem{},
	}

	if order.PaymentChannel == entity.PaymentChannelECPay {
		payment, err := s.paymentRepo.FindSettledOrLatestByOrder(ctx, order.ID)
		switch {
		case err == nil:
			method := payment.Method
			resp.PaymentMethod = &method
			if payment.Status == entity.OrderPaymentStatusPaid && payment.GatewayTradeNo != nil {
				tradeNo := *payment.GatewayTradeNo
				resp.GatewayTradeNo = &tradeNo
			}
		case !errors.Is(err, sqlx.ErrNotFound):
			return nil, internal(ctx, "find order payment", err)
		}
	}

	logs, err := s.statusLogRepo.ListByOrderWithAdmin(ctx, order.ID)
	if err != nil {
		return nil, internal(ctx, "list order logs", err)
	}
	for _, l := range logs {
		resp.Logs = append(resp.Logs, backend_interface.BackendOrderLogItem{
			FromStatus:   l.FromStatus,
			ToStatus:     l.ToStatus,
			OperatorType: l.OperatorType,
			AdminName:    l.AdminName,
			Remark:       l.Remark,
			CreatedAt:    l.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	reminders, err := s.orderRepo.ListReminders(ctx, order.ID)
	if err != nil {
		return nil, internal(ctx, "list order reminders", err)
	}
	for _, r := range reminders {
		resp.Reminders = append(resp.Reminders, backend_interface.BackendOrderReminderItem{
			AdminName: r.AdminName,
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return resp, nil
}

func (s *backendOrderService) Remind(ctx context.Context, operatorID, orderID int64) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	order, err := s.findOrder(ctx, orderID)
	if err != nil {
		return err
	}
	// 條件式 UPDATE 是唯一的判斷依據：並發催辦只有一個能影響 1 列並寫入紀錄。
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		n, err := s.orderRepo.MarkRemindedInTx(ctx, session, order.ID, RemindCooldown)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotRemindable
		}
		return s.orderRepo.InsertReminderInTx(ctx, session, order.ID, operatorID)
	})
	if err != nil {
		return toAppError(ctx, "remind order", err)
	}
	logx.WithContext(ctx).Infof("[backend-order] operator=%d action=remind order=%d", operatorID, order.ID)
	return nil
}

func (s *backendOrderService) ForceCancel(ctx context.Context, operatorID, orderID int64, reason string) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > forceCancelReasonMaxLength {
		return errReasonInvalid
	}
	order, err := s.findOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if order.Status != "matched" {
		return errNotCancellable
	}

	// 與使用者取消相同，先取得賣方錢包的分散式鎖。
	unlock, err := s.walletRepo.AcquireLocks(ctx, []int64{order.SellerID}, order.CryptoCurrency)
	if err != nil {
		return toAppError(ctx, "acquire wallet lock", err)
	}
	defer unlock()

	fromStatus := "matched"
	var locked *entity.Order
	// 鎖序：訂單列（FOR UPDATE）→ 付款嘗試列 → 掛單列 → 錢包列，與建立付款嘗試、綠界付款確認、取消、逾時一致。
	// 建立付款嘗試同樣先鎖訂單列並確認 matched，因此強制取消與建立付款嘗試互斥。
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var err error
		locked, err = s.orderRepo.FindByIDForUpdateInTx(ctx, session, order.ID)
		if err != nil {
			return err
		}
		if locked.Status != fromStatus {
			return errNotCancellable
		}
		// 存在待付款的付款嘗試時，買方可能已在綠界付款，訂單交由付款逾時處理。
		if _, err := s.paymentRepo.FindPendingByOrderForUpdateInTx(ctx, session, locked.ID); err == nil {
			return errPaymentInProgress
		} else if !errors.Is(err, sqlx.ErrNotFound) {
			return err
		}
		// 不寫入 cancelled_by_user_id：強制取消不計入任何使用者的每日取消次數。
		n, err := s.orderRepo.UpdateStatusInTx(ctx, session, locked.ID, fromStatus, "cancelled", map[string]interface{}{
			"cancelled_at":  time.Now(),
			"cancel_reason": reason,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotCancellable
		}
		if err := orderallocation.ReleaseInTx(ctx, session, s.listingRepo, s.walletRepo, locked); err != nil {
			return err
		}
		return s.statusLogRepo.AppendInTx(ctx, session, &orderstatuslogrepo.OrderStatusLog{
			OrderID:      locked.ID,
			FromStatus:   &fromStatus,
			ToStatus:     "cancelled",
			OperatorType: "admin",
			OperatorID:   &operatorID,
			Remark:       &reason,
		})
	})
	if err != nil {
		return toAppError(ctx, "force cancel order", err)
	}
	logx.WithContext(ctx).Infof("[backend-order] operator=%d action=force_cancel order=%d", operatorID, locked.ID)
	order_service.PublishOrderStatusChanged(s.publisher, locked, "cancelled")
	return nil
}

func (s *backendOrderService) CountReleaseOverdue(ctx context.Context) (int64, error) {
	n, err := s.orderRepo.CountReleaseOverdue(ctx)
	if err != nil {
		return 0, internal(ctx, "count release overdue", err)
	}
	return n, nil
}

func (s *backendOrderService) findOrder(ctx context.Context, orderID int64) (*entity.Order, error) {
	if orderID <= 0 {
		return nil, apierrors.ErrNotFound
	}
	order, err := s.orderRepo.FindByID(ctx, orderID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, apierrors.ErrNotFound
	}
	if err != nil {
		return nil, internal(ctx, "find order", err)
	}
	return order, nil
}

// toAppError 保留 AppError；其餘錯誤記錄後轉為 500，不把內部訊息回給呼叫端。
func toAppError(ctx context.Context, action string, err error) error {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return internal(ctx, action, err)
}

func internal(ctx context.Context, action string, err error) error {
	logx.WithContext(ctx).Errorf("[backend-order] %s: %v", action, err)
	return apierrors.ErrInternal
}
