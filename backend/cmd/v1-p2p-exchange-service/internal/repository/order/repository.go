package orderrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const orderSelectCols = `id, order_no, listing_id, listing_type, seller_id, buyer_id, crypto_currency, fiat_currency,
  crypto_amount, price, fiat_amount, platform_fee_base, platform_fee_amount, payment_fee_base, payment_fee_amount,
  total_fee, total_amount, payment_method_id, status, payment_channel, payment_deadline, paid_amount, released_amount,
  paid_at, confirmed_at, completed_at, cancelled_at, cancel_reason, release_deadline, reminded_at, created_at, updated_at`

// releaseOverdueSQL 放行逾時：待放行（matched 或 paid）且超過放行期限。放行逾時不是訂單狀態，不影響放行。
// 部署前遺留的 matched 訂單放行期限為 NULL，不會符合。
const releaseOverdueSQL = `status IN ('matched', 'paid') AND release_deadline < NOW()`

// BackendListFilter 後台訂單列表條件。Tab 為空不依分頁過濾、Status 為空不依狀態過濾，兩者同時指定時皆須符合。
type BackendListFilter struct {
	Status string
	Tab    string
}

// ErrUnknownTab 後台訂單分頁不在 BackendOrderTabs 內。
var ErrUnknownTab = errors.New("unknown order tab")

// BackendOrderTabs 後台訂單列表可用的分頁，依顯示順序。matched 與 paid 不含放行逾時的訂單，放行逾時另列於 overdue。
var BackendOrderTabs = []string{"matched", "paid", "overdue", "completed", "cancelled", "timeout"}

var backendOrderTabConditions = map[string]string{
	"matched":   `status = 'matched' AND (release_deadline IS NULL OR release_deadline >= NOW())`,
	"paid":      `status = 'paid' AND (release_deadline IS NULL OR release_deadline >= NOW())`,
	"overdue":   releaseOverdueSQL,
	"completed": `status = 'completed'`,
	"cancelled": `status = 'cancelled'`,
	"timeout":   `status = 'timeout'`,
}

// IsBackendOrderTab 是否為後台訂單列表可用的分頁。
func IsBackendOrderTab(tab string) bool {
	_, ok := backendOrderTabConditions[tab]
	return ok
}

// ActiveStatusesSQL 為訂單的非終態，SQL 片段與 p2p-listing 規格「進行中訂單」的定義一致。
const ActiveStatusesSQL = `('matched', 'paid', 'releasing')`

const (
	insertOrderQuery = `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_currency, fiat_currency,
		  crypto_amount, price, fiat_amount, platform_fee_base, platform_fee_amount, payment_fee_base, payment_fee_amount,
		  total_fee, total_amount, payment_method_id, status, payment_deadline, payment_channel, release_deadline, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, NOW(), NOW())
		 RETURNING id`

	// hasActiveOrdersByListingQuery 刻意不加任何鎖子句（FOR UPDATE / FOR SHARE）：
	// 呼叫端已持有掛單列的 FOR UPDATE 鎖，建單與釋放都先鎖同一列，
	// 在 READ COMMITTED 下這個一般 SELECT 能看到所有已提交的訂單，不會漏掉並發建立的訂單。
	hasActiveOrdersByListingQuery = `SELECT EXISTS (SELECT 1 FROM orders WHERE listing_id = $1 AND status IN ` + ActiveStatusesSQL + `)`

	// takerOfOrderSQL 「$1 為該訂單的吃單者」：吃 sell 掛單者為買方，吃 buy 掛單者為賣方。身為掛單方的訂單不符合。
	takerOfOrderSQL = `((listing_type = 'sell' AND buyer_id = $1) OR (listing_type = 'buy' AND seller_id = $1))`

	countActiveAsTakerQuery = `SELECT COUNT(*) FROM orders WHERE ` + takerOfOrderSQL + ` AND status IN ` + ActiveStatusesSQL

	countActiveAsSellerQuery = `SELECT COUNT(*) FROM orders WHERE seller_id = $1 AND status IN ` + ActiveStatusesSQL

	// countCancelledByTakerTodayQuery 本人為吃單者的訂單中，台北時間今日由本人取消或付款逾時的筆數。
	// 對方取消不計。逾時轉換與取消都寫入 cancelled_at，日期一律以 cancelled_at 的台北日期判斷。
	countCancelledByTakerTodayQuery = `SELECT COUNT(*) FROM orders
		WHERE ((status = 'cancelled' AND cancelled_by_user_id = $1) OR status = 'timeout') AND ` + takerOfOrderSQL + `
		  AND (cancelled_at AT TIME ZONE 'Asia/Taipei')::date = (NOW() AT TIME ZONE 'Asia/Taipei')::date`
)

// UserName 訂單列表顯示用的使用者名稱；Phone 為 NULL 時沒有手機號碼。
type UserName struct {
	ID    int64   `db:"id"`
	Name  string  `db:"name"`
	Phone *string `db:"phone"`
}

// OwnerOrderGroup 掛單擁有者的訂單依掛單與狀態分組的筆數與數量；ReleasedAmount 沒有放行數量的訂單以訂單數量計。
type OwnerOrderGroup struct {
	ListingID      int64           `db:"listing_id"`
	Status         string          `db:"status"`
	Count          int64           `db:"order_count"`
	CryptoAmount   decimal.Decimal `db:"crypto_amount"`
	ReleasedAmount decimal.Decimal `db:"released_amount"`
}

type OrderRepository interface {
	// GroupByOwner 以一次查詢回傳 ownerID 為掛單擁有者的全部訂單（sell 訂單的賣方、buy 訂單的買方）依掛單與狀態分組的彙總。
	GroupByOwner(ctx context.Context, ownerID int64) ([]*OwnerOrderGroup, error)
	Create(ctx context.Context, o *entity.Order) (int64, error)
	// CreateInTx 與 Create 相同，但在呼叫端傳入的交易 session 內寫入，
	// 讓「凍結 + 寫入訂單 + 扣減剩餘量 + 託管紀錄 + 狀態日誌」是同一個原子交易。
	CreateInTx(ctx context.Context, session sqlx.Session, o *entity.Order) (int64, error)
	// HasActiveOrdersByListingInTx 在交易內查詢該掛單是否仍有非終態訂單
	// （matched、paid、releasing）。必須在取得掛單列的 FOR UPDATE 鎖之後呼叫。
	HasActiveOrdersByListingInTx(ctx context.Context, session sqlx.Session, listingID int64) (bool, error)
	// CountActiveAsTakerInTx 在交易內計算 userID 身為吃單者的進行中訂單（matched、paid、releasing）筆數。
	// 必須在取得吃單者使用者列的鎖之後呼叫，才不會漏算並發建立的訂單。
	CountActiveAsTakerInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error)
	// CountCancelledByTakerTodayInTx 在交易內計算 userID 身為吃單者、且由本人取消或付款逾時的訂單在台北時間今日的筆數。
	CountCancelledByTakerTodayInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error)
	// CountCancelledByTakerToday 與 CountCancelledByTakerTodayInTx 相同條件（下單的每日取消上限即以此判斷），不在交易內。
	CountCancelledByTakerToday(ctx context.Context, userID int64) (int64, error)
	// CountActiveAsSellerInTx 在交易內計算 sellerID 身為賣方的進行中訂單（matched、paid、releasing）筆數。
	CountActiveAsSellerInTx(ctx context.Context, session sqlx.Session, sellerID int64) (int64, error)
	FindByID(ctx context.Context, id int64) (*entity.Order, error)
	// FindByIDForUpdateInTx 在交易內以 FOR UPDATE 讀取並鎖定訂單列；查無資料時回傳 sqlx.ErrNotFound。
	FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Order, error)
	// List 訂單列表（新到舊）。role 為 buyer、seller 時只查該身分，owner 時只查 userID 為掛單擁有者的訂單，
	// 其他值查 userID 為買方或賣方的訂單；statuses 為空時不過濾，否則只回狀態為其中之一的訂單（以參數佔位符組 IN）。
	// limit 收斂為 1-100（<= 0 用預設 20），offset 負數視為 0。
	List(ctx context.Context, userID int64, role string, statuses []string, limit, offset int64) ([]*entity.Order, error)
	// BackendList 後台訂單列表（新到舊）；filter.Tab 不在 BackendOrderTabs 內時回 ErrUnknownTab。
	BackendList(ctx context.Context, filter BackendListFilter, limit, offset int64) ([]*entity.Order, error)
	// BackendCount 與 BackendList 相同條件的總筆數。
	BackendCount(ctx context.Context, filter BackendListFilter) (int64, error)
	// UserNames 回傳指定使用者的顯示名稱（商家為商戶名稱，其餘為帳號名）與手機號碼，鍵為使用者 ID；查無的使用者不在結果內。
	UserNames(ctx context.Context, ids []int64) (map[int64]UserName, error)
	// MerchantNames 以一次查詢回傳指定使用者的目前商戶名稱（merchants.name），鍵為商家專屬的 app_users.id；
	// 不是商家的使用者不在結果內（不回退成帳號名或手機號碼）。
	MerchantNames(ctx context.Context, userIDs []int64) (map[int64]string, error)
	// CountReleaseOverdue 放行逾時（status 為 matched 或 paid 且 release_deadline < NOW()）的訂單筆數。
	CountReleaseOverdue(ctx context.Context) (int64, error)
	// MarkRemindedInTx 以單一條件式 UPDATE 寫入催辦時間：訂單須為放行逾時，且未催辦或上次催辦已超過 cooldown。
	// 回傳影響列數；0 代表不符條件（含並發催辦已先寫入），呼叫端不得寫入催辦紀錄。
	MarkRemindedInTx(ctx context.Context, session sqlx.Session, id int64, cooldown time.Duration) (int64, error)
	// InsertReminderInTx 新增一筆催辦紀錄；必須與 MarkRemindedInTx 同一交易。
	InsertReminderInTx(ctx context.Context, session sqlx.Session, orderID, adminID int64) error
	// ListReminders 依時間舊到新回傳訂單的催辦紀錄與操作管理員名稱。
	ListReminders(ctx context.Context, orderID int64) ([]*entity.OrderReminder, error)
	// UpdateStatusInTx 在呼叫端傳入的交易 session 內，以條件式 UPDATE（WHERE status = fromStatus）
	// 把訂單從 fromStatus 轉為 toStatus，回傳影響列數。影響 0 列代表訂單狀態已被其他請求改變，
	// 呼叫端必須據此中止後續的錢包操作。
	UpdateStatusInTx(ctx context.Context, session sqlx.Session, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error)
	// UpdateStatus 與 UpdateStatusInTx 相同的條件式狀態轉換，但不在交易內執行。
	UpdateStatus(ctx context.Context, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error)
}

type orderRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) Create(ctx context.Context, o *entity.Order) (int64, error) {
	var id int64
	err := r.db.QueryRowCtx(ctx, &id, insertOrderQuery, insertOrderArgs(o)...)
	return id, err
}

func (r *orderRepository) CreateInTx(ctx context.Context, session sqlx.Session, o *entity.Order) (int64, error) {
	var id int64
	err := session.QueryRowCtx(ctx, &id, insertOrderQuery, insertOrderArgs(o)...)
	return id, err
}

func insertOrderArgs(o *entity.Order) []interface{} {
	return []interface{}{
		o.OrderNo, o.ListingID, o.ListingType, o.SellerID, o.BuyerID, o.CryptoCurrency, o.FiatCurrency,
		o.CryptoAmount, o.Price, o.FiatAmount, o.PlatformFeeBase, o.PlatformFeeAmount, o.PaymentFeeBase, o.PaymentFeeAmount,
		o.TotalFee, o.TotalAmount, o.PaymentMethodID, o.Status, o.PaymentDeadline, paymentChannelOrDefault(o.PaymentChannel),
		o.ReleaseDeadline,
	}
}

// paymentChannelOrDefault 未指定付款管道的訂單一律為 manual。
func paymentChannelOrDefault(channel string) string {
	if channel == "" {
		return entity.PaymentChannelManual
	}
	return channel
}

func (r *orderRepository) HasActiveOrdersByListingInTx(ctx context.Context, session sqlx.Session, listingID int64) (bool, error) {
	var exists bool
	err := session.QueryRowCtx(ctx, &exists, hasActiveOrdersByListingQuery, listingID)
	return exists, err
}

func (r *orderRepository) CountActiveAsTakerInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error) {
	var n int64
	err := session.QueryRowCtx(ctx, &n, countActiveAsTakerQuery, userID)
	return n, err
}

func (r *orderRepository) CountActiveAsSellerInTx(ctx context.Context, session sqlx.Session, sellerID int64) (int64, error) {
	var n int64
	err := session.QueryRowCtx(ctx, &n, countActiveAsSellerQuery, sellerID)
	return n, err
}

func (r *orderRepository) CountCancelledByTakerTodayInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error) {
	var n int64
	err := session.QueryRowCtx(ctx, &n, countCancelledByTakerTodayQuery, userID)
	return n, err
}

func (r *orderRepository) CountCancelledByTakerToday(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, countCancelledByTakerTodayQuery, userID)
	return n, err
}

func (r *orderRepository) FindByID(ctx context.Context, id int64) (*entity.Order, error) {
	var o entity.Order
	err := r.db.QueryRowCtx(ctx, &o,
		`SELECT `+orderSelectCols+` FROM orders WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *orderRepository) FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.Order, error) {
	var o entity.Order
	err := session.QueryRowCtx(ctx, &o,
		`SELECT `+orderSelectCols+` FROM orders WHERE id = $1 FOR UPDATE`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// defaultListLimit、maxListLimit 訂單列表每頁筆數的預設值與上限。
const (
	defaultListLimit = 20
	maxListLimit     = 100
)

func (r *orderRepository) List(ctx context.Context, userID int64, role string, statuses []string, limit, offset int64) ([]*entity.Order, error) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}
	query := `SELECT ` + orderSelectCols + ` FROM orders WHERE 1=1`
	args := []interface{}{}
	argIdx := 1

	switch role {
	case "buyer":
		query += fmt.Sprintf(" AND buyer_id = $%d", argIdx)
		args = append(args, userID)
		argIdx++
	case "seller":
		query += fmt.Sprintf(" AND seller_id = $%d", argIdx)
		args = append(args, userID)
		argIdx++
	case "owner":
		query += " AND " + fmt.Sprintf(ownerConditionFormat, argIdx)
		args = append(args, userID)
		argIdx++
	default:
		query += fmt.Sprintf(" AND (buyer_id = $%d OR seller_id = $%d)", argIdx, argIdx)
		args = append(args, userID)
		argIdx++
	}

	if len(statuses) > 0 {
		placeholders := make([]string, len(statuses))
		for i, status := range statuses {
			placeholders[i] = fmt.Sprintf("$%d", argIdx)
			args = append(args, status)
			argIdx++
		}
		query += " AND status IN (" + strings.Join(placeholders, ", ") + ")"
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, limit, offset)

	var rows []*entity.Order
	err := r.db.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

// ownerConditionFormat 訂單的掛單擁有者為參數 $%[1]d：sell 訂單為賣方、buy 訂單為買方。
const ownerConditionFormat = `((listing_type = 'sell' AND seller_id = $%[1]d) OR (listing_type = 'buy' AND buyer_id = $%[1]d))`

var groupByOwnerQuery = `SELECT listing_id, status, COUNT(*) AS order_count,
	SUM(crypto_amount) AS crypto_amount, SUM(COALESCE(released_amount, crypto_amount)) AS released_amount
	FROM orders WHERE ` + fmt.Sprintf(ownerConditionFormat, 1) + ` GROUP BY listing_id, status ORDER BY listing_id, status`

func (r *orderRepository) GroupByOwner(ctx context.Context, ownerID int64) ([]*OwnerOrderGroup, error) {
	var rows []*OwnerOrderGroup
	err := r.db.QueryRowsCtx(ctx, &rows, groupByOwnerQuery, ownerID)
	return rows, err
}

func (r *orderRepository) BackendList(ctx context.Context, filter BackendListFilter, limit, offset int64) ([]*entity.Order, error) {
	where, args, err := backendListWhere(filter)
	if err != nil {
		return nil, err
	}
	query := `SELECT ` + orderSelectCols + ` FROM orders WHERE ` + where +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit, offset)

	var rows []*entity.Order
	err = r.db.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (r *orderRepository) BackendCount(ctx context.Context, filter BackendListFilter) (int64, error) {
	where, args, err := backendListWhere(filter)
	if err != nil {
		return 0, err
	}
	var n int64
	err = r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM orders WHERE `+where, args...)
	return n, err
}

// backendListWhere 組出後台訂單列表的 WHERE：分頁條件只取自 backendOrderTabConditions，狀態以參數傳入。
func backendListWhere(filter BackendListFilter) (string, []interface{}, error) {
	where := "1=1"
	var args []interface{}
	if filter.Tab != "" {
		cond, ok := backendOrderTabConditions[filter.Tab]
		if !ok {
			return "", nil, ErrUnknownTab
		}
		where += " AND " + cond
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	return where, args, nil
}

func (r *orderRepository) CountReleaseOverdue(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, `SELECT COUNT(*) FROM orders WHERE `+releaseOverdueSQL)
	return n, err
}

func (r *orderRepository) MarkRemindedInTx(ctx context.Context, session sqlx.Session, id int64, cooldown time.Duration) (int64, error) {
	result, err := session.ExecCtx(ctx,
		`UPDATE orders SET reminded_at = NOW()
		 WHERE id = $1 AND `+releaseOverdueSQL+`
		   AND (reminded_at IS NULL OR reminded_at <= NOW() - make_interval(secs => $2))`,
		id, cooldown.Seconds(),
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *orderRepository) InsertReminderInTx(ctx context.Context, session sqlx.Session, orderID, adminID int64) error {
	_, err := session.ExecCtx(ctx, `INSERT INTO order_reminders (order_id, admin_id) VALUES ($1, $2)`, orderID, adminID)
	return err
}

func (r *orderRepository) ListReminders(ctx context.Context, orderID int64) ([]*entity.OrderReminder, error) {
	var rows []*entity.OrderReminder
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT m.id, m.order_id, m.admin_id, COALESCE(NULLIF(b.name, ''), b.username) AS admin_name, m.created_at
		 FROM order_reminders m JOIN backend_users b ON b.id = m.admin_id
		 WHERE m.order_id = $1 ORDER BY m.created_at, m.id`,
		orderID,
	)
	return rows, err
}

func (r *orderRepository) UpdateStatus(ctx context.Context, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error) {
	return buildStatusUpdate(r.db, ctx, id, fromStatus, toStatus, extras)
}

func (r *orderRepository) UpdateStatusInTx(ctx context.Context, session sqlx.Session, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error) {
	query, args := buildStatusUpdateQuery(id, fromStatus, toStatus, extras)
	result, err := session.ExecCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, _ := result.RowsAffected()
	return n, nil
}

func buildStatusUpdate(db sqlx.SqlConn, ctx context.Context, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error) {
	query, args := buildStatusUpdateQuery(id, fromStatus, toStatus, extras)
	result, err := db.ExecCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// buildStatusUpdateQuery 組出條件式狀態轉換的 UPDATE 語句。
// WHERE 必須同時比對 id 與 fromStatus：讀取訂單（FindByID）到寫入之間若有其他請求先改了狀態，
// 這次 UPDATE 只會影響 0 列，避免同一筆訂單被重複放幣、解凍或退款。
func buildStatusUpdateQuery(id int64, fromStatus, toStatus string, extras map[string]interface{}) (string, []interface{}) {
	query := "UPDATE orders SET status = $1, updated_at = NOW()"
	args := []interface{}{toStatus}
	argIdx := 2

	for key, val := range extras {
		switch key {
		case "paid_at", "confirmed_at", "completed_at", "cancelled_at", "cancel_reason", "cancelled_by_user_id",
			"paid_amount", "released_amount", "release_deadline":
			query += fmt.Sprintf(", %s = $%d", key, argIdx)
			args = append(args, val)
			argIdx++
		}
	}

	query += fmt.Sprintf(" WHERE id = $%d AND status = $%d", argIdx, argIdx+1)
	args = append(args, id, fromStatus)
	return query, args
}

func (r *orderRepository) UserNames(ctx context.Context, ids []int64) (map[int64]UserName, error) {
	names := make(map[int64]UserName, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	var rows []UserName
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT u.id, COALESCE(m.name, u.username) AS name, u.phone
		 FROM app_users u LEFT JOIN merchants m ON m.app_user_id = u.id
		 WHERE u.id IN (`+strings.Join(placeholders, ", ")+`)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.ID] = row
	}
	return names, nil
}

type merchantNameRow struct {
	UserID int64  `db:"app_user_id"`
	Name   string `db:"name"`
}

func (r *orderRepository) MerchantNames(ctx context.Context, userIDs []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(userIDs))
	if len(userIDs) == 0 {
		return names, nil
	}
	placeholders := make([]string, len(userIDs))
	args := make([]interface{}, len(userIDs))
	for i, id := range userIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	var rows []merchantNameRow
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT app_user_id, name FROM merchants WHERE app_user_id IN (`+strings.Join(placeholders, ", ")+`)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.UserID] = row.Name
	}
	return names, nil
}
