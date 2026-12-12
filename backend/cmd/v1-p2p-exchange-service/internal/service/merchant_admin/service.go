// Package merchant_admin_service 營運後台的商家開通與管理（僅超級管理員，由路由權限表控管）。
//
// 開通時一律建立新的專屬 app_users 列，不連結任何既有帳號。每個寫入操作與其操作紀錄在同一交易內完成；
// 停權、復權、重設密碼、重設二次驗證皆遞增 token_version，使商家既有 token 立即失效。
// 操作人（actorID）一律由 handler 從授權中介層取得。臨時密碼只出現在回應中一次，不寫入任何 log。
//
// 開通時在同一交易內建立商家的 USDT 錢包；停權時在同一交易內下架商家全部 active / paused 掛單
// （鎖序：商家列 → 依 id 一次鎖住的掛單列 → 錢包列；剩餘可購的鎖定解除，流水 ref "L{id}"），復權不恢復掛單。
package merchant_admin_service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
)

const (
	maxNameRunes        = 100
	maxLegalEntityRunes = 100
	maxContactNameRunes = 50
	maxPhoneLength      = 30
	maxEmailLength      = 255

	// appUsernamePrefix 商家專屬 app_users 列的帳號前綴，後接隨機字串，不可被預先佔用。
	appUsernamePrefix = "merchant_"

	// walletCurrency 商家開通時建立的錢包幣別，也是詳情鎖定額度的幣別。
	walletCurrency = "USDT"
	// recentRecordLimit 詳情顯示的最近充值、下發紀錄筆數。
	recentRecordLimit = 20
)

var (
	taxIDPattern = regexp.MustCompile(`^[0-9]{8}$`)
	phonePattern = regexp.MustCompile(`^\+?[0-9][0-9 -]{5,29}$`)
)

var (
	ErrNameRequired        = apierrors.New(http.StatusBadRequest, "請輸入商戶名稱")
	ErrNameTooLong         = apierrors.New(http.StatusBadRequest, "商戶名稱不可超過 100 個字元")
	ErrLegalEntityRequired = apierrors.New(http.StatusBadRequest, "請輸入認證主體")
	ErrLegalEntityTooLong  = apierrors.New(http.StatusBadRequest, "認證主體不可超過 100 個字元")
	ErrInvalidTaxID        = apierrors.New(http.StatusBadRequest, "統一編號需為 8 位數字")
	ErrContactRequired     = apierrors.New(http.StatusBadRequest, "請輸入聯絡人")
	ErrContactTooLong      = apierrors.New(http.StatusBadRequest, "聯絡人不可超過 50 個字元")
	ErrInvalidPhone        = apierrors.New(http.StatusBadRequest, "聯絡電話格式不正確")
	ErrInvalidEmail        = apierrors.New(http.StatusBadRequest, "登入 Email 格式不正確")
	ErrInvalidStatus       = apierrors.New(http.StatusBadRequest, "狀態不正確")
	ErrNameTaken           = apierrors.New(http.StatusConflict, "商戶名稱已存在")
	ErrEmailTaken          = apierrors.New(http.StatusConflict, "登入 Email 已存在")
	ErrMerchantNotFound    = apierrors.New(http.StatusNotFound, "商家不存在")
	ErrAlreadySuspended    = apierrors.New(http.StatusConflict, "商家已是停權狀態")
	ErrNotSuspended        = apierrors.New(http.StatusConflict, "商家不是停權狀態")
)

type MerchantAdminService interface {
	// Create 開通商家：建立專屬 app_users 列與待啟用的商家，回傳只出現一次的初始密碼。
	Create(ctx context.Context, actorID int64, req backend_interface.CreateMerchantRequest) (*backend_interface.MerchantTemporaryPasswordResponse, error)
	List(ctx context.Context, req backend_interface.ListMerchantsRequest) (*backend_interface.ListMerchantsResponse, error)
	// Get 詳情：基本資料、掛單與訂單統計、鎖定額度、最近充值與下發紀錄；一律以 DB 中的 app_user_id 查詢。
	Get(ctx context.Context, id int64) (*backend_interface.MerchantDetailResponse, error)
	// Suspend 停權：記錄停權前狀態（待啟用或正常），撤銷既有 token，並下架全部 active / paused 掛單。
	Suspend(ctx context.Context, actorID, id int64) error
	// Resume 復權：回到停權前狀態，撤銷既有 token。
	Resume(ctx context.Context, actorID, id int64) error
	// ResetPassword 產生臨時密碼並要求改密碼；正常狀態回到待啟用（停權中則復權後為待啟用），撤銷既有 token。
	ResetPassword(ctx context.Context, actorID, id int64) (*backend_interface.MerchantTemporaryPasswordResponse, error)
	// ResetTOTP 清除二次驗證綁定；正常狀態回到待啟用（停權中則復權後為待啟用），撤銷既有 token。
	ResetTOTP(ctx context.Context, actorID, id int64) error
}

type merchantAdminService struct {
	settings    config.MerchantSettings
	repo        merchantrepo.MerchantRepository
	listingRepo listingrepo.ListingRepository
	walletRepo  walletrepo.WalletRepository
	depositSvc  cryptodeposit_service.CryptoDepositService
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService
}

func New(
	settings config.MerchantSettings,
	repo merchantrepo.MerchantRepository,
	listingRepo listingrepo.ListingRepository,
	walletRepo walletrepo.WalletRepository,
	depositSvc cryptodeposit_service.CryptoDepositService,
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService,
) MerchantAdminService {
	return &merchantAdminService{
		settings:    settings,
		repo:        repo,
		listingRepo: listingRepo,
		walletRepo:  walletRepo,
		depositSvc:  depositSvc,
		withdrawSvc: withdrawSvc,
	}
}

func (s *merchantAdminService) Create(ctx context.Context, actorID int64, req backend_interface.CreateMerchantRequest) (*backend_interface.MerchantTemporaryPasswordResponse, error) {
	if !s.settings.Enabled {
		return nil, merchant_auth_service.ErrMerchantUnavailable
	}
	m, err := validateCreate(req)
	if err != nil {
		return nil, err
	}
	tempPassword, hash, err := newTemporaryPassword()
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] generate temporary password failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	appUsername, err := newAppUsername()
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] generate app username failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	m.PasswordHash = hash
	m.MustChangePassword = true
	m.Status = entity.MerchantStatusPending
	m.CreatedBy = actorID

	err = s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		appUserID, err := s.repo.CreateAppUserInTx(ctx, session, appUsername)
		if err != nil {
			return err
		}
		m.AppUserID = appUserID
		id, err := s.repo.CreateInTx(ctx, session, m)
		if err != nil {
			return err
		}
		if err := s.walletRepo.CreateEmptyInTx(ctx, session, appUserID, walletCurrency); err != nil {
			return err
		}
		m.ID = id
		return s.repo.InsertOperationLogInTx(ctx, session, &entity.MerchantOperationLog{
			MerchantID: id, Action: entity.MerchantActionCreate,
			StatusAfter: m.Status, OperatorID: actorID,
		})
	})
	switch {
	case errors.Is(err, merchantrepo.ErrNameTaken):
		return nil, ErrNameTaken
	case errors.Is(err, merchantrepo.ErrEmailTaken):
		return nil, ErrEmailTaken
	case err != nil:
		logx.WithContext(ctx).Errorf("[merchant-admin] create merchant failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[merchant-admin] operator=%d action=create target=%d", actorID, m.ID)
	return &backend_interface.MerchantTemporaryPasswordResponse{
		ID: m.ID, LoginEmail: m.LoginEmail, Status: m.Status, TemporaryPassword: tempPassword,
	}, nil
}

func (s *merchantAdminService) List(ctx context.Context, req backend_interface.ListMerchantsRequest) (*backend_interface.ListMerchantsResponse, error) {
	if req.Status != "" && !isValidStatus(req.Status) {
		return nil, ErrInvalidStatus
	}
	rows, err := s.repo.List(ctx, req.Status, req.Limit, req.Offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] list merchants failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.Count(ctx, req.Status)
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] count merchants failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	appUserIDs := make([]int64, 0, len(rows))
	for _, m := range rows {
		appUserIDs = append(appUserIDs, m.AppUserID)
	}
	stats, err := s.repo.FindListStats(ctx, appUserIDs, walletCurrency)
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] list stats failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.MerchantListItem, 0, len(rows))
	for _, m := range rows {
		item := backend_interface.MerchantListItem{MerchantItem: toItem(m), LockedAmount: "0"}
		if st, ok := stats[m.AppUserID]; ok {
			item.ActiveListings, item.LockedAmount = st.ActiveListings, st.LockedAmount
		}
		items = append(items, item)
	}
	return &backend_interface.ListMerchantsResponse{List: items, Total: total}, nil
}

func (s *merchantAdminService) Get(ctx context.Context, id int64) (*backend_interface.MerchantDetailResponse, error) {
	m, err := s.repo.FindByID(ctx, id)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrMerchantNotFound
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] get merchant %d failed: %v", id, err)
		return nil, apierrors.ErrInternal
	}
	stats, err := s.repo.FindStats(ctx, m.AppUserID, walletCurrency)
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] stats of merchant %d failed: %v", id, err)
		return nil, apierrors.ErrInternal
	}
	deposits, err := s.depositSvc.ListDeposits(ctx, m.AppUserID, recentRecordLimit, 0)
	if err != nil {
		return nil, err
	}
	withdrawals, err := s.withdrawSvc.ListWithdrawals(ctx, m.AppUserID, recentRecordLimit, 0)
	if err != nil {
		return nil, err
	}
	return &backend_interface.MerchantDetailResponse{
		MerchantItem: toItem(m),
		Stats: backend_interface.MerchantStats{
			ActiveListings: stats.ActiveListings,
			PausedListings: stats.PausedListings,
			LockedAmount:   stats.LockedAmount,
			MatchedOrders:  stats.MatchedOrders,
			PaidOrders:     stats.PaidOrders,
		},
		RecentDeposits:    deposits.List,
		RecentWithdrawals: withdrawals.List,
	}, nil
}

func (s *merchantAdminService) Suspend(ctx context.Context, actorID, id int64) error {
	_, err := s.mutateInTx(ctx, actorID, id, entity.MerchantActionSuspend, func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
		if m.Status == entity.MerchantStatusSuspended {
			return ErrAlreadySuspended
		}
		m.StatusBeforeSuspend = sql.NullString{String: m.Status, Valid: true}
		m.Status = entity.MerchantStatusSuspended
		// 商家列已鎖定（FOR UPDATE）：同時進行的商家掛單操作（FOR SHARE 商家列）會等本交易結束後讀到 suspended 而失敗，
		// 已提交的掛單則在此一併下架，因此停權後不會留下 active / paused 掛單。任一張下架失敗整筆回滾。
		return s.cancelOpenListingsInTx(ctx, session, m.AppUserID)
	})
	return err
}

// cancelOpenListingsInTx 依 id 一次鎖住商家全部 active / paused 掛單後逐張下架；
// 進行中訂單保留的數量待訂單結束時由 orderallocation 解除或轉移。
func (s *merchantAdminService) cancelOpenListingsInTx(ctx context.Context, session sqlx.Session, appUserID int64) error {
	listings, err := s.listingRepo.ListOpenByUserForUpdateInTx(ctx, session, appUserID)
	if err != nil {
		return err
	}
	for _, l := range listings {
		if err := listing_service.CancelLockedInTx(ctx, session, s.listingRepo, s.walletRepo, l); err != nil {
			return err
		}
	}
	return nil
}

func (s *merchantAdminService) Resume(ctx context.Context, actorID, id int64) error {
	_, err := s.mutate(ctx, actorID, id, entity.MerchantActionResume, func(m *entity.Merchant) error {
		if m.Status != entity.MerchantStatusSuspended || !m.StatusBeforeSuspend.Valid {
			return ErrNotSuspended
		}
		m.Status = m.StatusBeforeSuspend.String
		m.StatusBeforeSuspend = sql.NullString{}
		return nil
	})
	return err
}

func (s *merchantAdminService) ResetPassword(ctx context.Context, actorID, id int64) (*backend_interface.MerchantTemporaryPasswordResponse, error) {
	if !s.settings.Enabled {
		return nil, merchant_auth_service.ErrMerchantUnavailable
	}
	tempPassword, hash, err := newTemporaryPassword()
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-admin] generate temporary password failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	m, err := s.mutate(ctx, actorID, id, entity.MerchantActionResetPassword, func(m *entity.Merchant) error {
		m.PasswordHash = hash
		m.MustChangePassword = true
		// 營運重設即解除失敗鎖定，讓商家可用新密碼登入。
		m.FailedAttempts = 0
		m.LockedUntil = sql.NullTime{}
		backToPending(m)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &backend_interface.MerchantTemporaryPasswordResponse{
		ID: m.ID, LoginEmail: m.LoginEmail, Status: m.Status, TemporaryPassword: tempPassword,
	}, nil
}

func (s *merchantAdminService) ResetTOTP(ctx context.Context, actorID, id int64) error {
	if !s.settings.Enabled {
		return merchant_auth_service.ErrMerchantUnavailable
	}
	_, err := s.mutate(ctx, actorID, id, entity.MerchantActionResetTOTP, func(m *entity.Merchant) error {
		m.TOTPSecretEnc = nil
		m.TOTPConfirmed = false
		m.TOTPLastStep = sql.NullInt64{}
		m.FailedAttempts = 0
		m.LockedUntil = sql.NullTime{}
		backToPending(m)
		return nil
	})
	return err
}

// mutate 在交易內鎖定商家、套用 change、遞增 token_version，並寫入同一交易的操作紀錄。
func (s *merchantAdminService) mutate(ctx context.Context, actorID, id int64, action string, change func(m *entity.Merchant) error) (*entity.Merchant, error) {
	return s.mutateInTx(ctx, actorID, id, action, func(_ context.Context, _ sqlx.Session, m *entity.Merchant) error {
		return change(m)
	})
}

// mutateInTx 與 mutate 相同，change 另可在同一交易內寫入其他資料（鎖序：商家列在前）。
func (s *merchantAdminService) mutateInTx(ctx context.Context, actorID, id int64, action string, change func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error) (*entity.Merchant, error) {
	var updated *entity.Merchant
	err := s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		m, err := s.repo.FindByIDForUpdateInTx(ctx, session, id)
		if errors.Is(err, sqlx.ErrNotFound) {
			return ErrMerchantNotFound
		}
		if err != nil {
			return err
		}
		before := m.Status
		if err := change(ctx, session, m); err != nil {
			return err
		}
		m.TokenVersion++
		if err := s.repo.UpdateStateInTx(ctx, session, m); err != nil {
			return err
		}
		updated = m
		return s.repo.InsertOperationLogInTx(ctx, session, &entity.MerchantOperationLog{
			MerchantID: m.ID, Action: action, StatusBefore: before, StatusAfter: m.Status, OperatorID: actorID,
		})
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		logx.WithContext(ctx).Errorf("[merchant-admin] %s merchant %d failed: %v", action, id, err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[merchant-admin] operator=%d action=%s target=%d status=%s", actorID, action, id, updated.Status)
	return updated, nil
}

// backToPending 重設後須重新完成首次設定：正常狀態轉為待啟用；停權中則把復權後的狀態改為待啟用。
func backToPending(m *entity.Merchant) {
	if m.Status == entity.MerchantStatusSuspended {
		m.StatusBeforeSuspend = sql.NullString{String: entity.MerchantStatusPending, Valid: true}
		return
	}
	m.Status = entity.MerchantStatusPending
}

func validateCreate(req backend_interface.CreateMerchantRequest) (*entity.Merchant, error) {
	m := &entity.Merchant{
		Name:         strings.TrimSpace(req.Name),
		LegalEntity:  strings.TrimSpace(req.LegalEntity),
		TaxID:        strings.TrimSpace(req.TaxID),
		ContactName:  strings.TrimSpace(req.ContactName),
		ContactPhone: strings.TrimSpace(req.ContactPhone),
		LoginEmail:   merchant_auth_service.NormalizeEmail(req.LoginEmail),
	}
	switch {
	case m.Name == "":
		return nil, ErrNameRequired
	case utf8.RuneCountInString(m.Name) > maxNameRunes:
		return nil, ErrNameTooLong
	case m.LegalEntity == "":
		return nil, ErrLegalEntityRequired
	case utf8.RuneCountInString(m.LegalEntity) > maxLegalEntityRunes:
		return nil, ErrLegalEntityTooLong
	case !taxIDPattern.MatchString(m.TaxID):
		return nil, ErrInvalidTaxID
	case m.ContactName == "":
		return nil, ErrContactRequired
	case utf8.RuneCountInString(m.ContactName) > maxContactNameRunes:
		return nil, ErrContactTooLong
	case len(m.ContactPhone) > maxPhoneLength || !phonePattern.MatchString(m.ContactPhone):
		return nil, ErrInvalidPhone
	case !isPlainEmail(m.LoginEmail):
		return nil, ErrInvalidEmail
	}
	return m, nil
}

// isPlainEmail 只接受單純的 local@domain 位址（不含顯示名稱或角括號）。
func isPlainEmail(email string) bool {
	if email == "" || len(email) > maxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	return at > 0 && strings.Contains(email[at+1:], ".")
}

func isValidStatus(status string) bool {
	switch status {
	case entity.MerchantStatusPending, entity.MerchantStatusActive, entity.MerchantStatusSuspended:
		return true
	}
	return false
}

func toItem(m *entity.Merchant) backend_interface.MerchantItem {
	return backend_interface.MerchantItem{
		ID:                  m.ID,
		Name:                m.Name,
		LegalEntity:         m.LegalEntity,
		TaxID:               m.TaxID,
		ContactName:         m.ContactName,
		ContactPhone:        m.ContactPhone,
		LoginEmail:          m.LoginEmail,
		Status:              m.Status,
		StatusBeforeSuspend: m.StatusBeforeSuspend.String,
		MustChangePassword:  m.MustChangePassword,
		TOTPBound:           m.TOTPConfirmed,
		CreatedAt:           formatTime(m.CreatedAt),
		UpdatedAt:           formatTime(m.UpdatedAt),
	}
}

func newTemporaryPassword() (plain, hash string, err error) {
	plain, err = backend_auth_service.GenerateTemporaryPassword()
	if err != nil {
		return "", "", err
	}
	hash, err = backend_auth_service.HashPassword(plain)
	if err != nil {
		return "", "", err
	}
	return plain, hash, nil
}

func newAppUsername() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return appUsernamePrefix + hex.EncodeToString(buf), nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
