// UpdatePushToken 的 PostgreSQL 整合測試：同一推播 token 只能綁定在一位使用者身上。
//
// 環境變數 TEST_DATABASE_DSN 指向已套用全部 migration 的拋棄式 PostgreSQL；未設定時略過。
// 每個情境使用自己產生的帳號與 token，不清除資料；斷言只針對該情境建立的資料。
package userrepo

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/pkg/database_module/postgresql"
)

func openPushTokenIntegration(t *testing.T) (UserRepository, sqlx.SqlConn) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping PostgreSQL push token integration test")
	}
	logx.Disable()
	conn := postgresql.NewConn(dsn)
	return New(conn), conn
}

// createPushTokenTestUser 建立一位測試專用使用者並回傳 ID。
func createPushTokenTestUser(t *testing.T, conn sqlx.SqlConn) int64 {
	t.Helper()
	var id int64
	username := fmt.Sprintf("pt_%d", rand.Int64N(1_000_000_000_000))
	if err := conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'not-a-real-hash') RETURNING id`, username); err != nil {
		t.Fatal(err)
	}
	return id
}

func uniquePushToken() string {
	return fmt.Sprintf("ExponentPushToken[it-%d]", rand.Int64N(1_000_000_000_000))
}

// pushTokenHolders 回傳目前持有該 token 的使用者 ID。
func pushTokenHolders(t *testing.T, conn sqlx.SqlConn, token string) []int64 {
	t.Helper()
	var ids []int64
	if err := conn.QueryRowsCtx(context.Background(), &ids,
		`SELECT id FROM app_users WHERE expo_push_token = $1 ORDER BY id`, token); err != nil {
		t.Fatal(err)
	}
	return ids
}

// TestIntegrationPushTokenMovesToLatestAccount 重現情境：同一台裝置先登入 A、再切換成 B。
// 修正前 A 與 B 都持有同一 token，A 的訂單通知仍會推到這台由 B 使用的裝置。
func TestIntegrationPushTokenMovesToLatestAccount(t *testing.T) {
	repo, conn := openPushTokenIntegration(t)
	ctx := context.Background()
	userA := createPushTokenTestUser(t, conn)
	userB := createPushTokenTestUser(t, conn)
	token := uniquePushToken()

	if err := repo.UpdatePushToken(ctx, userA, token); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdatePushToken(ctx, userB, token); err != nil {
		t.Fatal(err)
	}

	holders := pushTokenHolders(t, conn, token)
	if len(holders) != 1 || holders[0] != userB {
		t.Fatalf("token 應只綁定在 B(%d)，實際持有者 %v", userB, holders)
	}
	if got, err := repo.GetPushToken(ctx, userB); err != nil || got != token {
		t.Fatalf("B 應讀得到自己的推播 token，實際為 %q，錯誤 %v", got, err)
	}
	got, err := repo.GetPushToken(ctx, userA)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("A 的推播 token 應已清除，實際為 %q", got)
	}
}

// TestIntegrationPushTokenReRegisterKeepsOwner 同一使用者重複註冊同一 token 仍保留綁定。
func TestIntegrationPushTokenReRegisterKeepsOwner(t *testing.T) {
	repo, conn := openPushTokenIntegration(t)
	ctx := context.Background()
	user := createPushTokenTestUser(t, conn)
	token := uniquePushToken()

	for range 2 {
		if err := repo.UpdatePushToken(ctx, user, token); err != nil {
			t.Fatal(err)
		}
	}

	holders := pushTokenHolders(t, conn, token)
	if len(holders) != 1 || holders[0] != user {
		t.Fatalf("token 應綁定在 %d，實際持有者 %v", user, holders)
	}
}

// TestIntegrationConcurrentPushTokenRegistration 多個帳號同時註冊同一 token，最後只能剩一位持有者。
func TestIntegrationConcurrentPushTokenRegistration(t *testing.T) {
	repo, conn := openPushTokenIntegration(t)
	token := uniquePushToken()

	const workers = 8
	users := make([]int64, workers)
	for i := range users {
		users[i] = createPushTokenTestUser(t, conn)
	}

	var wg sync.WaitGroup
	errs := make([]error, workers)
	start := make(chan struct{})
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = repo.UpdatePushToken(context.Background(), users[i], token)
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("user %d: %v", users[i], err)
		}
	}
	holders := pushTokenHolders(t, conn, token)
	if len(holders) != 1 {
		t.Fatalf("並發註冊後應只剩一位持有者，實際 %v", holders)
	}
}
