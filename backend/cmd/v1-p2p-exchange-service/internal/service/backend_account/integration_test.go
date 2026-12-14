package backend_account_service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/database_module/postgresql"
)

// integrationDSNEnv 指向已套用 migrations 的拋棄式 PostgreSQL。未設定時略過。
// 測試只新增並在結束時刪除自己建立的帳號，不動其他資料。
const integrationDSNEnv = "BACKEND_ADMIN_IT_DSN"

func openIntegrationRepo(t *testing.T) (backenduserrepo.BackendUserRepository, sqlx.SqlConn) {
	t.Helper()
	dsn := os.Getenv(integrationDSNEnv)
	if dsn == "" {
		t.Skipf("%s not set; skipping PostgreSQL integration test", integrationDSNEnv)
	}
	conn := postgresql.NewConn(dsn)
	return backenduserrepo.New(conn), conn
}

func createSuper(t *testing.T, repo backenduserrepo.BackendUserRepository, conn sqlx.SqlConn, prefix string) int64 {
	t.Helper()
	username := fmt.Sprintf("it_%s_%d", prefix, time.Now().UnixNano())
	id, err := repo.Create(context.Background(), &entity.BackendUser{
		Username: username, Name: username, PasswordHash: "x", Role: "super", Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecCtx(context.Background(), `DELETE FROM backend_users WHERE id = $1`, id)
	})
	return id
}

// TestConcurrentCrossDemotionKeepsAnActiveSuper 兩位超級管理員同時互相停用或降級：
// 交易先鎖定啟用中超級管理員集合，後到的交易看到操作人已失去資格而被拒絕，
// 因此恰好一個請求成功，且兩人之中至少一位仍是啟用中的超級管理員。
func TestConcurrentCrossDemotionKeepsAnActiveSuper(t *testing.T) {
	repo, conn := openIntegrationRepo(t)
	svc := New(repo)
	a := createSuper(t, repo, conn, "a")
	b := createSuper(t, repo, conn, "b")

	variants := []func(actor, target int64) UpdateAdminInput{
		func(actor, target int64) UpdateAdminInput {
			return UpdateAdminInput{ActorID: actor, TargetID: target, Status: "disabled"}
		},
		func(actor, target int64) UpdateAdminInput {
			return UpdateAdminInput{ActorID: actor, TargetID: target, Role: "cs"}
		},
	}
	for round := 0; round < 20; round++ {
		build := variants[round%len(variants)]
		for _, id := range []int64{a, b} {
			if _, err := conn.ExecCtx(context.Background(),
				`UPDATE backend_users SET role = 'super', status = 'active' WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
		}

		start := make(chan struct{})
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, pair := range [][2]int64{{a, b}, {b, a}} {
			wg.Add(1)
			go func(i int, actor, target int64) {
				defer wg.Done()
				<-start
				errs[i] = svc.UpdateAdmin(context.Background(), build(actor, target))
			}(i, pair[0], pair[1])
		}
		close(start)
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, apierrors.ErrForbidden):
			default:
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}
		if succeeded != 1 {
			t.Fatalf("round %d: %d requests succeeded, want exactly 1 (errs=%v)", round, succeeded, errs)
		}

		var remaining int64
		if err := conn.QueryRowCtx(context.Background(), &remaining,
			`SELECT COUNT(*) FROM backend_users WHERE id IN ($1, $2) AND role = 'super' AND status = 'active'`, a, b); err != nil {
			t.Fatal(err)
		}
		if remaining != 1 {
			t.Fatalf("round %d: %d active supers remain among the pair, want 1", round, remaining)
		}
	}
}

// TestUpdateAccessBumpsTokenVersion 角色或狀態變更會遞增 token_version（撤銷既有 token），無變更則不遞增。
func TestUpdateAccessBumpsTokenVersion(t *testing.T) {
	repo, conn := openIntegrationRepo(t)
	svc := New(repo)
	actor := createSuper(t, repo, conn, "actor")
	target := createSuper(t, repo, conn, "target")

	before, _ := repo.FindByID(context.Background(), target)
	if err := svc.UpdateAdmin(context.Background(), UpdateAdminInput{ActorID: actor, TargetID: target, Role: "super"}); err != nil {
		t.Fatal(err)
	}
	unchanged, _ := repo.FindByID(context.Background(), target)
	if unchanged.TokenVersion != before.TokenVersion {
		t.Fatal("no-op update must not revoke tokens")
	}
	if err := svc.UpdateAdmin(context.Background(), UpdateAdminInput{ActorID: actor, TargetID: target, Role: "finance"}); err != nil {
		t.Fatal(err)
	}
	after, _ := repo.FindByID(context.Background(), target)
	if after.Role != "finance" || after.TokenVersion != before.TokenVersion+1 {
		t.Fatalf("expected role change and token version bump, got %+v", after)
	}

	out, err := svc.ResetPassword(context.Background(), actor, target)
	if err != nil {
		t.Fatal(err)
	}
	reset, _ := repo.FindByID(context.Background(), target)
	if !reset.MustChangePassword || reset.TokenVersion != after.TokenVersion+1 || reset.PasswordHash == out.TemporaryPassword {
		t.Fatalf("unexpected state after reset %+v", reset)
	}
}
