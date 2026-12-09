package cryptodepositrepo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// ErrDuplicateTxHash 代表同一筆鏈上交易轉入同一收款地址的記錄已存在
// （違反 crypto_deposits 的 UNIQUE(tx_hash, deposit_address)）。
// 交易內的 INSERT 一旦違反約束，整個交易已被 PostgreSQL 標記為 abort，
// 無法在同一交易內改查既有記錄，因此 CreateInTx 只能把這個錯誤往上拋，
// 由呼叫端判斷為「該筆充值已被處理」並放棄本次入帳。
var ErrDuplicateTxHash = errors.New("crypto deposit for this tx_hash and deposit address already exists")

const (
	// uniqueViolationCode PostgreSQL unique_violation 的 SQLSTATE。
	uniqueViolationCode = "23505"
	// txHashDepositAddressConstraint 充值冪等鍵的約束名稱（migration 023）。
	txHashDepositAddressConstraint = "crypto_deposits_tx_hash_deposit_address_key"
)

// defaultPendingLimit ListPending 未指定（或給了非正數）limit 時的預設上限。
const defaultPendingLimit = 100

// cryptoDepositColumns 查詢共用欄位；amount 以 ::text 取出避免浮點誤差。
const cryptoDepositColumns = `id, order_no, user_id, currency, amount::text, tx_hash, deposit_address, from_address, memo, status, confirmed_at, created_at, updated_at`

// CryptoDepositRepository 存取 crypto_deposits 表（鏈上 USDT 充值記錄）、熱錢包掃描游標與無法入帳紀錄。
type CryptoDepositRepository interface {
	// CreateInTx 在呼叫端傳入的交易 session 內建立記錄，供「建立即已確認、需同時入帳」的路徑使用。
	// 同一 tx_hash 與 deposit_address 已存在時回傳包裝 ErrDuplicateTxHash 的錯誤，交易須整筆回滾
	// （不可在同一交易內續作查詢）；訂單編號重複等其他衝突回傳一般錯誤，由呼叫端下輪重試。
	CreateInTx(ctx context.Context, session sqlx.Session, d *entity.CryptoDeposit) (*entity.CryptoDeposit, error)
	// FindByTxHashAndAddress 依鏈上交易雜湊與收款地址（熱錢包為空字串）查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByTxHashAndAddress(ctx context.Context, txHash, depositAddress string) (*entity.CryptoDeposit, error)
	// ListPending 取出待確認的充值記錄（建立時間由舊到新），limit <= 0 時使用預設上限。
	ListPending(ctx context.Context, limit int) ([]*entity.CryptoDeposit, error)
	// ListByUserID 分頁查詢使用者的充值記錄，依建立時間新到舊排序。
	ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.CryptoDeposit, error)
	// CountByUserID 回傳使用者充值記錄總筆數。
	CountByUserID(ctx context.Context, userID int64) (int64, error)
	// ConfirmInTx 在呼叫端傳入的交易 session 內把狀態由 pending 轉為 confirmed，回傳異動筆數。
	// 回傳 0 代表該筆已被其他流程確認過，呼叫端必須視為冪等成功並「不再入帳」，
	// 否則同一筆充值會被重複計入餘額。
	ConfirmInTx(ctx context.Context, session sqlx.Session, id int64, confirmedAt time.Time) (int64, error)

	// ListForAdmin 後台鏈上充值列表：依狀態篩選（status 為空代表全部），建立時間新到舊排序，含使用者帳號。
	ListForAdmin(ctx context.Context, status string, limit, offset int64) ([]*entity.CryptoDepositAdminRow, error)
	// CountForAdmin 回傳後台鏈上充值列表在該狀態篩選下的總筆數。
	CountForAdmin(ctx context.Context, status string) (int64, error)

	// RecordAnomaly 記錄一筆無法自動入帳的轉入；同一 (tx_hash, to_address, reason) 已存在時不重複寫入。
	RecordAnomaly(ctx context.Context, a *entity.CryptoDepositAnomaly) error
	// GetScanCursor 讀取指定名稱的掃描游標（區塊時間毫秒）；不存在時 found 為 false。
	GetScanCursor(ctx context.Context, name string) (cursorMs int64, found bool, err error)
	// SaveScanCursor 寫入指定名稱的掃描游標並把最後掃描時間設為現在。
	SaveScanCursor(ctx context.Context, name string, cursorMs int64) error
}

type cryptoDepositRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) CryptoDepositRepository {
	return &cryptoDepositRepository{db: db}
}

// uniqueViolationConstraint 錯誤為 PostgreSQL unique_violation 時回傳約束名稱與 true。
func uniqueViolationConstraint(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		return pgErr.ConstraintName, true
	}
	return "", false
}

const insertCryptoDepositSQL = `INSERT INTO crypto_deposits
		 (order_no, user_id, currency, amount, tx_hash, deposit_address, from_address, memo, status, confirmed_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING ` + cryptoDepositColumns

func (r *cryptoDepositRepository) CreateInTx(ctx context.Context, session sqlx.Session, d *entity.CryptoDeposit) (*entity.CryptoDeposit, error) {
	if d.OrderNo == "" {
		return nil, errors.New("crypto deposit order_no is required")
	}
	var created entity.CryptoDeposit
	err := session.QueryRowCtx(ctx, &created, insertCryptoDepositSQL,
		d.OrderNo, d.UserID, d.Currency, d.Amount, d.TxHash, d.DepositAddress, d.FromAddress, d.Memo, d.Status, d.ConfirmedAt,
	)
	if err != nil {
		if constraint, ok := uniqueViolationConstraint(err); ok && constraint == txHashDepositAddressConstraint {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateTxHash, d.TxHash)
		}
		return nil, err
	}
	return &created, nil
}

func (r *cryptoDepositRepository) FindByTxHashAndAddress(ctx context.Context, txHash, depositAddress string) (*entity.CryptoDeposit, error) {
	var d entity.CryptoDeposit
	err := r.db.QueryRowCtx(ctx, &d,
		`SELECT `+cryptoDepositColumns+` FROM crypto_deposits WHERE tx_hash = $1 AND deposit_address = $2`,
		txHash, depositAddress,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *cryptoDepositRepository) ListPending(ctx context.Context, limit int) ([]*entity.CryptoDeposit, error) {
	if limit <= 0 {
		limit = defaultPendingLimit
	}
	var rows []*entity.CryptoDeposit
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+cryptoDepositColumns+` FROM crypto_deposits
		 WHERE status = 'pending' ORDER BY created_at ASC LIMIT $1`,
		limit,
	)
	return rows, err
}

func (r *cryptoDepositRepository) ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.CryptoDeposit, error) {
	var rows []*entity.CryptoDeposit
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+cryptoDepositColumns+` FROM crypto_deposits
		 WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`,
		userID, limit, offset,
	)
	return rows, err
}

func (r *cryptoDepositRepository) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM crypto_deposits WHERE user_id = $1`,
		userID,
	)
	return count, err
}

func (r *cryptoDepositRepository) ConfirmInTx(ctx context.Context, session sqlx.Session, id int64, confirmedAt time.Time) (int64, error) {
	// 條件式 UPDATE：WHERE 帶 status = 'pending'，重複觸發時不會異動任何列，
	// 由 RowsAffected 讓呼叫端判斷是否真的完成了 pending → confirmed 的狀態轉換。
	res, err := session.ExecCtx(ctx,
		`UPDATE crypto_deposits SET status = 'confirmed', confirmed_at = $2, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending'`,
		id, confirmedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *cryptoDepositRepository) RecordAnomaly(ctx context.Context, a *entity.CryptoDepositAnomaly) error {
	_, err := r.db.ExecCtx(ctx,
		`INSERT INTO crypto_deposit_anomalies (tx_hash, to_address, reason, amount_raw)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (tx_hash, to_address, reason) DO NOTHING`,
		a.TxHash, a.ToAddress, a.Reason, a.AmountRaw,
	)
	return err
}

func (r *cryptoDepositRepository) GetScanCursor(ctx context.Context, name string) (int64, bool, error) {
	var cursorMs int64
	err := r.db.QueryRowCtx(ctx, &cursorMs,
		`SELECT cursor_ms FROM crypto_deposit_scan_cursors WHERE name = $1`, name)
	if errors.Is(err, sqlx.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return cursorMs, true, nil
}

func (r *cryptoDepositRepository) SaveScanCursor(ctx context.Context, name string, cursorMs int64) error {
	_, err := r.db.ExecCtx(ctx,
		`INSERT INTO crypto_deposit_scan_cursors (name, cursor_ms, last_scanned_at) VALUES ($1, $2, NOW())
		 ON CONFLICT (name) DO UPDATE SET cursor_ms = EXCLUDED.cursor_ms, last_scanned_at = NOW()`,
		name, cursorMs,
	)
	return err
}

// adminListColumns 後台列表欄位：充值記錄加上使用者帳號；amount 以 ::text 取出避免浮點誤差。
const adminListColumns = `d.id, d.order_no, d.user_id, d.currency, d.amount::text AS amount, d.tx_hash, d.deposit_address, d.from_address,
	d.memo, d.status, d.confirmed_at, d.created_at, d.updated_at, u.username`

func (r *cryptoDepositRepository) ListForAdmin(ctx context.Context, status string, limit, offset int64) ([]*entity.CryptoDepositAdminRow, error) {
	var rows []*entity.CryptoDepositAdminRow
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+adminListColumns+`
		 FROM crypto_deposits d
		 JOIN app_users u ON u.id = d.user_id
		 WHERE ($1 = '' OR d.status = $1)
		 ORDER BY d.created_at DESC, d.id DESC LIMIT $2 OFFSET $3`,
		status, limit, offset,
	)
	return rows, err
}

func (r *cryptoDepositRepository) CountForAdmin(ctx context.Context, status string) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM crypto_deposits d WHERE ($1 = '' OR d.status = $1)`,
		status,
	)
	return count, err
}
