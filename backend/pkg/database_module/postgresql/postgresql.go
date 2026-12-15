package postgresql

import (
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"
)

var Module = fx.Module("postgresql",
	fx.Provide(NewPostgreSQL),
)

const (
	maxOpenConns = 64
	maxIdleConns = 64
	// connMaxLifetime 連線最長存活時間。go-zero 預設 1 分鐘，對遠端資料庫（Neon us-east-2）
	// 每分鐘都要重做 TLS 與密碼驗證，單次可達 1~2 秒，因此拉長為 30 分鐘。
	connMaxLifetime = 30 * time.Minute
)

type Config struct {
	DSN string
}

var (
	poolsMu sync.Mutex
	pools   = map[string]*sql.DB{}
)

func NewPostgreSQL(cfg Config) sqlx.SqlConn {
	conn := NewConn(cfg.DSN)
	fmt.Println("postgresql is connected")
	return conn
}

// NewConn 建立套用本服務熔斷判斷規則的 PostgreSQL 連線；同一個 DSN 共用同一個連線池。
func NewConn(dsn string) sqlx.SqlConn {
	return sqlx.NewSqlConnFromDB(pool(dsn), sqlx.WithAcceptable(isAcceptable))
}

func pool(dsn string) *sql.DB {
	poolsMu.Lock()
	defer poolsMu.Unlock()
	if db, ok := pools[dsn]; ok {
		return db
	}
	// sql.Open 不會建立連線，只在 driver 未註冊時回錯；pgx 已由上方 import 註冊。
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		panic(fmt.Sprintf("postgresql: open pool: %v", err))
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxIdleConns)
	db.SetConnMaxLifetime(connMaxLifetime)
	pools[dsn] = db
	return db
}
