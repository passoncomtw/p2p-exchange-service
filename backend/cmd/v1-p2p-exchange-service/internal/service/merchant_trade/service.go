// Package merchant_trade_service 商家業務中需要商家身分檢查的寫入操作：掛單（建立、修改、暫停、恢復、下架）、
// 收款方式新增與 USDT 提領（下發）。
//
// 資金異動一律交給既有的掛單與提領服務（同一套交易、錢包鎖定與守衛），本套件只加上商家專屬的前置檢查：
//   - 掛單：交易開頭以 FOR SHARE 讀取商家列並要求 active 且 token 版本相符，與營運停權（FOR UPDATE）互斥。
//   - 收款方式：交易內以 FOR UPDATE 鎖定商家列後確認沒有其他啟用中的收款方式，商家最多一個收款帳戶。
//   - 提領：先以獨立交易再驗一次二次驗證碼，通過後才建立提領申請。
//
// 使用者身分一律為授權中介層放入的商家專屬 app_users.id，不接受呼叫端指定。
package merchant_trade_service

import (
	"context"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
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
	// RequestWithdraw 驗證二次驗證碼後建立 USDT 提幣（鎖定對應額度）；驗證未通過時不建立提幣也不鎖定。
	RequestWithdraw(ctx context.Context, m Merchant, req merchant_interface.CryptoWithdrawRequest) (*app_interface.CryptoWithdrawalItem, error)
}

type merchantTradeService struct {
	merchantRepo merchantrepo.MerchantRepository
	paymentRepo  paymentrepo.PaymentMethodRepository
	authSvc      merchant_auth_service.MerchantAuthService
	listingSvc   listing_service.ListingService
	withdrawSvc  cryptowithdraw_service.CryptoWithdrawService
}

func New(
	merchantRepo merchantrepo.MerchantRepository,
	paymentRepo paymentrepo.PaymentMethodRepository,
	authSvc merchant_auth_service.MerchantAuthService,
	listingSvc listing_service.ListingService,
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService,
) MerchantTradeService {
	return &merchantTradeService{merchantRepo: merchantRepo, paymentRepo: paymentRepo, authSvc: authSvc, listingSvc: listingSvc, withdrawSvc: withdrawSvc}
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
