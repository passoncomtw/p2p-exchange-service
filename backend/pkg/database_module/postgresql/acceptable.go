package postgresql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"

	apierrors "p2p-exchange/internal/errors"
)

// unhealthySQLStateClasses 代表資料庫本身異常的 SQLSTATE 類別：
// 08 連線異常、53 資源不足、57 操作中止（關機、逾時）、58 系統錯誤、XX 內部錯誤。
var unhealthySQLStateClasses = map[string]bool{"08": true, "53": true, "57": true, "58": true, "XX": true}

// isAcceptable 回報錯誤發生時資料庫是否仍健康，健康者不計入 go-zero 熔斷器的失敗次數。
// 熔斷器由整個連線共用，業務拒絕、唯一約束衝突等預期中的錯誤若計入失敗，會讓其他請求一併被拒絕。
func isAcceptable(err error) bool {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr.Code < http.StatusInternalServerError
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return len(pgErr.Code) < 2 || !unhealthySQLStateClasses[pgErr.Code[:2]]
	}
	return !isConnectionError(err)
}

func isConnectionError(err error) bool {
	var netErr net.Error
	var connectErr *pgconn.ConnectError
	if errors.As(err, &netErr) || errors.As(err, &connectErr) {
		return true
	}
	for _, target := range []error{driver.ErrBadConn, sql.ErrConnDone, io.EOF, io.ErrUnexpectedEOF, context.DeadlineExceeded} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
