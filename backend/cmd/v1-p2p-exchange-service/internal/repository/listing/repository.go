package listingrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
)

// ErrRestoreOutOfRange 還原後的剩餘量會超過總量（或掛單不存在），呼叫端必須回滾整筆交易。
var ErrRestoreOutOfRange = errors.New("listing: restored remaining amount out of range")

var listingColumns = []string{
	"id", "user_id", "type", "crypto_currency", "fiat_currency", "total_amount", "remaining_amount", "price",
	"min_order_fiat", "max_order_fiat", "platform_fee_base", "platform_fee_rate", "payment_fee_base", "payment_fee_rate",
	"payment_time_limit", "payment_method_id", "status", "created_at", "updated_at",
}

var (
	listingSelectCols      = strings.Join(listingColumns, ", ")
	findByIDForUpdateQuery = `SELECT ` + listingSelectCols + ` FROM listings WHERE id = $1 FOR UPDATE`
)

// prefixedListingCols 以資料表別名限定掛單欄位，供 JOIN 查詢使用（輸出欄名不變）。
func prefixedListingCols(alias string) string {
	cols := make([]string, len(listingColumns))
	for i, c := range listingColumns {
		cols[i] = alias + "." + c
	}
	return strings.Join(cols, ", ")
}

type ListingRepository interface {
	// CreateInTx 在呼叫端傳入的交易 session 內寫入掛單並回傳 id，
	// 讓「建立掛單 + 鎖定掛單總量」是同一個原子交易。
	CreateInTx(ctx context.Context, session sqlx.Session, l *entity.Listing) (int64, error)
	FindByID(ctx context.Context, id int64) (*entity.Listing, error)
	ListByUser(ctx context.Context, userID int64, listType, status string, limit, offset int64) ([]*entity.Listing, error)

	// ListMarket 市場列表：只回 listType（sell 或 buy）的可成交掛單（active、擁有者為 active 商家、
	// remaining × price 不低於 max(掛單單筆最低, 系統單筆下限)），附商戶名稱與該商家已完成訂單數。
	ListMarket(ctx context.Context, listType string, limit, offset int64) ([]*entity.MarketListing, error)
	// FindMarketByID 掛單詳情（不限狀態），擁有者是商家時附商戶名稱與已完成訂單數；查無資料回 sqlx.ErrNotFound。
	FindMarketByID(ctx context.Context, id int64) (*entity.MarketListing, error)
	// BackendList 營運掛單列表（listType、status 為空字串時不過濾），依建立時間新到舊。
	BackendList(ctx context.Context, listType, status string, limit, offset int64) ([]*entity.BackendListing, error)
	// BackendCount 回傳與 BackendList 相同過濾條件下的總筆數。
	BackendCount(ctx context.Context, listType, status string) (int64, error)

	// FindByIDForUpdateInTx 在呼叫端傳入的交易 session 內以 SELECT ... FOR UPDATE 讀取並鎖住掛單列，
	// 直到交易結束。建單、釋放訂單配置、放行、修改與下架掛單都必須先取得這把列鎖，彼此才會序列化。
	FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Listing, error)
	// ListOpenByUserForUpdateInTx 在交易內依 id 升冪一次鎖住 userID 全部 active / paused 掛單。
	ListOpenByUserForUpdateInTx(ctx context.Context, session sqlx.Session, userID int64) ([]*entity.Listing, error)
	// RepointOpenPaymentMethodInTx 在交易內把 userID 全部 active / paused 掛單的收款方式改為 paymentMethodID，回傳影響列數。
	// 呼叫端須先以 ListOpenByUserForUpdateInTx 鎖住這些掛單，影響列數應與鎖住的筆數相同。
	RepointOpenPaymentMethodInTx(ctx context.Context, session sqlx.Session, userID, paymentMethodID int64) (int64, error)
	// FindOwnerMerchantStatusInTx 在交易內（不加鎖）讀取掛單擁有者的商家狀態；擁有者不是商家時回空字串。
	FindOwnerMerchantStatusInTx(ctx context.Context, session sqlx.Session, userID int64) (string, error)

	// DeductAmountInTx 在交易內以條件式 UPDATE 扣減掛單剩餘量，只在掛單仍為 active
	// 且剩餘量足夠時生效，回傳影響列數；影響 0 列代表不可扣減，呼叫端必須回滾整筆交易。
	DeductAmountInTx(ctx context.Context, session sqlx.Session, id int64, amount decimal.Decimal) (int64, error)
	// RestoreAmountInTx 在交易內以條件式 UPDATE 還原掛單剩餘量，只在還原後不超過總量時生效；
	// 否則回傳 ErrRestoreOutOfRange，呼叫端必須回滾整筆交易。
	RestoreAmountInTx(ctx context.Context, session sqlx.Session, id int64, amount decimal.Decimal) error
	// CancelInTx 在交易內以條件式 UPDATE 把 active 或 paused 的掛單轉為 cancelled，回傳影響列數；
	// 影響 0 列代表掛單狀態已被其他請求改變，呼叫端不得再解除任何鎖定額度。
	CancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)
	// UpdateTermsInTx 在交易內以條件式 UPDATE 修改 active 或 paused 掛單的單價與單筆限額，回傳影響列數。
	UpdateTermsInTx(ctx context.Context, session sqlx.Session, id int64, price, minOrderFiat, maxOrderFiat decimal.Decimal) (int64, error)
	// TransitionStatusInTx 在交易內以條件式 UPDATE 把狀態由 from 改為 to，回傳影響列數。
	TransitionStatusInTx(ctx context.Context, session sqlx.Session, id int64, from, to string) (int64, error)
	// CompleteIfDrainedInTx 在交易內把剩餘量為 0 的 active / paused 掛單轉為 completed，回傳影響列數。
	CompleteIfDrainedInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)

	// InsertOperationLogInTx 寫入一筆營運對掛單的操作紀錄。
	InsertOperationLogInTx(ctx context.Context, session sqlx.Session, log *entity.ListingOperationLog) error
}

const (
	deductAmountQuery = `UPDATE listings SET remaining_amount = remaining_amount - $1, updated_at = NOW()
		 WHERE id = $2 AND status = 'active' AND remaining_amount >= $1`

	restoreAmountQuery = `UPDATE listings SET remaining_amount = remaining_amount + $1, updated_at = NOW()
		 WHERE id = $2 AND remaining_amount + $1 <= total_amount`

	cancelQuery = `UPDATE listings SET status = 'cancelled', updated_at = NOW()
		 WHERE id = $1 AND status IN ('active', 'paused')`

	updateTermsQuery = `UPDATE listings SET price = $2, min_order_fiat = $3, max_order_fiat = $4, updated_at = NOW()
		 WHERE id = $1 AND status IN ('active', 'paused')`

	transitionStatusQuery = `UPDATE listings SET status = $3, updated_at = NOW() WHERE id = $1 AND status = $2`

	completeIfDrainedQuery = `UPDATE listings SET status = 'completed', updated_at = NOW()
		 WHERE id = $1 AND status IN ('active', 'paused') AND remaining_amount = 0`

	repointOpenPaymentMethodQuery = `UPDATE listings SET payment_method_id = $2, updated_at = NOW()
		 WHERE user_id = $1 AND status IN ('active', 'paused')`

	ownerMerchantStatusQuery = `SELECT COALESCE((SELECT status FROM merchants WHERE app_user_id = $1), '')`
)

// marketColumns 市場與詳情查詢共用的附加欄位：商戶名稱與該商家身為掛單擁有者
// （sell 訂單的賣方、buy 訂單的買方）的已完成訂單數。
const marketColumns = `COALESCE(m.name, '') AS merchant_name,
	CASE WHEN m.id IS NULL THEN 0
	     ELSE (SELECT COUNT(*) FROM orders o WHERE o.status = 'completed'
	           AND ((o.listing_type = 'sell' AND o.seller_id = l.user_id) OR (o.listing_type = 'buy' AND o.buyer_id = l.user_id))) END AS completed_orders`

// tradableCondition 可成交條件（與吃單交易內的檢查一致）：類型為 $1（sell 或 buy，由呼叫端驗證）、active、
// 擁有者為 active 商家、剩餘可下單金額不低於 max(掛單單筆最低, 系統單筆下限)。
const tradableCondition = `l.type = $1 AND l.status = 'active' AND m.status = 'active'
	AND l.remaining_amount * l.price >= GREATEST(l.min_order_fiat, s.order_min_fiat)`

// backendFilter listType、status 為空字串時不過濾。
const backendFilter = `WHERE ($1::text = '' OR l.type = $1::text) AND ($2::text = '' OR l.status = $2::text)`

type listingRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) ListingRepository {
	return &listingRepository{db: db}
}

func (r *listingRepository) CreateInTx(ctx context.Context, session sqlx.Session, l *entity.Listing) (int64, error) {
	var id int64
	err := session.QueryRowCtx(ctx, &id,
		`INSERT INTO listings (user_id, type, crypto_currency, fiat_currency, total_amount, remaining_amount, price,
		  min_order_fiat, max_order_fiat, platform_fee_base, platform_fee_rate, payment_fee_base, payment_fee_rate,
		  payment_time_limit, payment_method_id, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NOW(), NOW())
		 RETURNING id`,
		l.UserID, l.Type, l.CryptoCurrency, l.FiatCurrency, l.TotalAmount, l.RemainingAmount, l.Price,
		l.MinOrderFiat, l.MaxOrderFiat, l.PlatformFeeBase, l.PlatformFeeRate, l.PaymentFeeBase, l.PaymentFeeRate,
		l.PaymentTimeLimit, l.PaymentMethodID, l.Status,
	)
	return id, err
}

func (r *listingRepository) FindByID(ctx context.Context, id int64) (*entity.Listing, error) {
	var l entity.Listing
	err := r.db.QueryRowCtx(ctx, &l,
		`SELECT `+listingSelectCols+` FROM listings WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *listingRepository) ListByUser(ctx context.Context, userID int64, listType, status string, limit, offset int64) ([]*entity.Listing, error) {
	query := `SELECT ` + listingSelectCols + ` FROM listings WHERE user_id = $1`
	args := []interface{}{userID}
	argIdx := 2

	if listType != "" {
		query += fmt.Sprintf(" AND type = $%d", argIdx)
		args = append(args, listType)
		argIdx++
	}
	if status != "" {
		query += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, limit, offset)

	var rows []*entity.Listing
	err := r.db.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (r *listingRepository) ListMarket(ctx context.Context, listType string, limit, offset int64) ([]*entity.MarketListing, error) {
	query := `SELECT ` + prefixedListingCols("l") + `, ` + marketColumns + `
		FROM listings l
		JOIN merchants m ON m.app_user_id = l.user_id
		CROSS JOIN system_settings s
		WHERE s.id = 1 AND ` + tradableCondition + `
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $2 OFFSET $3`
	var rows []*entity.MarketListing
	err := r.db.QueryRowsCtx(ctx, &rows, query, listType, limit, offset)
	return rows, err
}

func (r *listingRepository) FindMarketByID(ctx context.Context, id int64) (*entity.MarketListing, error) {
	var row entity.MarketListing
	err := r.db.QueryRowCtx(ctx, &row,
		`SELECT `+prefixedListingCols("l")+`, `+marketColumns+`
		 FROM listings l
		 LEFT JOIN merchants m ON m.app_user_id = l.user_id
		 WHERE l.id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *listingRepository) BackendList(ctx context.Context, listType, status string, limit, offset int64) ([]*entity.BackendListing, error) {
	query := `SELECT ` + prefixedListingCols("l") + `,
		COALESCE(m.name, u.username) AS owner_name,
		CASE WHEN m.name IS NULL THEN u.phone END AS owner_phone,
		COALESCE(m.id, 0) AS merchant_id,
		s.reserved_amount, s.filled_amount, s.active_order_count
		FROM listings l
		JOIN app_users u ON u.id = l.user_id
		LEFT JOIN merchants m ON m.app_user_id = l.user_id
		CROSS JOIN LATERAL (
			SELECT COALESCE(SUM(crypto_amount) FILTER (WHERE status IN ('matched', 'paid')), 0) AS reserved_amount,
			       COALESCE(SUM(COALESCE(released_amount, crypto_amount)) FILTER (WHERE status = 'completed'), 0) AS filled_amount,
			       COUNT(*) FILTER (WHERE status IN ` + orderrepo.ActiveStatusesSQL + `) AS active_order_count
			FROM orders WHERE listing_id = l.id
		) s
		` + backendFilter + `
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $3 OFFSET $4`
	var rows []*entity.BackendListing
	err := r.db.QueryRowsCtx(ctx, &rows, query, listType, status, limit, offset)
	return rows, err
}

func (r *listingRepository) BackendCount(ctx context.Context, listType, status string) (int64, error) {
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM listings l `+backendFilter, listType, status)
	return n, err
}

func (r *listingRepository) FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Listing, error) {
	var l entity.Listing
	if err := session.QueryRowCtx(ctx, &l, findByIDForUpdateQuery, id); err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *listingRepository) ListOpenByUserForUpdateInTx(ctx context.Context, session sqlx.Session, userID int64) ([]*entity.Listing, error) {
	var rows []*entity.Listing
	err := session.QueryRowsCtx(ctx, &rows,
		`SELECT `+listingSelectCols+` FROM listings
		 WHERE user_id = $1 AND status IN ('active', 'paused')
		 ORDER BY id FOR UPDATE`,
		userID,
	)
	return rows, err
}

func (r *listingRepository) RepointOpenPaymentMethodInTx(ctx context.Context, session sqlx.Session, userID, paymentMethodID int64) (int64, error) {
	return execRowsAffected(ctx, session, repointOpenPaymentMethodQuery, userID, paymentMethodID)
}

func (r *listingRepository) FindOwnerMerchantStatusInTx(ctx context.Context, session sqlx.Session, userID int64) (string, error) {
	var status string
	err := session.QueryRowCtx(ctx, &status, ownerMerchantStatusQuery, userID)
	return status, err
}

func (r *listingRepository) DeductAmountInTx(ctx context.Context, session sqlx.Session, id int64, amount decimal.Decimal) (int64, error) {
	return execRowsAffected(ctx, session, deductAmountQuery, amount, id)
}

func (r *listingRepository) RestoreAmountInTx(ctx context.Context, session sqlx.Session, id int64, amount decimal.Decimal) error {
	n, err := execRowsAffected(ctx, session, restoreAmountQuery, amount, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRestoreOutOfRange
	}
	return nil
}

func (r *listingRepository) CancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	return execRowsAffected(ctx, session, cancelQuery, id)
}

func (r *listingRepository) UpdateTermsInTx(ctx context.Context, session sqlx.Session, id int64, price, minOrderFiat, maxOrderFiat decimal.Decimal) (int64, error) {
	return execRowsAffected(ctx, session, updateTermsQuery, id, price, minOrderFiat, maxOrderFiat)
}

func (r *listingRepository) TransitionStatusInTx(ctx context.Context, session sqlx.Session, id int64, from, to string) (int64, error) {
	return execRowsAffected(ctx, session, transitionStatusQuery, id, from, to)
}

func (r *listingRepository) CompleteIfDrainedInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	return execRowsAffected(ctx, session, completeIfDrainedQuery, id)
}

func (r *listingRepository) InsertOperationLogInTx(ctx context.Context, session sqlx.Session, log *entity.ListingOperationLog) error {
	_, err := session.ExecCtx(ctx, `
		INSERT INTO listing_operation_logs (listing_id, action, status_before, status_after, operator_id)
		VALUES ($1, $2, $3, $4, $5)`,
		log.ListingID, log.Action, log.StatusBefore, log.StatusAfter, log.OperatorID,
	)
	return err
}

// execRowsAffected 在交易 session 內執行 UPDATE 並回傳影響列數，讓呼叫端以列數判斷條件是否成立。
func execRowsAffected(ctx context.Context, session sqlx.Session, query string, args ...interface{}) (int64, error) {
	result, err := session.ExecCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
