package postgresql

import (
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"
)

var Module = fx.Module("postgresql",
	fx.Provide(NewPostgreSQL),
)

type Config struct {
	DSN string
}

func NewPostgreSQL(cfg Config) sqlx.SqlConn {
	conn := NewConn(cfg.DSN)
	fmt.Println("postgresql is connected")
	return conn
}

// NewConn 建立套用本服務熔斷判斷規則的 PostgreSQL 連線。
func NewConn(dsn string) sqlx.SqlConn {
	return sqlx.NewSqlConn("pgx", dsn, sqlx.WithAcceptable(isAcceptable))
}
