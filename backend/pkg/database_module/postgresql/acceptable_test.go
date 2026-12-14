package postgresql

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	apierrors "p2p-exchange/internal/errors"
)

func TestIsAcceptable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"業務拒絕", apierrors.New(400, "rejected"), true},
		{"領域錯誤", errors.New("phone already registered"), true},
		{"唯一約束衝突", &pgconn.PgError{Code: "23505"}, true},
		{"檢查約束衝突", fmt.Errorf("update wallet: %w", &pgconn.PgError{Code: "23514"}), true},
		{"死結", &pgconn.PgError{Code: "40P01"}, true},
		{"內部錯誤回應", apierrors.ErrInternal, false},
		{"連線數已滿", &pgconn.PgError{Code: "53300"}, false},
		{"資料庫關閉中", &pgconn.PgError{Code: "57P01"}, false},
		{"網路錯誤", &net.OpError{Op: "dial", Err: errors.New("connection refused")}, false},
		{"壞掉的連線", driver.ErrBadConn, false},
		{"連線中斷", fmt.Errorf("read: %w", io.ErrUnexpectedEOF), false},
		{"逾時", context.DeadlineExceeded, false},
	}
	for _, c := range cases {
		if got := isAcceptable(c.err); got != c.want {
			t.Errorf("%s: isAcceptable(%v) = %v, want %v", c.name, c.err, got, c.want)
		}
	}
}

// TestRejectedTransactionsDoNotOpenBreaker 大量業務拒絕之後，同一連線的其他請求仍可執行。
func TestRejectedTransactionsDoNotOpenBreaker(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping PostgreSQL breaker integration test")
	}
	conn := NewConn(dsn)
	rejected := apierrors.New(400, "rejected")
	for i := range 100 {
		err := conn.TransactCtx(context.Background(), func(context.Context, sqlx.Session) error { return rejected })
		if !errors.Is(err, rejected) {
			t.Fatalf("transaction %d: %v", i, err)
		}
	}
	var one int
	if err := conn.QueryRowCtx(context.Background(), &one, `SELECT 1`); err != nil {
		t.Fatalf("query after rejected transactions: %v", err)
	}
}
