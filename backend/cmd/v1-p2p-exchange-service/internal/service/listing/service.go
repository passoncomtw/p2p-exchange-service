package listing_service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ordersuspension"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/money"
)

// TxGuard 在建立掛單交易的最開頭（寫入任何資料之前）執行的檢查；回傳錯誤時整筆交易回滾。
// 例如商家掛單以此鎖定並檢查商家狀態，鎖序因此為「守衛鎖定的列 → 新掛單列 → 使用者列 → 錢包列」。
type TxGuard func(ctx context.Context, session sqlx.Session) error

type ListingService interface {
	Create(ctx context.Context, uid int64, req app_interface.CreateListingRequest) (*app_interface.CreateListingResponse, error)
	// CreateGuarded 與 Create 相同，另在同一交易的最開頭執行 guard。
	CreateGuarded(ctx context.Context, uid int64, req app_interface.CreateListingRequest, guard TxGuard) (*app_interface.CreateListingResponse, error)
	List(ctx context.Context, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error)
	ListMine(ctx context.Context, uid int64, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error)
	Get(ctx context.Context, id int64) (*app_interface.ListingItem, error)
	Cancel(ctx context.Context, uid, id int64) error
}

// walletLockTTL 建立與取消賣幣掛單時持有 Redis 錢包鎖 lock:wallet:{uid}:{currency} 的上限。
const walletLockTTL = 10 * time.Second

// supportedFiatCurrency 本版唯一開放的法幣。
const supportedFiatCurrency = "TWD"

var errFiatCurrencyNotSupported = apierrors.New(400, "fiatCurrency must be TWD")

// errListingNotCancellable 掛單已是終態（cancelled / completed），不可再取消。
var errListingNotCancellable = apierrors.New(400, "only active or paused listings can be cancelled")

// errInvalidPaymentMethod paymentMethodId 不屬於掛單者或已停用。
var errInvalidPaymentMethod = apierrors.New(400, "paymentMethodId must be one of your active payment methods")

type listingService struct {
	db          sqlx.SqlConn
	rdb         *rdb.Client
	listingRepo listingrepo.ListingRepository
	orderRepo   orderrepo.OrderRepository
	walletRepo  walletrepo.WalletRepository
	// suspensionRepo 建立掛單的交易內讀取掛單者的暫停下單狀態。
	suspensionRepo ordersuspensionrepo.OrderSuspensionRepository
	// paymentRepo 建立掛單的交易內確認 paymentMethodId 屬於掛單者且啟用中。
	paymentRepo paymentrepo.PaymentMethodRepository
}

func New(db sqlx.SqlConn, rdb *rdb.Client, listingRepo listingrepo.ListingRepository, orderRepo orderrepo.OrderRepository, walletRepo walletrepo.WalletRepository, suspensionRepo ordersuspensionrepo.OrderSuspensionRepository, paymentRepo paymentrepo.PaymentMethodRepository) ListingService {
	return &listingService{db: db, rdb: rdb, listingRepo: listingRepo, orderRepo: orderRepo, walletRepo: walletRepo, suspensionRepo: suspensionRepo, paymentRepo: paymentRepo}
}

func (s *listingService) Create(ctx context.Context, uid int64, req app_interface.CreateListingRequest) (*app_interface.CreateListingResponse, error) {
	return s.create(ctx, uid, req, nil)
}

func (s *listingService) CreateGuarded(ctx context.Context, uid int64, req app_interface.CreateListingRequest, guard TxGuard) (*app_interface.CreateListingResponse, error) {
	if guard == nil {
		return nil, apierrors.ErrInternal
	}
	return s.create(ctx, uid, req, guard)
}

func (s *listingService) create(ctx context.Context, uid int64, req app_interface.CreateListingRequest, guard TxGuard) (*app_interface.CreateListingResponse, error) {
	if err := validateCreateListingRequest(req); err != nil {
		return nil, err
	}

	if req.Type == "sell" && req.PaymentMethodID == nil {
		return nil, apierrors.New(400, "sell listing requires a payment method")
	}
	if !money.IsStorable(req.TotalAmount.Decimal) {
		return nil, apierrors.New(400, "totalAmount must have at most 18 decimal places")
	}

	l := &entity.Listing{
		UserID:           uid,
		Type:             req.Type,
		CryptoCurrency:   req.CryptoCurrency,
		FiatCurrency:     req.FiatCurrency,
		TotalAmount:      req.TotalAmount.Decimal,
		RemainingAmount:  req.TotalAmount.Decimal,
		Price:            req.Price.Decimal,
		MinOrderFiat:     req.MinOrderFiat.Decimal,
		MaxOrderFiat:     req.MaxOrderFiat.Decimal,
		PlatformFeeBase:  decimal.Zero,
		PlatformFeeRate:  decimal.Zero,
		PaymentFeeBase:   decimal.Zero,
		PaymentFeeRate:   decimal.Zero,
		PaymentTimeLimit: req.PaymentTimeLimit,
		PaymentMethodID:  req.PaymentMethodID,
		Status:           "active",
	}

	// Redis 錢包鎖在交易外取得（與取消掛單相同的鎖）。
	if l.Type == "sell" && s.rdb != nil {
		unlock, err := s.rdb.AcquireLock(ctx, walletLockKey(uid, l.CryptoCurrency), walletLockTTL)
		if err != nil {
			return nil, apierrors.ErrInternal
		}
		defer unlock()
	}

	// 賣幣掛單：建立掛單與鎖定掛單總量在同一筆交易內完成，可用額度不足時兩者一起回滾。
	// 鎖定流水的 ref_order_no 為 "L{掛單 id}"，可追溯到這筆掛單。
	// 交易內的鎖序為「（guard 鎖定的列）→ 收款帳戶列（FOR SHARE）→ 新掛單列 → 使用者列（FOR SHARE，暫停下單檢查）→ 錢包列」；
	// 任一檢查失敗時整筆回滾，不留下掛單或流水。
	var id int64
	if err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if guard != nil {
			if err := guard(ctx, session); err != nil {
				return err
			}
		}
		if err := s.requireOwnPaymentMethodInTx(ctx, session, uid, l.PaymentMethodID); err != nil {
			return err
		}
		var err error
		id, err = s.listingRepo.CreateInTx(ctx, session, l)
		if err != nil {
			return err
		}
		if err := ordersuspension.RequirePostAllowedInTx(ctx, s.suspensionRepo, session, uid); err != nil {
			return err
		}
		if l.Type != "sell" {
			return nil
		}
		return s.walletRepo.FreezeInTx(ctx, session, uid, l.CryptoCurrency, l.TotalAmount.StringFixed(money.Scale), walletrepo.ListingRef(id))
	}); err != nil {
		return nil, toAppError(err)
	}

	return &app_interface.CreateListingResponse{ID: id}, nil
}

func (s *listingService) List(ctx context.Context, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error) {
	rows, err := s.listingRepo.List(ctx, req.Type, req.Status, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	list := make([]app_interface.ListingItem, 0, len(rows))
	for _, row := range rows {
		list = append(list, toListingItem(row))
	}
	return &app_interface.ListListingsResponse{List: list}, nil
}

func (s *listingService) ListMine(ctx context.Context, uid int64, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error) {
	rows, err := s.listingRepo.ListByUser(ctx, uid, req.Type, req.Status, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	list := make([]app_interface.ListingItem, 0, len(rows))
	for _, row := range rows {
		list = append(list, toListingItem(row))
	}
	return &app_interface.ListListingsResponse{List: list}, nil
}

func (s *listingService) Get(ctx context.Context, id int64) (*app_interface.ListingItem, error) {
	row, err := s.listingRepo.FindByID(ctx, id)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}
	item := toListingItem(row)
	return &item, nil
}

func (s *listingService) Cancel(ctx context.Context, uid, id int64) error {
	listing, err := s.listingRepo.FindByID(ctx, id)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return apierrors.ErrNotFound
		}
		return apierrors.ErrInternal
	}

	if listing.UserID != uid {
		return apierrors.ErrForbidden
	}

	if listing.Status != "active" && listing.Status != "paused" {
		return errListingNotCancellable
	}

	if listing.Type == "sell" && s.rdb != nil {
		unlock, err := s.rdb.AcquireLock(ctx, walletLockKey(uid, listing.CryptoCurrency), walletLockTTL)
		if err != nil {
			return apierrors.ErrInternal
		}
		defer unlock()
	}

	// 以掛單列的 FOR UPDATE 鎖與建單、訂單釋放序列化：鎖內讀到的狀態與 remaining 才是可解凍的額度，
	// 鎖內查到的進行中訂單也不會漏掉並發建立的訂單（建單同樣先鎖這一列）。
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		locked, err := s.listingRepo.FindByIDForUpdateInTx(ctx, session, id)
		if err != nil {
			if err == sqlx.ErrNotFound {
				return apierrors.ErrNotFound
			}
			return apierrors.ErrInternal
		}
		if locked.Status != "active" && locked.Status != "paused" {
			return errListingNotCancellable
		}

		hasActiveOrders, err := s.orderRepo.HasActiveOrdersByListingInTx(ctx, session, id)
		if err != nil {
			return apierrors.ErrInternal
		}
		if hasActiveOrders {
			return apierrors.New(400, "listing has active orders")
		}

		n, err := s.listingRepo.CancelInTx(ctx, session, id)
		if err != nil {
			return apierrors.ErrInternal
		}
		if n == 0 {
			return apierrors.New(409, "listing status changed")
		}

		// 剩餘可購的鎖定額度轉回可用；鎖定額度不足（例如沒有對應鎖定的掛單）時整筆回滾，掛單維持原狀態。
		if locked.Type == "sell" && locked.RemainingAmount.IsPositive() {
			if err := s.walletRepo.UnfreezeInTx(ctx, session, uid, locked.CryptoCurrency, locked.RemainingAmount, walletrepo.ListingRef(id)); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return toAppError(err)
	}
	return nil
}

// requireOwnPaymentMethodInTx 有帶 paymentMethodId 時，必須是掛單者本人且啟用中的收款帳戶。
func (s *listingService) requireOwnPaymentMethodInTx(ctx context.Context, session sqlx.Session, uid int64, paymentMethodID *int64) error {
	if paymentMethodID == nil {
		return nil
	}
	owned, err := s.paymentRepo.IsActiveOwnedForShareInTx(ctx, session, *paymentMethodID, uid)
	if err != nil {
		return err
	}
	if !owned {
		return errInvalidPaymentMethod
	}
	return nil
}

// toAppError 保留交易中回傳的 AppError；其餘（資料庫等）錯誤一律轉為 500，不把內部訊息回給使用者。
func toAppError(err error) error {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return apierrors.ErrInternal
}

// validateCreateListingRequest 驗證掛單的數值欄位，必須在凍結餘額之前執行：
// 負數的 totalAmount 會讓 Freeze 反向增加可用餘額，等同憑空造幣；
// 金額字串的格式、小數位數與範圍已由 money.Amount 在反序列化時驗證。
func validateCreateListingRequest(req app_interface.CreateListingRequest) error {
	// 系統設定的單筆上下限以 TWD 計，本版只開放 TWD 掛單。
	if req.FiatCurrency != supportedFiatCurrency {
		return errFiatCurrencyNotSupported
	}
	if !req.TotalAmount.IsPositive() {
		return apierrors.New(400, "totalAmount must be greater than 0")
	}
	if !req.Price.IsPositive() {
		return apierrors.New(400, "price must be greater than 0")
	}
	if req.MinOrderFiat.IsNegative() {
		return apierrors.New(400, "minOrderFiat must not be negative")
	}
	if req.MaxOrderFiat.LessThan(req.MinOrderFiat.Decimal) {
		return apierrors.New(400, "maxOrderFiat must not be less than minOrderFiat")
	}
	// paymentTimeLimit 保留相容（仍須大於 0 並存於掛單），訂單的付款期限一律取自系統設定。
	if req.PaymentTimeLimit <= 0 {
		return apierrors.New(400, "paymentTimeLimit must be greater than 0")
	}
	return nil
}

func walletLockKey(userID int64, currency string) string {
	return fmt.Sprintf("lock:wallet:%d:%s", userID, currency)
}

func toListingItem(l *entity.Listing) app_interface.ListingItem {
	return app_interface.ListingItem{
		ID:               l.ID,
		UserID:           l.UserID,
		Type:             l.Type,
		CryptoCurrency:   l.CryptoCurrency,
		FiatCurrency:     l.FiatCurrency,
		TotalAmount:      l.TotalAmount,
		RemainingAmount:  l.RemainingAmount,
		Price:            l.Price,
		MinOrderFiat:     l.MinOrderFiat,
		MaxOrderFiat:     l.MaxOrderFiat,
		PlatformFeeBase:  l.PlatformFeeBase,
		PlatformFeeRate:  l.PlatformFeeRate,
		PaymentFeeBase:   l.PaymentFeeBase,
		PaymentFeeRate:   l.PaymentFeeRate,
		PaymentTimeLimit: l.PaymentTimeLimit,
		PaymentMethodID:  l.PaymentMethodID,
		Status:           l.Status,
		CreatedAt:        l.CreatedAt.Format(time.RFC3339),
	}
}
