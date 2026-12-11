// Package merchantrepo 商家資料存取（merchants、merchant_operation_logs 與商家專屬的 app_users 列）。
package merchantrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const (
	uniqueViolationCode = "23505"

	nameUniqueIndex  = "merchants_name_key"
	emailUniqueIndex = "merchants_login_email_key"

	defaultPageSize = 10
	maxPageSize     = 100
)

var (
	// ErrNameTaken 商戶名稱已存在（不分大小寫、去除前後空白後比對）。
	ErrNameTaken = errors.New("merchant: name already exists")
	// ErrEmailTaken 登入 Email 已存在（不分大小寫、去除前後空白後比對）。
	ErrEmailTaken = errors.New("merchant: login email already exists")
)

const merchantColumns = `id, app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email,
	password_hash, must_change_password, status, status_before_suspend, token_version,
	totp_secret_enc, totp_confirmed, totp_last_step, failed_attempts, locked_until,
	created_by, created_at, updated_at`

// statusFilter status 為空字串時不過濾。
const statusFilter = `WHERE ($1::text = '' OR status = $1::text)`

type MerchantRepository interface {
	// Transact 以單一 DB 交易執行 fn。
	Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error

	// CreateAppUserInTx 建立商家專屬的 app_users 列（不可用密碼、無 email）並回傳 ID。
	CreateAppUserInTx(ctx context.Context, session sqlx.Session, username string) (int64, error)
	// CreateInTx 新增商家並回傳 ID；名稱或 Email 重複時回傳 ErrNameTaken / ErrEmailTaken。
	CreateInTx(ctx context.Context, session sqlx.Session, m *entity.Merchant) (int64, error)
	// InsertOperationLogInTx 寫入一筆營運操作紀錄。
	InsertOperationLogInTx(ctx context.Context, session sqlx.Session, log *entity.MerchantOperationLog) error

	// FindByID 依主鍵查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.Merchant, error)
	// FindByIDForUpdateInTx 在交易內鎖定並讀取單一商家；查無資料時回傳 sqlx.ErrNotFound。
	FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Merchant, error)
	// FindByIDForShareInTx 在交易內以 FOR SHARE 讀取單一商家並持有共享鎖到交易結束，
	// 與營運寫入（FOR UPDATE）互斥；查無資料時回傳 sqlx.ErrNotFound。
	FindByIDForShareInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Merchant, error)
	// FindByEmailForUpdateInTx 在交易內以正規化後的登入 Email 鎖定並讀取商家；查無資料時回傳 sqlx.ErrNotFound。
	FindByEmailForUpdateInTx(ctx context.Context, session sqlx.Session, normalizedEmail string) (*entity.Merchant, error)
	// UpdateStateInTx 寫回可變狀態欄位（密碼、狀態、token_version、二次驗證、失敗計數）。
	// 呼叫端須先以 FindBy...ForUpdateInTx 鎖定該列。
	UpdateStateInTx(ctx context.Context, session sqlx.Session, m *entity.Merchant) error

	// List 依狀態分頁查詢（status 為空字串時不過濾），依 ID 倒序。
	List(ctx context.Context, status string, limit, offset int64) ([]*entity.Merchant, error)
	// Count 回傳與 List 相同過濾條件下的總筆數。
	Count(ctx context.Context, status string) (int64, error)

	// IsMerchantAppUser appUserID 是否為商家專屬的 app_users 列。
	IsMerchantAppUser(ctx context.Context, appUserID int64) (bool, error)

	// FindStats 以商家專屬的 app_users.id 統計掛單、鎖定額度與進行中訂單（營運詳情用）。
	FindStats(ctx context.Context, appUserID int64, currency string) (*entity.MerchantStats, error)
	// FindListStats 以一次查詢取得多個商家專屬帳號的上架中掛單數與鎖定額度（營運列表用），定義與 FindStats 相同；
	// 回傳以 app_user_id 為鍵。
	FindListStats(ctx context.Context, appUserIDs []int64, currency string) (map[int64]entity.MerchantListStats, error)
}

type merchantRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) MerchantRepository {
	return &merchantRepository{db: db}
}

func (r *merchantRepository) Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error {
	return r.db.TransactCtx(ctx, fn)
}

func (r *merchantRepository) CreateAppUserInTx(ctx context.Context, session sqlx.Session, username string) (int64, error) {
	var id int64
	err := session.QueryRowCtx(ctx, &id,
		`INSERT INTO app_users (username, password_hash) VALUES ($1, $2) RETURNING id`,
		username, entity.MerchantAppUserPasswordHash,
	)
	return id, err
}

func (r *merchantRepository) CreateInTx(ctx context.Context, session sqlx.Session, m *entity.Merchant) (int64, error) {
	var id int64
	err := session.QueryRowCtx(ctx, &id, `
		INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email,
		                       password_hash, must_change_password, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		m.AppUserID, m.Name, m.LegalEntity, m.TaxID, m.ContactName, m.ContactPhone, m.LoginEmail,
		m.PasswordHash, m.MustChangePassword, m.Status, m.CreatedBy,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		switch pgErr.ConstraintName {
		case nameUniqueIndex:
			return 0, ErrNameTaken
		case emailUniqueIndex:
			return 0, ErrEmailTaken
		}
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *merchantRepository) InsertOperationLogInTx(ctx context.Context, session sqlx.Session, log *entity.MerchantOperationLog) error {
	_, err := session.ExecCtx(ctx, `
		INSERT INTO merchant_operation_logs (merchant_id, action, status_before, status_after, operator_id)
		VALUES ($1, $2, $3, $4, $5)`,
		log.MerchantID, log.Action, log.StatusBefore, log.StatusAfter, log.OperatorID,
	)
	return err
}

func (r *merchantRepository) FindByID(ctx context.Context, id int64) (*entity.Merchant, error) {
	var m entity.Merchant
	if err := r.db.QueryRowCtx(ctx, &m, `SELECT `+merchantColumns+` FROM merchants WHERE id = $1`, id); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *merchantRepository) FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Merchant, error) {
	var m entity.Merchant
	if err := session.QueryRowCtx(ctx, &m, `SELECT `+merchantColumns+` FROM merchants WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *merchantRepository) FindByIDForShareInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Merchant, error) {
	var m entity.Merchant
	if err := session.QueryRowCtx(ctx, &m, `SELECT `+merchantColumns+` FROM merchants WHERE id = $1 FOR SHARE`, id); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *merchantRepository) FindByEmailForUpdateInTx(ctx context.Context, session sqlx.Session, normalizedEmail string) (*entity.Merchant, error) {
	var m entity.Merchant
	err := session.QueryRowCtx(ctx, &m,
		`SELECT `+merchantColumns+` FROM merchants WHERE lower(btrim(login_email)) = $1 FOR UPDATE`,
		normalizedEmail,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *merchantRepository) UpdateStateInTx(ctx context.Context, session sqlx.Session, m *entity.Merchant) error {
	_, err := session.ExecCtx(ctx, `
		UPDATE merchants
		SET password_hash = $2, must_change_password = $3, status = $4, status_before_suspend = $5,
		    token_version = $6, totp_secret_enc = $7, totp_confirmed = $8, totp_last_step = $9,
		    failed_attempts = $10, locked_until = $11, updated_at = NOW()
		WHERE id = $1`,
		m.ID, m.PasswordHash, m.MustChangePassword, m.Status, m.StatusBeforeSuspend,
		m.TokenVersion, m.TOTPSecretEnc, m.TOTPConfirmed, m.TOTPLastStep,
		m.FailedAttempts, m.LockedUntil,
	)
	return err
}

func (r *merchantRepository) List(ctx context.Context, status string, limit, offset int64) ([]*entity.Merchant, error) {
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	if offset < 0 {
		offset = 0
	}
	var rows []*entity.Merchant
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+merchantColumns+` FROM merchants `+statusFilter+` ORDER BY id DESC LIMIT $2 OFFSET $3`,
		status, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *merchantRepository) Count(ctx context.Context, status string) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count, `SELECT COUNT(*) FROM merchants `+statusFilter, status)
	return count, err
}

func (r *merchantRepository) IsMerchantAppUser(ctx context.Context, appUserID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowCtx(ctx, &exists,
		`SELECT EXISTS (SELECT 1 FROM merchants WHERE app_user_id = $1)`, appUserID)
	return exists, err
}

// activeListingsExpr、lockedAmountExpr 詳情與列表共用的統計定義；%[1]s 為使用者 id 的運算式，%[2]s 為幣別參數。
const (
	activeListingsExpr = `(SELECT COUNT(*) FROM listings WHERE user_id = %[1]s AND status = 'active')`
	lockedAmountExpr   = `(SELECT COALESCE(SUM(frozen_balance), 0)::text FROM wallets WHERE user_id = %[1]s AND currency = %[2]s)`
)

// statsQuery 掛單數依狀態分開計算；鎖定額度為該幣別錢包的 frozen_balance（無錢包時為 0）；
// 進行中訂單只計 matched 與 paid（買賣任一方為本人）。
var statsQuery = `SELECT
	` + fmt.Sprintf(activeListingsExpr, "$1") + ` AS active_listings,
	(SELECT COUNT(*) FROM listings WHERE user_id = $1 AND status = 'paused') AS paused_listings,
	` + fmt.Sprintf(lockedAmountExpr, "$1", "$2") + ` AS locked_amount,
	(SELECT COUNT(*) FROM orders WHERE (seller_id = $1 OR buyer_id = $1) AND status = 'matched') AS matched_orders,
	(SELECT COUNT(*) FROM orders WHERE (seller_id = $1 OR buyer_id = $1) AND status = 'paid') AS paid_orders`

// listStatsQuery $1 為幣別，%s 為 $2 起的使用者 id 佔位符清單。
var listStatsQuery = `SELECT u.id AS app_user_id, ` +
	fmt.Sprintf(activeListingsExpr, "u.id") + ` AS active_listings, ` +
	fmt.Sprintf(lockedAmountExpr, "u.id", "$1") + ` AS locked_amount
	FROM app_users u WHERE u.id IN (%s)`

func (r *merchantRepository) FindListStats(ctx context.Context, appUserIDs []int64, currency string) (map[int64]entity.MerchantListStats, error) {
	stats := make(map[int64]entity.MerchantListStats, len(appUserIDs))
	if len(appUserIDs) == 0 {
		return stats, nil
	}
	placeholders := make([]string, len(appUserIDs))
	args := make([]any, 0, len(appUserIDs)+1)
	args = append(args, currency)
	for i, id := range appUserIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+2)
		args = append(args, id)
	}
	var rows []entity.MerchantListStats
	if err := r.db.QueryRowsCtx(ctx, &rows, fmt.Sprintf(listStatsQuery, strings.Join(placeholders, ", ")), args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		stats[row.AppUserID] = row
	}
	return stats, nil
}

func (r *merchantRepository) FindStats(ctx context.Context, appUserID int64, currency string) (*entity.MerchantStats, error) {
	var stats entity.MerchantStats
	if err := r.db.QueryRowCtx(ctx, &stats, statsQuery, appUserID, currency); err != nil {
		return nil, err
	}
	return &stats, nil
}
