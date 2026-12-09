// Package merchant_order_service 商家查詢本人（賣方）訂單的詳情與處理紀錄。
//
// 只認訂單的賣方為目前商家的專屬 app_users.id；不是本人的訂單與不存在的訂單回相同的 404，不透露訂單是否存在。
// 回應不含 ATM 虛擬帳號、銀行代碼與付款連結。
package merchant_order_service

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	apierrors "p2p-exchange/internal/errors"
)

type MerchantOrderService interface {
	// List 本人為賣方的訂單（新到舊）；status 為空時不過濾。
	List(ctx context.Context, sellerID int64, status string, limit, offset int64) (*merchant_interface.ListOrdersResponse, error)
	// Get 本人為賣方的訂單詳情。
	Get(ctx context.Context, sellerID, orderID int64) (*merchant_interface.OrderDetailResponse, error)
	// ListLogs 本人為賣方的訂單處理紀錄。
	ListLogs(ctx context.Context, sellerID, orderID int64) (*merchant_interface.OrderLogsResponse, error)
}

type merchantOrderService struct {
	orderRepo     orderrepo.OrderRepository
	paymentRepo   orderpaymentrepo.OrderPaymentRepository
	statusLogRepo orderstatuslogrepo.OrderStatusLogRepository
}

func New(
	orderRepo orderrepo.OrderRepository,
	paymentRepo orderpaymentrepo.OrderPaymentRepository,
	statusLogRepo orderstatuslogrepo.OrderStatusLogRepository,
) MerchantOrderService {
	return &merchantOrderService{orderRepo: orderRepo, paymentRepo: paymentRepo, statusLogRepo: statusLogRepo}
}

// ownOrder 讀取訂單並確認賣方為 sellerID；不存在與非本人回相同的 404。
func (s *merchantOrderService) ownOrder(ctx context.Context, sellerID, orderID int64) (*entity.Order, error) {
	if sellerID <= 0 || orderID <= 0 {
		return nil, apierrors.ErrNotFound
	}
	order, err := s.orderRepo.FindByID(ctx, orderID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, apierrors.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if order.SellerID != sellerID {
		return nil, apierrors.ErrNotFound
	}
	return order, nil
}

// sellerRole 商家只能是賣方，訂單列表固定查詢本人為賣方的訂單。
const sellerRole = "seller"

func (s *merchantOrderService) List(ctx context.Context, sellerID int64, status string, limit, offset int64) (*merchant_interface.ListOrdersResponse, error) {
	if sellerID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	rows, err := s.orderRepo.List(ctx, sellerID, sellerRole, status, limit, offset)
	if err != nil {
		return nil, err
	}
	list := make([]merchant_interface.OrderListItem, 0, len(rows))
	for _, o := range rows {
		list = append(list, toListItem(o))
	}
	return &merchant_interface.ListOrdersResponse{List: list}, nil
}

func toListItem(o *entity.Order) merchant_interface.OrderListItem {
	return merchant_interface.OrderListItem{
		OrderItem:  order_service.ToOrderItem(o),
		RemindedAt: order_service.FormatOptionalTime(o.RemindedAt),
	}
}

func (s *merchantOrderService) Get(ctx context.Context, sellerID, orderID int64) (*merchant_interface.OrderDetailResponse, error) {
	order, err := s.ownOrder(ctx, sellerID, orderID)
	if err != nil {
		return nil, err
	}
	resp := &merchant_interface.OrderDetailResponse{OrderListItem: toListItem(order)}
	if order.PaymentChannel != entity.PaymentChannelECPay {
		return resp, nil
	}
	payment, err := s.paymentRepo.FindSettledOrLatestByOrder(ctx, order.ID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, err
	}
	method := payment.Method
	resp.PaymentMethod = &method
	if payment.Status == entity.OrderPaymentStatusPaid && payment.GatewayTradeNo != nil {
		tradeNo := *payment.GatewayTradeNo
		resp.GatewayTradeNo = &tradeNo
	}
	return resp, nil
}

func (s *merchantOrderService) ListLogs(ctx context.Context, sellerID, orderID int64) (*merchant_interface.OrderLogsResponse, error) {
	order, err := s.ownOrder(ctx, sellerID, orderID)
	if err != nil {
		return nil, err
	}
	rows, err := s.statusLogRepo.ListByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	list := make([]merchant_interface.OrderLogItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, merchant_interface.OrderLogItem{
			FromStatus:   r.FromStatus,
			ToStatus:     r.ToStatus,
			OperatorType: r.OperatorType,
			Remark:       r.Remark,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &merchant_interface.OrderLogsResponse{List: list}, nil
}
