// Package merchant_trade_service 商家業務中需要商家身分檢查的寫入操作：掛單（建立、修改、暫停、恢復、下架）、
// 收款方式新增與更換、USDT 提領（下發）。
//
// 資金異動一律交給既有的掛單與提領服務（同一套交易、錢包鎖定與守衛），本套件只加上商家專屬的前置檢查：
//   - 掛單：交易開頭以 FOR SHARE 讀取商家列並要求 active 且 token 版本相符，與營運停權（FOR UPDATE）互斥。
//   - 收款方式：交易內以 FOR UPDATE 鎖定商家列後確認沒有其他啟用中的收款方式，商家最多一個收款帳戶。
//   - 更換收款方式：先驗二次驗證碼，再於單一交易內停用舊帳戶、新增新帳戶並把上架中與暫停中的掛單改指向新帳戶。
//   - 提領：先以獨立交易再驗一次二次驗證碼，通過後才建立提領申請。
//
// 使用者身分一律為授權中介層放入的商家專屬 app_users.id，不接受呼叫端指定。
package merchant_trade_service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
)

var (
	// ErrSellOnly 商家只能建立賣單。
	ErrSellOnly = apierrors.New(http.StatusBadRequest, "商家只能建立賣出掛單")
	// ErrPaymentMethodExists 商家只能設定一個啟用中的收款方式。
	ErrPaymentMethodExists = apierrors.New(http.StatusConflict, "已有收款方式，商家只能設定一個收款帳戶")
)

// Merchant 目前商家：MerchantID 用於鎖定商家列，AppUserID 為業務資料的使用者身分。
type Merchant struct {
	MerchantID int64
	AppUserID  int64
	Session    merchant_auth_service.Session
}

type MerchantTradeService interface {
	// CreateListing 建立賣出掛單（鎖定 totalAmount）；商家在交易開頭已非 active 時回 401。
	CreateListing(ctx context.Context, m Merchant, req merchant_interface.CreateListingRequest) (*app_interface.CreateListingResponse, error)
	// UpdateListing 修改本人掛單的單價與單筆限額（只套用到之後成立的訂單）。
	UpdateListing(ctx context.Context, m Merchant, req merchant_interface.UpdateListingRequest) error
	// PauseListing 暫停本人上架中的掛單。
	PauseListing(ctx context.Context, m Merchant, id int64) error
	// ResumeListing 恢復本人暫停中的掛單。
	ResumeListing(ctx context.Context, m Merchant, id int64) error
	// CancelListing 下架本人掛單：剩餘可購的鎖定立即解除，進行中訂單保留的數量待訂單結束。
	CancelListing(ctx context.Context, m Merchant, id int64) error
	// CreatePaymentMethod 新增收款方式；已有啟用中的收款方式時回 409。
	CreatePaymentMethod(ctx context.Context, m Merchant, req app_interface.CreatePaymentMethodRequest) (*app_interface.CreatePaymentMethodResponse, error)
	// ChangePaymentMethod 驗證二次驗證碼後，以新帳戶取代本人啟用中的收款方式 id（同一交易內停用本人全部啟用中的收款方式、
	// 新增新帳戶，並把 active / paused 掛單改指向新帳戶）。既有訂單不改寫。id 不是本人啟用中的收款方式時回 404 且不異動。
	ChangePaymentMethod(ctx context.Context, m Merchant, req merchant_interface.ChangePaymentMethodRequest) (*merchant_interface.ChangePaymentMethodResponse, error)
	// RequestWithdraw 驗證二次驗證碼後建立 USDT 提幣（鎖定對應額度）；驗證未通過時不建立提幣也不鎖定。
	RequestWithdraw(ctx context.Context, m Merchant, req merchant_interface.CryptoWithdrawRequest) (*app_interface.CryptoWithdrawalItem, error)
}

type merchantTradeService struct {
	merchantRepo merchantrepo.MerchantRepository
	paymentRepo  paymentrepo.PaymentMethodRepository
	listingRepo  listingrepo.ListingRepository
	orderRepo    orderrepo.OrderRepository
	authSvc      merchant_auth_service.MerchantAuthService
	listingSvc   listing_service.ListingService
	withdrawSvc  cryptowithdraw_service.CryptoWithdrawService
}

func New(
	merchantRepo merchantrepo.MerchantRepository,
	paymentRepo paymentrepo.PaymentMethodRepository,
	listingRepo listingrepo.ListingRepository,
	orderRepo orderrepo.OrderRepository,
	authSvc merchant_auth_service.MerchantAuthService,
	listingSvc listing_service.ListingService,
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService,
) MerchantTradeService {
	return &merchantTradeService{
		merchantRepo: merchantRepo, paymentRepo: paymentRepo, listingRepo: listingRepo, orderRepo: orderRepo,
		authSvc: authSvc, listingSvc: listingSvc, withdrawSvc: withdrawSvc,
	}
}

func (s *merchantTradeService) CreateListing(ctx context.Context, m Merchant, req merchant_interface.CreateListingRequest) (*app_interface.CreateListingResponse, error) {
	if !m.valid() {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	if req.Type != "" && req.Type != entity.ListingTypeSell {
		return nil, ErrSellOnly
	}
	return s.listingSvc.Create(ctx, m.AppUserID, listing_service.CreateInput{
		CryptoCurrency: req.CryptoCurrency,
		FiatCurrency:   req.FiatCurrency,
		TotalAmount:    req.TotalAmount.Decimal,
		Terms: listing_service.Terms{
			Price:        req.Price.Decimal,
			MinOrderFiat: req.MinOrderFiat.Decimal,
			MaxOrderFiat: req.MaxOrderFiat.Decimal,
		},
	}, s.requireActiveGuard(m))
}

func (s *merchantTradeService) UpdateListing(ctx context.Context, m Merchant, req merchant_interface.UpdateListingRequest) error {
	if !m.valid() {
		return merchant_auth_service.ErrSessionInvalid
	}
	return s.listingSvc.UpdateTerms(ctx, m.AppUserID, req.ID, listing_service.Terms{
		Price:        req.Price.Decimal,
		MinOrderFiat: req.MinOrderFiat.Decimal,
		MaxOrderFiat: req.MaxOrderFiat.Decimal,
	}, s.requireActiveGuard(m))
}

func (s *merchantTradeService) PauseListing(ctx context.Context, m Merchant, id int64) error {
	if !m.valid() {
		return merchant_auth_service.ErrSessionInvalid
	}
	return s.listingSvc.Pause(ctx, m.AppUserID, id, s.requireActiveGuard(m))
}

func (s *merchantTradeService) ResumeListing(ctx context.Context, m Merchant, id int64) error {
	if !m.valid() {
		return merchant_auth_service.ErrSessionInvalid
	}
	return s.listingSvc.Resume(ctx, m.AppUserID, id, s.requireActiveGuard(m))
}

func (s *merchantTradeService) CancelListing(ctx context.Context, m Merchant, id int64) error {
	if !m.valid() {
		return merchant_auth_service.ErrSessionInvalid
	}
	return s.listingSvc.Cancel(ctx, m.AppUserID, id, s.requireActiveGuard(m))
}

func (s *merchantTradeService) CreatePaymentMethod(ctx context.Context, m Merchant, req app_interface.CreatePaymentMethodRequest) (*app_interface.CreatePaymentMethodResponse, error) {
	if !m.valid() {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	var id int64
	// 商家列 FOR UPDATE 讓同一商家的新增依序執行；部分唯一索引為資料庫層的最後防線。
	err := s.merchantRepo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		row, err := s.merchantRepo.FindByIDForUpdateInTx(ctx, session, m.MerchantID)
		if err := requireSameActiveMerchant(row, err, m); err != nil {
			return err
		}
		active, err := s.paymentRepo.CountActiveByUserInTx(ctx, session, m.AppUserID)
		if err != nil {
			return err
		}
		if active > 0 {
			return ErrPaymentMethodExists
		}
		id, err = s.paymentRepo.CreateForMerchantInTx(ctx, session, m.MerchantID, &entity.PaymentMethod{
			UserID:        m.AppUserID,
			Type:          req.Type,
			BankName:      req.BankName,
			AccountName:   req.AccountName,
			AccountNumber: req.AccountNumber,
			IsActive:      true,
		})
		return err
	})
	if errors.Is(err, paymentrepo.ErrMerchantPaymentMethodExists) {
		return nil, ErrPaymentMethodExists
	}
	if err != nil {
		return nil, err
	}
	return &app_interface.CreatePaymentMethodResponse{ID: id}, nil
}

// requireActiveGuard 掛單交易開頭的商家狀態守衛：FOR SHARE 讀取商家列並要求 active，且身分與 token 相符。
// 與停權交易（FOR UPDATE 商家列後下架全部 active / paused 掛單）互斥：停權先取得鎖時本交易讀到 suspended 而回滾；
// 本交易先取得鎖時停權會等到本交易提交，再把剛建立或修改的掛單一併下架。
func (s *merchantTradeService) requireActiveGuard(m Merchant) listing_service.TxGuard {
	return func(ctx context.Context, session sqlx.Session) error {
		row, err := s.merchantRepo.FindByIDForShareInTx(ctx, session, m.MerchantID)
		return requireSameActiveMerchant(row, err, m)
	}
}

// requireSameActiveMerchant 鎖定讀到的商家必須仍為 active，且商家專屬使用者與 token 版本與請求相同。
func requireSameActiveMerchant(row *entity.Merchant, err error, m Merchant) error {
	if errors.Is(err, sqlx.ErrNotFound) {
		return merchant_auth_service.ErrSessionInvalid
	}
	if err != nil {
		return err
	}
	if row.Status != entity.MerchantStatusActive || row.AppUserID != m.AppUserID || row.TokenVersion != m.Session.TokenVersion {
		return merchant_auth_service.ErrSessionInvalid
	}
	return nil
}

func (m Merchant) valid() bool {
	return m.MerchantID > 0 && m.AppUserID > 0
}

func (s *merchantTradeService) RequestWithdraw(ctx context.Context, m Merchant, req merchant_interface.CryptoWithdrawRequest) (*app_interface.CryptoWithdrawalItem, error) {
	if m.MerchantID <= 0 || m.AppUserID <= 0 || m.Session.MerchantID != m.MerchantID {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	if err := s.authSvc.VerifyActionCode(ctx, m.Session, req.TOTPCode); err != nil {
		return nil, err
	}
	resp, err := s.withdrawSvc.RequestWithdraw(ctx, m.AppUserID, req.ToAddress, req.Amount, req.ExpectedFee)
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("[merchant-trade] merchant=%d action=withdraw id=%d", m.MerchantID, resp.ID)
	return resp, nil
}

// 收款帳戶欄位長度上限（與 payment_methods 欄位一致，以字元計）。
const (
	maxBankNameLength      = 100
	maxAccountNameLength   = 100
	maxAccountNumberLength = 50
)

// paymentTypeBankTransfer 更換後的收款方式類型由伺服器固定（payment_methods.type 目前只允許此值）。
const paymentTypeBankTransfer = "bank_transfer"

// accountNumberPattern 帳號只允許數字與連字號。
var accountNumberPattern = regexp.MustCompile(`^[0-9-]+$`)

// receivingAccountInput 去除前後空白並驗證後的收款帳戶欄位。
type receivingAccountInput struct {
	BankName      string
	AccountName   string
	AccountNumber string
}

// normalizeReceivingAccount 去除前後空白後驗證：三欄必填、長度上限 100 / 100 / 50 字，帳號只允許數字與連字號。
func normalizeReceivingAccount(bankName, accountName, accountNumber string) (receivingAccountInput, error) {
	in := receivingAccountInput{
		BankName:      strings.TrimSpace(bankName),
		AccountName:   strings.TrimSpace(accountName),
		AccountNumber: strings.TrimSpace(accountNumber),
	}
	for _, f := range []struct {
		label string
		value string
		max   int
	}{
		{"銀行名稱", in.BankName, maxBankNameLength},
		{"戶名", in.AccountName, maxAccountNameLength},
		{"帳號", in.AccountNumber, maxAccountNumberLength},
	} {
		if f.value == "" {
			return in, apierrors.New(http.StatusBadRequest, "請輸入"+f.label)
		}
		if utf8.RuneCountInString(f.value) > f.max {
			return in, apierrors.New(http.StatusBadRequest, fmt.Sprintf("%s最多 %d 字", f.label, f.max))
		}
	}
	if !accountNumberPattern.MatchString(in.AccountNumber) {
		return in, apierrors.New(http.StatusBadRequest, "帳號只能包含數字與連字號")
	}
	return in, nil
}

func (s *merchantTradeService) ChangePaymentMethod(ctx context.Context, m Merchant, req merchant_interface.ChangePaymentMethodRequest) (*merchant_interface.ChangePaymentMethodResponse, error) {
	if !m.valid() || m.Session.MerchantID != m.MerchantID {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	account, err := normalizeReceivingAccount(req.BankName, req.AccountName, req.AccountNumber)
	if err != nil {
		return nil, err
	}
	// 與提幣相同：先以獨立交易驗證並消耗驗證碼，通過後才讀取 :id 與開始業務交易。
	if err := s.authSvc.VerifyActionCode(ctx, m.Session, req.TOTPCode); err != nil {
		return nil, err
	}

	var (
		deactivated []int64
		newID       int64
		activeCount int64
	)
	// 鎖序：商家列（FOR UPDATE）→ 本人 active / paused 掛單列（依 id，FOR UPDATE）→ 收款方式列（條件式 UPDATE）。
	// 與停權（商家列 → 掛單列）、建立掛單（商家列 FOR SHARE → 收款方式列）同序；建單只鎖掛單列並對收款方式取外鍵 KEY SHARE，
	// 與停用收款方式的 UPDATE 相容，不形成相反鎖序。
	err = s.merchantRepo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		row, err := s.merchantRepo.FindByIDForUpdateInTx(ctx, session, m.MerchantID)
		if err := requireSameActiveMerchant(row, err, m); err != nil {
			return err
		}
		locked, err := s.listingRepo.ListOpenByUserForUpdateInTx(ctx, session, m.AppUserID)
		if err != nil {
			return err
		}
		deactivated, err = s.paymentRepo.DeactivateActiveByUserInTx(ctx, session, m.AppUserID)
		if err != nil {
			return err
		}
		if !slices.Contains(deactivated, req.ID) {
			return apierrors.ErrNotFound
		}
		newID, err = s.paymentRepo.CreateForMerchantInTx(ctx, session, m.MerchantID, &entity.PaymentMethod{
			UserID:        m.AppUserID,
			Type:          paymentTypeBankTransfer,
			BankName:      account.BankName,
			AccountName:   account.AccountName,
			AccountNumber: account.AccountNumber,
			IsActive:      true,
		})
		if err != nil {
			return err
		}
		if len(locked) > 0 {
			n, err := s.listingRepo.RepointOpenPaymentMethodInTx(ctx, session, m.AppUserID, newID)
			if err != nil {
				return err
			}
			if n != int64(len(locked)) {
				return fmt.Errorf("repoint listings: updated %d rows, locked %d", n, len(locked))
			}
		}
		activeCount, err = s.orderRepo.CountActiveAsSellerInTx(ctx, session, m.AppUserID)
		return err
	})
	if errors.Is(err, paymentrepo.ErrMerchantPaymentMethodExists) {
		return nil, ErrPaymentMethodExists
	}
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("[merchant-trade] merchant=%d action=change_payment_method old=%s new=%d",
		m.MerchantID, joinIDs(deactivated), newID)
	return &merchant_interface.ChangePaymentMethodResponse{ID: newID, ActiveOrderCount: activeCount}, nil
}

// joinIDs 以逗號串接 id，供 log 使用。
func joinIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return strings.Join(parts, ",")
}
