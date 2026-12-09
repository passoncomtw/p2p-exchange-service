package auth_service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest/handler"
	"golang.org/x/crypto/bcrypt"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
)

const (
	testSecret   = "test-app-access-secret-do-not-reuse"
	testExpire   = int64(3600)
	testPhone    = "0912345678"
	testPassword = "abc12345"
)

// fakeSession 代表 Transact 傳入的交易；只用來比對同一交易，不實作任何方法。
type fakeSession struct{ sqlx.Session }

// stubUserRepo 只實作註冊與登入會用到的方法；其餘方法沿用內嵌的 nil 介面，
// 走到未預期的路徑會直接 panic，不會靜默通過。
type stubUserRepo struct {
	userrepo.UserRepository

	byUsername map[string]*entity.AppUser
	byPhone    map[string]*entity.AppUser
	findErr    error

	createErr      error
	createCalls    int
	createSession  sqlx.Session
	gotPhone       string
	gotPassHash    string
	gotTermsAt     time.Time
	nextID         int64
	phoneLookups   []string
	usernameLookup []string
	txErr          error
}

func (r *stubUserRepo) FindByUsername(_ context.Context, username string) (*entity.AppUser, error) {
	r.usernameLookup = append(r.usernameLookup, username)
	if r.findErr != nil {
		return nil, r.findErr
	}
	if u, ok := r.byUsername[username]; ok {
		return u, nil
	}
	return nil, sqlx.ErrNotFound
}

func (r *stubUserRepo) FindByPhone(_ context.Context, phone string) (*entity.AppUser, error) {
	r.phoneLookups = append(r.phoneLookups, phone)
	if r.findErr != nil {
		return nil, r.findErr
	}
	if u, ok := r.byPhone[phone]; ok {
		return u, nil
	}
	return nil, sqlx.ErrNotFound
}

func (r *stubUserRepo) Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error {
	if err := fn(ctx, &fakeSession{}); err != nil {
		return err
	}
	return r.txErr
}

func (r *stubUserRepo) CreateWithPhoneInTx(_ context.Context, session sqlx.Session, phone, passwordHash string, termsAgreedAt time.Time) (*entity.AppUser, error) {
	r.createCalls++
	r.createSession = session
	r.gotPhone = phone
	r.gotPassHash = passwordHash
	r.gotTermsAt = termsAgreedAt
	if r.createErr != nil {
		return nil, r.createErr
	}
	id := r.nextID
	if id == 0 {
		id = 1001
	}
	return &entity.AppUser{ID: id, Username: phone, Phone: &phone, PasswordHash: passwordHash, TermsAgreedAt: &termsAgreedAt}, nil
}

type stubWalletRepo struct {
	walletrepo.WalletRepository

	calls       int
	gotSession  sqlx.Session
	gotUserID   int64
	gotCurrency string
	err         error
}

func (w *stubWalletRepo) CreateEmptyInTx(_ context.Context, session sqlx.Session, userID int64, currency string) error {
	w.calls++
	w.gotSession = session
	w.gotUserID = userID
	w.gotCurrency = currency
	return w.err
}

// stubMerchantRepo 只實作 App 登入會用到的 IsMerchantAppUser。
type stubMerchantRepo struct {
	merchantrepo.MerchantRepository

	merchantUserIDs map[int64]bool
	err             error
}

func (m *stubMerchantRepo) IsMerchantAppUser(_ context.Context, appUserID int64) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.merchantUserIDs[appUserID], nil
}

// memoryThrottle 與 Redis 版相同規則（同一識別碼 + IP 失敗 5 次即鎖定）的記憶體實作。
type memoryThrottle struct {
	failures map[string]int
}

func newMemoryThrottle() *memoryThrottle { return &memoryThrottle{failures: map[string]int{}} }

func (m *memoryThrottle) Locked(_ context.Context, identifier, ip string) bool {
	return m.failures[identifier+"\x00"+ip] >= loginMaxFailures
}

func (m *memoryThrottle) RecordFailure(_ context.Context, identifier, ip string) {
	m.failures[identifier+"\x00"+ip]++
}

func (m *memoryThrottle) Reset(_ context.Context, identifier, ip string) {
	delete(m.failures, identifier+"\x00"+ip)
}

func newTestConfig() *config.Config {
	cfg := &config.Config{}
	cfg.App.AccessSecret = testSecret
	cfg.App.AccessExpire = testExpire
	return cfg
}

func newTestService(users *stubUserRepo, wallets *stubWalletRepo) AuthService {
	return newService(newTestConfig(), users, wallets, &stubMerchantRepo{}, newMemoryThrottle())
}

func validRegister() RegisterInput {
	return RegisterInput{Phone: testPhone, Password: testPassword, AgreedTerms: true}
}

func mustHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

func assertAppErrCode(t *testing.T, err error, want int) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apierrors.AppError, got %T (%v)", err, err)
	}
	if appErr.Code != want {
		t.Fatalf("expected code %d, got %d (%s)", want, appErr.Code, appErr.Message)
	}
}

func TestNormalizePhone(t *testing.T) {
	valid := []string{
		"0912345678", "0912 345 678", "0912-345-678", " 0912345678 ", "0912\t345678",
		"+886912345678", "+886 912 345 678", "+886-912-345-678", "886912345678", "912345678",
	}
	for _, in := range valid {
		got, ok := NormalizePhone(in)
		if !ok || got != testPhone {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q, true", in, got, ok, testPhone)
		}
	}
	invalid := []string{
		"", "0812345678", "091234567", "09123456789", "+8860912345678", "+1912345678",
		"0912345678a", "abc", "testdemo001", "０９１２３４５６７８", "09.12345678", "+886+912345678",
	}
	for _, in := range invalid {
		if got, ok := NormalizePhone(in); ok {
			t.Errorf("NormalizePhone(%q) 應判定為不合法，實際得到 %q", in, got)
		}
	}
}

func TestMaskIdentifier(t *testing.T) {
	if got := maskIdentifier(testPhone); got != "0912***678" || strings.Contains(got, "345") {
		t.Fatalf("手機號碼遮罩錯誤：%q", got)
	}
	if got := maskIdentifier("abc"); got != "***" {
		t.Fatalf("短識別碼應全部遮罩，實際 %q", got)
	}
}

// TestRegisterRejectsInvalidInput 號碼、密碼規則與同意條款都必須在建立任何資料之前擋下。
func TestRegisterRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*RegisterInput)
		wantErr *apierrors.AppError
	}{
		{name: "號碼空字串", mutate: func(in *RegisterInput) { in.Phone = "" }, wantErr: ErrInvalidPhone},
		{name: "非手機號碼", mutate: func(in *RegisterInput) { in.Phone = "0212345678" }, wantErr: ErrInvalidPhone},
		{name: "帳號名不可當號碼", mutate: func(in *RegisterInput) { in.Phone = "testdemo001" }, wantErr: ErrInvalidPhone},
		{name: "密碼 7 字元", mutate: func(in *RegisterInput) { in.Password = "abc1234" }, wantErr: ErrPasswordPolicy},
		{name: "密碼空字串", mutate: func(in *RegisterInput) { in.Password = "" }, wantErr: ErrPasswordPolicy},
		{name: "密碼只有英文", mutate: func(in *RegisterInput) { in.Password = "abcdefgh" }, wantErr: ErrPasswordPolicy},
		{name: "密碼只有數字", mutate: func(in *RegisterInput) { in.Password = "12345678" }, wantErr: ErrPasswordPolicy},
		{name: "密碼只有全形英數", mutate: func(in *RegisterInput) { in.Password = "ａｂｃｄ１２３４" }, wantErr: ErrPasswordPolicy},
		{name: "密碼超過 72 bytes", mutate: func(in *RegisterInput) { in.Password = "a1" + strings.Repeat("x", 71) }, wantErr: ErrPasswordTooLong},
		{name: "未同意條款", mutate: func(in *RegisterInput) { in.AgreedTerms = false }, wantErr: ErrTermsNotAgreed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &stubUserRepo{}
			wallets := &stubWalletRepo{}
			in := validRegister()
			tt.mutate(&in)

			out, err := newTestService(users, wallets).Register(context.Background(), in)
			if err == nil {
				t.Fatalf("expected rejection, got %+v", out)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
			assertAppErrCode(t, err, 400)
			if users.createCalls != 0 || wallets.calls != 0 {
				t.Fatalf("驗證失敗仍寫入資料：create %d、wallet %d", users.createCalls, wallets.calls)
			}
		})
	}
}

// TestRegisterAcceptsBoundaryInput 剛好落在合法邊界上的輸入必須通過。
func TestRegisterAcceptsBoundaryInput(t *testing.T) {
	passwords := map[string]string{
		"密碼 8 字元":     "abcdefg1",
		"密碼 72 bytes": "a1" + strings.Repeat("x", 70),
		"含其他字元":       "密碼Pass1234!",
		"大寫英文與數字":     "ABCDEFG1",
	}
	for name, pw := range passwords {
		t.Run(name, func(t *testing.T) {
			in := validRegister()
			in.Password = pw
			if _, err := newTestService(&stubUserRepo{}, &stubWalletRepo{}).Register(context.Background(), in); err != nil {
				t.Fatalf("expected success, got %v", err)
			}
		})
	}
}

// TestRegisterNormalizesPhoneAndIgnoresClientUsername 帳號名一律由伺服器設為正規化號碼。
func TestRegisterNormalizesPhoneAndIgnoresClientUsername(t *testing.T) {
	for _, in := range []string{"+886 912-345-678", "0912 345 678", "886912345678"} {
		users := &stubUserRepo{}
		before := time.Now().UTC()
		out, err := newTestService(users, &stubWalletRepo{}).Register(context.Background(),
			RegisterInput{Phone: in, Password: testPassword, AgreedTerms: true})
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if users.gotPhone != testPhone || out.Username != testPhone {
			t.Fatalf("%q: 寫入號碼 %q、回應帳號 %q，應皆為 %q", in, users.gotPhone, out.Username, testPhone)
		}
		if users.gotTermsAt.Before(before) || users.gotTermsAt.After(time.Now().UTC()) {
			t.Fatalf("同意時間應為伺服器當下時間，實際 %v", users.gotTermsAt)
		}
	}
}

// TestRegisterDuplicatePhoneReturns409 號碼已註冊（含並發時的唯一約束衝突）回 409，且不建立錢包。
func TestRegisterDuplicatePhoneReturns409(t *testing.T) {
	users := &stubUserRepo{createErr: userrepo.ErrPhoneTaken}
	wallets := &stubWalletRepo{}
	out, err := newTestService(users, wallets).Register(context.Background(), validRegister())
	if err == nil {
		t.Fatalf("號碼已存在卻註冊成功：%+v", out)
	}
	if !errors.Is(err, ErrPhoneRegistered) {
		t.Fatalf("expected ErrPhoneRegistered, got %v", err)
	}
	assertAppErrCode(t, err, 409)
	if wallets.calls != 0 {
		t.Fatalf("號碼已存在仍建立了錢包（%d 次）", wallets.calls)
	}
}

// TestRegisterCreateFailureIsGeneric 建立帳號失敗時只回泛用 500，不外露 DB 錯誤字串。
func TestRegisterCreateFailureIsGeneric(t *testing.T) {
	users := &stubUserRepo{createErr: errors.New(`pq: connection reset by peer on host db-prod-1`)}
	_, err := newTestService(users, &stubWalletRepo{}).Register(context.Background(), validRegister())
	assertAppErrCode(t, err, 500)
	if strings.Contains(err.Error(), "db-prod-1") {
		t.Fatalf("內部 DB 錯誤字串外洩：%q", err.Error())
	}
}

// TestRegisterCreatesWalletInSameTransaction 錢包與使用者在同一交易內建立。
func TestRegisterCreatesWalletInSameTransaction(t *testing.T) {
	users := &stubUserRepo{nextID: 4242}
	wallets := &stubWalletRepo{}
	if _, err := newTestService(users, wallets).Register(context.Background(), validRegister()); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if wallets.calls != 1 || wallets.gotUserID != 4242 || wallets.gotCurrency != "USDT" {
		t.Fatalf("錢包建立錯誤：calls=%d user=%d currency=%q", wallets.calls, wallets.gotUserID, wallets.gotCurrency)
	}
	if wallets.gotSession == nil || wallets.gotSession != users.createSession {
		t.Fatal("錢包未在建立使用者的同一交易內建立")
	}
}

// TestRegisterFailsWhenWalletOrCommitFails 錢包建立或交易提交失敗即整個註冊失敗，不得回傳 token。
func TestRegisterFailsWhenWalletOrCommitFails(t *testing.T) {
	t.Run("錢包失敗", func(t *testing.T) {
		wallets := &stubWalletRepo{err: errors.New(`violates foreign key constraint "wallets_user_id_fkey"`)}
		out, err := newTestService(&stubUserRepo{}, wallets).Register(context.Background(), validRegister())
		if err == nil {
			t.Fatalf("錢包建立失敗卻回傳成功：%+v", out)
		}
		assertAppErrCode(t, err, 500)
		if strings.Contains(err.Error(), "foreign key") {
			t.Fatalf("內部 DB 錯誤字串外洩：%q", err.Error())
		}
	})
	t.Run("提交失敗", func(t *testing.T) {
		out, err := newTestService(&stubUserRepo{txErr: errors.New("commit failed")}, &stubWalletRepo{}).Register(context.Background(), validRegister())
		if err == nil {
			t.Fatalf("交易提交失敗卻回傳成功：%+v", out)
		}
		assertAppErrCode(t, err, 500)
	})
}

// TestRegisterStoresBcryptHashNotPlaintext 寫入 DB 的必須是 bcrypt 雜湊，絕不能是明文密碼。
func TestRegisterStoresBcryptHashNotPlaintext(t *testing.T) {
	const password = "sup3r-secret-pw"
	users := &stubUserRepo{}
	in := validRegister()
	in.Password = password
	if _, err := newTestService(users, &stubWalletRepo{}).Register(context.Background(), in); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if users.gotPassHash == password || !strings.HasPrefix(users.gotPassHash, "$2a$") {
		t.Fatalf("expected bcrypt hash, got %q", users.gotPassHash)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(users.gotPassHash), []byte(password)); err != nil {
		t.Fatalf("寫入的雜湊無法比對回原密碼：%v", err)
	}
}

// parseAppToken 以 App JWT 密鑰解析 token 並回傳 claims。
func parseAppToken(t *testing.T, tokenStr string) jwt.MapClaims {
	t.Helper()
	claims := jwt.MapClaims{}
	tok, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(testSecret), nil
	})
	if err != nil || !tok.Valid {
		t.Fatalf("token 無法以 App 密鑰解析：%v", err)
	}
	return claims
}

// TestRegisterIssuesUsableAppToken 註冊回傳的 token 必須帶齊 App JWT 中介層需要的 claims，
// 並能通過既有的 App JWT 中介層（go-zero rest.WithJwt 底層即 handler.Authorize）。
func TestRegisterIssuesUsableAppToken(t *testing.T) {
	users := &stubUserRepo{nextID: 8899}
	out, err := newTestService(users, &stubWalletRepo{}).Register(context.Background(), validRegister())
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if out.ExpireIn != testExpire || out.UserID != 8899 || out.Username != testPhone {
		t.Fatalf("unexpected output: %+v", out)
	}
	claims := parseAppToken(t, out.AccessToken)
	if len(claims) != 5 || claims["username"] != testPhone || claims["platform"] != "app" {
		t.Fatalf("claims 錯誤：%v", claims)
	}
	if uid, _ := claims["uid"].(float64); int64(uid) != 8899 {
		t.Fatalf("uid claim 錯誤：%v", claims["uid"])
	}

	if _, err := jwt.Parse(out.AccessToken, func(*jwt.Token) (any, error) { return []byte("some-other-secret"), nil }); err == nil {
		t.Fatal("token 竟能以其他密鑰驗證通過")
	}

	var gotUID int64
	protected := handler.Authorize(testSecret)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if num, ok := r.Context().Value("uid").(json.Number); ok {
			gotUID, _ = num.Int64()
		}
	}))
	req := httptest.NewRequest(http.MethodGet, "/app/profile", nil)
	req.Header.Set("Authorization", "Bearer "+out.AccessToken)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotUID != 8899 {
		t.Fatalf("註冊 token 未通過 JWT 中介層：%d uid=%d", rec.Code, gotUID)
	}
}

// TestLoginByPhoneLooksUpPhoneOnly 輸入符合手機格式時只比對 phone，各種寫法視為同一號碼。
func TestLoginByPhoneLooksUpPhoneOnly(t *testing.T) {
	phone := testPhone
	user := &entity.AppUser{ID: 55, Username: phone, Phone: &phone, PasswordHash: mustHash(t, testPassword)}
	for _, in := range []string{"0912345678", "+886912345678", "0912 345 678", "886-912-345-678"} {
		users := &stubUserRepo{byPhone: map[string]*entity.AppUser{phone: user}}
		out, err := newTestService(users, &stubWalletRepo{}).Login(context.Background(), LoginInput{Username: in, Password: testPassword})
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if out.UserID != 55 || out.Username != phone {
			t.Fatalf("%q: unexpected output %+v", in, out)
		}
		if len(users.usernameLookup) != 0 || len(users.phoneLookups) != 1 || users.phoneLookups[0] != phone {
			t.Fatalf("%q: 應只以正規化號碼查 phone，實際 phone=%v username=%v", in, users.phoneLookups, users.usernameLookup)
		}
	}
}

// TestLoginDoesNotFallBackBetweenNamespaces 手機格式只查 phone、其他只查 username，兩者不互相 fallback。
//
// 情境：若手機格式查不到時改查 username（或反之），username 恰為某號碼寫法的帳號
// 就能以他人號碼的形式被登入，或反過來搶占他人號碼。
func TestLoginDoesNotFallBackBetweenNamespaces(t *testing.T) {
	hash := mustHash(t, testPassword)
	legacy := &entity.AppUser{ID: 60, Username: testPhone, PasswordHash: hash} // phone 為 NULL 的帳號名
	users := &stubUserRepo{byUsername: map[string]*entity.AppUser{testPhone: legacy}}
	if out, err := newTestService(users, &stubWalletRepo{}).Login(context.Background(), LoginInput{Username: testPhone, Password: testPassword}); err == nil {
		t.Fatalf("手機格式輸入不應改查 username：%+v", out)
	}
	if len(users.usernameLookup) != 0 {
		t.Fatalf("手機格式輸入查了 username：%v", users.usernameLookup)
	}

	phone := testPhone
	phoneUser := &entity.AppUser{ID: 61, Username: "someone", Phone: &phone, PasswordHash: hash}
	users = &stubUserRepo{
		byPhone:    map[string]*entity.AppUser{phone: phoneUser},
		byUsername: map[string]*entity.AppUser{"testdemo001": {ID: 62, Username: "testdemo001", PasswordHash: hash}},
	}
	svc := newTestService(users, &stubWalletRepo{})
	out, err := svc.Login(context.Background(), LoginInput{Username: "testdemo001", Password: testPassword})
	if err != nil || out.UserID != 62 {
		t.Fatalf("既有帳號名登入失敗：%+v %v", out, err)
	}
	if len(users.phoneLookups) != 0 {
		t.Fatalf("帳號名輸入查了 phone：%v", users.phoneLookups)
	}
}

// TestLoginFailures 帳號不存在、密碼錯誤、商家帳號回相同的 401；DB 錯誤回 500。
func TestLoginFailures(t *testing.T) {
	hash := mustHash(t, testPassword)
	phone := testPhone
	user := &entity.AppUser{ID: 55, Username: phone, Phone: &phone, PasswordHash: hash}

	users := &stubUserRepo{byPhone: map[string]*entity.AppUser{phone: user}}
	svc := newTestService(users, &stubWalletRepo{})
	_, errNoUser := svc.Login(context.Background(), LoginInput{Username: "0987654321", Password: testPassword})
	_, errBadPass := svc.Login(context.Background(), LoginInput{Username: phone, Password: "wrong-pass1"})
	for _, err := range []error{errNoUser, errBadPass} {
		if !errors.Is(err, ErrInvalidCredentials) || err.Error() != "帳號或密碼錯誤" {
			t.Fatalf("expected 帳號或密碼錯誤, got %v", err)
		}
		assertAppErrCode(t, err, 401)
	}

	_, err := newTestService(&stubUserRepo{findErr: errors.New("db down on host db-prod-1")}, &stubWalletRepo{}).
		Login(context.Background(), LoginInput{Username: phone, Password: testPassword})
	assertAppErrCode(t, err, 500)
	if strings.Contains(err.Error(), "db-prod-1") {
		t.Fatalf("內部錯誤外洩：%q", err.Error())
	}
}

// TestLoginThrottle 同一識別碼 + IP 連續失敗 5 次後，第 6 次即使密碼正確也回 429；
// 識別碼以正規化號碼計算（不同寫法共用計數），成功登入會重設計數，不同 IP 各自計數。
func TestLoginThrottle(t *testing.T) {
	phone := testPhone
	user := &entity.AppUser{ID: 55, Username: phone, Phone: &phone, PasswordHash: mustHash(t, testPassword)}
	users := &stubUserRepo{byPhone: map[string]*entity.AppUser{phone: user}}
	svc := newService(newTestConfig(), users, &stubWalletRepo{}, &stubMerchantRepo{}, newMemoryThrottle())
	ctx := context.Background()
	const ip = "198.51.100.7"

	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: "wrong-pass1", IP: ip}); err == nil {
		t.Fatal("expected failure")
	}
	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: testPassword, IP: ip}); err != nil {
		t.Fatalf("成功登入應不受先前一次失敗影響：%v", err)
	}

	formats := []string{"0912345678", "+886912345678", "0912 345 678", "886912345678", "912345678"}
	for i, f := range formats {
		_, err := svc.Login(ctx, LoginInput{Username: f, Password: "wrong-pass1", IP: ip})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("第 %d 次失敗應回 401，實際 %v", i+1, err)
		}
	}
	_, err := svc.Login(ctx, LoginInput{Username: phone, Password: testPassword, IP: ip})
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("第 6 次應回 429，實際 %v", err)
	}
	assertAppErrCode(t, err, 429)

	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: testPassword, IP: "203.0.113.9"}); err != nil {
		t.Fatalf("不同 IP 不應被鎖：%v", err)
	}

	// 查無帳號也計入失敗次數。
	for i := 0; i < loginMaxFailures; i++ {
		_, _ = svc.Login(ctx, LoginInput{Username: "nobody", Password: "x", IP: ip})
	}
	if _, err := svc.Login(ctx, LoginInput{Username: "nobody", Password: "x", IP: ip}); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("查無帳號連續失敗後應回 429，實際 %v", err)
	}
}

// TestLoginRejectsMerchantAccount 商家專屬的 app_users 列不可經 App 登入取得 App token。
//
// 情境：即使該列的密碼雜湊被改成可比對的值，只要它屬於商家，App 登入仍一律失敗，
// 且訊息與一般帳密錯誤相同；查詢商家資料失敗時也拒絕登入（fail closed）。
func TestLoginRejectsMerchantAccount(t *testing.T) {
	hash := mustHash(t, "correct-password1")
	merchantUser := &entity.AppUser{ID: 77, Username: "merchant_0011223344556677", PasswordHash: hash}
	byUsername := map[string]*entity.AppUser{merchantUser.Username: merchantUser}
	newSvc := func(m *stubMerchantRepo) AuthService {
		return newService(newTestConfig(), &stubUserRepo{byUsername: byUsername}, &stubWalletRepo{}, m, newMemoryThrottle())
	}

	t.Run("商家帳號即使密碼正確也無法登入", func(t *testing.T) {
		out, err := newSvc(&stubMerchantRepo{merchantUserIDs: map[int64]bool{77: true}}).
			Login(context.Background(), LoginInput{Username: merchantUser.Username, Password: "correct-password1"})
		if err == nil || out != nil {
			t.Fatalf("商家帳號取得 App token：%+v", out)
		}
		if err.Error() != "帳號或密碼錯誤" {
			t.Fatalf("訊息應與帳密錯誤相同，實際為 %q", err.Error())
		}
	})

	t.Run("商家查詢失敗時拒絕登入", func(t *testing.T) {
		if out, err := newSvc(&stubMerchantRepo{err: errors.New("db down")}).
			Login(context.Background(), LoginInput{Username: merchantUser.Username, Password: "correct-password1"}); err == nil {
			t.Fatalf("查詢失敗仍登入成功：%+v", out)
		}
	})

	t.Run("開通時寫入的不可用密碼雜湊無法比對成功", func(t *testing.T) {
		unusable := &entity.AppUser{ID: 78, Username: "merchant_8899aabbccddeeff", PasswordHash: entity.MerchantAppUserPasswordHash}
		svc := newService(newTestConfig(), &stubUserRepo{byUsername: map[string]*entity.AppUser{unusable.Username: unusable}},
			&stubWalletRepo{}, &stubMerchantRepo{}, newMemoryThrottle())
		for _, pw := range []string{"", entity.MerchantAppUserPasswordHash, "a12345678"} {
			if out, err := svc.Login(context.Background(), LoginInput{Username: unusable.Username, Password: pw}); err == nil {
				t.Fatalf("密碼 %q 竟登入成功：%+v", pw, out)
			}
		}
	})
}

// TestLoginAndRegisterTokensShareSameShape 兩條路徑必須共用同一套簽發邏輯，claims 結構不得分岔。
func TestLoginAndRegisterTokensShareSameShape(t *testing.T) {
	phone := testPhone
	loginUsers := &stubUserRepo{byPhone: map[string]*entity.AppUser{phone: {ID: 55, Username: phone, Phone: &phone, PasswordHash: mustHash(t, testPassword)}}}
	loginOut, err := newTestService(loginUsers, &stubWalletRepo{}).Login(context.Background(), LoginInput{Username: phone, Password: testPassword})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	registerOut, err := newTestService(&stubUserRepo{nextID: 55}, &stubWalletRepo{}).Register(context.Background(), validRegister())
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	loginClaims := parseAppToken(t, loginOut.AccessToken)
	registerClaims := parseAppToken(t, registerOut.AccessToken)
	if len(loginClaims) != len(registerClaims) {
		t.Fatalf("claims 數量不一致：login %v vs register %v", loginClaims, registerClaims)
	}
	for _, key := range []string{"uid", "username", "platform"} {
		if loginClaims[key] != registerClaims[key] {
			t.Fatalf("claim %s 不一致：login %v vs register %v", key, loginClaims[key], registerClaims[key])
		}
	}
}

// TestRedisThrottleWithoutRedisAllowsLogin Redis 未設定時節流放行，不阻擋登入。
func TestRedisThrottleWithoutRedisAllowsLogin(t *testing.T) {
	throttle := NewLoginThrottle(nil)
	ctx := context.Background()
	for i := 0; i < loginMaxFailures+1; i++ {
		throttle.RecordFailure(ctx, testPhone, "198.51.100.7")
	}
	if throttle.Locked(ctx, testPhone, "198.51.100.7") {
		t.Fatal("Redis 未設定時不應鎖定")
	}
	if key := loginFailureKey(testPhone, "198.51.100.7"); strings.Contains(key, testPhone) || !strings.HasPrefix(key, loginFailureKeyPrefix) {
		t.Fatalf("Redis key 不應含明碼號碼：%q", key)
	}
}
