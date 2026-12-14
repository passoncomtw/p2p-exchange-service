// App 手機號碼註冊與登入（issue #31）的 PostgreSQL 整合測試。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration（含 014）的拋棄式 PostgreSQL；未設定時略過。
// TEST_REDIS_ADDR 指向拋棄式 Redis，未設定時略過登入節流情境。
// 每個情境使用自己產生的號碼與帳號，不清除資料；斷言只針對該情境建立的資料。
package auth_service

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/crypto/bcrypt"

	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/database_module/postgresql"
)

func openIntegration(t *testing.T, rdbClient *rdb.Client) (AuthService, sqlx.SqlConn) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping PostgreSQL auth integration test")
	}
	logx.Disable()
	conn := postgresql.NewConn(dsn)
	svc := New(newTestConfig(), userrepo.New(conn), walletrepo.New(conn, nil), merchantrepo.New(conn), rdbClient)
	return svc, conn
}

// unusedPhone 產生一個資料庫中尚未使用的 09 開頭號碼。
func unusedPhone(t *testing.T, conn sqlx.SqlConn) string {
	t.Helper()
	for i := 0; i < 20; i++ {
		phone := fmt.Sprintf("09%08d", rand.IntN(100_000_000))
		var n int64
		if err := conn.QueryRowCtx(context.Background(), &n,
			`SELECT COUNT(*) FROM app_users WHERE phone = $1 OR username = $1`, phone); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return phone
		}
	}
	t.Fatal("cannot find unused phone")
	return ""
}

// internationalFormat 把 09xxxxxxxx 轉成 "+886 9xx-xxx-xxx"。
func internationalFormat(phone string) string {
	return "+886 " + phone[1:4] + "-" + phone[4:7] + "-" + phone[7:]
}

func countWallets(t *testing.T, conn sqlx.SqlConn, phone string) int64 {
	t.Helper()
	var n int64
	if err := conn.QueryRowCtx(context.Background(), &n,
		`SELECT COUNT(*) FROM wallets w JOIN app_users u ON u.id = w.user_id WHERE u.phone = $1 AND w.currency = 'USDT'`, phone); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestIntegrationPhoneRegisterAndLogin 合法號碼可註冊（不同寫法視為同號）並登入，重複號碼回 409。
func TestIntegrationPhoneRegisterAndLogin(t *testing.T) {
	svc, conn := openIntegration(t, nil)
	ctx := context.Background()
	phone := unusedPhone(t, conn)

	reg, err := svc.Register(ctx, RegisterInput{Phone: internationalFormat(phone), Password: testPassword, AgreedTerms: true})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if reg.Username != phone {
		t.Fatalf("帳號名應為正規化號碼 %q，實際 %q", phone, reg.Username)
	}

	var row struct {
		Username      string     `db:"username"`
		Phone         *string    `db:"phone"`
		TermsAgreedAt *time.Time `db:"terms_agreed_at"`
		PasswordHash  string     `db:"password_hash"`
	}
	if err := conn.QueryRowCtx(ctx, &row, `SELECT username, phone, terms_agreed_at, password_hash FROM app_users WHERE id = $1`, reg.UserID); err != nil {
		t.Fatal(err)
	}
	if row.Username != phone || row.Phone == nil || *row.Phone != phone || row.TermsAgreedAt == nil {
		t.Fatalf("unexpected row: %+v", row)
	}
	if time.Since(*row.TermsAgreedAt) > time.Minute {
		t.Fatalf("同意時間應為伺服器當下時間：%v", row.TermsAgreedAt)
	}
	if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(testPassword)) != nil {
		t.Fatal("寫入的密碼雜湊無法比對")
	}
	if n := countWallets(t, conn, phone); n != 1 {
		t.Fatalf("應建立 1 個 USDT 錢包，實際 %d", n)
	}

	for _, in := range []string{phone, "+886" + phone[1:], phone[:4] + " " + phone[4:7] + " " + phone[7:], "886" + phone[1:]} {
		out, err := svc.Login(ctx, LoginInput{Username: in, Password: testPassword})
		if err != nil {
			t.Fatalf("login %q: %v", in, err)
		}
		if out.UserID != reg.UserID {
			t.Fatalf("login %q 得到 uid %d，應為 %d", in, out.UserID, reg.UserID)
		}
	}
	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: "wrong-pass1"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("密碼錯誤應回 401，實際 %v", err)
	}

	for _, in := range []string{phone, phone[:4] + "-" + phone[4:7] + "-" + phone[7:]} {
		_, err := svc.Register(ctx, RegisterInput{Phone: in, Password: "other1234", AgreedTerms: true})
		if !errors.Is(err, ErrPhoneRegistered) {
			t.Fatalf("重複號碼 %q 應回 409，實際 %v", in, err)
		}
	}
	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: testPassword}); err != nil {
		t.Fatalf("重複註冊後原密碼應仍有效：%v", err)
	}
}

// TestIntegrationRegisterRejectsInvalidInput 密碼不符規則或未同意條款時不建立任何資料。
func TestIntegrationRegisterRejectsInvalidInput(t *testing.T) {
	svc, conn := openIntegration(t, nil)
	ctx := context.Background()
	phone := unusedPhone(t, conn)

	for _, in := range []RegisterInput{
		{Phone: phone, Password: "abcdefgh", AgreedTerms: true},
		{Phone: phone, Password: "12345678", AgreedTerms: true},
		{Phone: phone, Password: "abc1234", AgreedTerms: true},
		{Phone: phone, Password: testPassword, AgreedTerms: false},
	} {
		if _, err := svc.Register(ctx, in); err == nil {
			t.Fatalf("expected rejection for %+v", in)
		}
	}
	var n int64
	if err := conn.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM app_users WHERE phone = $1 OR username = $1`, phone); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("驗證失敗仍建立了 %d 筆使用者", n)
	}
}

// TestIntegrationConcurrentRegisterSamePhone 並發註冊同一號碼：一筆成功、其餘 409，且只有一個錢包。
func TestIntegrationConcurrentRegisterSamePhone(t *testing.T) {
	svc, conn := openIntegration(t, nil)
	phone := unusedPhone(t, conn)

	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Register(context.Background(), RegisterInput{Phone: phone, Password: testPassword, AgreedTerms: true})
		}(i)
	}
	close(start)
	wg.Wait()

	var ok, conflict int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrPhoneRegistered):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || conflict != workers-1 {
		t.Fatalf("expected 1 success and %d conflicts, got %d / %d", workers-1, ok, conflict)
	}
	var users int64
	if err := conn.QueryRowCtx(context.Background(), &users, `SELECT COUNT(*) FROM app_users WHERE phone = $1`, phone); err != nil {
		t.Fatal(err)
	}
	if users != 1 || countWallets(t, conn, phone) != 1 {
		t.Fatalf("expected 1 user and 1 wallet, got %d users / %d wallets", users, countWallets(t, conn, phone))
	}
}

// TestIntegrationLegacyAccountsStillLogIn 種子帳號與 username 非手機格式的既有帳號仍以帳號名登入，且不受 014 影響。
func TestIntegrationLegacyAccountsStillLogIn(t *testing.T) {
	svc, conn := openIntegration(t, nil)
	ctx := context.Background()

	// 002_seeds.sql 的種子帳號（密碼為刻意保留的預設值）。
	out, err := svc.Login(ctx, LoginInput{Username: "testdemo001", Password: "a12345678"})
	if err != nil {
		t.Fatalf("seed account login: %v", err)
	}
	var seedPhoneIsNull bool
	if err := conn.QueryRowCtx(ctx, &seedPhoneIsNull, `SELECT phone IS NULL FROM app_users WHERE id = $1`, out.UserID); err != nil {
		t.Fatal(err)
	}
	if !seedPhoneIsNull {
		t.Fatal("種子帳號不應被回填號碼")
	}

	username := fmt.Sprintf("legacy_%d", time.Now().UnixNano())
	hash, _ := bcrypt.GenerateFromPassword([]byte("legacy-pass"), bcrypt.MinCost)
	var id int64
	if err := conn.QueryRowCtx(ctx, &id, `INSERT INTO app_users (username, password_hash) VALUES ($1, $2) RETURNING id`, username, string(hash)); err != nil {
		t.Fatal(err)
	}
	// 舊帳號的密碼不受註冊密碼規則限制。
	out, err = svc.Login(ctx, LoginInput{Username: username, Password: "legacy-pass"})
	if err != nil || out.UserID != id || out.Username != username {
		t.Fatalf("legacy login: %+v %v", out, err)
	}
}

// TestIntegrationMerchantCannotLoginViaApp 商家專屬帳號即使密碼雜湊可比對，App 登入仍拒絕。
func TestIntegrationMerchantCannotLoginViaApp(t *testing.T) {
	svc, conn := openIntegration(t, nil)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var adminID, appUserID int64
	if err := conn.QueryRowCtx(ctx, &adminID,
		`INSERT INTO backend_users (username, name, password_hash, role, status) VALUES ($1, $1, 'x', 'super', 'active') RETURNING id`,
		"it31_admin_"+suffix); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	username := "merchant_" + suffix
	if err := conn.QueryRowCtx(ctx, &appUserID,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, $2) RETURNING id`, username, string(hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecCtx(ctx, `
		INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash, created_by)
		VALUES ($1, $2, 'x', '00000000', 'x', '0912345678', $3, 'x', $4)`,
		appUserID, "it31商行"+suffix, "it31_"+suffix+"@example.com", adminID); err != nil {
		t.Fatal(err)
	}
	if out, err := svc.Login(ctx, LoginInput{Username: username, Password: testPassword}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("商家帳號經 App 登入應回 401，實際 %+v %v", out, err)
	}
}

// TestIntegrationLoginThrottle 同一號碼 + IP 連續失敗 5 次後，第 6 次即使密碼正確也回 429。
func TestIntegrationLoginThrottle(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set; skipping Redis throttle integration test")
	}
	client := rdb.NewFromConfig(rdb.Config{Addr: addr})
	defer client.Close()
	svc, conn := openIntegration(t, client)
	ctx := context.Background()
	phone := unusedPhone(t, conn)
	if _, err := svc.Register(ctx, RegisterInput{Phone: phone, Password: testPassword, AgreedTerms: true}); err != nil {
		t.Fatal(err)
	}
	// 每次執行使用不同的來源識別，避免與前次執行殘留的計數互相影響。
	ip := fmt.Sprintf("it31-%d", time.Now().UnixNano())
	defer NewLoginThrottle(client).Reset(ctx, phone, ip)

	for i := 1; i <= loginMaxFailures; i++ {
		if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: "wrong-pass1", IP: ip}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("第 %d 次失敗應回 401，實際 %v", i, err)
		}
	}
	if _, err := svc.Login(ctx, LoginInput{Username: "+886" + phone[1:], Password: testPassword, IP: ip}); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("第 6 次應回 429，實際 %v", err)
	}
	if _, err := svc.Login(ctx, LoginInput{Username: phone, Password: testPassword, IP: ip + "-other"}); err != nil {
		t.Fatalf("不同 IP 不應被鎖：%v", err)
	}
}
