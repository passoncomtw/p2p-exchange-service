package walletflow

// 本套件會修改全域單列的 system_settings、掃描全庫的逾期訂單，與其他套件平行執行時會互相干擾，
// 因此在 TEST_DATABASE_DSN 所在的伺服器上建立套件專用的暫時資料庫，結束後刪除。

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/migrations"
)

// TestMain 關閉 go-zero 的 SQL 日誌，讓失敗訊息不被每條 SQL 淹沒；有設定資料庫時改指向暫時資料庫。
func TestMain(m *testing.M) {
	logx.Disable()
	os.Exit(runWithScratchDatabase(m))
}

func runWithScratchDatabase(m *testing.M) int {
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		return m.Run()
	}
	scratchDSN, drop, err := createScratchDatabase(context.Background(), dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create scratch database: %v\n", err)
		return 1
	}
	defer drop()
	if err := os.Setenv(dsnEnv, scratchDSN); err != nil {
		fmt.Fprintf(os.Stderr, "set %s: %v\n", dsnEnv, err)
		return 1
	}
	return m.Run()
}

func createScratchDatabase(ctx context.Context, dsn string) (scratchDSN string, drop func(), err error) {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		return "", nil, fmt.Errorf("%s must be a URL: %v", dsnEnv, err)
	}
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", nil, err
	}
	name := fmt.Sprintf("walletflow_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(ctx)
		return "", nil, err
	}
	drop = func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			fmt.Fprintf(os.Stderr, "drop scratch database %s: %v\n", name, err)
		}
		_ = admin.Close(ctx)
	}
	u.Path = "/" + name
	if err := applyMigrations(ctx, u.String()); err != nil {
		drop()
		return "", nil, err
	}
	return u.String(), drop, nil
}

func applyMigrations(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	// fs.Glob 回傳的檔名已依字典序排列，即 migration 編號順序。
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return err
	}
	for _, file := range files {
		sql, err := fs.ReadFile(migrations.FS, file)
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply %s: %w", file, err)
		}
	}
	return nil
}
