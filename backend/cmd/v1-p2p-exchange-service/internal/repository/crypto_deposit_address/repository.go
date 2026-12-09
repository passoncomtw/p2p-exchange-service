package cryptodepositaddressrepo

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const depositAddressColumns = `id, user_id, chain, address, derivation_index, xpub_fingerprint, created_at`

// CryptoDepositAddressRepository 存取 crypto_deposit_addresses 表（使用者專屬充值地址）。
// 所有方法皆為單一陳述式，不開交易；並發配發的正確性由 UNIQUE(user_id, chain) 保證。
type CryptoDepositAddressRepository interface {
	// FindByUser 查詢使用者在指定鏈上的地址；查無資料時回傳 sqlx.ErrNotFound。
	FindByUser(ctx context.Context, userID int64, chain string) (*entity.CryptoDepositAddress, error)
	// NextDerivationIndex 由 crypto_deposit_address_index_seq 取下一個派生索引。
	NextDerivationIndex(ctx context.Context) (int64, error)
	// InsertIfUserAbsent 新增地址；同一使用者與鏈已有地址時不新增並回傳 false。
	// 地址或派生索引重複等其他衝突回傳錯誤。
	InsertIfUserAbsent(ctx context.Context, a *entity.CryptoDepositAddress) (bool, error)
	// ListFingerprints 回傳所有地址列中出現過的 xpub 指紋（不重複）。
	ListFingerprints(ctx context.Context) ([]string, error)
	// FindIndexBounds 回傳派生索引最小與最大的地址列；表為空時兩者皆為 nil。
	FindIndexBounds(ctx context.Context) (lowest, highest *entity.CryptoDepositAddress, err error)

	// ListForScan 依最後掃描時間由舊到新（從未掃描者優先）取出最多 limit 個地址列與其掃描狀態。
	ListForScan(ctx context.Context, limit int) ([]*entity.CryptoDepositAddressScan, error)
	// MarkScanned 把地址列的最後掃描時間設為現在；cursorMs 非 nil 時一併更新掃描游標。
	MarkScanned(ctx context.Context, id int64, cursorMs *int64) error
	// IsAllocated 回傳地址是否為已配發的專屬地址。
	IsAllocated(ctx context.Context, address string) (bool, error)
}

type cryptoDepositAddressRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) CryptoDepositAddressRepository {
	return &cryptoDepositAddressRepository{db: db}
}

func (r *cryptoDepositAddressRepository) FindByUser(ctx context.Context, userID int64, chain string) (*entity.CryptoDepositAddress, error) {
	var a entity.CryptoDepositAddress
	err := r.db.QueryRowCtx(ctx, &a,
		`SELECT `+depositAddressColumns+` FROM crypto_deposit_addresses WHERE user_id = $1 AND chain = $2`,
		userID, chain,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *cryptoDepositAddressRepository) NextDerivationIndex(ctx context.Context) (int64, error) {
	var index int64
	err := r.db.QueryRowCtx(ctx, &index, `SELECT nextval('crypto_deposit_address_index_seq')`)
	return index, err
}

func (r *cryptoDepositAddressRepository) InsertIfUserAbsent(ctx context.Context, a *entity.CryptoDepositAddress) (bool, error) {
	res, err := r.db.ExecCtx(ctx,
		`INSERT INTO crypto_deposit_addresses (user_id, chain, address, derivation_index, xpub_fingerprint)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, chain) DO NOTHING`,
		a.UserID, a.Chain, a.Address, a.DerivationIndex, a.XPubFingerprint,
	)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

type fingerprintRow struct {
	XPubFingerprint string `db:"xpub_fingerprint"`
}

func (r *cryptoDepositAddressRepository) ListFingerprints(ctx context.Context) ([]string, error) {
	var rows []fingerprintRow
	if err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT DISTINCT xpub_fingerprint FROM crypto_deposit_addresses`,
	); err != nil {
		return nil, err
	}
	fingerprints := make([]string, 0, len(rows))
	for _, row := range rows {
		fingerprints = append(fingerprints, row.XPubFingerprint)
	}
	return fingerprints, nil
}

func (r *cryptoDepositAddressRepository) FindIndexBounds(ctx context.Context) (*entity.CryptoDepositAddress, *entity.CryptoDepositAddress, error) {
	lowest, err := r.findFirst(ctx, `ORDER BY derivation_index ASC LIMIT 1`)
	if err != nil || lowest == nil {
		return nil, nil, err
	}
	highest, err := r.findFirst(ctx, `ORDER BY derivation_index DESC LIMIT 1`)
	if err != nil {
		return nil, nil, err
	}
	if highest == nil {
		return nil, nil, errors.New("crypto deposit address: highest index row disappeared")
	}
	return lowest, highest, nil
}

func (r *cryptoDepositAddressRepository) findFirst(ctx context.Context, orderClause string) (*entity.CryptoDepositAddress, error) {
	var a entity.CryptoDepositAddress
	err := r.db.QueryRowCtx(ctx, &a,
		`SELECT `+depositAddressColumns+` FROM crypto_deposit_addresses `+orderClause,
	)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

const depositAddressScanColumns = depositAddressColumns + `, scan_cursor_ms, last_scanned_at`

func (r *cryptoDepositAddressRepository) ListForScan(ctx context.Context, limit int) ([]*entity.CryptoDepositAddressScan, error) {
	var rows []*entity.CryptoDepositAddressScan
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+depositAddressScanColumns+` FROM crypto_deposit_addresses
		 ORDER BY last_scanned_at ASC NULLS FIRST, id ASC LIMIT $1`,
		limit,
	)
	return rows, err
}

func (r *cryptoDepositAddressRepository) MarkScanned(ctx context.Context, id int64, cursorMs *int64) error {
	_, err := r.db.ExecCtx(ctx,
		`UPDATE crypto_deposit_addresses
		 SET scan_cursor_ms = COALESCE($2, scan_cursor_ms), last_scanned_at = NOW()
		 WHERE id = $1`,
		id, cursorMs,
	)
	return err
}

func (r *cryptoDepositAddressRepository) IsAllocated(ctx context.Context, address string) (bool, error) {
	var exists bool
	err := r.db.QueryRowCtx(ctx, &exists,
		`SELECT EXISTS (SELECT 1 FROM crypto_deposit_addresses WHERE address = $1)`, address)
	return exists, err
}
