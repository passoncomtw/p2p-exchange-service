package fiatdepositrepo

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	testBankCode       = "812"
	testVirtualAccount = "9103522175887271"
)

// recordingConnector 假的 database/sql 連線：記錄每次 Exec 的 SQL、參數與 context，回傳指定的異動筆數或錯誤，不連任何資料庫。
type recordingConnector struct {
	mu       sync.Mutex
	execs    []recordedExec
	affected int64
	err      error
}

type recordedExec struct {
	query string
	args  []any
	ctx   context.Context
}

func (c *recordingConnector) Connect(context.Context) (driver.Conn, error) {
	return &recordingConn{c: c}, nil
}
func (c *recordingConnector) Driver() driver.Driver { return recordingDriver{} }

func (c *recordingConnector) recorded() []recordedExec {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]recordedExec(nil), c.execs...)
}

type recordingDriver struct{}

func (recordingDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("recordingDriver: use sql.OpenDB with recordingConnector")
}

type recordingConn struct{ c *recordingConnector }

func (*recordingConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("recordingConn: prepare not supported")
}
func (*recordingConn) Close() error { return nil }
func (*recordingConn) Begin() (driver.Tx, error) {
	return nil, errors.New("recordingConn: tx not supported")
}

func (rc *recordingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	values := make([]any, len(args))
	for i, a := range args {
		values[i] = a.Value
	}
	rc.c.mu.Lock()
	defer rc.c.mu.Unlock()
	rc.c.execs = append(rc.c.execs, recordedExec{query: query, args: values, ctx: ctx})
	if rc.c.err != nil {
		return nil, rc.c.err
	}
	return driver.RowsAffected(rc.c.affected), nil
}

// newRecordingRepo 以假連線建立 go-zero SqlConn 與 repository（兩者共用同一個 *sql.DB）。
func newRecordingRepo(t *testing.T, affected int64, err error) (*recordingConnector, sqlx.SqlConn, FiatDepositRepository) {
	t.Helper()
	connector := &recordingConnector{affected: affected, err: err}
	db := sql.OpenDB(connector)
	t.Cleanup(func() { _ = db.Close() })
	conn := sqlx.NewSqlConnFromDB(db)
	return connector, conn, New(conn)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureAllLogs 攔截所有 logx 輸出（含 go-zero 框架的 SQL 語句、慢查詢與錯誤日誌），測試結束後關閉日誌。
func captureAllLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	logx.SetLevel(logx.InfoLevel)
	logx.SetWriter(logx.NewWriter(buf))
	t.Cleanup(logx.Disable)
	return buf
}

// containsToken 日誌是否含有獨立出現的 value（前後不接英數字或小數點，避免與時間戳記的毫秒或其他數字誤判）。
func containsToken(logs, value string) bool {
	return regexp.MustCompile(`(^|[^0-9A-Za-z.])` + regexp.QuoteMeta(value) + `($|[^0-9A-Za-z.])`).MatchString(logs)
}

func assertNoATMSecrets(t *testing.T, label, logs string) {
	t.Helper()
	if strings.Contains(logs, testVirtualAccount) || containsToken(logs, testBankCode) {
		t.Fatalf("%s: logs contain bank code or virtual account:\n%s", label, logs)
	}
}

type ctxKey struct{}

// TestRecordATMInfoNeverLogsParameters 取號寫入不經 go-zero sqlx：成功、影響 0 列與失敗時，所有日誌（含框架）都不含銀行代碼與虛擬帳號；
// 仍為單一條件式 UPDATE（pending、ATM、尚未取號），參數與 context 原樣傳給資料庫，回傳異動筆數。
// 對照組證明同一連線經 go-zero ExecCtx 執行時，框架確實會把參數值寫進日誌（攔截有效）。
func TestRecordATMInfoNeverLogsParameters(t *testing.T) {
	expireAt := time.Date(2026, 12, 13, 23, 59, 59, 0, time.FixedZone("Asia/Taipei", 8*60*60))

	t.Run("對照組：go-zero ExecCtx 會記錄參數值", func(t *testing.T) {
		_, conn, _ := newRecordingRepo(t, 1, nil)
		logs := captureAllLogs(t)
		if _, err := conn.ExecCtx(context.Background(),
			`UPDATE fiat_deposits SET bank_code = $2, virtual_account = $3 WHERE id = $1`, int64(42), testBankCode, testVirtualAccount); err != nil {
			t.Fatal(err)
		}
		out := logs.String()
		if !strings.Contains(out, testVirtualAccount) || !containsToken(out, testBankCode) {
			t.Fatalf("control: go-zero statement log not captured:\n%s", out)
		}
	})

	for _, tc := range []struct {
		name     string
		affected int64
		err      error
	}{
		{"寫入成功", 1, nil},
		{"影響 0 列", 0, nil},
		{"資料庫錯誤", 0, errors.New("driver failure")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connector, _, repo := newRecordingRepo(t, tc.affected, tc.err)
			logs := captureAllLogs(t)
			ctx := context.WithValue(context.Background(), ctxKey{}, tc.name)

			n, err := repo.RecordATMInfo(ctx, 42, testBankCode, testVirtualAccount, expireAt)
			if !errors.Is(err, tc.err) || n != tc.affected {
				t.Fatalf("RecordATMInfo = (%d, %v), want (%d, %v)", n, err, tc.affected, tc.err)
			}
			assertNoATMSecrets(t, tc.name, logs.String())

			execs := connector.recorded()
			if len(execs) != 1 {
				t.Fatalf("exec count = %d, want 1", len(execs))
			}
			got := execs[0]
			query := strings.Join(strings.Fields(got.query), " ")
			for _, want := range []string{
				"UPDATE fiat_deposits SET bank_code = $2, virtual_account = $3, payment_expire_at = $4,",
				"WHERE id = $1 AND status = 'pending' AND payment_method = 'atm' AND virtual_account IS NULL",
			} {
				if !strings.Contains(query, want) {
					t.Fatalf("query missing %q:\n%s", want, query)
				}
			}
			if want := []any{int64(42), testBankCode, testVirtualAccount, expireAt}; !reflect.DeepEqual(got.args, want) {
				t.Fatalf("args = %#v, want %#v", got.args, want)
			}
			if got.ctx.Value(ctxKey{}) != tc.name {
				t.Fatal("caller context not passed to the database")
			}
		})
	}
}

// TestRecordATMInfoOnlyExtendsDeadline 付款期限的寫入式只延長不縮短：取原 expires_at 與「繳費期限加 60 分鐘、上限現在加 3 天」的較大者。
// 實際資料庫上的行為（過去的繳費期限不縮短 expires_at）由整合測試 TestFiatDepositPaymentInfoKeepsLongerDeadline 驗證。
func TestRecordATMInfoOnlyExtendsDeadline(t *testing.T) {
	connector, _, repo := newRecordingRepo(t, 1, nil)
	if _, err := repo.RecordATMInfo(context.Background(), 42, testBankCode, testVirtualAccount, time.Now()); err != nil {
		t.Fatal(err)
	}
	execs := connector.recorded()
	if len(execs) != 1 {
		t.Fatalf("exec count = %d, want 1", len(execs))
	}
	query := strings.Join(strings.Fields(execs[0].query), " ")
	want := "expires_at = GREATEST(expires_at, LEAST($4::timestamptz + interval '60 minutes', NOW() + interval '3 days')),"
	if !strings.Contains(query, want) {
		t.Fatalf("query missing %q:\n%s", want, query)
	}
}
