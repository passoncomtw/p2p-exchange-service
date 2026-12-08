package backend_auth_service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
)

const testSecret = "test-backend-secret"

// seedPassword 為 migrations/002_seeds.sql 公開的預設密碼，只用於驗證「不可設回預設值」。
const seedPassword = "a12345678"

type fakeRepo struct {
	backenduserrepo.BackendUserRepository
	users       map[string]*entity.BackendUser
	logs        []entity.BackendLoginLog
	findCalls   int
	updatedHash string
}

func (f *fakeRepo) FindByUsername(_ context.Context, username string) (*entity.BackendUser, error) {
	f.findCalls++
	u, ok := f.users[username]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *u
	return &copied, nil
}

func (f *fakeRepo) FindByID(_ context.Context, id int64) (*entity.BackendUser, error) {
	for _, u := range f.users {
		if u.ID == id {
			copied := *u
			return &copied, nil
		}
	}
	return nil, sqlx.ErrNotFound
}

func (f *fakeRepo) UpdatePassword(_ context.Context, id, expectedVersion int64, hash string, mustChange bool) (int64, error) {
	for _, u := range f.users {
		if u.ID != id {
			continue
		}
		if u.TokenVersion != expectedVersion {
			return 0, backenduserrepo.ErrVersionConflict
		}
		u.PasswordHash, u.MustChangePassword = hash, mustChange
		u.TokenVersion++
		f.updatedHash = hash
		return u.TokenVersion, nil
	}
	return 0, sqlx.ErrNotFound
}

func (f *fakeRepo) InsertLoginLog(_ context.Context, log *entity.BackendLoginLog) error {
	f.logs = append(f.logs, *log)
	return nil
}

type fakeThrottle struct {
	locked   bool
	failures int
	resets   int
}

func (t *fakeThrottle) Locked(context.Context, string, string) bool   { return t.locked }
func (t *fakeThrottle) RecordFailure(context.Context, string, string) { t.failures++ }
func (t *fakeThrottle) Reset(context.Context, string, string)         { t.resets++ }

func mustHash(t *testing.T, password string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

func newTestService(t *testing.T) (*backendAuthService, *fakeRepo, *fakeThrottle) {
	t.Helper()
	repo := &fakeRepo{users: map[string]*entity.BackendUser{
		"active":   {ID: 1, Username: "active", PasswordHash: mustHash(t, "correct-password"), Role: "cs", Status: "active", TokenVersion: 4},
		"disabled": {ID: 2, Username: "disabled", PasswordHash: mustHash(t, "correct-password"), Role: "cs", Status: "disabled"},
		"pending":  {ID: 3, Username: "pending", PasswordHash: mustHash(t, "temporary-pass"), Role: "super", Status: "active", MustChangePassword: true},
	}}
	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testSecret
	cfg.Backend.AccessExpire = 3600
	throttle := &fakeThrottle{}
	return newService(cfg, repo, throttle), repo, throttle
}

func parseClaims(t *testing.T, token string) jwt.MapClaims {
	t.Helper()
	parsed, err := jwt.NewParser(jwt.WithJSONNumber()).Parse(token, func(*jwt.Token) (interface{}, error) {
		return []byte(testSecret), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Claims.(jwt.MapClaims)
}

func TestLoginSuccessIssuesVersionedTokenWithoutRole(t *testing.T) {
	svc, repo, throttle := newTestService(t)
	out, err := svc.Login(context.Background(), LoginInput{Username: "active", Password: "correct-password", IP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	claims := parseClaims(t, out.Token)
	if claims["tv"].(interface{ String() string }).String() != "4" || claims["platform"] != "backend" {
		t.Fatalf("unexpected claims %v", claims)
	}
	if _, hasRole := claims["role"]; hasRole {
		t.Fatal("token must not carry role; role is always read from DB")
	}
	if throttle.resets != 1 {
		t.Fatal("successful login must reset the failure counter")
	}
	if len(repo.logs) != 1 || !repo.logs[0].Success || repo.logs[0].IP != "192.0.2.1" {
		t.Fatalf("expected one success login log, got %+v", repo.logs)
	}
}

func TestLoginDisabledAccountIsRejected(t *testing.T) {
	svc, repo, _ := newTestService(t)
	_, err := svc.Login(context.Background(), LoginInput{Username: "disabled", Password: "correct-password"})
	if !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("got %v, want ErrAccountDisabled", err)
	}
	if len(repo.logs) != 1 || repo.logs[0].Success || repo.logs[0].Reason != loginReasonDisabled {
		t.Fatalf("expected disabled failure log, got %+v", repo.logs)
	}
}

func TestLoginWrongPasswordAndUnknownUserCountFailures(t *testing.T) {
	svc, repo, throttle := newTestService(t)
	for _, username := range []string{"active", "nobody"} {
		_, err := svc.Login(context.Background(), LoginInput{Username: username, Password: "wrong-password"})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("%s: got %v, want ErrInvalidCredentials", username, err)
		}
	}
	if throttle.failures != 2 {
		t.Fatalf("got %d recorded failures, want 2", throttle.failures)
	}
	if repo.logs[0].BackendUserID.Int64 != 1 || repo.logs[1].BackendUserID.Valid {
		t.Fatalf("unexpected login logs %+v", repo.logs)
	}
	for _, l := range repo.logs {
		if strings.Contains(l.Reason+l.Username+l.UserAgent, "wrong-password") {
			t.Fatal("password must never be written to login logs")
		}
	}
}

func TestLoginThrottledSkipsPasswordCheck(t *testing.T) {
	svc, repo, throttle := newTestService(t)
	throttle.locked = true
	_, err := svc.Login(context.Background(), LoginInput{Username: "active", Password: "correct-password"})
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}
	if repo.findCalls != 0 {
		t.Fatal("throttled login must not look up the account")
	}
}

func TestLoginReportsMustChangePassword(t *testing.T) {
	svc, _, _ := newTestService(t)
	out, err := svc.Login(context.Background(), LoginInput{Username: "pending", Password: "temporary-pass"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.MustChangePassword {
		t.Fatal("expected mustChangePassword=true")
	}
}

func TestChangePasswordRevokesOldTokenAndClearsFlag(t *testing.T) {
	svc, repo, _ := newTestService(t)
	session := Session{UID: 3, TokenVersion: 0, Platform: TokenPlatform}

	if _, err := svc.ChangePassword(context.Background(), ChangePasswordInput{Session: session, CurrentPassword: "wrong", NewPassword: "brand-new-pass"}); !errors.Is(err, ErrCurrentPassword) {
		t.Fatalf("got %v, want ErrCurrentPassword", err)
	}

	out, err := svc.ChangePassword(context.Background(), ChangePasswordInput{Session: session, CurrentPassword: "temporary-pass", NewPassword: "brand-new-pass"})
	if err != nil {
		t.Fatal(err)
	}
	if out.MustChangePassword {
		t.Fatal("flag must be cleared after change")
	}
	if parseClaims(t, out.Token)["tv"].(interface{ String() string }).String() != "1" {
		t.Fatal("new token must carry the bumped token version")
	}
	if _, err := svc.ValidateSession(context.Background(), session); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("old token must be revoked, got %v", err)
	}
	if repo.users["pending"].MustChangePassword {
		t.Fatal("must_change_password must be cleared in DB")
	}
}

func TestValidateNewPasswordPolicy(t *testing.T) {
	current := mustHash(t, "current-password")
	cases := []struct {
		name     string
		password string
		want     error
	}{
		{"too short", "1234567", ErrPasswordTooShort},
		{"exactly 8", "12345678", nil},
		{"multibyte 8 chars", "密碼密碼密碼密碼", nil},
		{"over 72 bytes", strings.Repeat("密", 25), ErrPasswordTooLong},
		{"exactly 72 bytes", strings.Repeat("a", 72), nil},
		{"same as current", "current-password", ErrPasswordUnchanged},
		{"seed default", seedPassword, ErrPasswordIsDefault},
	}
	for _, tc := range cases {
		if err := ValidateNewPassword(tc.password, current); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestGenerateTemporaryPassword(t *testing.T) {
	a, err := GenerateTemporaryPassword()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := GenerateTemporaryPassword()
	if len(a) != temporaryPasswordLength || a == b {
		t.Fatalf("unexpected temporary passwords %q %q", a, b)
	}
	for _, ch := range a {
		if !strings.ContainsRune(temporaryPasswordAlphabet, ch) {
			t.Fatalf("unexpected character %q", ch)
		}
	}
	if err := ValidateNewPassword(a, ""); err != nil {
		t.Fatalf("temporary password must satisfy the policy: %v", err)
	}
}

func TestAuthorizeWebSocket(t *testing.T) {
	svc, _, _ := newTestService(t)
	sign := func(secret string, method jwt.SigningMethod, claims jwt.MapClaims) string {
		s, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	future := func(c jwt.MapClaims) jwt.MapClaims { c["exp"] = 4102444800; return c }

	ok := sign(testSecret, jwt.SigningMethodHS256, future(jwt.MapClaims{"uid": 1, "platform": "backend", "tv": 4}))
	if _, err := svc.AuthorizeWebSocket(context.Background(), ok); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}

	rejected := map[string]string{
		"must change password": sign(testSecret, jwt.SigningMethodHS256, future(jwt.MapClaims{"uid": 3, "platform": "backend", "tv": 0})),
		"disabled":             sign(testSecret, jwt.SigningMethodHS256, future(jwt.MapClaims{"uid": 2, "platform": "backend", "tv": 0})),
		"stale version":        sign(testSecret, jwt.SigningMethodHS256, future(jwt.MapClaims{"uid": 1, "platform": "backend", "tv": 3})),
		"wrong secret":         sign("other", jwt.SigningMethodHS256, future(jwt.MapClaims{"uid": 1, "platform": "backend", "tv": 4})),
		"hs512 not allowed":    sign(testSecret, jwt.SigningMethodHS512, future(jwt.MapClaims{"uid": 1, "platform": "backend", "tv": 4})),
		"missing exp":          sign(testSecret, jwt.SigningMethodHS256, jwt.MapClaims{"uid": 1, "platform": "backend", "tv": 4}),
		"empty":                "",
	}
	for name, token := range rejected {
		if _, err := svc.AuthorizeWebSocket(context.Background(), token); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

func TestRedisThrottleWithoutClientAllows(t *testing.T) {
	throttle := NewLoginThrottle(nil)
	throttle.RecordFailure(context.Background(), "u", "ip")
	if throttle.Locked(context.Background(), "u", "ip") {
		t.Fatal("missing redis must not lock logins")
	}
}
