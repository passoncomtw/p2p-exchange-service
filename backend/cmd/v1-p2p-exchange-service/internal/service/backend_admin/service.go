package backend_admin_service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	apierrors "p2p-exchange/internal/errors"
)

// errListingNotCancellable 掛單已是終態（cancelled / completed），不可再下架。
var errListingNotCancellable = apierrors.New(http.StatusBadRequest, "only active or paused listings can be cancelled")

type BackendAdminService interface {
	// ListListings 營運掛單列表：狀態篩選、分頁與總筆數，附擁有者名稱、保留數量、成交數量與進行中訂單數。
	ListListings(ctx context.Context, req backend_interface.BackendListListingsRequest) (*backend_interface.BackendListListingsResponse, error)
	// ForceCancelListing 營運強制下架 active / paused 掛單，與操作紀錄同一交易寫入。
	// operatorID 必須由 handler 從授權中介層取得；絕不可來自 request body。
	ForceCancelListing(ctx context.Context, operatorID, listingID int64) error
	ListOrders(ctx context.Context, req backend_interface.BackendListOrdersRequest) (*app_interface.ListOrdersResponse, error)
	// ListMembers 分頁查詢 App 會員。
	ListMembers(ctx context.Context, keyword string, limit, offset int64) (*backend_interface.BackendListMembersResponse, error)
	// DepositToMember 後台手動為會員入金。
	// adminUID 為執行此操作的後台帳號 ID，必須由 handler 從 JWT context 取得後傳入，
	// 用於稽核記錄；絕不可來自 request body。
	DepositToMember(ctx context.Context, adminUID int64, id int64, currency string, amount string) (*backend_interface.BackendDepositResponse, error)
	// SuspendMemberOrdering 暫停會員下單（吃單與建立掛單），reason 會顯示給該會員。
	// operatorID 為操作人（後台帳號 ID），必須由 handler 從授權中介層取得；絕不可來自 request body。
	// 會員不存在回 404，已是暫停狀態回 409。
	SuspendMemberOrdering(ctx context.Context, operatorID, memberID int64, reason string) error
	// ResumeMemberOrdering 恢復會員下單。operatorID 規則同 SuspendMemberOrdering；
	// 會員不存在回 404，未暫停回 409。
	ResumeMemberOrdering(ctx context.Context, operatorID, memberID int64) error
	// GetPlatformWalletInfo 聚合平台 Tron 熱錢包與 ECPay 設定資訊（唯讀，永遠成功回應）。
	GetPlatformWalletInfo(ctx context.Context) (*backend_interface.PlatformWalletInfoResponse, error)
	// ListFiatWithdrawals 分頁查詢法幣提領申請（含完整銀行帳號，供後台審核核對）。
	ListFiatWithdrawals(ctx context.Context, status string, limit, offset int64) (*backend_interface.BackendListFiatWithdrawalsResponse, error)
	// ReviewFiatWithdrawal 審核法幣提領申請（approve 扣款 / reject 解凍）。
	// reviewerID 為審核人（後台帳號 ID），必須由 handler 從 JWT context 取得後傳入；
	// 絕不可來自 request body。已審核過的申請回傳 409。
	ReviewFiatWithdrawal(ctx context.Context, reviewerID, id int64, action, reason string) error
}

type backendAdminService struct {
	db               sqlx.SqlConn
	cfg              *config.Config
	listingRepo      listingrepo.ListingRepository
	orderRepo        orderrepo.OrderRepository
	walletRepo       walletrepo.WalletRepository
	userRepo         userrepo.UserRepository
	fiatWithdrawRepo fiatwithdrawrepo.FiatWithdrawRepository
	suspensionRepo   ordersuspensionrepo.OrderSuspensionRepository
}

func New(
	db sqlx.SqlConn,
	cfg *config.Config,
	listingRepo listingrepo.ListingRepository,
	orderRepo orderrepo.OrderRepository,
	walletRepo walletrepo.WalletRepository,
	userRepo userrepo.UserRepository,
	fiatWithdrawRepo fiatwithdrawrepo.FiatWithdrawRepository,
	suspensionRepo ordersuspensionrepo.OrderSuspensionRepository,
) BackendAdminService {
	return &backendAdminService{
		db:               db,
		cfg:              cfg,
		listingRepo:      listingRepo,
		orderRepo:        orderRepo,
		walletRepo:       walletRepo,
		userRepo:         userRepo,
		fiatWithdrawRepo: fiatWithdrawRepo,
		suspensionRepo:   suspensionRepo,
	}
}

func (s *backendAdminService) ListListings(ctx context.Context, req backend_interface.BackendListListingsRequest) (*backend_interface.BackendListListingsResponse, error) {
	rows, err := s.listingRepo.BackendList(ctx, req.Type, req.Status, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	total, err := s.listingRepo.BackendCount(ctx, req.Type, req.Status)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.BackendListingItem, 0, len(rows))
	for _, l := range rows {
		items = append(items, backend_interface.BackendListingItem{
			ListingItem:      listing_service.ToListingItem(&l.Listing),
			OwnerName:        l.OwnerName,
			MerchantID:       l.MerchantID,
			ReservedAmount:   l.ReservedAmount,
			FilledAmount:     l.FilledAmount,
			ActiveOrderCount: l.ActiveOrderCount,
		})
	}
	return &backend_interface.BackendListListingsResponse{List: items, Total: total}, nil
}

func (s *backendAdminService) ForceCancelListing(ctx context.Context, operatorID, listingID int64) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	// 鎖序：掛單列（FOR UPDATE）→ 錢包列；不鎖商家列，與停權（商家列 → 掛單列）不會互相等待成環。
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		locked, err := s.listingRepo.FindByIDForUpdateInTx(ctx, session, listingID)
		if errors.Is(err, sqlx.ErrNotFound) {
			return apierrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if !locked.IsOpen() {
			return errListingNotCancellable
		}
		if err := listing_service.CancelLockedInTx(ctx, session, s.listingRepo, s.walletRepo, locked); err != nil {
			return err
		}
		return s.listingRepo.InsertOperationLogInTx(ctx, session, &entity.ListingOperationLog{
			ListingID:    listingID,
			Action:       entity.ListingActionForceCancel,
			StatusBefore: locked.Status,
			StatusAfter:  entity.ListingStatusCancelled,
			OperatorID:   operatorID,
		})
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return appErr
		}
		logx.WithContext(ctx).Errorf("[backend-admin] force cancel listing %d failed: %v", listingID, err)
		return apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-admin] operator=%d action=force_cancel listing=%d", operatorID, listingID)
	return nil
}

func (s *backendAdminService) ListOrders(ctx context.Context, req backend_interface.BackendListOrdersRequest) (*app_interface.ListOrdersResponse, error) {
	orders, err := s.orderRepo.BackendList(ctx, req.Status, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	items := make([]app_interface.OrderItem, 0, len(orders))
	for _, o := range orders {
		items = append(items, toOrderItem(o))
	}
	return &app_interface.ListOrdersResponse{List: items}, nil
}

func toOrderItem(o *entity.Order) app_interface.OrderItem {
	item := app_interface.OrderItem{
		ID:                o.ID,
		OrderNo:           o.OrderNo,
		ListingID:         o.ListingID,
		ListingType:       o.ListingType,
		SellerID:          o.SellerID,
		BuyerID:           o.BuyerID,
		CryptoCurrency:    o.CryptoCurrency,
		FiatCurrency:      o.FiatCurrency,
		CryptoAmount:      o.CryptoAmount,
		Price:             o.Price,
		FiatAmount:        o.FiatAmount,
		PlatformFeeBase:   o.PlatformFeeBase,
		PlatformFeeAmount: o.PlatformFeeAmount,
		PaymentFeeBase:    o.PaymentFeeBase,
		PaymentFeeAmount:  o.PaymentFeeAmount,
		TotalFee:          o.TotalFee,
		TotalAmount:       o.TotalAmount,
		PaymentMethodID:   o.PaymentMethodID,
		Status:            o.Status,
		PaymentChannel:    o.PaymentChannel,
		PaymentDeadline:   o.PaymentDeadline.Format(time.RFC3339),
		CancelReason:      o.CancelReason,
		CreatedAt:         o.CreatedAt.Format(time.RFC3339),
	}
	if o.PaidAt != nil {
		s := o.PaidAt.Format(time.RFC3339)
		item.PaidAt = &s
	}
	if o.ConfirmedAt != nil {
		s := o.ConfirmedAt.Format(time.RFC3339)
		item.ConfirmedAt = &s
	}
	if o.CompletedAt != nil {
		s := o.CompletedAt.Format(time.RFC3339)
		item.CompletedAt = &s
	}
	if o.CancelledAt != nil {
		s := o.CancelledAt.Format(time.RFC3339)
		item.CancelledAt = &s
	}
	return item
}
