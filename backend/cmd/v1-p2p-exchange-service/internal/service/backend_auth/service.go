package backend_auth_service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
)

// TokenPlatform 後台 JWT 的 platform claim 值。
const TokenPlatform = "backend"

// JWT claim 名稱；授權中介層從 go-zero 放入 context 的 claims 讀取同名欄位。
const (
	ClaimUID          = "uid"
	ClaimUsername     = "username"
	ClaimPlatform     = "platform"
	ClaimTokenVersion = "tv"
)

// 登入紀錄的失敗原因。
const (
	loginReasonUnknownUser = "unknown_user"
	loginReasonBadPassword = "bad_password"
	loginReasonDisabled    = "disabled"
	loginReasonThrottled   = "throttled"
)

// 登入紀錄欄位長度上限（與 backend_login_logs 欄位定義一致）。
const (
	maxLogUsernameRunes  = 50
	maxLogIPRunes        = 64
	maxLogForwardedRunes = 255
	maxLogUserAgentRunes = 255
)

var (
	ErrInvalidCredentials = apierrors.New(http.StatusUnauthorized, "帳號或密碼錯誤")
	ErrAccountDisabled    = apierrors.New(http.StatusUnauthorized, "帳號已停用")
	ErrTooManyAttempts    = apierrors.New(http.StatusTooManyRequests, "登入失敗次數過多，請 15 分鐘後再試")
	ErrSessionInvalid     = apierrors.New(http.StatusUnauthorized, "登入已失效，請重新登入")
	ErrCurrentPassword    = apierrors.New(http.StatusBadRequest, "目前密碼錯誤")
	// ErrPasswordChangeRequired WebSocket 連線時帳號仍須改密碼。
	ErrPasswordChangeRequired = apierrors.New(http.StatusForbidden, "請先修改密碼")
)

type LoginInput struct {
	Username string
	Password string
	// IP 取自連線來源位址；ForwardedFor 為 X-Forwarded-For 原值，僅記錄供參考。
	IP           string
	ForwardedFor string
	UserAgent    string
}

type LoginOutput struct {
	Token              string
	ExpiresIn          int64
	MustChangePassword bool
}

// Session 後台 JWT 內與授權相關的欄位。
type Session struct {
	UID          int64
	TokenVersion int64
	Platform     string
}

type ChangePasswordInput struct {
	Session         Session
	CurrentPassword string
	NewPassword     string
}

type BackendAuthService interface {
	Login(ctx context.Context, in LoginInput) (*LoginOutput, error)
	// ChangePassword 驗證目前密碼後更新為新密碼，撤銷既有 token 並回傳新 token。
	ChangePassword(ctx context.Context, in ChangePasswordInput) (*LoginOutput, error)
	// ValidateSession 以 DB 現況驗證 token：帳號存在、啟用中、token_version 相符、platform 為 backend。
	// 驗證失敗回傳 ErrSessionInvalid；DB 錯誤回傳 ErrInternal。
	ValidateSession(ctx context.Context, s Session) (*entity.BackendUser, error)
	// AuthorizeWebSocket 驗證 WebSocket 連線帶的 token（簽章、效期、DB 現況），
	// 且帳號不可處於須改密碼狀態。
	AuthorizeWebSocket(ctx context.Context, token string) (Session, error)
	// RecheckWebSocket 連線期間定期重查；回傳錯誤時呼叫端應關閉連線。
	RecheckWebSocket(ctx context.Context, s Session) error
}

type backendAuthService struct {
	cfg             *config.Config
	backendUserRepo backenduserrepo.BackendUserRepository
	throttle        LoginThrottle
}

func New(cfg *config.Config, backendUserRepo backenduserrepo.BackendUserRepository, rdbClient *rdb.Client) BackendAuthService {
	return newService(cfg, backendUserRepo, NewLoginThrottle(rdbClient))
}

func newService(cfg *config.Config, backendUserRepo backenduserrepo.BackendUserRepository, throttle LoginThrottle) *backendAuthService {
	return &backendAuthService{cfg: cfg, backendUserRepo: backendUserRepo, throttle: throttle}
}

func (s *backendAuthService) Login(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	if s.throttle.Locked(ctx, in.Username, in.IP) {
		s.recordLogin(ctx, nil, in, loginReasonThrottled)
		return nil, ErrTooManyAttempts
	}

	user, err := s.backendUserRepo.FindByUsername(ctx, in.Username)
	if errors.Is(err, sqlx.ErrNotFound) {
		// 帳號不存在時仍執行一次 bcrypt，使回應時間與「密碼錯誤」相近，避免以時間差列舉帳號。
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(in.Password))
		s.throttle.RecordFailure(ctx, in.Username, in.IP)
		s.recordLogin(ctx, nil, in, loginReasonUnknownUser)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] find user failed: %v", err)
		return nil, apierrors.ErrInternal
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		s.throttle.RecordFailure(ctx, in.Username, in.IP)
		s.recordLogin(ctx, user, in, loginReasonBadPassword)
		return nil, ErrInvalidCredentials
	}

	if !user.IsActive() {
		s.recordLogin(ctx, user, in, loginReasonDisabled)
		return nil, ErrAccountDisabled
	}

	out, err := s.issueToken(user, user.TokenVersion)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] sign token failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	s.throttle.Reset(ctx, in.Username, in.IP)
	s.recordLogin(ctx, user, in, "")
	return out, nil
}

func (s *backendAuthService) ChangePassword(ctx context.Context, in ChangePasswordInput) (*LoginOutput, error) {
	user, err := s.ValidateSession(ctx, in.Session)
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.CurrentPassword)); err != nil {
		return nil, ErrCurrentPassword
	}
	if err := ValidateNewPassword(in.NewPassword, user.PasswordHash); err != nil {
		return nil, err
	}
	hash, err := HashPassword(in.NewPassword)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] hash password failed: %v", err)
		return nil, apierrors.ErrInternal
	}

	newVersion, err := s.backendUserRepo.UpdatePassword(ctx, user.ID, user.TokenVersion, hash, false)
	if errors.Is(err, backenduserrepo.ErrVersionConflict) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] update password failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-admin] operator=%d action=change_password target=%d", user.ID, user.ID)

	user.MustChangePassword = false
	out, err := s.issueToken(user, newVersion)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] sign token failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	return out, nil
}

func (s *backendAuthService) ValidateSession(ctx context.Context, session Session) (*entity.BackendUser, error) {
	if session.UID <= 0 || session.Platform != TokenPlatform {
		return nil, ErrSessionInvalid
	}
	user, err := s.backendUserRepo.FindByID(ctx, session.UID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-auth] find user %d failed: %v", session.UID, err)
		return nil, apierrors.ErrInternal
	}
	if !user.IsActive() || user.TokenVersion != session.TokenVersion {
		return nil, ErrSessionInvalid
	}
	return user, nil
}

func (s *backendAuthService) AuthorizeWebSocket(ctx context.Context, token string) (Session, error) {
	session, err := s.parseToken(token)
	if err != nil {
		return Session{}, ErrSessionInvalid
	}
	if err := s.RecheckWebSocket(ctx, session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *backendAuthService) RecheckWebSocket(ctx context.Context, session Session) error {
	user, err := s.ValidateSession(ctx, session)
	if err != nil {
		return err
	}
	if user.MustChangePassword {
		return ErrPasswordChangeRequired
	}
	return nil
}

// parseToken 驗證後台 JWT 簽章（僅接受 HS256）與效期，取出授權相關欄位。
func (s *backendAuthService) parseToken(tokenStr string) (Session, error) {
	if tokenStr == "" {
		return Session{}, errors.New("empty token")
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithJSONNumber())
	token, err := parser.Parse(tokenStr, func(*jwt.Token) (interface{}, error) {
		return []byte(s.cfg.Backend.AccessSecret), nil
	})
	if err != nil || !token.Valid {
		return Session{}, errors.New("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return Session{}, errors.New("invalid claims")
	}
	if _, hasExp := claims["exp"]; !hasExp {
		return Session{}, errors.New("missing exp")
	}
	return SessionFromClaims(func(key string) any { return claims[key] })
}

// SessionFromClaims 由 claim 取值函式組出 Session；uid 與 tv 必須存在且為整數。
// HTTP 授權中介層（go-zero 放入 context 的 claims）與 WebSocket 共用此函式。
func SessionFromClaims(claim func(key string) any) (Session, error) {
	uid, ok := int64Claim(claim(ClaimUID))
	if !ok {
		return Session{}, errors.New("missing uid")
	}
	version, ok := int64Claim(claim(ClaimTokenVersion))
	if !ok {
		return Session{}, errors.New("missing token version")
	}
	platform, _ := claim(ClaimPlatform).(string)
	return Session{UID: uid, TokenVersion: version, Platform: platform}, nil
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

func (s *backendAuthService) issueToken(user *entity.BackendUser, tokenVersion int64) (*LoginOutput, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		ClaimUID:          user.ID,
		ClaimUsername:     user.Username,
		ClaimPlatform:     TokenPlatform,
		ClaimTokenVersion: tokenVersion,
		"iat":             now.Unix(),
		"exp":             now.Unix() + s.cfg.Backend.AccessExpire,
	}
	tokenStr, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.cfg.Backend.AccessSecret))
	if err != nil {
		return nil, err
	}
	return &LoginOutput{
		Token:              tokenStr,
		ExpiresIn:          s.cfg.Backend.AccessExpire,
		MustChangePassword: user.MustChangePassword,
	}, nil
}

// recordLogin 寫入登入紀錄；reason 為空代表成功。寫入失敗只記錄錯誤，不影響登入結果。
func (s *backendAuthService) recordLogin(ctx context.Context, user *entity.BackendUser, in LoginInput, reason string) {
	log := &entity.BackendLoginLog{
		Username:     truncateRunes(in.Username, maxLogUsernameRunes),
		Success:      reason == "",
		Reason:       reason,
		IP:           truncateRunes(in.IP, maxLogIPRunes),
		ForwardedFor: truncateRunes(in.ForwardedFor, maxLogForwardedRunes),
		UserAgent:    truncateRunes(in.UserAgent, maxLogUserAgentRunes),
	}
	if user != nil {
		log.BackendUserID = sql.NullInt64{Int64: user.ID, Valid: true}
	}
	if err := s.backendUserRepo.InsertLoginLog(ctx, log); err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] write login log failed: %v", err)
	}
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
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
