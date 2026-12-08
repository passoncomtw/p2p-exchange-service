// Package merchant_auth_service 商家登入、首次登入改密碼、二次驗證綁定與 token 驗證。
//
// 商家 token 以獨立密鑰（Merchant.AccessSecret）簽發，platform 為 merchant，帶商家 ID（mid）與 token_version（tv），
// 不帶 uid；每次請求由授權中介層以 DB 現況驗證。商家設定停用時一律回 503，不以任何密鑰簽發或驗證 token。
// 密碼、二次驗證秘密與驗證碼不寫入任何 log。
package merchant_auth_service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	apierrors "p2p-exchange/internal/errors"
)

// TokenPlatform 商家 JWT 的 platform claim 值。
const TokenPlatform = "merchant"

// 商家 JWT 的 claim 名稱。刻意不使用 uid，避免與 App token 的身分欄位混用。
const (
	ClaimMerchantID   = "mid"
	ClaimPlatform     = "platform"
	ClaimTokenVersion = "tv"
)

const (
	// MaxFailedAttempts 登入（密碼或驗證碼）與二次驗證確認連續失敗達此次數即鎖定。
	MaxFailedAttempts = 5
	// LockDuration 鎖定時間。
	LockDuration = 15 * time.Minute
)

var (
	ErrMerchantUnavailable = apierrors.New(http.StatusServiceUnavailable, "商家功能暫不開放")
	ErrInvalidCredentials  = apierrors.New(http.StatusUnauthorized, "Email、密碼或驗證碼錯誤")
	ErrTOTPRequired        = apierrors.New(http.StatusUnauthorized, "請輸入二次驗證碼")
	ErrAccountSuspended    = apierrors.New(http.StatusUnauthorized, "帳號已停權")
	ErrTooManyAttempts     = apierrors.New(http.StatusTooManyRequests, "失敗次數過多，請 15 分鐘後再試")
	ErrSessionInvalid      = apierrors.New(http.StatusUnauthorized, "登入已失效，請重新登入")
	ErrCurrentPassword     = apierrors.New(http.StatusBadRequest, "目前密碼錯誤")
	ErrPasswordChangeFirst = apierrors.New(http.StatusConflict, "請先修改密碼")
	ErrTOTPAlreadyBound    = apierrors.New(http.StatusConflict, "已完成二次驗證綁定")
	ErrTOTPNotSetUp        = apierrors.New(http.StatusConflict, "請先產生二次驗證金鑰")
	ErrInvalidTOTPCode     = apierrors.New(http.StatusBadRequest, "驗證碼錯誤")
	// ErrActionCodeRequired 敏感操作（如提領）未帶二次驗證碼。刻意用 400 而非 401，避免前端誤判為登入失效。
	ErrActionCodeRequired = apierrors.New(http.StatusBadRequest, "請輸入二次驗證碼")
)

// Session 商家 JWT 內與授權相關的欄位。
type Session struct {
	MerchantID   int64
	TokenVersion int64
	Platform     string
}

type LoginInput struct {
	Email    string
	Password string
	// Code 二次驗證碼；已綁定二次驗證的帳號必填。
	Code string
}

// TokenOutput 簽發的 token 與帳號目前的設定進度。
type TokenOutput struct {
	Token              string
	ExpiresIn          int64
	Status             string
	MustChangePassword bool
	TOTPBound          bool
}

type ChangePasswordInput struct {
	Session         Session
	CurrentPassword string
	NewPassword     string
}

// TOTPSetup 新產生的二次驗證秘密；只在產生的回應出現一次，伺服器只保存加密後的值。
type TOTPSetup struct {
	Secret     string
	OtpauthURI string
}

type MerchantAuthService interface {
	// Enabled 商家設定是否有效。
	Enabled() bool
	// Login 以 Email 與密碼登入；已綁定二次驗證者另需驗證碼。待啟用帳號取得的 token 只能完成首次設定。
	Login(ctx context.Context, in LoginInput) (*TokenOutput, error)
	// ParseToken 驗證商家 JWT 簽章（僅 HS256）與效期並取出授權欄位。
	ParseToken(token string) (Session, error)
	// ValidateSession 以 DB 現況驗證 token：platform 為 merchant、商家存在、未停權、token_version 相符。
	ValidateSession(ctx context.Context, s Session) (*entity.Merchant, error)
	// ChangePassword 驗證目前密碼後更新密碼；已綁定二次驗證的待啟用帳號轉為正常。撤銷既有 token 並回傳新 token。
	ChangePassword(ctx context.Context, in ChangePasswordInput) (*TokenOutput, error)
	// SetupTOTP 產生（或重新產生尚未確認的）二次驗證秘密；須先改密碼。
	SetupTOTP(ctx context.Context, s Session) (*TOTPSetup, error)
	// ConfirmTOTP 以驗證碼確認綁定；成功後帳號轉為正常、撤銷既有 token 並回傳新 token。
	ConfirmTOTP(ctx context.Context, s Session, code string) (*TokenOutput, error)
	// VerifyActionCode 敏感操作前以獨立交易再驗一次二次驗證碼：鎖定商家列、須為正常狀態，
	// 沿用防重放（totp_last_step）與登入共用的失敗計數與鎖定。
	// 缺碼回 ErrActionCodeRequired（400）、錯碼或重複使用回 ErrInvalidTOTPCode（400）、鎖定中回 ErrTooManyAttempts（429）。
	VerifyActionCode(ctx context.Context, s Session, code string) error
}

type merchantAuthService struct {
	settings config.MerchantSettings
	repo     merchantrepo.MerchantRepository
	now      func() time.Time
}

func New(settings config.MerchantSettings, repo merchantrepo.MerchantRepository) MerchantAuthService {
	return &merchantAuthService{settings: settings, repo: repo, now: time.Now}
}

// NewWithClock 供測試注入時間。
func NewWithClock(settings config.MerchantSettings, repo merchantrepo.MerchantRepository, now func() time.Time) MerchantAuthService {
	return &merchantAuthService{settings: settings, repo: repo, now: now}
}

// NormalizeEmail 登入 Email 一律去除前後空白並轉小寫後比對與儲存。
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *merchantAuthService) Enabled() bool {
	return s.settings.Enabled
}

func (s *merchantAuthService) Login(ctx context.Context, in LoginInput) (*TokenOutput, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	email := NormalizeEmail(in.Email)

	var out *TokenOutput
	var authErr error
	err := s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		m, err := s.repo.FindByEmailForUpdateInTx(ctx, session, email)
		if errors.Is(err, sqlx.ErrNotFound) {
			// 帳號不存在時仍執行一次 bcrypt，使回應時間與「密碼錯誤」相近，避免以時間差列舉帳號。
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(in.Password))
			authErr = ErrInvalidCredentials
			return nil
		}
		if err != nil {
			return err
		}
		now := s.now()
		if m.LockedAt(now) {
			authErr = ErrTooManyAttempts
			return nil
		}
		if bcrypt.CompareHashAndPassword([]byte(m.PasswordHash), []byte(in.Password)) != nil {
			authErr = ErrInvalidCredentials
			return s.recordFailureInTx(ctx, session, m, now)
		}
		if m.Status == entity.MerchantStatusSuspended {
			authErr = ErrAccountSuspended
			return nil
		}
		if m.TOTPConfirmed {
			if strings.TrimSpace(in.Code) == "" {
				authErr = ErrTOTPRequired
				return nil
			}
			step, ok, err := s.checkCode(m, in.Code, now)
			if err != nil {
				return err
			}
			if !ok {
				authErr = ErrInvalidCredentials
				return s.recordFailureInTx(ctx, session, m, now)
			}
			m.TOTPLastStep = sql.NullInt64{Int64: step, Valid: true}
		}
		clearFailures(m)
		if err := s.repo.UpdateStateInTx(ctx, session, m); err != nil {
			return err
		}
		out, err = s.issueToken(m)
		return err
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-login] login failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	if authErr != nil {
		return nil, authErr
	}
	return out, nil
}

func (s *merchantAuthService) ParseToken(tokenStr string) (Session, error) {
	if !s.settings.Enabled {
		return Session{}, ErrMerchantUnavailable
	}
	if tokenStr == "" {
		return Session{}, ErrSessionInvalid
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithJSONNumber())
	token, err := parser.Parse(tokenStr, func(*jwt.Token) (interface{}, error) {
		return []byte(s.settings.AccessSecret), nil
	})
	if err != nil || !token.Valid {
		return Session{}, ErrSessionInvalid
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return Session{}, ErrSessionInvalid
	}
	if _, hasExp := claims["exp"]; !hasExp {
		return Session{}, ErrSessionInvalid
	}
	mid, ok := int64Claim(claims[ClaimMerchantID])
	if !ok {
		return Session{}, ErrSessionInvalid
	}
	version, ok := int64Claim(claims[ClaimTokenVersion])
	if !ok {
		return Session{}, ErrSessionInvalid
	}
	platform, _ := claims[ClaimPlatform].(string)
	return Session{MerchantID: mid, TokenVersion: version, Platform: platform}, nil
}

func (s *merchantAuthService) ValidateSession(ctx context.Context, session Session) (*entity.Merchant, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	if session.MerchantID <= 0 || session.Platform != TokenPlatform {
		return nil, ErrSessionInvalid
	}
	m, err := s.repo.FindByID(ctx, session.MerchantID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-auth] find merchant %d failed: %v", session.MerchantID, err)
		return nil, apierrors.ErrInternal
	}
	if err := checkSession(m, session); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *merchantAuthService) ChangePassword(ctx context.Context, in ChangePasswordInput) (*TokenOutput, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	var out *TokenOutput
	err := s.withLockedSession(ctx, in.Session, func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
		if bcrypt.CompareHashAndPassword([]byte(m.PasswordHash), []byte(in.CurrentPassword)) != nil {
			return ErrCurrentPassword
		}
		if err := backend_auth_service.ValidateNewPassword(in.NewPassword, m.PasswordHash); err != nil {
			return err
		}
		hash, err := backend_auth_service.HashPassword(in.NewPassword)
		if err != nil {
			return err
		}
		m.PasswordHash = hash
		m.MustChangePassword = false
		if m.Status == entity.MerchantStatusPending && m.SetupComplete() {
			m.Status = entity.MerchantStatusActive
		}
		m.TokenVersion++
		if err := s.repo.UpdateStateInTx(ctx, session, m); err != nil {
			return err
		}
		out, err = s.issueToken(m)
		return err
	})
	if err != nil {
		return nil, s.publicError(ctx, "change password", err)
	}
	logx.WithContext(ctx).Infof("[merchant-auth] merchant=%d action=change_password status=%s", in.Session.MerchantID, out.Status)
	return out, nil
}

func (s *merchantAuthService) SetupTOTP(ctx context.Context, sess Session) (*TOTPSetup, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	var setup *TOTPSetup
	err := s.withLockedSession(ctx, sess, func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
		if m.MustChangePassword {
			return ErrPasswordChangeFirst
		}
		if m.TOTPConfirmed {
			return ErrTOTPAlreadyBound
		}
		secret, err := newTOTPSecret()
		if err != nil {
			return err
		}
		sealed, err := encryptTOTPSecret(s.settings.TOTPKey, secret, m.ID)
		if err != nil {
			return err
		}
		m.TOTPSecretEnc = sealed
		m.TOTPLastStep = sql.NullInt64{}
		if err := s.repo.UpdateStateInTx(ctx, session, m); err != nil {
			return err
		}
		setup = &TOTPSetup{Secret: base32NoPadding.EncodeToString(secret), OtpauthURI: otpauthURI(secret, m.LoginEmail)}
		return nil
	})
	if err != nil {
		return nil, s.publicError(ctx, "setup totp", err)
	}
	return setup, nil
}

func (s *merchantAuthService) ConfirmTOTP(ctx context.Context, sess Session, code string) (*TokenOutput, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	var out *TokenOutput
	var codeErr error
	err := s.withLockedSession(ctx, sess, func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
		if m.TOTPConfirmed {
			return ErrTOTPAlreadyBound
		}
		if m.MustChangePassword {
			return ErrPasswordChangeFirst
		}
		if len(m.TOTPSecretEnc) == 0 {
			return ErrTOTPNotSetUp
		}
		now := s.now()
		if m.LockedAt(now) {
			return ErrTooManyAttempts
		}
		step, ok, err := s.checkCode(m, code, now)
		if err != nil {
			return err
		}
		if !ok {
			// 失敗計數須寫入，因此回傳 nil 讓交易提交，錯誤另外帶出。
			codeErr = ErrInvalidTOTPCode
			return s.recordFailureInTx(ctx, session, m, now)
		}
		m.TOTPConfirmed = true
		m.TOTPLastStep = sql.NullInt64{Int64: step, Valid: true}
		clearFailures(m)
		if m.Status == entity.MerchantStatusPending && m.SetupComplete() {
			m.Status = entity.MerchantStatusActive
		}
		m.TokenVersion++
		if err := s.repo.UpdateStateInTx(ctx, session, m); err != nil {
			return err
		}
		out, err = s.issueToken(m)
		return err
	})
	if err != nil {
		return nil, s.publicError(ctx, "confirm totp", err)
	}
	if codeErr != nil {
		return nil, codeErr
	}
	logx.WithContext(ctx).Infof("[merchant-auth] merchant=%d action=confirm_totp status=%s", sess.MerchantID, out.Status)
	return out, nil
}

func (s *merchantAuthService) VerifyActionCode(ctx context.Context, sess Session, code string) error {
	if !s.settings.Enabled {
		return ErrMerchantUnavailable
	}
	if strings.TrimSpace(code) == "" {
		return ErrActionCodeRequired
	}
	var codeErr error
	err := s.withLockedSession(ctx, sess, func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
		if m.Status != entity.MerchantStatusActive || !m.TOTPConfirmed {
			return ErrSessionInvalid
		}
		now := s.now()
		if m.LockedAt(now) {
			return ErrTooManyAttempts
		}
		step, ok, err := s.checkCode(m, code, now)
		if err != nil {
			return err
		}
		if !ok {
			// 失敗計數須寫入，因此回傳 nil 讓交易提交，錯誤另外帶出。
			codeErr = ErrInvalidTOTPCode
			return s.recordFailureInTx(ctx, session, m, now)
		}
		m.TOTPLastStep = sql.NullInt64{Int64: step, Valid: true}
		clearFailures(m)
		return s.repo.UpdateStateInTx(ctx, session, m)
	})
	if err != nil {
		return s.publicError(ctx, "verify action code", err)
	}
	return codeErr
}

// withLockedSession 在交易內鎖定 token 所屬的商家列，以鎖定後的現況重新驗證 token 再執行 fn。
func (s *merchantAuthService) withLockedSession(ctx context.Context, sess Session, fn func(ctx context.Context, session sqlx.Session, m *entity.Merchant) error) error {
	if sess.MerchantID <= 0 || sess.Platform != TokenPlatform {
		return ErrSessionInvalid
	}
	return s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		m, err := s.repo.FindByIDForUpdateInTx(ctx, session, sess.MerchantID)
		if errors.Is(err, sqlx.ErrNotFound) {
			return ErrSessionInvalid
		}
		if err != nil {
			return err
		}
		if err := checkSession(m, sess); err != nil {
			return err
		}
		return fn(ctx, session, m)
	})
}

// checkSession 停權或 token_version 不符即視為失效。
func checkSession(m *entity.Merchant, sess Session) error {
	if m.Status == entity.MerchantStatusSuspended || m.TokenVersion != sess.TokenVersion {
		return ErrSessionInvalid
	}
	return nil
}

// checkCode 解密二次驗證秘密並驗證 code；解密失敗屬內部錯誤（金鑰或資料異常）。
func (s *merchantAuthService) checkCode(m *entity.Merchant, code string, now time.Time) (int64, bool, error) {
	secret, err := decryptTOTPSecret(s.settings.TOTPKey, m.TOTPSecretEnc, m.ID)
	if err != nil {
		return 0, false, err
	}
	lastStep := int64(-1)
	if m.TOTPLastStep.Valid {
		lastStep = m.TOTPLastStep.Int64
	}
	step, ok := verifyTOTP(secret, strings.TrimSpace(code), now, lastStep)
	return step, ok, nil
}

// recordFailureInTx 失敗計數加一；達上限時鎖定 LockDuration 並將計數歸零（解鎖後重新計算）。
func (s *merchantAuthService) recordFailureInTx(ctx context.Context, session sqlx.Session, m *entity.Merchant, now time.Time) error {
	m.FailedAttempts++
	if m.FailedAttempts >= MaxFailedAttempts {
		m.FailedAttempts = 0
		m.LockedUntil = sql.NullTime{Time: now.Add(LockDuration), Valid: true}
	}
	return s.repo.UpdateStateInTx(ctx, session, m)
}

func clearFailures(m *entity.Merchant) {
	m.FailedAttempts = 0
	m.LockedUntil = sql.NullTime{}
}

// publicError 業務錯誤原樣回傳；其餘記錄後回傳不含細節的 500。
func (s *merchantAuthService) publicError(ctx context.Context, action string, err error) error {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return err
	}
	logx.WithContext(ctx).Errorf("[merchant-auth] %s failed: %v", action, err)
	return apierrors.ErrInternal
}

func (s *merchantAuthService) issueToken(m *entity.Merchant) (*TokenOutput, error) {
	if !s.settings.Enabled || s.settings.AccessSecret == "" {
		return nil, ErrMerchantUnavailable
	}
	now := s.now()
	claims := jwt.MapClaims{
		ClaimMerchantID:   m.ID,
		ClaimPlatform:     TokenPlatform,
		ClaimTokenVersion: m.TokenVersion,
		"iat":             now.Unix(),
		"exp":             now.Unix() + s.settings.AccessExpire,
	}
	tokenStr, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.settings.AccessSecret))
	if err != nil {
		return nil, err
	}
	return &TokenOutput{
		Token:              tokenStr,
		ExpiresIn:          s.settings.AccessExpire,
		Status:             m.Status,
		MustChangePassword: m.MustChangePassword,
		TOTPBound:          m.TOTPConfirmed,
	}, nil
}

func int64Claim(v any) (int64, bool) {
	switch val := v.(type) {
	case json.Number:
		n, err := val.Int64()
		return n, err == nil
	case float64:
		n := int64(val)
		return n, float64(n) == val
	case int64:
		return val, true
	default:
		return 0, false
	}
}

var (
	dummyHashOnce sync.Once
	dummyHash     []byte
)

// dummyPasswordHash 供「帳號不存在」時比對用的雜湊，cost 與實際密碼相同。
func dummyPasswordHash() []byte {
	dummyHashOnce.Do(func() {
		secret := make([]byte, 32)
		_, _ = rand.Read(secret)
		dummyHash, _ = bcrypt.GenerateFromPassword(secret, bcrypt.DefaultCost)
	})
	return dummyHash
}
