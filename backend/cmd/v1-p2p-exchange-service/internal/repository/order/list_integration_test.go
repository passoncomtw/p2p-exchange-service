package orderrepo

import (
	"context"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestIntegrationListByEveryRole(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN 未設定")
	}
	repo := &orderRepository{db: sqlx.NewSqlConn("pgx", dsn)}

	for _, role := range []string{"", "buyer", "seller", "owner"} {
		for _, statuses := range [][]string{nil, {"paid"}, {"matched", "paid"}} {
			if _, err := repo.List(context.Background(), 1, role, statuses, 20, 0); err != nil {
				t.Errorf("role=%q statuses=%v: %v", role, statuses, err)
			}
		}
	}
}
