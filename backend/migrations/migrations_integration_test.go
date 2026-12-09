// 014_app_user_phone.sql 的回填與中止條件整合測試。
//
// 環境變數 TEST_DATABASE_DSN 指向拋棄式 PostgreSQL；未設定時略過。測試以該連線另建一個暫時資料庫，
// 依序套用 001-013、放入測試資料後再套用 014（與 cmd/migrate 相同：pgx 無參數 Exec，整檔為單一 simple query），
// 結束時刪除該暫時資料庫，不動 TEST_DATABASE_DSN 指向的資料庫內容。
package migrations_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"p2p-exchange/migrations"
)

const migration014 = "014_app_user_phone.sql"

// newScratchDatabase 建立暫時資料庫並套用 014 之前的所有 migration。
func newScratchDatabase(t *testing.T) *pgx.Conn {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping migration integration test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("mig014_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = name
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close(ctx)
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
			t.Logf("drop scratch database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, f := range files {
		if f >= migration014 {
			break
		}
		applyFile(t, conn, f)
	}
	return conn
}

func applyFile(t *testing.T, conn *pgx.Conn, name string) {
	t.Helper()
	if err := execFile(conn, name); err != nil {
		t.Fatalf("apply %s: %v", name, err)
	}
}

func execFile(conn *pgx.Conn, name string) error {
	sql, err := fs.ReadFile(migrations.FS, name)
	if err != nil {
		return err
	}
	_, err = conn.Exec(context.Background(), string(sql))
	return err
}

func mustExec(t *testing.T, conn *pgx.Conn, sql string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func insertUser(t *testing.T, conn *pgx.Conn, username string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(context.Background(),
		`INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func phoneColumnExists(t *testing.T, conn *pgx.Conn) bool {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM information_schema.columns
		 WHERE table_name = 'app_users' AND column_name IN ('phone', 'terms_agreed_at')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

// TestMigration014AbortsOnAmbiguousUsernames 非商家帳號的 username 近似手機號碼但不是 09xxxxxxxx 時，
// 014 必須整檔中止、schema 不變；移除這些帳號後即可套用。
func TestMigration014AbortsOnAmbiguousUsernames(t *testing.T) {
	conn := newScratchDatabase(t)

	for _, username := range []string{"912345678", "+886912345678", "886912345678", "0912-345-678", "0912 345 678", "+886 912-345-678"} {
		t.Run(username, func(t *testing.T) {
			id := insertUser(t, conn, username)
			defer mustExec(t, conn, `DELETE FROM app_users WHERE id = $1`, id)

			err := execFile(conn, migration014)
			if err == nil || !strings.Contains(err.Error(), "014_app_user_phone aborted: 1 ") {
				t.Fatalf("expected abort with count 1, got %v", err)
			}
			if phoneColumnExists(t, conn) {
				t.Fatal("014 中止後 schema 不應改變")
			}
		})
	}

	applyFile(t, conn, migration014)
	if !phoneColumnExists(t, conn) {
		t.Fatal("移除近似號碼帳號後 014 應可套用")
	}
}

// TestMigration014Backfill 回填僅限非商家且 username 完全符合 09xxxxxxxx 的帳號；種子帳號與其他帳號不變，
// 商家帳號即使 username 近似號碼也不影響套用。
func TestMigration014Backfill(t *testing.T) {
	conn := newScratchDatabase(t)
	ctx := context.Background()

	phoneUser := insertUser(t, conn, "0911111111")
	plainUser := insertUser(t, conn, "alice")
	digitsUser := insertUser(t, conn, "0911111111999") // 長度不符
	merchantExact := insertUser(t, conn, "0922222222")
	merchantLike := insertUser(t, conn, "+886933333333")

	var adminID int64
	if err := conn.QueryRow(ctx,
		`INSERT INTO backend_users (username, name, password_hash, role, status) VALUES ('mig014_admin', 'x', 'x', 'super', 'active') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{merchantExact, merchantLike} {
		mustExec(t, conn, `
			INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash, created_by)
			VALUES ($1, $2, 'x', '00000000', 'x', '0912345678', $3, 'x', $4)`,
			id, fmt.Sprintf("商行%d", i), fmt.Sprintf("m%d@example.com", i), adminID)
	}

	applyFile(t, conn, migration014)

	rows, err := conn.Query(ctx, `SELECT id, username, phone, terms_agreed_at IS NOT NULL FROM app_users ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]*string{}
	seeds := map[string]*string{}
	for rows.Next() {
		var id int64
		var username string
		var phone *string
		var agreed bool
		if err := rows.Scan(&id, &username, &phone, &agreed); err != nil {
			t.Fatal(err)
		}
		if agreed {
			t.Fatalf("既有帳號 %s 不應有同意時間", username)
		}
		got[id] = phone
		seeds[username] = phone
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if p := got[phoneUser]; p == nil || *p != "0911111111" {
		t.Fatalf("符合格式的非商家帳號應回填，實際 %v", p)
	}
	for _, id := range []int64{plainUser, digitsUser, merchantExact, merchantLike} {
		if got[id] != nil {
			t.Fatalf("帳號 %d 不應回填，實際 %s", id, *got[id])
		}
	}
	for _, seed := range []string{"testdemo001", "testdemo002", "testdemo003", "seller001", "buyer001"} {
		p, ok := seeds[seed]
		if !ok || p != nil {
			t.Fatalf("種子帳號 %s 應存在且不回填（exists=%v）", seed, ok)
		}
	}

	// 約束：格式與唯一性。
	if _, err := conn.Exec(ctx, `UPDATE app_users SET phone = '912345678' WHERE id = $1`, plainUser); err == nil {
		t.Fatal("phone 格式約束未生效")
	}
	if _, err := conn.Exec(ctx, `UPDATE app_users SET phone = '0911111111' WHERE id = $1`, plainUser); err == nil {
		t.Fatal("phone 唯一約束未生效")
	}
}
