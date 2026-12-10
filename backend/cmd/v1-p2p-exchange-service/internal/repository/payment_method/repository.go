package paymentrepo

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const (
	uniqueViolationCode = "23505"
	// merchantActiveUniqueIndex 每個商家最多一筆啟用中收款方式（migration 015）。
	merchantActiveUniqueIndex = "payment_methods_merchant_active_key"

	paymentMethodColumns = `id, user_id, type, bank_name, account_name, account_number, is_active, created_at, updated_at`
)

// ErrMerchantPaymentMethodExists 商家已有啟用中的收款方式。
var ErrMerchantPaymentMethodExists = errors.New("payment method: merchant already has an active payment method")

type PaymentMethodRepository interface {
	Create(ctx context.Context, pm *entity.PaymentMethod) (int64, error)
	FindByUserID(ctx context.Context, userID int64) ([]*entity.PaymentMethod, error)
	SoftDelete(ctx context.Context, id, userID int64) error
	// FindActiveByUserForShareInTx 在交易內以 FOR SHARE 讀取 userID 全部啟用中的收款方式（依 id 升冪），
	// 鎖住到交易結束（同時進行的停用須等交易結束）。
	FindActiveByUserForShareInTx(ctx context.Context, session sqlx.Session, userID int64) ([]*entity.PaymentMethod, error)
	// CountActiveByUserInTx 在交易內計算 userID 啟用中的收款方式筆數。
	CountActiveByUserInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error)
	// CreateForMerchantInTx 在交易內新增商家的收款方式（記錄 merchant_id）；
	// 該商家已有啟用中的收款方式時回 ErrMerchantPaymentMethodExists。
	CreateForMerchantInTx(ctx context.Context, session sqlx.Session, merchantID int64, pm *entity.PaymentMethod) (int64, error)
	// DeactivateActiveByUserInTx 在交易內以條件式 UPDATE 停用 userID 全部啟用中的收款方式，回傳被停用的 id（升冪）。
	// 只比對 user_id（舊資料的 merchant_id 可能為 NULL）。刻意不先 SELECT ... FOR UPDATE：
	// 只改 is_active 的 UPDATE 取得的列鎖與建單外鍵檢查的 KEY SHARE 相容，FOR UPDATE 則會互斥而形成死鎖。
	DeactivateActiveByUserInTx(ctx context.Context, session sqlx.Session, userID int64) ([]int64, error)
	// FindByID 依 id 讀取收款方式（不過濾 is_active）；查無資料時回傳 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.PaymentMethod, error)
}

type paymentMethodRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) PaymentMethodRepository {
	return &paymentMethodRepository{db: db}
}

func (r *paymentMethodRepository) Create(ctx context.Context, pm *entity.PaymentMethod) (int64, error) {
	var id int64
	err := r.db.QueryRowCtx(ctx, &id,
		`INSERT INTO payment_methods (user_id, type, bank_name, account_name, account_number, is_active, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		 RETURNING id`,
		pm.UserID, pm.Type, pm.BankName, pm.AccountName, pm.AccountNumber, pm.IsActive,
	)
	return id, err
}

func (r *paymentMethodRepository) FindByUserID(ctx context.Context, userID int64) ([]*entity.PaymentMethod, error) {
	var rows []*entity.PaymentMethod
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT id, user_id, type, bank_name, account_name, account_number, is_active, created_at, updated_at
		 FROM payment_methods
		 WHERE user_id = $1 AND is_active = true
		 ORDER BY created_at DESC`,
		userID,
	)
	return rows, err
}

func (r *paymentMethodRepository) SoftDelete(ctx context.Context, id, userID int64) error {
	_, err := r.db.ExecCtx(ctx,
		`UPDATE payment_methods SET is_active = false, updated_at = NOW() WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	return err
}

func (r *paymentMethodRepository) FindActiveByUserForShareInTx(ctx context.Context, session sqlx.Session, userID int64) ([]*entity.PaymentMethod, error) {
	var rows []*entity.PaymentMethod
	err := session.QueryRowsCtx(ctx, &rows,
		`SELECT `+paymentMethodColumns+` FROM payment_methods
		 WHERE user_id = $1 AND is_active = TRUE
		 ORDER BY id FOR SHARE`,
		userID,
	)
	return rows, err
}

func (r *paymentMethodRepository) CountActiveByUserInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error) {
	var n int64
	err := session.QueryRowCtx(ctx, &n,
		`SELECT COUNT(*) FROM payment_methods WHERE user_id = $1 AND is_active = TRUE`, userID)
	return n, err
}

func (r *paymentMethodRepository) CreateForMerchantInTx(ctx context.Context, session sqlx.Session, merchantID int64, pm *entity.PaymentMethod) (int64, error) {
	var id int64
	err := session.QueryRowCtx(ctx, &id,
		`INSERT INTO payment_methods (user_id, merchant_id, type, bank_name, account_name, account_number, is_active, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
		 RETURNING id`,
		pm.UserID, merchantID, pm.Type, pm.BankName, pm.AccountName, pm.AccountNumber, pm.IsActive,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode && pgErr.ConstraintName == merchantActiveUniqueIndex {
		return 0, ErrMerchantPaymentMethodExists
	}
	return id, err
}

func (r *paymentMethodRepository) DeactivateActiveByUserInTx(ctx context.Context, session sqlx.Session, userID int64) ([]int64, error) {
	var ids []int64
	err := session.QueryRowsCtx(ctx, &ids,
		`UPDATE payment_methods SET is_active = FALSE, updated_at = NOW()
		 WHERE user_id = $1 AND is_active = TRUE
		 RETURNING id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	slices.Sort(ids)
	return ids, nil
}

func (r *paymentMethodRepository) FindByID(ctx context.Context, id int64) (*entity.PaymentMethod, error) {
	var pm entity.PaymentMethod
	if err := r.db.QueryRowCtx(ctx, &pm, `SELECT `+paymentMethodColumns+` FROM payment_methods WHERE id = $1`, id); err != nil {
		return nil, err
	}
	return &pm, nil
}
