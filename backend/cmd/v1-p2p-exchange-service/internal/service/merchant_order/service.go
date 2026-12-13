// Package merchant_order_service 商家查詢本人掛單的訂單詳情與處理紀錄。
//
// 只認訂單的掛單擁有者（sell 訂單的賣方、buy 訂單的買方）為目前商家的專屬 app_users.id；
// 不是本人的訂單與不存在的訂單回相同的 404，不透露訂單是否存在。
// 回應不含 ATM 虛擬帳號、銀行代碼與付款連結；manual 訂單附訂單成立時的收款帳戶。
package merchant_order_service

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	paymentmethodrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	apierrors "p2p-exchange/internal/errors"
)

type MerchantOrderService interface {
	// List 本人為掛單擁有者的訂單（新到舊）；status 為逗號分隔的狀態，空值不過濾、不在白名單內回 400。
	List(ctx context.Context, ownerID int64, status string, limit, offset int64) (*merchant_interface.ListOrdersResponse, error)
	// Summary 本人為掛單擁有者的全部訂單彙總：各狀態筆數與各掛單的成交、保留數量。
	Summary(ctx context.Context, ownerID int64) (*merchant_interface.OrderSummaryResponse, error)
	// Get 本人為掛單擁有者的訂單詳情。
	Get(ctx context.Context, ownerID, orderID int64) (*merchant_interface.OrderDetailResponse, error)
	// ListLogs 本人為掛單擁有者的訂單處理紀錄。
	ListLogs(ctx context.Context, ownerID, orderID int64) (*merchant_interface.OrderLogsResponse, error)
}

type merchantOrderService struct {
	orderRepo         orderrepo.OrderRepository
	paymentRepo       orderpaymentrepo.OrderPaymentRepository
	statusLogRepo     orderstatuslogrepo.OrderStatusLogRepository
	paymentMethodRepo paymentmethodrepo.PaymentMethodRepository
}

func New(
	orderRepo orderrepo.OrderRepository,
	paymentRepo orderpaymentrepo.OrderPaymentRepository,
	statusLogRepo orderstatuslogrepo.OrderStatusLogRepository,
	paymentMethodRepo paymentmethodrepo.PaymentMethodRepository,
) MerchantOrderService {
	return &merchantOrderService{orderRepo: orderRepo, paymentRepo: paymentRepo, statusLogRepo: statusLogRepo, paymentMethodRepo: paymentMethodRepo}
}

// ownOrder 讀取訂單並確認掛單擁有者為 ownerID；不存在與非本人（含吃單者）回相同的 404。
func (s *merchantOrderService) ownOrder(ctx context.Context, ownerID, orderID int64) (*entity.Order, error) {
	if ownerID <= 0 || orderID <= 0 {
		return nil, apierrors.ErrNotFound
	}
	order, err := s.orderRepo.FindByID(ctx, orderID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, apierrors.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if order.OwnerID() != ownerID {
		return nil, apierrors.ErrNotFound
	}
	return order, nil
}

// ownerRole 商家訂單列表固定查詢本人為掛單擁有者的訂單。
const ownerRole = "owner"

func (s *merchantOrderService) List(ctx context.Context, ownerID int64, status string, limit, offset int64) (*merchant_interface.ListOrdersResponse, error) {
	if ownerID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	statuses, err := order_service.ParseStatusFilter(status)
	if err != nil {
		return nil, err
	}
	rows, err := s.orderRepo.List(ctx, ownerID, ownerRole, statuses, limit, offset)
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

func (s *merchantOrderService) Summary(ctx context.Context, ownerID int64) (*merchant_interface.OrderSummaryResponse, error) {
	if ownerID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	groups, err := s.orderRepo.GroupByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return summarize(groups), nil
}

type listingAmounts struct {
	sold     decimal.Decimal
	reserved decimal.Decimal
}

// summarize 把分組結果轉為各狀態筆數與各掛單的成交、保留數量；groups 依掛單排序，輸出維持同一順序。
func summarize(groups []*orderrepo.OwnerOrderGroup) *merchant_interface.OrderSummaryResponse {
	var counts merchant_interface.OrderStatusCounts
	countOf := map[string]*int64{
		"matched":   &counts.Matched,
		"paid":      &counts.Paid,
		"releasing": &counts.Releasing,
		"completed": &counts.Completed,
		"cancelled": &counts.Cancelled,
		"timeout":   &counts.Timeout,
	}
	var listingIDs []int64
	amounts := map[int64]*listingAmounts{}
	for _, g := range groups {
		if count, ok := countOf[g.Status]; ok {
			*count += g.Count
		}
		a := amounts[g.ListingID]
		if a == nil {
			a = &listingAmounts{}
			amounts[g.ListingID] = a
			listingIDs = append(listingIDs, g.ListingID)
		}
		switch g.Status {
		case "completed":
			a.sold = a.sold.Add(g.ReleasedAmount)
		case "matched", "paid", "releasing":
			a.reserved = a.reserved.Add(g.CryptoAmount)
		}
	}
	listings := make([]merchant_interface.ListingOrderAmounts, 0, len(listingIDs))
	for _, id := range listingIDs {
		listings = append(listings, merchant_interface.ListingOrderAmounts{
			ListingID:      id,
			SoldAmount:     amounts[id].sold.String(),
			ReservedAmount: amounts[id].reserved.String(),
		})
	}
	return &merchant_interface.OrderSummaryResponse{StatusCounts: counts, Listings: listings}
}

func (s *merchantOrderService) Get(ctx context.Context, ownerID, orderID int64) (*merchant_interface.OrderDetailResponse, error) {
	order, err := s.ownOrder(ctx, ownerID, orderID)
	if err != nil {
		return nil, err
	}
	resp := &merchant_interface.OrderDetailResponse{OrderListItem: toListItem(order)}
	if order.PaymentChannel == entity.PaymentChannelManual {
		account, err := s.receivingAccount(ctx, order)
		if err != nil {
			return nil, err
		}
		resp.ReceivingAccount = account
		return resp, nil
	}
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

// receivingAccount 訂單成立時記錄的收款帳戶（orders.payment_method_id，不論目前是否仍啟用）。
// 訂單沒有收款帳戶、帳戶不存在或不屬於訂單賣方時不回傳（null）。
func (s *merchantOrderService) receivingAccount(ctx context.Context, order *entity.Order) (*merchant_interface.ReceivingAccount, error) {
	if order.PaymentMethodID == nil || *order.PaymentMethodID <= 0 {
		return nil, nil
	}
	pm, err := s.paymentMethodRepo.FindByID(ctx, *order.PaymentMethodID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if pm.UserID != order.SellerID {
		return nil, nil
	}
	return &merchant_interface.ReceivingAccount{
		BankName:      pm.BankName,
		AccountName:   pm.AccountName,
		AccountNumber: pm.AccountNumber,
	}, nil
}

func (s *merchantOrderService) ListLogs(ctx context.Context, ownerID, orderID int64) (*merchant_interface.OrderLogsResponse, error) {
	order, err := s.ownOrder(ctx, ownerID, orderID)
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
