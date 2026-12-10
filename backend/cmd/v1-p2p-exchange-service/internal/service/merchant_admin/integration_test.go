// 商家開通、首次設定與停權（issue #37 第一階段）的 PostgreSQL 整合測試。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL；未設定時略過。
// 每個情境建立自己的管理員、商家與使用者，不清除資料；斷言只針對該情境建立的資料。
package merchant_admin_service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/auth"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/database_module/postgresql"
)

const dsnEnv = "TEST_DATABASE_DSN"

func TestMain(m *testing.M) {
	logx.Disable()
	os.Exit(m.Run())
}

type clock struct{ now atomic.Int64 }

func (c *clock) Now() time.Time          { return time.Unix(c.now.Load(), 0) }
func (c *clock) advance(d time.Duration) { c.now.Add(int64(d / time.Second)) }

type harness struct {
	conn    sqlx.SqlConn
	repo    merchantrepo.MerchantRepository
	admin   MerchantAdminService
	auth    merchant_auth_service.MerchantAuthService
	appAuth auth_service.AuthService
	clock   *clock
	actorID int64
}

func testSettings() config.MerchantSettings {
	return config.MerchantSettings{
		Enabled:      true,
		AccessSecret: "integration-merchant-secret-0123456789",
		AccessExpire: 3600,
		TOTPKey:      bytes.Repeat([]byte{7}, 32),
	}
}

var seq atomic.Int64

func unique(prefix string) string {
	return fmt.Sprintf("%s%d%d", prefix, time.Now().UnixNano(), seq.Add(1))
}

func newHarness(t *testing.T, settings config.MerchantSettings) *harness {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s not set; skipping PostgreSQL merchant integration test", dsnEnv)
	}
	conn := postgresql.NewConn(dsn)
	repo := merchantrepo.New(conn)
	c := &clock{}
	// 從 30 分鐘前開始並對齊到時間步起點：推進時間後簽發的 token 仍不晚於真實時間（iat）且尚未過期（exp）。
	c.now.Store((time.Now().Unix() - 1800) / 30 * 30)

	var actorID int64
	name := unique("it_m_admin_")
	if err := conn.QueryRowCtx(context.Background(), &actorID,
		`INSERT INTO backend_users (username, name, password_hash, role, status) VALUES ($1, $1, 'x', 'super', 'active') RETURNING id`,
		name); err != nil {
		t.Fatal(err)
	}
	appCfg := &config.Config{}
	appCfg.App.AccessSecret = "integration-app-secret"
	appCfg.App.AccessExpire = 3600
	return &harness{
		conn:    conn,
		repo:    repo,
		admin:   newAdminService(conn, settings, repo),
		auth:    merchant_auth_service.NewWithClock(settings, repo, c.Now),
		appAuth: auth_service.New(appCfg, userrepo.New(conn), walletrepo.New(conn, nil), repo, nil),
		clock:   c,
		actorID: actorID,
	}
}

// newAdminService 以真實 repository 組出營運商家服務（Tron 未設定，充值與下發只查紀錄）。
func newAdminService(conn sqlx.SqlConn, settings config.MerchantSettings, repo merchantrepo.MerchantRepository) MerchantAdminService {
	wallets := walletrepo.New(conn, nil)
	return New(settings, repo, listingrepo.New(conn), wallets,
		cryptodeposit_service.New(&config.Config{}, cryptodepositrepo.New(conn), nil, nil),
		cryptowithdraw_service.New(conn, wallets, cryptowithdrawrepo.New(conn), systemsettingrepo.New(conn), nil))
}

func (h *harness) createMerchant(t *testing.T) (*backend_interface.MerchantTemporaryPasswordResponse, backend_interface.CreateMerchantRequest) {
	t.Helper()
	req := backend_interface.CreateMerchantRequest{
		Name:         unique("商行"),
		LegalEntity:  "測試有限公司",
		TaxID:        "00000000",
		ContactName:  "王小明",
		ContactPhone: "+886 912-345-678",
		LoginEmail:   "  " + strings.ToUpper(unique("owner")) + "@Example.COM ",
	}
	out, err := h.admin.Create(context.Background(), h.actorID, req)
	if err != nil {
		t.Fatalf("create merchant: %v", err)
	}
	return out, req
}

// code 以獨立實作的 RFC 6238 算出指定時間的驗證碼。
func code(t *testing.T, base32Secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(base32Secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", v%1000000)
}

func (h *harness) session(t *testing.T, token string) merchant_auth_service.Session {
	t.Helper()
	s, err := h.auth.ParseToken(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	return s
}

func (h *harness) assertSessionRevoked(t *testing.T, token, when string) {
	t.Helper()
	if _, err := h.auth.ValidateSession(context.Background(), h.session(t, token)); !errors.Is(err, merchant_auth_service.ErrSessionInvalid) {
		t.Fatalf("%s: old token still valid (err=%v)", when, err)
	}
}

func (h *harness) logActions(t *testing.T, merchantID int64) []string {
	t.Helper()
	var actions []string
	if err := h.conn.QueryRowsCtx(context.Background(), &actions,
		`SELECT action FROM merchant_operation_logs WHERE merchant_id = $1 AND operator_id = $2 ORDER BY id`, merchantID, h.actorID); err != nil {
		t.Fatal(err)
	}
	return actions
}

func assertErr(t *testing.T, err, want error, when string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s: got %v, want %v", when, err, want)
	}
}

// activate 以臨時密碼走完首次設定（改密碼、產生並確認二次驗證），回傳新密碼、二次驗證秘密與正常狀態的 token。
func (h *harness) activate(t *testing.T, email, tempPassword string) (password, secret, token string) {
	t.Helper()
	ctx := context.Background()
	out, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: tempPassword})
	if err != nil {
		t.Fatalf("pending login: %v", err)
	}
	password = "n3w-" + unique("pw")
	changed, err := h.auth.ChangePassword(ctx, merchant_auth_service.ChangePasswordInput{
		Session: h.session(t, out.Token), CurrentPassword: tempPassword, NewPassword: password,
	})
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	setup, err := h.auth.SetupTOTP(ctx, h.session(t, changed.Token))
	if err != nil {
		t.Fatalf("setup totp: %v", err)
	}
	confirmed, err := h.auth.ConfirmTOTP(ctx, h.session(t, changed.Token), code(t, setup.Secret, h.clock.Now()))
	if err != nil {
		t.Fatalf("confirm totp: %v", err)
	}
	if confirmed.Status != "active" {
		t.Fatalf("status after confirm = %s", confirmed.Status)
	}
	return password, setup.Secret, confirmed.Token
}

// nextLogin 推進到下一個時間步後以三要素登入。
func (h *harness) nextLogin(t *testing.T, email, password, secret string) *merchant_auth_service.TokenOutput {
	t.Helper()
	h.clock.advance(30 * time.Second)
	out, err := h.auth.Login(context.Background(), merchant_auth_service.LoginInput{
		Email: email, Password: password, Code: code(t, secret, h.clock.Now()),
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return out
}

// TestMerchantOnboardingToActive 開通 -> 待啟用登入 -> 先改密碼才能產生二次驗證 -> 確認後轉正常並重發 token；
// 正常狀態登入需三要素，同一驗證碼不可重複使用；營運詳情與 DB 不含明文秘密。
func TestMerchantOnboardingToActive(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	created, req := h.createMerchant(t)
	email := merchant_auth_service.NormalizeEmail(req.LoginEmail)

	if created.Status != "pending" || created.LoginEmail != email || len(created.TemporaryPassword) < 16 {
		t.Fatalf("unexpected create response %+v", created)
	}
	row, err := h.repo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.PasswordHash == created.TemporaryPassword || bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(created.TemporaryPassword)) != nil {
		t.Fatal("initial password must be stored as a bcrypt hash only")
	}
	if !row.MustChangePassword || row.Status != "pending" || row.TOTPConfirmed {
		t.Fatalf("unexpected initial state %+v", row)
	}

	pending, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: "  " + strings.ToUpper(email) + " ", Password: created.TemporaryPassword})
	if err != nil {
		t.Fatalf("pending login (email normalized): %v", err)
	}
	if pending.Status != "pending" || !pending.MustChangePassword || pending.TOTPBound {
		t.Fatalf("unexpected pending login %+v", pending)
	}

	_, err = h.auth.SetupTOTP(ctx, h.session(t, pending.Token))
	assertErr(t, err, merchant_auth_service.ErrPasswordChangeFirst, "setup totp before password change")

	_, err = h.auth.ChangePassword(ctx, merchant_auth_service.ChangePasswordInput{
		Session: h.session(t, pending.Token), CurrentPassword: "wrong-password", NewPassword: "another-pass-1",
	})
	assertErr(t, err, merchant_auth_service.ErrCurrentPassword, "wrong current password")

	newPassword := "n3w-" + unique("pw")
	changed, err := h.auth.ChangePassword(ctx, merchant_auth_service.ChangePasswordInput{
		Session: h.session(t, pending.Token), CurrentPassword: created.TemporaryPassword, NewPassword: newPassword,
	})
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	if changed.Status != "pending" || changed.MustChangePassword {
		t.Fatalf("after password change %+v", changed)
	}
	h.assertSessionRevoked(t, pending.Token, "after password change")

	setup, err := h.auth.SetupTOTP(ctx, h.session(t, changed.Token))
	if err != nil {
		t.Fatalf("setup totp: %v", err)
	}
	// 二次驗證秘密只以密文保存；營運詳情不含秘密。
	row, _ = h.repo.FindByID(ctx, created.ID)
	rawSecret, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if len(row.TOTPSecretEnc) == 0 || bytes.Contains(row.TOTPSecretEnc, rawSecret) || bytes.Contains(row.TOTPSecretEnc, []byte(setup.Secret)) {
		t.Fatal("totp secret stored in plaintext")
	}
	detail, err := h.admin.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	detailJSON, _ := json.Marshal(detail)
	if strings.Contains(string(detailJSON), setup.Secret) || strings.Contains(strings.ToLower(string(detailJSON)), "secret") ||
		strings.Contains(string(detailJSON), "password_hash") || strings.Contains(string(detailJSON), row.PasswordHash) {
		t.Fatalf("operator detail leaks secrets: %s", detailJSON)
	}

	_, err = h.auth.ConfirmTOTP(ctx, h.session(t, changed.Token), "000000")
	if code(t, setup.Secret, h.clock.Now()) != "000000" {
		assertErr(t, err, merchant_auth_service.ErrInvalidTOTPCode, "wrong confirm code")
	}
	confirmCode := code(t, setup.Secret, h.clock.Now())
	confirmed, err := h.auth.ConfirmTOTP(ctx, h.session(t, changed.Token), confirmCode)
	if err != nil {
		t.Fatalf("confirm totp: %v", err)
	}
	if confirmed.Status != "active" || !confirmed.TOTPBound || confirmed.MustChangePassword {
		t.Fatalf("after confirm %+v", confirmed)
	}
	h.assertSessionRevoked(t, changed.Token, "after totp confirm")
	if m, err := h.auth.ValidateSession(ctx, h.session(t, confirmed.Token)); err != nil || m.FailedAttempts != 0 {
		t.Fatalf("active token invalid or failures not cleared: %v", err)
	}

	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: newPassword})
	assertErr(t, err, merchant_auth_service.ErrTOTPRequired, "active login without code")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: newPassword, Code: confirmCode})
	assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, "replayed confirm code")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: "wrong", Code: code(t, setup.Secret, h.clock.Now().Add(30*time.Second))})
	assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, "wrong password with valid code")

	active := h.nextLogin(t, email, newPassword, setup.Secret)
	if active.Status != "active" {
		t.Fatalf("active login %+v", active)
	}
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: newPassword, Code: code(t, setup.Secret, h.clock.Now())})
	assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, "replayed login code")

	if got := h.logActions(t, created.ID); strings.Join(got, ",") != "create" {
		t.Fatalf("operation logs = %v", got)
	}
}

// TestMerchantStateTransitions 狀態流轉表：停權、復權回到停權前狀態、重設密碼與重設二次驗證回到待啟用；
// 每次營運寫入都遞增 token_version（舊 token 下一請求即失效）並寫操作紀錄。
func TestMerchantStateTransitions(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	created, req := h.createMerchant(t)
	email := merchant_auth_service.NormalizeEmail(req.LoginEmail)
	id := created.ID

	// pending -> suspended -> pending
	pendingLogin, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: created.TemporaryPassword})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.admin.Suspend(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	h.assertSessionRevoked(t, pendingLogin.Token, "suspend pending")
	assertErr(t, h.admin.Suspend(ctx, h.actorID, id), ErrAlreadySuspended, "suspend twice")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: created.TemporaryPassword})
	assertErr(t, err, merchant_auth_service.ErrAccountSuspended, "login while suspended")
	if err := h.admin.Resume(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	assertErr(t, h.admin.Resume(ctx, h.actorID, id), ErrNotSuspended, "resume twice")
	if d, _ := h.admin.Get(ctx, id); d.Status != "pending" || d.StatusBeforeSuspend != "" {
		t.Fatalf("resume from pending: %+v", d)
	}

	// pending -> active
	password, secret, activeToken := h.activate(t, email, created.TemporaryPassword)

	// active -> suspended -> active
	if err := h.admin.Suspend(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	h.assertSessionRevoked(t, activeToken, "suspend active")
	if d, _ := h.admin.Get(ctx, id); d.Status != "suspended" || d.StatusBeforeSuspend != "active" {
		t.Fatalf("suspended detail %+v", d)
	}
	h.clock.advance(30 * time.Second)
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password, Code: code(t, secret, h.clock.Now())})
	assertErr(t, err, merchant_auth_service.ErrAccountSuspended, "login while suspended (active before)")
	if err := h.admin.Resume(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	if d, _ := h.admin.Get(ctx, id); d.Status != "active" {
		t.Fatalf("resume to active: %+v", d)
	}
	activeToken = h.nextLogin(t, email, password, secret).Token

	// active -> reset password -> pending（二次驗證保留，登入仍需驗證碼；改密碼後直接轉正常）
	reset, err := h.admin.ResetPassword(ctx, h.actorID, id)
	if err != nil {
		t.Fatal(err)
	}
	if reset.Status != "pending" || reset.TemporaryPassword == "" {
		t.Fatalf("reset password response %+v", reset)
	}
	h.assertSessionRevoked(t, activeToken, "reset password")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password, Code: code(t, secret, h.clock.Now().Add(30*time.Second))})
	assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, "old password after reset")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: reset.TemporaryPassword})
	assertErr(t, err, merchant_auth_service.ErrTOTPRequired, "temp password without code while totp bound")
	pendingAgain := h.nextLogin(t, email, reset.TemporaryPassword, secret)
	if pendingAgain.Status != "pending" || !pendingAgain.MustChangePassword || !pendingAgain.TOTPBound {
		t.Fatalf("pending after reset password %+v", pendingAgain)
	}
	password = "n3w-" + unique("pw")
	reactivated, err := h.auth.ChangePassword(ctx, merchant_auth_service.ChangePasswordInput{
		Session: h.session(t, pendingAgain.Token), CurrentPassword: reset.TemporaryPassword, NewPassword: password,
	})
	if err != nil || reactivated.Status != "active" {
		t.Fatalf("change password after reset: %+v %v", reactivated, err)
	}

	// active -> reset totp -> pending（只需重新綁定）
	if err := h.admin.ResetTOTP(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	h.assertSessionRevoked(t, reactivated.Token, "reset totp")
	row, _ := h.repo.FindByID(ctx, id)
	if row.Status != "pending" || row.TOTPConfirmed || row.TOTPSecretEnc != nil || row.TOTPLastStep.Valid {
		t.Fatalf("after reset totp %+v", row)
	}
	noTOTP, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password})
	if err != nil || noTOTP.Status != "pending" || noTOTP.MustChangePassword || noTOTP.TOTPBound {
		t.Fatalf("login after reset totp %+v %v", noTOTP, err)
	}
	setup, err := h.auth.SetupTOTP(ctx, h.session(t, noTOTP.Token))
	if err != nil {
		t.Fatal(err)
	}
	h.clock.advance(30 * time.Second)
	rebound, err := h.auth.ConfirmTOTP(ctx, h.session(t, noTOTP.Token), code(t, setup.Secret, h.clock.Now()))
	if err != nil || rebound.Status != "active" {
		t.Fatalf("rebind totp: %+v %v", rebound, err)
	}
	_, err = h.auth.SetupTOTP(ctx, h.session(t, rebound.Token))
	assertErr(t, err, merchant_auth_service.ErrTOTPAlreadyBound, "setup after bound")

	// suspended(active) -> reset password -> 仍停權，復權後為待啟用
	if err := h.admin.Suspend(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.admin.ResetPassword(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	if d, _ := h.admin.Get(ctx, id); d.Status != "suspended" || d.StatusBeforeSuspend != "pending" {
		t.Fatalf("reset while suspended %+v", d)
	}
	if err := h.admin.Resume(ctx, h.actorID, id); err != nil {
		t.Fatal(err)
	}
	if d, _ := h.admin.Get(ctx, id); d.Status != "pending" || !d.MustChangePassword {
		t.Fatalf("resume after reset while suspended %+v", d)
	}

	want := "create,suspend,resume,suspend,resume,reset_password,reset_totp,suspend,reset_password,resume"
	if got := strings.Join(h.logActions(t, id), ","); got != want {
		t.Fatalf("operation logs = %s, want %s", got, want)
	}
	assertErr(t, h.admin.Suspend(ctx, h.actorID, 0), ErrMerchantNotFound, "suspend unknown")
}

// TestMerchantFailureLockout 密碼錯誤與驗證碼錯誤共用帳號計數：連續 5 次鎖定 15 分鐘（鎖定期間正確密碼也拒絕），
// 計數存於資料庫；二次驗證確認失敗同樣計數。
func TestMerchantFailureLockout(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	created, req := h.createMerchant(t)
	email := merchant_auth_service.NormalizeEmail(req.LoginEmail)

	for i := 0; i < merchant_auth_service.MaxFailedAttempts; i++ {
		_, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: "wrong-password"})
		assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, fmt.Sprintf("failure %d", i+1))
	}
	_, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: created.TemporaryPassword})
	assertErr(t, err, merchant_auth_service.ErrTooManyAttempts, "correct password while locked")
	row, _ := h.repo.FindByID(ctx, created.ID)
	if !row.LockedUntil.Valid {
		t.Fatal("lock not persisted")
	}
	h.clock.advance(merchant_auth_service.LockDuration + time.Second)
	if _, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: created.TemporaryPassword}); err != nil {
		t.Fatalf("login after lock expiry: %v", err)
	}

	// 已綁定二次驗證後，錯誤驗證碼也累計並鎖定。
	password, secret, _ := h.activate(t, email, created.TemporaryPassword)
	for i := 0; i < merchant_auth_service.MaxFailedAttempts; i++ {
		_, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password, Code: "000001"})
		if code(t, secret, h.clock.Now()) == "000001" {
			t.Skip("random code collision")
		}
		assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, fmt.Sprintf("bad code %d", i+1))
	}
	h.clock.advance(30 * time.Second)
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password, Code: code(t, secret, h.clock.Now())})
	assertErr(t, err, merchant_auth_service.ErrTooManyAttempts, "valid code while locked")

	// 營運重設密碼解除鎖定。
	reset, err := h.admin.ResetPassword(ctx, h.actorID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	h.clock.advance(30 * time.Second)
	if _, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: reset.TemporaryPassword, Code: code(t, secret, h.clock.Now())}); err != nil {
		t.Fatalf("login after operator reset: %v", err)
	}

	// 二次驗證確認失敗也計數。
	other, otherReq := h.createMerchant(t)
	otherEmail := merchant_auth_service.NormalizeEmail(otherReq.LoginEmail)
	login, _ := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: otherEmail, Password: other.TemporaryPassword})
	changed, err := h.auth.ChangePassword(ctx, merchant_auth_service.ChangePasswordInput{
		Session: h.session(t, login.Token), CurrentPassword: other.TemporaryPassword, NewPassword: "n3w-" + unique("pw"),
	})
	if err != nil {
		t.Fatal(err)
	}
	otherSetup, err := h.auth.SetupTOTP(ctx, h.session(t, changed.Token))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < merchant_auth_service.MaxFailedAttempts; i++ {
		if code(t, otherSetup.Secret, h.clock.Now()) == "000001" {
			t.Skip("random code collision")
		}
		_, err := h.auth.ConfirmTOTP(ctx, h.session(t, changed.Token), "000001")
		assertErr(t, err, merchant_auth_service.ErrInvalidTOTPCode, fmt.Sprintf("bad confirm %d", i+1))
	}
	_, err = h.auth.ConfirmTOTP(ctx, h.session(t, changed.Token), code(t, otherSetup.Secret, h.clock.Now()))
	assertErr(t, err, merchant_auth_service.ErrTooManyAttempts, "confirm while locked")
}

// TestCreateMerchantValidationAndDuplicates 名稱與 Email 不分大小寫、去除空白後重複回 409；格式錯誤回 400。
func TestCreateMerchantValidationAndDuplicates(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	_, req := h.createMerchant(t)

	dupName := req
	dupName.Name = "  " + strings.ToLower(req.Name) + " "
	dupName.LoginEmail = unique("x") + "@example.com"
	_, err := h.admin.Create(ctx, h.actorID, dupName)
	assertErr(t, err, ErrNameTaken, "duplicate name")

	dupEmail := req
	dupEmail.Name = unique("另一商行")
	dupEmail.LoginEmail = strings.ToLower(strings.TrimSpace(req.LoginEmail))
	_, err = h.admin.Create(ctx, h.actorID, dupEmail)
	assertErr(t, err, ErrEmailTaken, "duplicate email")

	invalid := map[string]func(r *backend_interface.CreateMerchantRequest){
		"blank name":      func(r *backend_interface.CreateMerchantRequest) { r.Name = "  " },
		"blank entity":    func(r *backend_interface.CreateMerchantRequest) { r.LegalEntity = "" },
		"tax id 7 digits": func(r *backend_interface.CreateMerchantRequest) { r.TaxID = "1234567" },
		"tax id letters":  func(r *backend_interface.CreateMerchantRequest) { r.TaxID = "1234567a" },
		"blank contact":   func(r *backend_interface.CreateMerchantRequest) { r.ContactName = "" },
		"bad phone":       func(r *backend_interface.CreateMerchantRequest) { r.ContactPhone = "call me" },
		"bad email":       func(r *backend_interface.CreateMerchantRequest) { r.LoginEmail = "not-an-email" },
		"display name":    func(r *backend_interface.CreateMerchantRequest) { r.LoginEmail = "Owner <owner@example.com>" },
	}
	for name, mutate := range invalid {
		r := backend_interface.CreateMerchantRequest{
			Name: unique("v"), LegalEntity: "x", TaxID: "00000000", ContactName: "x",
			ContactPhone: "0912345678", LoginEmail: unique("v") + "@example.com",
		}
		mutate(&r)
		_, err := h.admin.Create(ctx, h.actorID, r)
		var appErr *apierrors.AppError
		if !errors.As(err, &appErr) || appErr.Code != 400 {
			t.Errorf("%s: got %v, want 400", name, err)
		}
	}
}

// TestMerchantAccountIsSeparateFromExistingUser 已有相同 email 的一般使用者時，開通仍建立獨立的 app_users 列；
// 商家帳號無法經 App 登入，一般使用者也無法以 App 帳密登入商家端。
func TestMerchantAccountIsSeparateFromExistingUser(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	email := unique("shared") + "@example.com"
	userPassword := "user-password-1"
	hash, _ := bcrypt.GenerateFromPassword([]byte(userPassword), bcrypt.MinCost)
	username := unique("u")
	var existingID int64
	if err := h.conn.QueryRowCtx(ctx, &existingID,
		`INSERT INTO app_users (username, password_hash, email) VALUES ($1, $2, $3) RETURNING id`,
		username, string(hash), email); err != nil {
		t.Fatal(err)
	}

	created, err := h.admin.Create(ctx, h.actorID, backend_interface.CreateMerchantRequest{
		Name: unique("獨立商行"), LegalEntity: "x", TaxID: "00000000", ContactName: "x",
		ContactPhone: "0912345678", LoginEmail: email,
	})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := h.repo.FindByID(ctx, created.ID)
	if row.AppUserID == existingID {
		t.Fatal("merchant linked to the existing user")
	}
	var appUser struct {
		Username     string  `db:"username"`
		PasswordHash string  `db:"password_hash"`
		Email        *string `db:"email"`
	}
	if err := h.conn.QueryRowCtx(ctx, &appUser, `SELECT username, password_hash, email FROM app_users WHERE id = $1`, row.AppUserID); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(appUser.Username, "merchant_") || appUser.PasswordHash != "!merchant" || appUser.Email != nil {
		t.Fatalf("unexpected merchant app user %+v", appUser)
	}

	// 商家帳號（以內部帳號或任何密碼）無法經 App 登入。
	for _, pw := range []string{created.TemporaryPassword, "!merchant", ""} {
		if out, err := h.appAuth.Login(ctx, auth_service.LoginInput{Username: appUser.Username, Password: pw}); err == nil {
			t.Fatalf("merchant obtained an App token: %+v", out)
		}
	}
	// 即使內部帳號的密碼雜湊被改成可用值，App 登入仍拒絕。
	if _, err := h.conn.ExecCtx(ctx, `UPDATE app_users SET password_hash = $2 WHERE id = $1`, row.AppUserID, string(hash)); err != nil {
		t.Fatal(err)
	}
	if out, err := h.appAuth.Login(ctx, auth_service.LoginInput{Username: appUser.Username, Password: userPassword}); err == nil {
		t.Fatalf("merchant obtained an App token after hash change: %+v", out)
	}
	// 一般使用者 App 登入不受影響，但其帳密無法登入商家端。
	if _, err := h.appAuth.Login(ctx, auth_service.LoginInput{Username: username, Password: userPassword}); err != nil {
		t.Fatalf("existing user app login: %v", err)
	}
	for _, id := range []string{username, email} {
		_, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: id, Password: userPassword})
		assertErr(t, err, merchant_auth_service.ErrInvalidCredentials, "app user on merchant login "+id)
	}
}

// TestMerchantListFilter 狀態篩選與分頁。
func TestMerchantListFilter(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()
	a, _ := h.createMerchant(t)
	b, _ := h.createMerchant(t)
	if err := h.admin.Suspend(ctx, h.actorID, b.ID); err != nil {
		t.Fatal(err)
	}
	suspended, err := h.admin.List(ctx, backend_interface.ListMerchantsRequest{Status: "suspended", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	found := map[int64]bool{}
	for _, m := range suspended.List {
		if m.Status != "suspended" {
			t.Fatalf("filter returned %s", m.Status)
		}
		found[m.ID] = true
	}
	if !found[b.ID] || found[a.ID] {
		t.Fatalf("suspended filter wrong: %v", found)
	}
	page, err := h.admin.List(ctx, backend_interface.ListMerchantsRequest{Limit: 1})
	if err != nil || len(page.List) != 1 || page.Total < 2 {
		t.Fatalf("paging: %+v %v", page, err)
	}
	_, err = h.admin.List(ctx, backend_interface.ListMerchantsRequest{Status: "deleted"})
	assertErr(t, err, ErrInvalidStatus, "invalid status filter")
}

// TestMerchantDisabledSettings 商家設定停用時，登入與開通、重設回 503；列表、詳情、停權、復權不受影響。
func TestMerchantDisabledSettings(t *testing.T) {
	enabled := newHarness(t, testSettings())
	created, req := enabled.createMerchant(t)

	h := newHarness(t, config.MerchantSettings{DisabledReason: "test"})
	ctx := context.Background()
	_, err := h.admin.Create(ctx, h.actorID, backend_interface.CreateMerchantRequest{
		Name: unique("停用"), LegalEntity: "x", TaxID: "00000000", ContactName: "x", ContactPhone: "0912345678",
		LoginEmail: unique("d") + "@example.com",
	})
	assertErr(t, err, merchant_auth_service.ErrMerchantUnavailable, "create when disabled")
	_, err = h.admin.ResetPassword(ctx, h.actorID, created.ID)
	assertErr(t, err, merchant_auth_service.ErrMerchantUnavailable, "reset password when disabled")
	assertErr(t, h.admin.ResetTOTP(ctx, h.actorID, created.ID), merchant_auth_service.ErrMerchantUnavailable, "reset totp when disabled")
	_, err = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: req.LoginEmail, Password: created.TemporaryPassword})
	assertErr(t, err, merchant_auth_service.ErrMerchantUnavailable, "login when disabled")
	if _, err := h.auth.ParseToken("x"); !errors.Is(err, merchant_auth_service.ErrMerchantUnavailable) {
		t.Fatalf("parse token when disabled: %v", err)
	}

	if _, err := h.admin.List(ctx, backend_interface.ListMerchantsRequest{}); err != nil {
		t.Fatalf("list when disabled: %v", err)
	}
	if _, err := h.admin.Get(ctx, created.ID); err != nil {
		t.Fatalf("get when disabled: %v", err)
	}
	if err := h.admin.Suspend(ctx, h.actorID, created.ID); err != nil {
		t.Fatalf("suspend when disabled: %v", err)
	}
	if err := h.admin.Resume(ctx, h.actorID, created.ID); err != nil {
		t.Fatalf("resume when disabled: %v", err)
	}
}

// TestMerchantConcurrentAttempts 並發的錯誤登入最多被接受 5 次判斷（其餘直接鎖定），
// 並發使用同一驗證碼登入只有一次成功（帳號列鎖定保證）。
func TestMerchantConcurrentAttempts(t *testing.T) {
	h := newHarness(t, testSettings())
	ctx := context.Background()

	created, req := h.createMerchant(t)
	email := merchant_auth_service.NormalizeEmail(req.LoginEmail)
	password, secret, _ := h.activate(t, email, created.TemporaryPassword)

	h.clock.advance(30 * time.Second)
	validCode := code(t, secret, h.clock.Now())
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: email, Password: password, Code: validCode})
		}(i)
	}
	close(start)
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("same code accepted %d times concurrently, want 1 (errs=%v)", succeeded, errs)
	}

	other, otherReq := h.createMerchant(t)
	otherEmail := merchant_auth_service.NormalizeEmail(otherReq.LoginEmail)
	const attempts = 20
	results := make([]error, attempts)
	start = make(chan struct{})
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, results[i] = h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: otherEmail, Password: "wrong-password"})
		}(i)
	}
	close(start)
	wg.Wait()
	judged := 0
	for _, err := range results {
		switch {
		case errors.Is(err, merchant_auth_service.ErrInvalidCredentials):
			judged++
		case errors.Is(err, merchant_auth_service.ErrTooManyAttempts):
		default:
			t.Fatalf("unexpected error %v", err)
		}
	}
	if judged != merchant_auth_service.MaxFailedAttempts {
		t.Fatalf("%d password guesses were evaluated, want %d", judged, merchant_auth_service.MaxFailedAttempts)
	}
	_, err := h.auth.Login(ctx, merchant_auth_service.LoginInput{Email: otherEmail, Password: other.TemporaryPassword})
	assertErr(t, err, merchant_auth_service.ErrTooManyAttempts, "correct password after concurrent lockout")
}
