// Package fiatdeposit_service 綠界充值（信用卡或 ATM 虛擬帳號）取得 USDT：建立充值訂單（固定匯率、鎖定 USDT）、
// 一次性付款頁、付款確認後入帳，以及逾期未付款的鎖定移除。
//
// 錢包異動一律與充值訂單的狀態轉換在同一交易內完成，鎖序固定為「使用者 USDT 錢包列 → 充值訂單條件式 UPDATE」：
// 建立、付款確認與逾期都先鎖同一個錢包列，因此同一使用者的這些流程依序執行，不會互相死鎖。
//
// 鎖定的 USDT 沒有鏈上支撐：本版沿用手動入金的增發做法，入帳時直接增加可用額度。
package fiatdeposit_service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/ecpay"
)

const (
	// CreditCurrency 充值入帳的幣別。
	CreditCurrency = "USDT"
	// fiatCurrency 充值訂單金額的幣別。
	fiatCurrency = "TWD"

	// 充值流水類型（wallet_ledgers.type），ref_order_no 皆為充值訂單的 merchant_trade_no。
	LedgerTypeLock    = "fiat_dep_lock"    // 建立：鎖定 +L
	LedgerTypeCredit  = "fiat_dep_credit"  // 入帳：可用 +入帳數量
	LedgerTypeRelease = "fiat_dep_release" // 移除該筆鎖定 -L

	// NotifyPath 綠界付款結果通知（ReturnURL）的路徑。
	NotifyPath = "/webhook/ecpay/notify"
	// PaymentInfoPath 綠界 ATM 取號結果通知（PaymentInfoURL）的路徑；與購買訂單的取號通知分開。
	PaymentInfoPath = "/webhook/ecpay/deposit-payment-info"
	// DepositPagePathPrefix 充值付款頁路徑前綴，其後接一次性連結代碼；與訂單付款頁（/pay/ecpay/<token>）分開。
	DepositPagePathPrefix = "/pay/ecpay/deposit/"

	// depositTTLMinutes 充值訂單的付款期限（分鐘）；ATM 取號後由取號通知延長到繳費期限之後。
	depositTTLMinutes = 30
	// atmExpireDays ATM 虛擬帳號繳費期限（天），建立表單時明確送出，不採綠界預設值。
	atmExpireDays = 1
	// pageTokenBytes 付款頁連結代碼的隨機位元組數（base64url 編碼後 43 字元），與訂單付款頁相同。
	pageTokenBytes = 32
	// pageTokenTTL 付款頁連結的有效時間；開啟一次即失效。
	pageTokenTTL = 5 * time.Minute
	// pageTokenKeyPrefix Redis 鍵前綴（與訂單付款頁的 order_payment:page: 分開），其後接代碼的 SHA-256（hex），值為 fiat_deposits.id。
	pageTokenKeyPrefix = "fiat_deposit:page:"
	// refreshLimit、refreshWindow 每位使用者重取付款頁連結的次數上限（固定時間窗，自第一次重取起算）。
	refreshLimit  = 5
	refreshWindow = 10 * time.Minute
	// refreshKeyPrefix 重取連結計數的 Redis 鍵前綴，其後接使用者 ID。
	refreshKeyPrefix = "fiat_deposit:refresh:"
	// pendingUniqueIndex 每位使用者最多一筆 pending 的唯一索引。
	pendingUniqueIndex = "uq_fiat_deposits_one_pending"

	tradeDesc = "P2P充值"
	itemName  = "USDT充值"
)

// taipei 綠界 MerchantTradeDate 使用台灣時間（UTC+8，無日光節約）。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

// wholeTWDPattern 新台幣整數元字串（不接受正負號、小數點與前導零）。
var wholeTWDPattern = regexp.MustCompile(`^[1-9][0-9]{0,11}$`)

var (
	errInvalidAmount   = apierrors.New(400, "充值金額須為新台幣整數元")
	errInvalidMethod   = apierrors.New(400, "付款方式須為 credit 或 atm")
	errPendingExists   = apierrors.New(409, "已有待付款的充值訂單")
	errDepositDisabled = apierrors.New(503, "充值尚未開放")
	errPageUnavailable = apierrors.New(503, "付款頁暫時無法使用")
	errInvalidID       = apierrors.New(400, "充值訂單 ID 格式錯誤")
	errDepositNotFound = apierrors.New(404, "充值訂單不存在")
	errRefreshConflict = apierrors.New(409, "付款頁已開啟過或充值訂單已結束，無法重取付款連結")
	errRefreshTooMany  = apierrors.New(429, "重取付款連結過於頻繁，請稍後再試")
)

// FiatDepositService App 端充值（信用卡或 ATM 虛擬帳號）。
type FiatDepositService interface {
	// CreateDeposit 以使用中匯率建立 pending 充值訂單，同一交易內鎖定 L = amount ÷ 匯率（USDT）並寫 fiat_dep_lock 流水，
	// 回傳一次性付款頁網址。method 空值或 credit 為信用卡、atm 為 ATM 虛擬帳號，其他值回 400；兩者的金額上下限與付款期限相同。
	// 每位使用者同時只能有一筆 pending（409）；匯率不可用、ECPay 或付款頁無法使用時回 503，皆無任何異動。
	CreateDeposit(ctx context.Context, uid int64, amount, method string) (*app_interface.FiatDepositResponse, error)
	// ListDeposits 分頁回傳使用者的充值訂單。
	ListDeposits(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListFiatDepositsResponse, error)
	// GetDeposit 回傳使用者本人的單筆充值訂單；不存在與不屬於本人一律回相同的 404，id 不是正整數回 400。
	GetDeposit(ctx context.Context, uid, id int64) (*app_interface.FiatDepositItem, error)
	// RefreshPaymentURL 為本人 pending、未逾付款期限且付款頁從未開啟過的充值訂單產生新的一次性付款頁連結（5 分鐘內有效）。
	// 不存在或非本人 404；已開啟過、已逾期或已結案 409；每位使用者 10 分鐘內最多 5 次，超過 429；Redis 無法使用 503。
	// 不改訂單與錢包；舊連結不作廢，但付款頁只能被開啟一次（見 RedeemDepositPage）。
	RefreshPaymentURL(ctx context.Context, uid, id int64) (*app_interface.FiatDepositPaymentURLResponse, error)
	// RedeemDepositPage 以付款頁連結代碼取出綠界付款表單（依訂單付款方式為信用卡或 ATM）；代碼取出即失效，
	// 且同一訂單的付款頁只能開啟一次（page_opened_at），之後其他仍有效的代碼也不再送出表單。
	// 代碼無效、已使用、已過期，或充值訂單非 pending、已逾付款期限、付款頁已開啟過時回 orderpayment_service.ErrPaymentPageNotFound。
	RedeemDepositPage(ctx context.Context, token string) (*orderpayment_service.PaymentPage, error)
	// CancelDeposit 取消本人 pending 且付款頁尚未開啟過的充值訂單，同一交易內釋放鎖定的 USDT（fiat_dep_release）。
	// 不存在或非本人 404；已開啟付款頁、非 pending 狀態 409。
	CancelDeposit(ctx context.Context, uid, id int64) error
	// AdminCancelDeposit 後台強制取消指定的充值訂單（不限使用者），同一交易內釋放鎖定的 USDT。
	// 不存在 404；已開啟付款頁、非 pending 狀態 409。
	AdminCancelDeposit(ctx context.Context, id int64) error
}

// Params 由 fx 注入。
type Params struct {
	fx.In

	Config      *config.Config
	DB          sqlx.SqlConn
	Repo        fiatdepositrepo.FiatDepositRepository
	WalletRepo  walletrepo.WalletRepository
	SettingRepo systemsettingrepo.SystemSettingRepository
	Rates       exchangerate_service.ExchangeRateService
	// RDB 未設定 Redis 時為 nil：無法產生付款頁連結，建立充值回 503。
	RDB *rdb.Client `optional:"true"`
}

type fiatDepositService struct {
	cfg      *config.Config
	db       sqlx.SqlConn
	repo     fiatdepositrepo.FiatDepositRepository
	wallets  walletrepo.WalletRepository
	settings systemsettingrepo.SystemSettingRepository
	rates    exchangerate_service.ExchangeRateService
	rdb      *rdb.Client
	now      func() time.Time
}

func New(p Params) FiatDepositService {
	return &fiatDepositService{
		cfg:      p.Config,
		db:       p.DB,
		repo:     p.Repo,
		wallets:  p.WalletRepo,
		settings: p.SettingRepo,
		rates:    p.Rates,
		rdb:      p.RDB,
		now:      time.Now,
	}
}

func (s *fiatDepositService) CreateDeposit(ctx context.Context, uid int64, amountInput, methodInput string) (*app_interface.FiatDepositResponse, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	if !s.cfg.ECPay.OrderPaymentEnabled() {
		return nil, errDepositDisabled
	}
	method, ok := parseMethod(methodInput)
	if !ok {
		return nil, errInvalidMethod
	}
	if !wholeTWDPattern.MatchString(amountInput) {
		return nil, errInvalidAmount
	}
	amount := decimal.RequireFromString(amountInput)
	if s.rdb == nil {
		return nil, errPageUnavailable
	}
	token, err := newPageToken()
	if err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit] page token: %v", err)
		return nil, errPageUnavailable
	}

	var (
		deposit *entity.FiatDeposit
		rate    *exchangerate_service.CurrentRate
	)
	err = s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 鎖序：先建立（若無）並鎖定使用者 USDT 錢包列，同一使用者的建立、付款確認與逾期依序執行。
		if err := s.wallets.CreateEmptyInTx(ctx, session, uid, CreditCurrency); err != nil {
			return err
		}
		if err := s.wallets.LockInTx(ctx, session, uid, CreditCurrency); err != nil {
			return err
		}
		pending, err := s.repo.HasPendingInTx(ctx, session, uid)
		if err != nil {
			return err
		}
		if pending {
			return errPendingExists
		}
		settings, err := s.settings.GetInTx(ctx, session)
		if err != nil {
			return err
		}
		if amount.LessThan(settings.CardDepositMinFiat) || amount.GreaterThan(settings.CardDepositMaxFiat) {
			return apierrors.New(400, fmt.Sprintf("充值金額須在 %s ~ %s TWD 之間",
				settings.CardDepositMinFiat.String(), settings.CardDepositMaxFiat.String()))
		}
		rate, err = s.rates.Current(ctx)
		if err != nil {
			return err
		}
		locked, err := money.FiatToCrypto(amount, rate.Rate)
		if err != nil || !locked.IsPositive() {
			return fmt.Errorf("convert %s TWD at rate %s: %v", amount, rate.Rate, err)
		}

		source := string(rate.Source)
		recordID := rate.RecordID
		deposit = &entity.FiatDeposit{
			UserID:          uid,
			Currency:        fiatCurrency,
			Amount:          amount.String(),
			MerchantTradeNo: newMerchantTradeNo(s.now()),
			PaymentMethod:   method,
			ExchangeRate:    decimal.NewNullDecimal(rate.Rate),
			RateRecordID:    &recordID,
			RateSource:      &source,
			LockedUSDT:      decimal.NewNullDecimal(locked),
		}
		if err := s.repo.CreateInTx(ctx, session, deposit, depositTTLMinutes); err != nil {
			return err
		}
		if err := s.wallets.LockIncreaseInTx(ctx, session, uid, CreditCurrency, locked, LedgerTypeLock, deposit.MerchantTradeNo); err != nil {
			return err
		}
		// 付款頁連結最後保存：保存失敗整筆回滾；交易提交失敗時連結指向不存在的訂單，開啟一律 404。
		if err := s.rdb.Set(ctx, pageTokenKey(token), strconv.FormatInt(deposit.ID, 10), pageTokenTTL); err != nil {
			logx.WithContext(ctx).Errorf("[fiat-deposit] save page token: %v", err)
			return errPageUnavailable
		}
		return nil
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		if isPendingConflict(err) {
			return nil, errPendingExists
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] create deposit uid=%d: %v", uid, err)
		return nil, apierrors.ErrInternal
	}

	return &app_interface.FiatDepositResponse{
		ID:              deposit.ID,
		MerchantTradeNo: deposit.MerchantTradeNo,
		PaymentMethod:   deposit.PaymentMethod,
		Status:          deposit.Status,
		Amount:          deposit.Amount,
		ExchangeRate:    rate.Rate.String(),
		RateSource:      string(rate.Source),
		RateUpdatedAt:   rate.FetchedAt.UTC().Format(time.RFC3339),
		ExpectedUSDT:    deposit.LockedUSDT.Decimal.String(),
		ExpiresAt:       deposit.ExpiresAt.UTC().Format(time.RFC3339),
		PaymentURL:      s.cfg.ECPay.PublicURL(DepositPagePathPrefix + token),
	}, nil
}

// parseMethod 充值付款方式：空值或 credit 為信用卡，atm 為 ATM 虛擬帳號，其他值不接受。
func parseMethod(input string) (string, bool) {
	switch input {
	case "", entity.FiatDepositMethodCredit:
		return entity.FiatDepositMethodCredit, true
	case entity.FiatDepositMethodATM:
		return entity.FiatDepositMethodATM, true
	}
	return "", false
}

func isPendingConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == pendingUniqueIndex
}

func (s *fiatDepositService) RedeemDepositPage(ctx context.Context, token string) (*orderpayment_service.PaymentPage, error) {
	if !validPageToken(token) || !s.cfg.ECPay.OrderPaymentEnabled() {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	if s.rdb == nil {
		return nil, errors.New("redis not configured")
	}
	val, found, err := s.rdb.GetDel(ctx, pageTokenKey(token))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	id, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, orderpayment_service.ErrPaymentPageNotFound
		}
		return nil, err
	}
	amount, err := decimal.NewFromString(d.Amount)
	choosePayment, knownMethod := methodToChoosePayment[d.PaymentMethod]
	if err != nil || d.Status != entity.FiatDepositStatusPending || d.ExpiresAt == nil || !d.LockedUSDT.Valid ||
		!s.now().Before(*d.ExpiresAt) || !amount.IsPositive() || !amount.IsInteger() || !knownMethod {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	// 同一交易號綠界只接受一次表單：以條件式更新記錄開啟時間，已開啟過（影響 0 列）不再送出表單。
	opened, err := s.repo.MarkPageOpened(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	if opened == 0 {
		return nil, orderpayment_service.ErrPaymentPageNotFound
	}
	return &orderpayment_service.PaymentPage{
		Action: s.cfg.ECPay.BaseURL + "/Cashier/AioCheckOut/V5",
		Fields: s.checkoutFields(d, amount.IntPart(), choosePayment),
		Amount: amount.IntPart(),
		Method: d.PaymentMethod,
	}, nil
}

func (s *fiatDepositService) RefreshPaymentURL(ctx context.Context, uid, id int64) (*app_interface.FiatDepositPaymentURLResponse, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	if !s.cfg.ECPay.OrderPaymentEnabled() {
		return nil, errDepositDisabled
	}
	if id <= 0 {
		return nil, errInvalidID
	}
	if s.rdb == nil {
		return nil, errPageUnavailable
	}
	count, err := s.rdb.IncrFixedWindow(ctx, refreshKeyPrefix+strconv.FormatInt(uid, 10), refreshWindow)
	if err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit] refresh rate limit uid=%d: %v", uid, err)
		return nil, errPageUnavailable
	}
	if count > refreshLimit {
		return nil, errRefreshTooMany
	}
	d, err := s.repo.FindByIDForUser(ctx, id, uid)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, errDepositNotFound
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] refresh find id=%d uid=%d: %v", id, uid, err)
		return nil, apierrors.ErrInternal
	}
	if d.Status != entity.FiatDepositStatusPending || d.ExpiresAt == nil || !s.now().Before(*d.ExpiresAt) || d.PageOpenedAt != nil {
		return nil, errRefreshConflict
	}
	token, err := newPageToken()
	if err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit] page token: %v", err)
		return nil, errPageUnavailable
	}
	if err := s.rdb.Set(ctx, pageTokenKey(token), strconv.FormatInt(d.ID, 10), pageTokenTTL); err != nil {
		logx.WithContext(ctx).Errorf("[fiat-deposit] save page token: %v", err)
		return nil, errPageUnavailable
	}
	return &app_interface.FiatDepositPaymentURLResponse{
		ID:         d.ID,
		PaymentURL: s.cfg.ECPay.PublicURL(DepositPagePathPrefix + token),
	}, nil
}

// methodToChoosePayment 充值訂單付款方式對應綠界 ChoosePayment。
var methodToChoosePayment = map[string]string{
	entity.FiatDepositMethodCredit: ecpay.ChoosePaymentCredit,
	entity.FiatDepositMethodATM:    ecpay.ChoosePaymentATM,
}

// checkoutFields 由充值訂單組出綠界付款表單；同一訂單每次組出的欄位與簽章相同。
// ATM 另明確送出繳費期限天數（ExpireDate）與取號結果通知網址（PaymentInfoURL，一律以 PublicBaseURL 組出）。
func (s *fiatDepositService) checkoutFields(d *entity.FiatDeposit, amount int64, choosePayment string) map[string]string {
	conf := s.cfg.ECPay
	req := ecpay.CheckoutRequest{
		MerchantID:        conf.MerchantID,
		MerchantTradeNo:   d.MerchantTradeNo,
		MerchantTradeDate: d.CreatedAt.In(taipei).Format("2006/01/02 15:04:05"),
		TotalAmount:       amount,
		TradeDesc:         tradeDesc,
		ItemName:          itemName,
		ReturnURL:         s.returnURL(),
		ClientBackURL:     conf.ClientBackURL,
		ChoosePayment:     choosePayment,
	}
	if d.PaymentMethod == entity.FiatDepositMethodATM {
		req.ExpireDays = atmExpireDays
		req.PaymentInfoURL = conf.PublicURL(PaymentInfoPath)
	}
	return ecpay.BuildAioCheckOut(req, conf.HashKey, conf.HashIV)
}

// returnURL 付款結果通知網址：沿用既有的 ECPAY_RETURN_URL 設定，未設定時為 PublicBaseURL 加 NotifyPath。
func (s *fiatDepositService) returnURL() string {
	if s.cfg.ECPay.ReturnURL != "" {
		return s.cfg.ECPay.ReturnURL
	}
	return s.cfg.ECPay.PublicURL(NotifyPath)
}

func (s *fiatDepositService) ListDeposits(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListFiatDepositsResponse, error) {
	if limit <= 0 || limit > maxDepositPageSize {
		limit = defaultDepositPageSize
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.repo.ListByUserID(ctx, uid, limit, offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.CountByUserID(ctx, uid)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	items := make([]app_interface.FiatDepositItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toDepositItem(r))
	}
	return &app_interface.AppListFiatDepositsResponse{List: items, Total: total}, nil
}

func (s *fiatDepositService) GetDeposit(ctx context.Context, uid, id int64) (*app_interface.FiatDepositItem, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	if id <= 0 {
		return nil, errInvalidID
	}
	d, err := s.repo.FindByIDForUser(ctx, id, uid)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, errDepositNotFound
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] get deposit id=%d uid=%d: %v", id, uid, err)
		return nil, apierrors.ErrInternal
	}
	item := toDepositItem(d)
	return &item, nil
}

var errCancelConflict = apierrors.New(409, "付款頁已開啟或訂單已非待付款狀態，無法取消")

func (s *fiatDepositService) CancelDeposit(ctx context.Context, uid, id int64) error {
	if uid <= 0 {
		return apierrors.ErrUnauthorized
	}
	if id <= 0 {
		return errInvalidID
	}
	d, err := s.repo.FindByIDForUser(ctx, id, uid)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return errDepositNotFound
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] cancel find id=%d uid=%d: %v", id, uid, err)
		return apierrors.ErrInternal
	}
	if d.Status != entity.FiatDepositStatusPending || d.PageOpenedAt != nil {
		return errCancelConflict
	}

	locked := d.LockedUSDT
	txErr := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if locked.Valid && locked.Decimal.IsPositive() {
			if err := s.wallets.LockInTx(ctx, session, uid, CreditCurrency); err != nil {
				return err
			}
		}
		n, err := s.repo.CancelInTx(ctx, session, id, uid)
		if err != nil {
			return err
		}
		if n == 0 {
			return errCancelConflict
		}
		if locked.Valid && locked.Decimal.IsPositive() {
			return s.wallets.LockReleaseInTx(ctx, session, uid, CreditCurrency, locked.Decimal, LedgerTypeRelease, d.MerchantTradeNo)
		}
		return nil
	})
	if txErr != nil {
		var appErr *apierrors.AppError
		if errors.As(txErr, &appErr) {
			return txErr
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] cancel id=%d uid=%d: %v", id, uid, txErr)
		return apierrors.ErrInternal
	}
	return nil
}

var errAdminCancelNotFound = apierrors.New(404, "充值訂單不存在")

func (s *fiatDepositService) AdminCancelDeposit(ctx context.Context, id int64) error {
	if id <= 0 {
		return errInvalidID
	}
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return errAdminCancelNotFound
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] admin-cancel find id=%d: %v", id, err)
		return apierrors.ErrInternal
	}
	if d.Status != entity.FiatDepositStatusPending || d.PageOpenedAt != nil {
		return errCancelConflict
	}

	uid := d.UserID
	locked := d.LockedUSDT
	txErr := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if locked.Valid && locked.Decimal.IsPositive() {
			if err := s.wallets.LockInTx(ctx, session, uid, CreditCurrency); err != nil {
				return err
			}
		}
		n, err := s.repo.AdminCancelInTx(ctx, session, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return errCancelConflict
		}
		if locked.Valid && locked.Decimal.IsPositive() {
			return s.wallets.LockReleaseInTx(ctx, session, uid, CreditCurrency, locked.Decimal, LedgerTypeRelease, d.MerchantTradeNo)
		}
		return nil
	})
	if txErr != nil {
		var appErr *apierrors.AppError
		if errors.As(txErr, &appErr) {
			return txErr
		}
		logx.WithContext(ctx).Errorf("[fiat-deposit] admin-cancel id=%d: %v", id, txErr)
		return apierrors.ErrInternal
	}
	return nil
}

// toDepositItem App 的充值訂單回應（只用於本人的訂單）。
func toDepositItem(r *entity.FiatDeposit) app_interface.FiatDepositItem {
	return app_interface.FiatDepositItem{
		ID:              r.ID,
		Currency:        r.Currency,
		Amount:          r.Amount,
		MerchantTradeNo: r.MerchantTradeNo,
		Status:          r.Status,
		ExchangeRate:    decimalString(r.ExchangeRate),
		LockedUSDT:      decimalString(r.LockedUSDT),
		CreditedUSDT:    decimalString(r.CreditedUSDT),
		PaidAmount:      decimalString(r.PaidAmount),
		PaymentType:     r.PaymentType,
		ExpiresAt:       formatTime(r.ExpiresAt),
		PaidAt:          formatTime(r.PaidAt),
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
		PaymentMethod:   r.PaymentMethod,
		BankCode:        r.BankCode,
		VirtualAccount:  r.VirtualAccount,
		PaymentExpireAt: formatTime(r.PaymentExpireAt),
	}
}

const (
	// 預設分頁筆數與上限（超出上限一律退回預設值）。
	defaultDepositPageSize = 20
	maxDepositPageSize     = 100
)

func decimalString(d decimal.NullDecimal) *string {
	if !d.Valid {
		return nil
	}
	s := d.Decimal.String()
	return &s
}

func formatTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// newMerchantTradeNo 充值交易號：P + 15 位時間戳（奈秒 / 100），≤ 20 字元；唯一性由 merchant_trade_no 的 UNIQUE 約束保證。
func newMerchantTradeNo(now time.Time) string {
	return fmt.Sprintf("P%015d", now.UnixNano()/100)
}

func newPageToken() (string, error) {
	raw := make([]byte, pageTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// validPageToken 連結代碼須為 32 位元組的標準 base64url（無補位）編碼。
func validPageToken(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(pageTokenBytes) {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(raw) == pageTokenBytes
}

func pageTokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return pageTokenKeyPrefix + hex.EncodeToString(sum[:])
}
