package order_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"time"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentmethodrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/orderallocation"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ordersuspension"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/notification"
	pkgws "p2p-exchange/pkg/ws"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"
)

// errOrderStatusChanged 條件式狀態轉換影響 0 列：訂單在讀取後已被其他請求改變狀態，
// 本次請求不得再執行任何錢包操作。
var errOrderStatusChanged = apierrors.New(409, "order status changed")

// errInsufficientRemaining 掛單剩餘量不足以成立這筆訂單（鎖內檢查或條件式扣量影響 0 列）。
var errInsufficientRemaining = apierrors.New(400, "insufficient remaining amount in listing")

// supportedFiatCurrency 系統設定的單筆上下限以 TWD 計，本版只接受 TWD 掛單成交。
const supportedFiatCurrency = "TWD"

var errFiatCurrencyNotSupported = apierrors.New(400, "listing fiat currency is not supported")

// errListingNotTradable 掛單不符合可成交條件（類型不是 sell 或 buy、非 active，或擁有者不是 active 商家）。
var errListingNotTradable = apierrors.New(400, "listing is not available")

// errInvalidFiatAmount 下單金額以新台幣元計，只接受正整數。
var errInvalidFiatAmount = apierrors.New(400, "fiatAmount must be a positive whole number")

// errFiatAmountTooSmall 下單金額依單價換算後的加密貨幣數量為 0。
var errFiatAmountTooSmall = apierrors.New(400, "fiatAmount is too small for the listing price")

// errECPayOrderSellerCancel 綠界付款管道的訂單，掛單擁有者不可取消（只有吃單者可取消）。
var errECPayOrderSellerCancel = apierrors.New(400, "seller cannot cancel an ECPay order awaiting payment")

type OrderService interface {
	Create(ctx context.Context, uid int64, req app_interface.CreateOrderRequest) (*app_interface.CreateOrderResponse, error)
	List(ctx context.Context, uid int64, req app_interface.ListOrdersRequest) (*app_interface.ListOrdersResponse, error)
	// Get 回傳訂單詳情；只有該筆訂單的買方或賣方可查詢，其他人一律視為訂單不存在。
	Get(ctx context.Context, uid, id int64) (*app_interface.AppOrderItem, error)
	Confirm(ctx context.Context, uid, id int64) error
	Cancel(ctx context.Context, uid int64, req app_interface.CancelOrderRequest) error
}

type orderService struct {
	db                sqlx.SqlConn
	mqPublisher       mq.Publisher
	orderRepo         orderrepo.OrderRepository
	listingRepo       listingrepo.ListingRepository
	walletRepo        walletrepo.WalletRepository
	escrowRepo        escrowrepo.EscrowRepository
	statusLogRepo     orderstatuslogrepo.OrderStatusLogRepository
	suspensionRepo    ordersuspensionrepo.OrderSuspensionRepository
	settingRepo       systemsettingrepo.SystemSettingRepository
	kycRepo           kycrepo.KYCRepository
	paymentMethodRepo paymentmethodrepo.PaymentMethodRepository
	cfg               *config.Config
}

type Params struct {
	fx.In

	DB            sqlx.SqlConn
	MQPublisher   mq.Publisher
	OrderRepo     orderrepo.OrderRepository
	ListingRepo   listingrepo.ListingRepository
	WalletRepo    walletrepo.WalletRepository
	EscrowRepo    escrowrepo.EscrowRepository
	StatusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	// SuspensionRepo 建單交易內讀取吃單者與掛單者的暫停下單狀態。
	SuspensionRepo ordersuspensionrepo.OrderSuspensionRepository
	// SettingRepo 建單交易內讀取系統設定（付款時限、單筆上下限、進行中與每日取消上限）。
	SettingRepo systemsettingrepo.SystemSettingRepository
	// KYCRepo 建單交易內讀取吃單者的實名狀態（未通過不可吃單）。
	KYCRepo kycrepo.KYCRepository
	// PaymentMethodRepo 查詢訂單關聯的收款帳戶詳情。
	PaymentMethodRepo paymentmethodrepo.PaymentMethodRepository
	// Config 決定新建訂單的付款管道（ECPay.OrderPaymentEnabled）；未提供時一律為 manual。
	Config *config.Config `optional:"true"`
}

func New(p Params) OrderService {
	return &orderService{
		db:                p.DB,
		mqPublisher:       p.MQPublisher,
		orderRepo:         p.OrderRepo,
		listingRepo:       p.ListingRepo,
		walletRepo:        p.WalletRepo,
		escrowRepo:        p.EscrowRepo,
		statusLogRepo:     p.StatusLogRepo,
		suspensionRepo:    p.SuspensionRepo,
		settingRepo:       p.SettingRepo,
		kycRepo:           p.KYCRepo,
		paymentMethodRepo: p.PaymentMethodRepo,
		cfg:               p.Config,
	}
}

// newOrderPaymentChannel 新建訂單的付款管道：綠界已設定且有對外網址時為 ecpay，否則為 manual。
func (s *orderService) newOrderPaymentChannel() string {
	if s.cfg != nil && s.cfg.ECPay.OrderPaymentEnabled() {
		return entity.PaymentChannelECPay
	}
	return entity.PaymentChannelManual
}

func (s *orderService) Create(ctx context.Context, uid int64, req app_interface.CreateOrderRequest) (*app_interface.CreateOrderResponse, error) {
	if !req.FiatAmount.IsPositive() || !req.FiatAmount.IsInteger() {
		return nil, errInvalidFiatAmount
	}

	paymentChannel := s.newOrderPaymentChannel()

	var order *entity.Order
	// 依 p2p-order「建立訂單的鎖與原子性」：以掛單列的 FOR UPDATE 鎖序列化同一掛單的建單、
	// 訂單釋放與掛單取消，並在同一交易內完成凍結、寫入訂單、扣量、託管紀錄與狀態日誌；
	// 任何一步失敗整筆回滾，錯誤一律不得忽略。
	if err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		listing, err := s.listingRepo.FindByIDForUpdateInTx(ctx, session, req.ListingID)
		if err != nil {
			if err == sqlx.ErrNotFound {
				return apierrors.ErrNotFound
			}
			return err
		}

		// 可成交條件（與市場列表相同）：sell 或 buy、active、擁有者為 active 商家；金額下限由 buildOrder 檢查。
		// 商家狀態不加鎖讀取：停權交易會先鎖商家列再鎖掛單列，本交易已持有掛單列鎖，不可再等商家列。
		if err := s.requireTradableInTx(ctx, session, listing); err != nil {
			return err
		}

		// 暫停下單檢查：在掛單列鎖之後、錢包之前，依 user id 升冪鎖定吃單者（FOR NO KEY UPDATE）與掛單者（FOR SHARE）；
		// 吃單者被暫停回 403（含原因），掛單者被暫停回 400 且不透露原因。
		// 吃單者列的鎖持有到交易結束，同一吃單者的建單依序執行，下方的筆數檢查不會被並發建單穿過。
		if err := ordersuspension.RequireTakeAllowedInTx(ctx, s.suspensionRepo, session, uid, listing.UserID); err != nil {
			return err
		}

		// 實名檢查：吃單者須已通過實名（商家專屬帳號視為通過），否則回 403（body code 40303）並回滾。
		// 在暫停檢查之後以一般讀取判斷；查無使用者或查詢失敗一律拒絕。
		if err := kyc_service.RequireVerifiedInTx(ctx, s.kycRepo, session, uid); err != nil {
			return err
		}

		// 系統設定在交易內讀取，讀不到一律拒絕；修改設定只影響之後建立的訂單。
		settings, err := s.settingRepo.GetInTx(ctx, session)
		if err != nil {
			return err
		}

		order, err = buildOrder(uid, listing, req.FiatAmount.Decimal, settings)
		if err != nil {
			return err
		}
		order.PaymentChannel = paymentChannel

		if err := s.requireTakerWithinLimitsInTx(ctx, session, uid, settings); err != nil {
			return err
		}

		// buy 掛單由吃單者（賣方）凍結 cryptoAmount；sell 掛單的額度已在掛單時凍結，這裡不再凍結。
		// 金額字串格式與 UnfreezeInTx / TransferInTx 內部的固定 18 位小數一致，凍結與釋放才會是同一個數值。
		// 這筆鎖定由訂單造成，流水的 ref_order_no 為訂單編號。
		if listing.Type == "buy" {
			if err := s.walletRepo.FreezeInTx(ctx, session, order.SellerID, order.CryptoCurrency, order.CryptoAmount.StringFixed(money.Scale), order.OrderNo); err != nil {
				return err
			}
		}

		orderID, err := s.orderRepo.CreateInTx(ctx, session, order)
		if err != nil {
			return err
		}
		order.ID = orderID

		n, err := s.listingRepo.DeductAmountInTx(ctx, session, listing.ID, order.CryptoAmount)
		if err != nil {
			return err
		}
		if n == 0 {
			return errInsufficientRemaining
		}

		if err := s.escrowRepo.CreateInTx(ctx, session, &escrowrepo.EscrowRecord{
			OrderID:        orderID,
			CryptoCurrency: order.CryptoCurrency,
			Amount:         order.CryptoAmount,
			Action:         "lock",
			Status:         "completed",
		}); err != nil {
			return err
		}

		return s.statusLogRepo.AppendInTx(ctx, session, &orderstatuslogrepo.OrderStatusLog{
			OrderID:      orderID,
			ToStatus:     "matched",
			OperatorType: "system",
		})
	}); err != nil {
		return nil, toAppError(err)
	}

	s.publishOrderStatusChanged(order, "matched")
	return &app_interface.CreateOrderResponse{ID: order.ID, OrderNo: order.OrderNo}, nil
}

// requireTradableInTx 由伺服器強制可成交條件的類型、狀態與擁有者部分（必須在取得掛單列鎖之後呼叫）。
func (s *orderService) requireTradableInTx(ctx context.Context, session sqlx.Session, listing *entity.Listing) error {
	if !isTradableType(listing.Type) || listing.Status != entity.ListingStatusActive {
		return errListingNotTradable
	}
	ownerStatus, err := s.listingRepo.FindOwnerMerchantStatusInTx(ctx, session, listing.UserID)
	if err != nil {
		return err
	}
	if ownerStatus != entity.MerchantStatusActive {
		return errListingNotTradable
	}
	return nil
}

// isTradableType 可成交的掛單類型：sell（吃單者為買方）與 buy（吃單者為賣方）。
func isTradableType(listingType string) bool {
	return listingType == entity.ListingTypeSell || listingType == entity.ListingTypeBuy
}

// requireTakerWithinLimitsInTx 吃單者的進行中訂單與今日本人取消或付款逾時的訂單（皆只計本人為吃單者的訂單）不得達到系統上限。
// 必須在取得吃單者使用者列的鎖之後、寫入訂單之前呼叫。
func (s *orderService) requireTakerWithinLimitsInTx(ctx context.Context, session sqlx.Session, uid int64, settings *entity.SystemSettings) error {
	active, err := s.orderRepo.CountActiveAsTakerInTx(ctx, session, uid)
	if err != nil {
		return err
	}
	if active >= settings.MaxActiveOrders {
		return apierrors.New(400, fmt.Sprintf("進行中的訂單已達上限（%d 筆），請先完成或取消後再下單", settings.MaxActiveOrders))
	}
	cancelled, err := s.orderRepo.CountCancelledByTakerTodayInTx(ctx, session, uid)
	if err != nil {
		return err
	}
	if cancelled >= settings.MaxDailyCancellations {
		return apierrors.New(400, fmt.Sprintf("今日取消訂單已達 %d 次，今日無法再下單", settings.MaxDailyCancellations))
	}
	return nil
}

// orderNoSuffixRange 讓同一天的訂單編號後綴有 12 位，總長 23 字元（欄位上限 30）。
const orderNoSuffixRange = 1_000_000_000_000

func newOrderNo(now time.Time) string {
	return fmt.Sprintf("P2P%s%012d", now.Format("20060102"), rand.Int63n(orderNoSuffixRange))
}

// buildOrder 以鎖內讀到的掛單與系統設定再驗證吃單條件並組出訂單（尚未寫入）。
// 吃單者輸入法幣金額（新台幣元），加密貨幣數量依掛單單價以 money.FiatToCrypto 換算（無條件捨去，乘回單價不大於法幣金額）；
// 換算量超過掛單剩餘量時拒絕，不自動調整金額。
// 付款時限與放行期限（下單時間 + 放行逾時分鐘數）取自系統設定，不取自掛單；法幣金額須同時落在掛單與系統的單筆上下限內（系統上下限以 TWD 計）。
// 本版不收手續費：訂單的各項手續費皆為 0，應付總額等於法幣金額。
// takerPaymentMethods / takerPaymentErr 為交易外查到的吃單者收款帳戶，只在 buy 掛單未指定收款帳戶時使用。
func buildOrder(uid int64, listing *entity.Listing, fiatAmount decimal.Decimal, settings *entity.SystemSettings) (*entity.Order, error) {
	// 買賣方為同一人沒有合法的交易意義，且屬於單一帳號自行造幣的路徑，一律拒絕。
	if listing.UserID == uid {
		return nil, apierrors.New(400, "cannot take own listing")
	}
	if listing.Status != "active" {
		return nil, apierrors.New(400, "listing is not active")
	}
	if listing.FiatCurrency != supportedFiatCurrency {
		return nil, errFiatCurrencyNotSupported
	}

	cryptoAmount, err := money.FiatToCrypto(fiatAmount, listing.Price)
	if err != nil {
		return nil, errListingNotTradable
	}
	if !cryptoAmount.IsPositive() {
		return nil, errFiatAmountTooSmall
	}
	if listing.RemainingAmount.LessThan(cryptoAmount) {
		return nil, errInsufficientRemaining
	}
	if !money.IsStorable(cryptoAmount) {
		return nil, apierrors.New(400, "order amount out of range")
	}

	if fiatAmount.LessThan(listing.MinOrderFiat) {
		return nil, apierrors.New(400, "order amount below minimum")
	}
	if fiatAmount.GreaterThan(listing.MaxOrderFiat) {
		return nil, apierrors.New(400, "order amount above maximum")
	}
	if fiatAmount.LessThan(settings.OrderMinFiat) {
		return nil, apierrors.New(400, "order amount below platform minimum")
	}
	if fiatAmount.GreaterThan(settings.OrderMaxFiat) {
		return nil, apierrors.New(400, "order amount above platform maximum")
	}

	var buyerID, sellerID int64
	if listing.Type == "sell" {
		buyerID = uid
		sellerID = listing.UserID
	} else {
		sellerID = uid
		buyerID = listing.UserID
	}

	// 收款帳戶沿用掛單指定的帳戶；掛單未指定時為 NULL，建單不要求收款帳戶。
	var paymentMethodID *int64
	if listing.PaymentMethodID != nil {
		id := *listing.PaymentMethodID
		paymentMethodID = &id
	}

	now := time.Now()
	releaseDeadline := ReleaseDeadlineFor(now, settings)
	return &entity.Order{
		OrderNo:           newOrderNo(now),
		ListingID:         listing.ID,
		ListingType:       listing.Type,
		SellerID:          sellerID,
		BuyerID:           buyerID,
		CryptoCurrency:    listing.CryptoCurrency,
		FiatCurrency:      listing.FiatCurrency,
		CryptoAmount:      cryptoAmount,
		Price:             listing.Price,
		FiatAmount:        fiatAmount,
		PlatformFeeBase:   decimal.Zero,
		PlatformFeeAmount: decimal.Zero,
		PaymentFeeBase:    decimal.Zero,
		PaymentFeeAmount:  decimal.Zero,
		TotalFee:          decimal.Zero,
		TotalAmount:       fiatAmount,
		PaymentMethodID:   paymentMethodID,
		Status:            "matched",
		PaymentChannel:    entity.PaymentChannelManual,
		PaymentDeadline:   now.Add(time.Duration(settings.PaymentTimeLimitMinutes) * time.Minute),
		ReleaseDeadline:   &releaseDeadline,
	}, nil
}

func (s *orderService) List(ctx context.Context, uid int64, req app_interface.ListOrdersRequest) (*app_interface.ListOrdersResponse, error) {
	statuses, err := ParseStatusFilter(req.Status)
	if err != nil {
		return nil, err
	}
	rows, err := s.orderRepo.List(ctx, uid, req.Role, statuses, req.Limit, req.Offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	list, err := s.toAppOrderItems(ctx, rows)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	cancelledToday, err := s.orderRepo.CountCancelledByTakerToday(ctx, uid)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	return &app_interface.ListOrdersResponse{List: list, CancelledToday: cancelledToday}, nil
}

// orderStatuses App 訂單列表 status 參數可用的狀態。
var orderStatuses = []string{"matched", "paid", "releasing", "completed", "cancelled", "timeout"}

var errInvalidStatusFilter = apierrors.New(400, "status 只接受 matched、paid、releasing、completed、cancelled、timeout，多個以逗號分隔")

// ParseStatusFilter 解析逗號分隔的 status（App 與商戶訂單列表共用）：空值不篩選；每一項去除前後空白後須在 orderStatuses 內，任一不符回 400。
func ParseStatusFilter(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	statuses := make([]string, 0, len(parts))
	for _, part := range parts {
		status := strings.TrimSpace(part)
		if !slices.Contains(orderStatuses, status) {
			return nil, errInvalidStatusFilter
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// toAppOrderItems 組出 App 訂單回應；掛單擁有者的商戶名稱與收款帳戶詳情以批次查詢取得。
func (s *orderService) toAppOrderItems(ctx context.Context, orders []*entity.Order) ([]app_interface.AppOrderItem, error) {
	items := make([]app_interface.AppOrderItem, 0, len(orders))
	if len(orders) == 0 {
		return items, nil
	}
	ownerIDs := make([]int64, 0, len(orders))
	seenOwners := make(map[int64]bool, len(orders))
	pmIDs := make([]int64, 0, len(orders))
	seenPM := make(map[int64]bool, len(orders))
	for _, o := range orders {
		if id := o.OwnerID(); id > 0 && !seenOwners[id] {
			seenOwners[id] = true
			ownerIDs = append(ownerIDs, id)
		}
		if o.PaymentMethodID != nil && !seenPM[*o.PaymentMethodID] {
			seenPM[*o.PaymentMethodID] = true
			pmIDs = append(pmIDs, *o.PaymentMethodID)
		}
	}
	names, err := s.orderRepo.MerchantNames(ctx, ownerIDs)
	if err != nil {
		return nil, err
	}
	pmDetails := make(map[int64]*app_interface.OrderPaymentMethodDetail, len(pmIDs))
	for _, pmID := range pmIDs {
		pm, err := s.paymentMethodRepo.FindByID(ctx, pmID)
		if err != nil {
			continue
		}
		pmDetails[pmID] = &app_interface.OrderPaymentMethodDetail{
			BankName:      pm.BankName,
			AccountName:   pm.AccountName,
			AccountNumber: pm.AccountNumber,
		}
	}
	for _, o := range orders {
		item := app_interface.AppOrderItem{
			OrderItem:    ToOrderItem(o),
			MerchantName: names[o.OwnerID()],
		}
		if o.PaymentMethodID != nil {
			item.PaymentMethod = pmDetails[*o.PaymentMethodID]
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *orderService) Get(ctx context.Context, uid, id int64) (*app_interface.AppOrderItem, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	order, err := s.orderRepo.FindByID(ctx, id)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}
	// 非買賣雙方與訂單不存在回相同的錯誤，不透露訂單是否存在。
	if order.BuyerID != uid && order.SellerID != uid {
		return nil, apierrors.ErrNotFound
	}
	items, err := s.toAppOrderItems(ctx, []*entity.Order{order})
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	return &items[0], nil
}

func (s *orderService) Confirm(ctx context.Context, uid, id int64) error {
	order, err := s.orderRepo.FindByID(ctx, id)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return apierrors.ErrNotFound
		}
		return apierrors.ErrInternal
	}
	// 只有掛單擁有者可放行；吃單者與第三人回 403。資金一律由賣方鎖定轉給買方。
	if uid <= 0 || order.OwnerID() != uid {
		return apierrors.ErrForbidden
	}
	if !order.AwaitingRelease() {
		return errNotAwaitingRelease
	}

	now := time.Now()
	unlock, err := s.walletRepo.AcquireLocks(ctx, []int64{order.SellerID, order.BuyerID}, order.CryptoCurrency)
	if err != nil {
		return err
	}
	defer unlock()

	// 鎖序：訂單列（FOR UPDATE 後條件式 UPDATE）→ 掛單列（FOR UPDATE）→ 錢包列。
	// 起始狀態取鎖內讀到的值（matched 或 paid），條件式 UPDATE 以它為條件；取消同樣以條件式 UPDATE 離開 matched，
	// 兩者只有一個能影響 1 列。放行數量依鎖內讀到的實付金額計算，條件式 UPDATE 同時寫入放行數量。
	if err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		locked, err := s.orderRepo.FindByIDForUpdateInTx(ctx, session, id)
		if err != nil {
			return err
		}
		if !locked.AwaitingRelease() || locked.OwnerID() != uid {
			return errOrderStatusChanged
		}
		fromStatus := locked.Status
		released := orderallocation.ReleasableAmount(locked)
		if !released.IsPositive() {
			return errNothingToRelease
		}
		returned := locked.CryptoAmount.Sub(released)

		n, err := s.orderRepo.UpdateStatusInTx(ctx, session, id, fromStatus, "completed", map[string]interface{}{
			"confirmed_at":    now,
			"completed_at":    now,
			"released_amount": decimal.NullDecimal{Decimal: released, Valid: true},
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errOrderStatusChanged
		}
		listing, err := s.listingRepo.FindByIDForUpdateInTx(ctx, session, locked.ListingID)
		if err != nil {
			return err
		}
		if err := s.walletRepo.TransferInTx(ctx, session, locked.SellerID, locked.BuyerID, locked.CryptoCurrency, released, locked.OrderNo); err != nil {
			return err
		}
		if err := s.appendEscrowInTx(ctx, session, locked, released, "release"); err != nil {
			return err
		}
		if returned.IsPositive() {
			// 未放行的數量退回掛單（或已結束掛單的賣方可用額度），與取消相同的分支。
			if err := orderallocation.ReturnInTx(ctx, session, s.listingRepo, s.walletRepo, locked, returned); err != nil {
				return err
			}
			if err := s.appendEscrowInTx(ctx, session, locked, returned, "refund"); err != nil {
				return err
			}
			if listing, err = s.listingRepo.FindByIDForUpdateInTx(ctx, session, locked.ListingID); err != nil {
				return err
			}
		}
		if err := s.completeListingIfDrainedInTx(ctx, session, listing); err != nil {
			return err
		}
		return s.statusLogRepo.AppendInTx(ctx, session, &orderstatuslogrepo.OrderStatusLog{
			OrderID:      id,
			FromStatus:   &fromStatus,
			ToStatus:     "completed",
			OperatorType: partyRole(locked, uid),
			OperatorID:   &uid,
			Remark:       partialReleaseRemark(locked, released, returned),
		})
	}); err != nil {
		return err
	}

	s.publishOrderStatusChanged(order, "completed")
	return nil
}

// partyRole 狀態紀錄的操作人身分：uid 為訂單賣方時為 seller，否則為 buyer（呼叫端已確認 uid 為買賣其中一方）。
func partyRole(o *entity.Order, uid int64) string {
	if uid == o.SellerID {
		return "seller"
	}
	return "buyer"
}

// errNotAwaitingRelease 訂單不是待放行（建立時已有放行期限的 matched，或 sell 掛單的 paid 舊資料）。
var errNotAwaitingRelease = apierrors.New(400, "order is not awaiting release")

// errNothingToRelease 依實付金額換算的放行數量為 0，訂單不可放行（狀態與資金皆不變）。
var errNothingToRelease = apierrors.New(409, "order has no releasable amount")

func (s *orderService) appendEscrowInTx(ctx context.Context, session sqlx.Session, o *entity.Order, amount decimal.Decimal, action string) error {
	return s.escrowRepo.CreateInTx(ctx, session, &escrowrepo.EscrowRecord{
		OrderID:        o.ID,
		CryptoCurrency: o.CryptoCurrency,
		Amount:         amount,
		Action:         action,
		Status:         "completed",
	})
}

// partialReleaseRemark 部分放行時在狀態紀錄註明放行與退回的數量；足額放行回 nil。
func partialReleaseRemark(o *entity.Order, released, returned decimal.Decimal) *string {
	if !returned.IsPositive() {
		return nil
	}
	remark := fmt.Sprintf("部分放行：放行 %s %s，退回 %s %s", released.String(), o.CryptoCurrency, returned.String(), o.CryptoCurrency)
	return &remark
}

// completeListingIfDrainedInTx 放行後，掛單剩餘量為 0 且沒有其他進行中訂單時轉為 completed。
// 必須在持有掛單列鎖時呼叫：同一掛單的建單與訂單釋放都先取得這把鎖，查到的進行中訂單不會漏掉。
func (s *orderService) completeListingIfDrainedInTx(ctx context.Context, session sqlx.Session, listing *entity.Listing) error {
	if !listing.IsOpen() || !listing.RemainingAmount.IsZero() {
		return nil
	}
	hasActive, err := s.orderRepo.HasActiveOrdersByListingInTx(ctx, session, listing.ID)
	if err != nil || hasActive {
		return err
	}
	_, err = s.listingRepo.CompleteIfDrainedInTx(ctx, session, listing.ID)
	return err
}

func (s *orderService) Cancel(ctx context.Context, uid int64, req app_interface.CancelOrderRequest) error {
	order, err := s.orderRepo.FindByID(ctx, req.ID)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return apierrors.ErrNotFound
		}
		return apierrors.ErrInternal
	}
	if order.BuyerID != uid && order.SellerID != uid {
		return apierrors.ErrForbidden
	}
	if order.Status != "matched" {
		return apierrors.New(400, "order can only be cancelled in matched status")
	}
	// 綠界付款管道的訂單：掛單擁有者（商家）不可取消，吃單的使用者一律可取消。
	if order.PaymentChannel == entity.PaymentChannelECPay && uid == order.OwnerID() {
		return errECPayOrderSellerCancel
	}

	now := time.Now()
	reason := req.Reason

	unlock, err := s.walletRepo.AcquireLocks(ctx, []int64{order.SellerID}, order.CryptoCurrency)
	if err != nil {
		return err
	}
	defer unlock()

	fromStatus := "matched"
	if err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 取消人與狀態在同一條件式 UPDATE 寫入，作為每日取消上限的計數依據。
		n, err := s.orderRepo.UpdateStatusInTx(ctx, session, req.ID, fromStatus, "cancelled", map[string]interface{}{
			"cancelled_at":         now,
			"cancel_reason":        reason,
			"cancelled_by_user_id": uid,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errOrderStatusChanged
		}
		return orderallocation.ReleaseInTx(ctx, session, s.listingRepo, s.walletRepo, order)
	}); err != nil {
		return err
	}

	_ = s.statusLogRepo.Append(ctx, &orderstatuslogrepo.OrderStatusLog{
		OrderID:      req.ID,
		FromStatus:   &fromStatus,
		ToStatus:     "cancelled",
		OperatorType: partyRole(order, uid),
		OperatorID:   &uid,
		Remark:       &reason,
	})

	s.publishOrderStatusChanged(order, "cancelled")
	return nil
}

func (s *orderService) publishOrderStatusChanged(order *entity.Order, status string) {
	PublishOrderStatusChanged(s.mqPublisher, order, status)
}

// PublishOrderStatusChanged 發布訂單狀態變更事件（後台、買方、賣方各一則）；publisher 為 nil 時不發布。
func PublishOrderStatusChanged(publisher mq.Publisher, order *entity.Order, status string) {
	if publisher == nil {
		return
	}
	data, err := json.Marshal(pkgws.OrderStatusChangedData{
		OrderID:  order.ID,
		Status:   status,
		BuyerID:  order.BuyerID,
		SellerID: order.SellerID,
	})
	if err != nil {
		return
	}
	publisher.PublishAsync(pkgws.SubjectNotifyAdmin, data)
	publisher.PublishAsync(pkgws.SubjectNotifyBuyerPrefix+strconv.FormatInt(order.BuyerID, 10), data)
	publisher.PublishAsync(pkgws.SubjectNotifySellerPrefix+strconv.FormatInt(order.SellerID, 10), data)
	pushOrderStatus(publisher, order, status)
}

// pushOrderStatus 依訂單狀態推播給需要知道的一方：新訂單通知掛單擁有者，完成通知吃單者。
func pushOrderStatus(publisher mq.Publisher, order *entity.Order, status string) {
	var title string
	var recipients []int64
	switch status {
	case "matched":
		title, recipients = "收到新訂單", []int64{order.OwnerID()}
	case "paid":
		title, recipients = "訂單已付款", []int64{order.BuyerID, order.SellerID}
	case "completed":
		title, recipients = "訂單已完成", []int64{order.TakerID()}
	case "cancelled":
		title, recipients = "訂單已取消", []int64{order.BuyerID, order.SellerID}
	default:
		return
	}
	for _, recipient := range recipients {
		appevent.Push(publisher, notification.Message{
			RecipientID: recipient,
			Title:       title,
			Body:        "訂單編號 " + order.OrderNo,
			OrderID:     order.ID,
		})
	}
}

// toAppError 保留交易中回傳的 AppError；其餘（資料庫等）錯誤一律轉為 500，不把內部訊息回給使用者。
func toAppError(err error) error {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return apierrors.ErrInternal
}

// ToOrderItem 訂單的回應格式（App、商家與後台共用）。金額欄位：
//   - paidAmount：實付金額，沒有時為 null。
//   - releasableAmount：只有 paid 訂單有值，為依實付金額換算的預計放行數量。
//   - releasedAmount：只有 completed 訂單有值；沒有放行紀錄的舊訂單視為 cryptoAmount。
func ToOrderItem(o *entity.Order) app_interface.OrderItem {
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
	if o.PaidAmount.Valid {
		v := o.PaidAmount.Decimal
		item.PaidAmount = &v
	}
	if o.AwaitingRelease() {
		v := orderallocation.ReleasableAmount(o)
		item.ReleasableAmount = &v
	}
	item.ReleasedAmount = orderallocation.SettledReleasedAmount(o)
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
	item.ReleaseDeadline = FormatOptionalTime(o.ReleaseDeadline)
	item.ReleaseOverdue = o.IsReleaseOverdue(time.Now())
	return item
}

// FormatOptionalTime 可空時間的回應格式（UTC RFC3339）；nil 回 nil。
func FormatOptionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ReleaseDeadlineFor 放行期限：起算時間 + 系統設定的放行逾時分鐘數。
// 建立訂單以下單時間起算；遺留訂單轉為 paid 時以付款時間起算。修改設定只影響之後寫入的期限。
func ReleaseDeadlineFor(paidAt time.Time, settings *entity.SystemSettings) time.Time {
	return paidAt.Add(time.Duration(settings.ReleaseTimeoutMinutes) * time.Minute)
}
