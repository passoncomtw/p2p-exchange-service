package orderrepo

import (
	"context"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"p2p-exchange/pkg/database_module/postgresql"
)

func TestIntegrationListByEveryRole(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN 未設定")
	}
	repo := &orderRepository{db: postgresql.NewConn(dsn)}

	for _, role := range []string{"", "buyer", "seller"} {
		for _, status := range []string{"", "paid"} {
			if _, err := repo.List(context.Background(), 1, role, status, 20, 0); err != nil {
				t.Errorf("role=%q status=%q: %v", role, status, err)
			}
		}
	}
}
