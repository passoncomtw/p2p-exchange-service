package auth_service

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"
)

const (
	// passwordMinLen 註冊密碼的最短字元數。
	passwordMinLen = 8
	// passwordMaxBytes bcrypt 只使用前 72 bytes，超過即拒絕，避免使用者以為長密碼全部有效。
	passwordMaxBytes = 72
	// defaultWalletCurrency 註冊時預先建立的錢包幣別。
	defaultWalletCurrency = "USDT"
)

// App 註冊與登入的錯誤；訊息會直接顯示給 App 使用者。
var (
	ErrInvalidPhone    = apierrors.New(http.StatusBadRequest, "請輸入有效的台灣手機號碼")
	ErrPasswordPolicy  = apierrors.New(http.StatusBadRequest, "密碼至少 8 碼，需含英文字母與數字")
	ErrPasswordTooLong = apierrors.New(http.StatusBadRequest, "密碼不可超過 72 bytes")
	ErrTermsNotAgreed  = apierrors.New(http.StatusBadRequest, "請先同意服務條款與隱私權政策")
	ErrPhoneRegistered = apierrors.New(http.StatusConflict, "此手機號碼已註冊")
	ErrTooManyAttempts = apierrors.New(http.StatusTooManyRequests, "登入失敗次數過多，請 15 分鐘後再試")
	// ErrInvalidCredentials 帳號不存在、密碼錯誤、商家帳號皆回相同訊息，避免列舉。
	ErrInvalidCredentials = apierrors.New(http.StatusUnauthorized, "帳號或密碼錯誤")
)

type LoginInput struct {
	// Username 使用者輸入的登入識別碼：符合手機格式時只比對 phone，否則只比對 username。
	Username string
	Password string
	// IP 取自連線來源位址，供登入失敗節流使用。
	IP string
}

type RegisterInput struct {
	Phone       string
	Password    string
	AgreedTerms bool
}

type LoginOutput struct {
	AccessToken string
	ExpireIn    int64
	UserID      int64
	Username    string
}

type AuthService interface {
	// Login 以手機號碼或既有帳號名登入。失敗回 401（ErrInvalidCredentials）、
	// 連續失敗達上限回 429（ErrTooManyAttempts）、DB 錯誤回 500。
	Login(ctx context.Context, in LoginInput) (*LoginOutput, error)
	// Register 以手機號碼建立 App 使用者與 USDT 錢包（同一交易），並比照登入成功回傳 access token。
	// 格式或密碼不符、未同意條款回 400；號碼已註冊回 409；其餘一律回傳不含內部細節的 500。
	Register(ctx context.Context, in RegisterInput) (*LoginOutput, error)
}

type authService struct {
	cfg          *config.Config
	userRepo     userrepo.UserRepository
	walletRepo   walletrepo.WalletRepository
	merchantRepo merchantrepo.MerchantRepository
	throttle     LoginThrottle
}

func New(cfg *config.Config, userRepo userrepo.UserRepository, walletRepo walletrepo.WalletRepository, merchantRepo merchantrepo.MerchantRepository, rdbClient *rdb.Client) AuthService {
	return newService(cfg, userRepo, walletRepo, merchantRepo, NewLoginThrottle(rdbClient))
}

func newService(cfg *config.Config, userRepo userrepo.UserRepository, walletRepo walletrepo.WalletRepository, merchantRepo merchantrepo.MerchantRepository, throttle LoginThrottle) *authService {
	return &authService{cfg: cfg, userRepo: userRepo, walletRepo: walletRepo, merchantRepo: merchantRepo, throttle: throttle}
}

func (s *authService) Login(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	identifier, byPhone := loginIdentifier(in.Username)
	if s.throttle.Locked(ctx, identifier, in.IP) {
		return nil, ErrTooManyAttempts
	}

	user, err := s.findLoginUser(ctx, identifier, byPhone)
	if errors.Is(err, sqlx.ErrNotFound) {
		// 帳號不存在時仍執行一次 bcrypt，使回應時間與「密碼錯誤」相近，避免以時間差列舉帳號。
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(in.Password))
		s.throttle.RecordFailure(ctx, identifier, in.IP)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-login] find user %s failed: %v", maskIdentifier(identifier), err)
		return nil, apierrors.ErrInternal
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		s.throttle.RecordFailure(ctx, identifier, in.IP)
		return nil, ErrInvalidCredentials
	}

	// 商家專屬的 app_users 列不可取得 App token（其密碼雜湊本身已不可用，此處再明確排除）；
	// 查詢失敗時一律拒絕登入。
	isMerchant, err := s.merchantRepo.IsMerchantAppUser(ctx, user.ID)
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-login] check merchant account for user %d failed: %v", user.ID, err)
		return nil, ErrInvalidCredentials
	}
	if isMerchant {
		s.throttle.RecordFailure(ctx, identifier, in.IP)
		return nil, ErrInvalidCredentials
	}

	tokenStr, err := s.issueAppToken(user.ID, user.Username)
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-login] issue token for user %d failed: %v", user.ID, err)
		return nil, apierrors.ErrInternal
	}
	s.throttle.Reset(ctx, identifier, in.IP)

	return &LoginOutput{
		AccessToken: tokenStr,
		ExpireIn:    s.cfg.App.AccessExpire,
		UserID:      user.ID,
		Username:    user.Username,
	}, nil
}

// loginIdentifier 輸入符合手機格式時回傳正規化號碼（只查 phone），否則回傳原始輸入（只查 username），兩者不互相 fallback。
func loginIdentifier(input string) (identifier string, byPhone bool) {
	if phone, ok := NormalizePhone(input); ok {
		return phone, true
	}
	return input, false
}

func (s *authService) findLoginUser(ctx context.Context, identifier string, byPhone bool) (*entity.AppUser, error) {
	if byPhone {
		return s.userRepo.FindByPhone(ctx, identifier)
	}
	return s.userRepo.FindByUsername(ctx, identifier)
}

func (s *authService) Register(ctx context.Context, in RegisterInput) (*LoginOutput, error) {
	phone, ok := NormalizePhone(in.Phone)
	if !ok {
		return nil, ErrInvalidPhone
	}
	if err := validateRegisterPassword(in.Password); err != nil {
		return nil, err
	}
	if !in.AgreedTerms {
		return nil, ErrTermsNotAgreed
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-register] hash password for %s failed: %v", maskIdentifier(phone), err)
		return nil, apierrors.ErrInternal
	}

	// 使用者與 USDT 錢包同一交易建立：任一失敗即整個註冊不成立。
	// 號碼唯一性由 app_users 的唯一約束保證，並發註冊同一號碼只有一筆成功。
	var user *entity.AppUser
	err = s.userRepo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		created, err := s.userRepo.CreateWithPhoneInTx(ctx, session, phone, string(hash), time.Now().UTC())
		if err != nil {
			return err
		}
		if err := s.walletRepo.CreateEmptyInTx(ctx, session, created.ID, defaultWalletCurrency); err != nil {
			return err
		}
		user = created
		return nil
	})
	if errors.Is(err, userrepo.ErrPhoneTaken) {
		return nil, ErrPhoneRegistered
	}
	if err != nil {
		// 只記錄遮罩後的號碼與錯誤，絕不記錄密碼或雜湊值。
		logx.WithContext(ctx).Errorf("[app-register] create user %s failed: %v", maskIdentifier(phone), err)
		return nil, apierrors.ErrInternal
	}

	tokenStr, err := s.issueAppToken(user.ID, user.Username)
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-register] issue token for user %d failed: %v", user.ID, err)
		return nil, apierrors.ErrInternal
	}

	return &LoginOutput{
		AccessToken: tokenStr,
		ExpireIn:    s.cfg.App.AccessExpire,
		UserID:      user.ID,
		Username:    user.Username,
	}, nil
}

// validateRegisterPassword 註冊密碼規則：至少 8 字元、至少一個英文字母與一個數字、不超過 72 bytes。
// 只用於註冊，不影響既有帳號以舊密碼登入。
func validateRegisterPassword(password string) error {
	if len(password) > passwordMaxBytes {
		return ErrPasswordTooLong
	}
	if utf8.RuneCountInString(password) < passwordMinLen {
		return ErrPasswordPolicy
	}
	var hasLetter, hasDigit bool
	for _, r := range password {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return ErrPasswordPolicy
	}
	return nil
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

// issueAppToken 簽發 App 端 JWT（HS256，密鑰為 App.AccessSecret）。
// Login 與 Register 共用同一份 claims 與過期時間計算，避免兩條路徑的 token 內容分岔。
func (s *authService) issueAppToken(userID int64, username string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"uid":      userID,
		"username": username,
		"platform": "app",
		"iat":      now.Unix(),
		"exp":      now.Unix() + s.cfg.App.AccessExpire,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.App.AccessSecret))
}
