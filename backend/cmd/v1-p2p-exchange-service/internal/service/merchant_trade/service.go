// Package merchant_trade_service 商家業務中需要商家身分檢查的寫入操作：建立掛單與 USDT 提領（下發）。
//
// 資金異動一律交給既有的掛單與提領服務（同一套交易、錢包鎖定與守衛），本套件只加上商家專屬的前置檢查：
//   - 建立掛單：只能是 sell；交易開頭以 FOR SHARE 讀取商家列並要求 active，與營運停權（FOR UPDATE）互斥。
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
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
)

const listingTypeSell = "sell"

var (
	// ErrSellOnly 商家只能建立賣單。
	ErrSellOnly = apierrors.New(http.StatusBadRequest, "商家只能建立賣出掛單")
	// ErrPaymentMethodRequired 商家掛單必須指定收款方式。
	ErrPaymentMethodRequired = apierrors.New(http.StatusBadRequest, "請選擇收款方式")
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
	// RequestWithdraw 驗證二次驗證碼後建立 USDT 提領申請（凍結對應餘額）；驗證未通過時不建立申請也不凍結。
	RequestWithdraw(ctx context.Context, m Merchant, req merchant_interface.CryptoWithdrawRequest) (*app_interface.CryptoWithdrawResponse, error)
}

type merchantTradeService struct {
	merchantRepo merchantrepo.MerchantRepository
	authSvc      merchant_auth_service.MerchantAuthService
	listingSvc   listing_service.ListingService
	withdrawSvc  cryptowithdraw_service.CryptoWithdrawService
}

func New(
	merchantRepo merchantrepo.MerchantRepository,
	authSvc merchant_auth_service.MerchantAuthService,
	listingSvc listing_service.ListingService,
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService,
) MerchantTradeService {
	return &merchantTradeService{merchantRepo: merchantRepo, authSvc: authSvc, listingSvc: listingSvc, withdrawSvc: withdrawSvc}
}

func (s *merchantTradeService) CreateListing(ctx context.Context, m Merchant, req merchant_interface.CreateListingRequest) (*app_interface.CreateListingResponse, error) {
	if m.MerchantID <= 0 || m.AppUserID <= 0 {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	if req.Type != "" && req.Type != listingTypeSell {
		return nil, ErrSellOnly
	}
	if req.PaymentMethodID <= 0 {
		return nil, ErrPaymentMethodRequired
	}
	paymentMethodID := req.PaymentMethodID
	return s.listingSvc.CreateGuarded(ctx, m.AppUserID, app_interface.CreateListingRequest{
		Type:             listingTypeSell,
		CryptoCurrency:   req.CryptoCurrency,
		FiatCurrency:     req.FiatCurrency,
		TotalAmount:      req.TotalAmount,
		Price:            req.Price,
		MinOrderFiat:     req.MinOrderFiat,
		MaxOrderFiat:     req.MaxOrderFiat,
		PaymentTimeLimit: req.PaymentTimeLimit,
		PaymentMethodID:  &paymentMethodID,
	}, s.requireActiveGuard(m))
}

// requireActiveGuard 建立掛單交易開頭的商家狀態守衛：FOR SHARE 讀取商家列並要求 active，且身分與 token 相符。
// 與停權交易（FOR UPDATE 商家列後下架全部 active 掛單）互斥：停權先取得鎖時本交易讀到 suspended 而回滾；
// 本交易先取得鎖時停權會等到本交易提交，再把剛建立的掛單一併改為 paused。
func (s *merchantTradeService) requireActiveGuard(m Merchant) listing_service.TxGuard {
	return func(ctx context.Context, session sqlx.Session) error {
		row, err := s.merchantRepo.FindByIDForShareInTx(ctx, session, m.MerchantID)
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
}

func (s *merchantTradeService) RequestWithdraw(ctx context.Context, m Merchant, req merchant_interface.CryptoWithdrawRequest) (*app_interface.CryptoWithdrawResponse, error) {
	if m.MerchantID <= 0 || m.AppUserID <= 0 || m.Session.MerchantID != m.MerchantID {
		return nil, merchant_auth_service.ErrSessionInvalid
	}
	if err := s.authSvc.VerifyActionCode(ctx, m.Session, req.TOTPCode); err != nil {
		return nil, err
	}
	resp, err := s.withdrawSvc.RequestWithdraw(ctx, m.AppUserID, req.ToAddress, req.Amount)
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("[merchant-trade] merchant=%d action=withdraw id=%d", m.MerchantID, resp.ID)
	return resp, nil
}
