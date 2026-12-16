// Package listing_service 掛單：商家建立、修改、暫停、恢復與下架賣幣（sell）與買幣（buy）掛單，以及市場列表與詳情。
//
// 本版只有商家可建立掛單：建立、修改、暫停與恢復一律須在交易開頭執行商家守衛（TxGuard）；
// App 使用者不能建立掛單，但仍可下架自己既有的掛單。buy 掛單建立時不鎖定額度、不指定收款帳戶。
//
// 不變量：
//   - I1：sell 掛單在賣方錢包鎖定中的額度 = （active / paused 時的 remaining）+ 該掛單 matched / paid 訂單數量和。
//   - I2：0 <= remaining <= total。
//
// 鎖序：商家列（守衛）→ 收款方式列 → 掛單列 → 使用者列 → 錢包列；訂單路徑為 訂單 → 掛單 → 錢包。
package listing_service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ordersuspension"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
)

// TxGuard 在交易的最開頭（讀寫任何掛單資料之前）執行的檢查；回傳錯誤時整筆交易回滾。
// 商家掛單以此鎖定（FOR SHARE）並檢查商家狀態，鎖序因此為「商家列 → 掛單列 → … → 錢包列」。
type TxGuard func(ctx context.Context, session sqlx.Session) error

// CreateInput 建立掛單的內容。Type 空值或 sell 為賣幣掛單、buy 為買幣掛單，其他值 400。
// 收款帳戶與付款時限不由呼叫端指定：sell 掛單的收款帳戶取自掛單者唯一啟用中的收款方式（buy 掛單為 NULL），
// 付款時限取自系統設定。
type CreateInput struct {
	Type           string
	CryptoCurrency string
	FiatCurrency   string
	TotalAmount    decimal.Decimal
	Terms          Terms
}

// Terms 可修改的掛單條件：單價與單筆法幣限額。修改只套用到之後成立的訂單。
type Terms struct {
	Price        decimal.Decimal
	MinOrderFiat decimal.Decimal
	MaxOrderFiat decimal.Decimal
}

type ListingService interface {
	// Create 建立掛單；sell 掛單鎖定 totalAmount，buy 掛單不鎖定。guard 必填（商家守衛）。
	Create(ctx context.Context, uid int64, in CreateInput, guard TxGuard) (*app_interface.CreateListingResponse, error)
	// UpdateTerms 修改本人 active / paused 掛單的單價與單筆限額；guard 必填。
	UpdateTerms(ctx context.Context, uid, id int64, terms Terms, guard TxGuard) error
	// Pause 暫停本人 active 掛單；guard 必填。
	Pause(ctx context.Context, uid, id int64, guard TxGuard) error
	// Resume 恢復本人 paused 掛單；guard 必填。
	Resume(ctx context.Context, uid, id int64, guard TxGuard) error
	// Cancel 下架本人 active / paused 掛單：剩餘可購的鎖定立即解除，進行中訂單保留的數量待訂單結束。
	// guard 可為 nil（App 既有掛單的下架）。
	Cancel(ctx context.Context, uid, id int64, guard TxGuard) error

	// ListMarket 市場列表：只回 type 指定類型（空值為 sell，buy 為買幣，其他值 400）的可成交掛單。
	ListMarket(ctx context.Context, req app_interface.ListListingsRequest) (*app_interface.ListMarketListingsResponse, error)
	ListMine(ctx context.Context, uid int64, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error)
	Get(ctx context.Context, id int64) (*app_interface.MarketListingItem, error)
}

// supportedFiatCurrency 本版唯一開放的法幣。
const supportedFiatCurrency = "TWD"

// maxPriceDecimals 單價小數位數上限（listings.price 為 NUMERIC(20, 8)）。
const maxPriceDecimals = 8

var (
	errFiatCurrencyNotSupported = apierrors.New(http.StatusBadRequest, "fiatCurrency must be TWD")
	errInvalidListingType       = apierrors.New(http.StatusBadRequest, "type must be sell or buy")
	// errListingNotCancellable 掛單已是終態（cancelled / completed），不可再下架。
	errListingNotCancellable = apierrors.New(http.StatusBadRequest, "only active or paused listings can be cancelled")
	errListingStatusChanged  = apierrors.New(http.StatusConflict, "listing status changed")
	errGuardRequired         = apierrors.ErrInternal

	errPaymentMethodMissing   = apierrors.New(http.StatusBadRequest, "請先新增收款方式")
	errPaymentMethodAmbiguous = apierrors.New(http.StatusConflict, "收款方式不只一筆，無法決定收款帳戶")
	errPricePrecision         = apierrors.New(http.StatusBadRequest, "單價最多 8 位小數")
	errListingNotEditable     = apierrors.New(http.StatusBadRequest, "只有上架中或暫停中的掛單可以修改")
	errListingNotPausable     = apierrors.New(http.StatusBadRequest, "只有上架中的掛單可以暫停")
	errListingNotResumable    = apierrors.New(http.StatusBadRequest, "只有暫停中的掛單可以恢復")
)

type listingService struct {
	db          sqlx.SqlConn
	listingRepo listingrepo.ListingRepository
	walletRepo  walletrepo.WalletRepository
	// suspensionRepo 建立掛單的交易內讀取掛單者的暫停下單狀態。
	suspensionRepo ordersuspensionrepo.OrderSuspensionRepository
	// paymentRepo 建立掛單的交易內取得掛單者唯一啟用中的收款方式。
	paymentRepo paymentrepo.PaymentMethodRepository
	// settingRepo 交易內讀取系統設定（單筆上下限、付款時限）。
	settingRepo systemsettingrepo.SystemSettingRepository
}

func New(
	db sqlx.SqlConn,
	listingRepo listingrepo.ListingRepository,
	walletRepo walletrepo.WalletRepository,
	suspensionRepo ordersuspensionrepo.OrderSuspensionRepository,
	paymentRepo paymentrepo.PaymentMethodRepository,
	settingRepo systemsettingrepo.SystemSettingRepository,
) ListingService {
	return &listingService{
		db: db, listingRepo: listingRepo, walletRepo: walletRepo,
		suspensionRepo: suspensionRepo, paymentRepo: paymentRepo, settingRepo: settingRepo,
	}
}

func (s *listingService) Create(ctx context.Context, uid int64, in CreateInput, guard TxGuard) (*app_interface.CreateListingResponse, error) {
	if guard == nil {
		return nil, errGuardRequired
	}
	listingType, err := normalizeListingType(in.Type)
	if err != nil {
		return nil, err
	}
	if err := validateCreateInput(in); err != nil {
		return nil, err
	}

	// sell 掛單的 Redis 錢包鎖在交易外取得（與下架相同的鎖）；buy 掛單不動錢包。
	if listingType == entity.ListingTypeSell {
		unlock, err := s.walletRepo.AcquireLocks(ctx, []int64{uid}, in.CryptoCurrency)
		if err != nil {
			return nil, apierrors.ErrInternal
		}
		defer unlock()
	}

	// 建立掛單與鎖定掛單總量在同一筆交易內完成，任一檢查失敗整筆回滾，不留下掛單或流水。
	// 鎖序：guard 鎖定的商家列 → 收款方式列（FOR SHARE，只有 sell）→ 新掛單列 → 使用者列（FOR SHARE，暫停下單）→ 錢包列（只有 sell）。
	// 鎖定流水的 ref_order_no 為 "L{掛單 id}"。
	var id int64
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := guard(ctx, session); err != nil {
			return err
		}
		settings, err := s.settingRepo.GetInTx(ctx, session)
		if err != nil {
			return err
		}
		if err := validateTermsAgainstSettings(in.Terms, settings); err != nil {
			return err
		}
		var paymentMethodID *int64
		if listingType == entity.ListingTypeSell {
			soleID, err := s.soleActivePaymentMethodInTx(ctx, session, uid)
			if err != nil {
				return err
			}
			paymentMethodID = &soleID
		}
		l := &entity.Listing{
			UserID:           uid,
			Type:             listingType,
			CryptoCurrency:   in.CryptoCurrency,
			FiatCurrency:     in.FiatCurrency,
			TotalAmount:      in.TotalAmount,
			RemainingAmount:  in.TotalAmount,
			Price:            in.Terms.Price,
			MinOrderFiat:     in.Terms.MinOrderFiat,
			MaxOrderFiat:     in.Terms.MaxOrderFiat,
			PlatformFeeBase:  decimal.Zero,
			PlatformFeeRate:  decimal.Zero,
			PaymentFeeBase:   decimal.Zero,
			PaymentFeeRate:   decimal.Zero,
			PaymentTimeLimit: settings.PaymentTimeLimitMinutes,
			PaymentMethodID:  paymentMethodID,
			Status:           entity.ListingStatusActive,
		}
		id, err = s.listingRepo.CreateInTx(ctx, session, l)
		if err != nil {
			return err
		}
		if err := ordersuspension.RequirePostAllowedInTx(ctx, s.suspensionRepo, session, uid); err != nil {
			return err
		}
		if listingType == entity.ListingTypeBuy {
			return nil
		}
		return s.walletRepo.FreezeInTx(ctx, session, uid, l.CryptoCurrency, l.TotalAmount.StringFixed(money.Scale), walletrepo.ListingRef(id))
	})
	if err != nil {
		return nil, toAppError(err)
	}
	return &app_interface.CreateListingResponse{ID: id}, nil
}

func (s *listingService) UpdateTerms(ctx context.Context, uid, id int64, terms Terms, guard TxGuard) error {
	if guard == nil {
		return errGuardRequired
	}
	if err := validateTerms(terms); err != nil {
		return err
	}
	// 只改掛單列；既有訂單的單價與法幣金額在成立時已寫入訂單，不受影響。
	return s.mutateOwnLocked(ctx, uid, id, guard, func(ctx context.Context, session sqlx.Session, locked *entity.Listing) error {
		if !locked.IsOpen() {
			return errListingNotEditable
		}
		settings, err := s.settingRepo.GetInTx(ctx, session)
		if err != nil {
			return err
		}
		if err := validateTermsAgainstSettings(terms, settings); err != nil {
			return err
		}
		n, err := s.listingRepo.UpdateTermsInTx(ctx, session, id, terms.Price, terms.MinOrderFiat, terms.MaxOrderFiat)
		return requireOneRow(n, err)
	})
}

func (s *listingService) Pause(ctx context.Context, uid, id int64, guard TxGuard) error {
	return s.transition(ctx, uid, id, guard, entity.ListingStatusActive, entity.ListingStatusPaused, errListingNotPausable)
}

func (s *listingService) Resume(ctx context.Context, uid, id int64, guard TxGuard) error {
	return s.transition(ctx, uid, id, guard, entity.ListingStatusPaused, entity.ListingStatusActive, errListingNotResumable)
}

// transition 暫停與恢復只改狀態，不動剩餘量與錢包（鎖定額度仍由掛單保留）。
func (s *listingService) transition(ctx context.Context, uid, id int64, guard TxGuard, from, to string, wrongStatus error) error {
	if guard == nil {
		return errGuardRequired
	}
	return s.mutateOwnLocked(ctx, uid, id, guard, func(ctx context.Context, session sqlx.Session, locked *entity.Listing) error {
		if locked.Status != from {
			return wrongStatus
		}
		n, err := s.listingRepo.TransitionStatusInTx(ctx, session, id, from, to)
		return requireOneRow(n, err)
	})
}

func (s *listingService) Cancel(ctx context.Context, uid, id int64, guard TxGuard) error {
	listing, err := s.listingRepo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return apierrors.ErrNotFound
		}
		return apierrors.ErrInternal
	}
	if listing.UserID != uid {
		return apierrors.ErrForbidden
	}
	if !listing.IsOpen() {
		return errListingNotCancellable
	}

	if listing.Type == entity.ListingTypeSell {
		unlock, err := s.walletRepo.AcquireLocks(ctx, []int64{uid}, listing.CryptoCurrency)
		if err != nil {
			return apierrors.ErrInternal
		}
		defer unlock()
	}

	// 以掛單列的 FOR UPDATE 鎖與建單、訂單釋放、放行序列化：鎖內讀到的狀態與 remaining 才是可解除的額度。
	// 進行中訂單保留的數量不在 remaining 內，訂單結束時依 orderallocation 解除或轉移。
	return s.mutateOwnLocked(ctx, uid, id, guard, func(ctx context.Context, session sqlx.Session, locked *entity.Listing) error {
		if !locked.IsOpen() {
			return errListingNotCancellable
		}
		return CancelLockedInTx(ctx, session, s.listingRepo, s.walletRepo, locked)
	})
}

// mutateOwnLocked 在交易內（guard 之後）鎖定掛單列並確認為 uid 本人的掛單，再執行 change。
func (s *listingService) mutateOwnLocked(ctx context.Context, uid, id int64, guard TxGuard, change func(ctx context.Context, session sqlx.Session, locked *entity.Listing) error) error {
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if guard != nil {
			if err := guard(ctx, session); err != nil {
				return err
			}
		}
		locked, err := s.listingRepo.FindByIDForUpdateInTx(ctx, session, id)
		if errors.Is(err, sqlx.ErrNotFound) {
			return apierrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if locked.UserID != uid {
			return apierrors.ErrForbidden
		}
		return change(ctx, session, locked)
	})
	return toAppError(err)
}

// CancelLockedInTx 下架已鎖定（FOR UPDATE）且為 active / paused 的掛單：條件式轉為 cancelled，
// sell 掛單再把剩餘可購的鎖定轉回可用（流水 ref "L{id}"）。鎖定額度不足時回錯誤，整筆交易必須回滾。
//
// 呼叫合約：必須在呼叫端的交易內、已取得掛單列鎖之後呼叫；條件式 UPDATE 影響 0 列時回 409，不解除任何額度，
// 因此同一掛單的剩餘量只會解除一次。進行中訂單保留的數量由 orderallocation 在訂單結束時處理。
func CancelLockedInTx(ctx context.Context, session sqlx.Session, listingRepo listingrepo.ListingRepository, walletRepo walletrepo.WalletRepository, locked *entity.Listing) error {
	n, err := listingRepo.CancelInTx(ctx, session, locked.ID)
	if err := requireOneRow(n, err); err != nil {
		return err
	}
	if locked.Type != entity.ListingTypeSell || !locked.RemainingAmount.IsPositive() {
		return nil
	}
	return walletRepo.UnfreezeInTx(ctx, session, locked.UserID, locked.CryptoCurrency, locked.RemainingAmount, walletrepo.ListingRef(locked.ID))
}

// ForceCancelLockedInTx 與 CancelLockedInTx 相同，但解凍時若鎖定額度不足只退回現有鎖定（不回錯誤）。
// 供後台強制下架使用：Seed 資料或異常情況下掛單 remaining_amount 與錢包 frozen_balance 可能不一致。
func ForceCancelLockedInTx(ctx context.Context, session sqlx.Session, listingRepo listingrepo.ListingRepository, walletRepo walletrepo.WalletRepository, locked *entity.Listing) error {
	n, err := listingRepo.CancelInTx(ctx, session, locked.ID)
	if err := requireOneRow(n, err); err != nil {
		return err
	}
	if locked.Type != entity.ListingTypeSell || !locked.RemainingAmount.IsPositive() {
		return nil
	}
	return walletRepo.ForceUnfreezeInTx(ctx, session, locked.UserID, locked.CryptoCurrency, locked.RemainingAmount, walletrepo.ListingRef(locked.ID))
}

func (s *listingService) ListMarket(ctx context.Context, req app_interface.ListListingsRequest) (*app_interface.ListMarketListingsResponse, error) {
	listType, err := normalizeListingType(req.Type)
	if err != nil {
		return nil, err
	}
	rows, err := s.listingRepo.ListMarket(ctx, listType, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	list := make([]app_interface.MarketListingItem, 0, len(rows))
	for _, row := range rows {
		list = append(list, toMarketListingItem(row))
	}
	return &app_interface.ListMarketListingsResponse{List: list}, nil
}

func (s *listingService) ListMine(ctx context.Context, uid int64, req app_interface.ListListingsRequest) (*app_interface.ListListingsResponse, error) {
	rows, err := s.listingRepo.ListByUser(ctx, uid, req.Type, req.Status, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	list := make([]app_interface.ListingItem, 0, len(rows))
	for _, row := range rows {
		list = append(list, ToListingItem(row))
	}
	return &app_interface.ListListingsResponse{List: list}, nil
}

func (s *listingService) Get(ctx context.Context, id int64) (*app_interface.MarketListingItem, error) {
	row, err := s.listingRepo.FindMarketByID(ctx, id)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}
	item := toMarketListingItem(row)
	return &item, nil
}

// soleActivePaymentMethodInTx 掛單的收款帳戶固定為掛單者唯一啟用中的收款方式（FOR SHARE 鎖到交易結束）。
func (s *listingService) soleActivePaymentMethodInTx(ctx context.Context, session sqlx.Session, uid int64) (int64, error) {
	methods, err := s.paymentRepo.FindActiveByUserForShareInTx(ctx, session, uid)
	if err != nil {
		return 0, err
	}
	switch len(methods) {
	case 0:
		return 0, errPaymentMethodMissing
	case 1:
		return methods[0].ID, nil
	default:
		return 0, errPaymentMethodAmbiguous
	}
}

// requireOneRow 條件式 UPDATE 必須剛好影響 1 列；0 列代表狀態已被其他請求改變。
func requireOneRow(n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return errListingStatusChanged
	}
	return nil
}

// toAppError 保留交易中回傳的 AppError；其餘（資料庫等）錯誤一律轉為 500，不把內部訊息回給使用者。
func toAppError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return apierrors.ErrInternal
}

// normalizeListingType 建立掛單的類型：空值或 sell 為 sell，buy 為 buy，其他值 400。
func normalizeListingType(listingType string) (string, error) {
	switch listingType {
	case "", entity.ListingTypeSell:
		return entity.ListingTypeSell, nil
	case entity.ListingTypeBuy:
		return entity.ListingTypeBuy, nil
	default:
		return "", errInvalidListingType
	}
}

// validateCreateInput 驗證建立掛單的數值欄位，必須在鎖定餘額之前執行：
// 負數的 totalAmount 會讓 Freeze 反向增加可用餘額，等同憑空造幣。
func validateCreateInput(in CreateInput) error {
	// 系統設定的單筆上下限以 TWD 計，本版只開放 TWD 掛單。
	if in.FiatCurrency != supportedFiatCurrency {
		return errFiatCurrencyNotSupported
	}
	if !in.TotalAmount.IsPositive() {
		return apierrors.New(http.StatusBadRequest, "totalAmount must be greater than 0")
	}
	if !money.IsStorable(in.TotalAmount) {
		return apierrors.New(http.StatusBadRequest, "totalAmount must have at most 18 decimal places")
	}
	return validateTerms(in.Terms)
}

// validateTerms 不需系統設定即可判斷的條件檢查。
func validateTerms(t Terms) error {
	if !t.Price.IsPositive() {
		return apierrors.New(http.StatusBadRequest, "price must be greater than 0")
	}
	if !t.Price.Equal(t.Price.Truncate(maxPriceDecimals)) {
		return errPricePrecision
	}
	if t.MinOrderFiat.IsNegative() {
		return apierrors.New(http.StatusBadRequest, "minOrderFiat must not be negative")
	}
	if t.MaxOrderFiat.LessThan(t.MinOrderFiat) {
		return apierrors.New(http.StatusBadRequest, "maxOrderFiat must not be less than minOrderFiat")
	}
	return nil
}

// validateTermsAgainstSettings 單筆限額須落在系統單筆上下限內（系統設定在交易內讀取）。
func validateTermsAgainstSettings(t Terms, settings *entity.SystemSettings) error {
	if t.MinOrderFiat.LessThan(settings.OrderMinFiat) {
		return apierrors.New(http.StatusBadRequest, fmt.Sprintf("單筆最低金額不可低於 NT$ %s", settings.OrderMinFiat.String()))
	}
	if t.MaxOrderFiat.GreaterThan(settings.OrderMaxFiat) {
		return apierrors.New(http.StatusBadRequest, fmt.Sprintf("單筆最高金額不可高於 NT$ %s", settings.OrderMaxFiat.String()))
	}
	return nil
}

func toMarketListingItem(l *entity.MarketListing) app_interface.MarketListingItem {
	return app_interface.MarketListingItem{
		ListingItem:     ToListingItem(&l.Listing),
		MerchantName:    l.MerchantName,
		CompletedOrders: l.CompletedOrders,
	}
}

// ToListingItem 掛單的 API 表示（App、商家與營運共用）。
func ToListingItem(l *entity.Listing) app_interface.ListingItem {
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
