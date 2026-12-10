// Package auditlogrepo 唯讀查詢七張稽核紀錄表，供超級管理員分頁檢視；本套件不提供任何寫入。
//
// 每個來源的 SQL 皆為常數（表名與欄位不由輸入組成），欄位以白名單列出：App 使用者只回傳 ID，
// 操作人名稱一律取自 backend_users。
package auditlogrepo

import (
	"context"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// Source 稽核紀錄來源，對應一張資料表。
type Source string

const (
	SourceOrderStatus       Source = "order_status_logs"
	SourceBackendLogin      Source = "backend_login_logs"
	SourceListingOperation  Source = "listing_operation_logs"
	SourceMerchantOperation Source = "merchant_operation_logs"
	SourceKYCAccess         Source = "user_kyc_access_logs"
	SourceKYCReview         Source = "user_kyc_review_logs"
	SourceOrderSuspension   Source = "user_order_suspension_logs"
)

// Sources 依顯示順序列出全部來源。
var Sources = []Source{
	SourceOrderStatus,
	SourceBackendLogin,
	SourceListingOperation,
	SourceMerchantOperation,
	SourceKYCAccess,
	SourceKYCReview,
	SourceOrderSuspension,
}

// countQueries 各來源的總筆數查詢（常數 SQL）；同時作為合法來源的清單。
var countQueries = map[Source]string{
	SourceOrderStatus:       `SELECT COUNT(*) FROM order_status_logs`,
	SourceBackendLogin:      `SELECT COUNT(*) FROM backend_login_logs`,
	SourceListingOperation:  `SELECT COUNT(*) FROM listing_operation_logs`,
	SourceMerchantOperation: `SELECT COUNT(*) FROM merchant_operation_logs`,
	SourceKYCAccess:         `SELECT COUNT(*) FROM user_kyc_access_logs`,
	SourceKYCReview:         `SELECT COUNT(*) FROM user_kyc_review_logs`,
	SourceOrderSuspension:   `SELECT COUNT(*) FROM user_order_suspension_logs`,
}

// IsValidSource 是否為已定義的來源。
func IsValidSource(source string) bool {
	_, ok := countQueries[Source(source)]
	return ok
}

// operatorName 後台管理員顯示名稱：姓名為空時用帳號。
const operatorName = `COALESCE(NULLIF(b.name, ''), b.username)`

const (
	// 只有 operator_type = 'admin' 時 operator_id 才是後台管理員；買方、賣方的 operator_id 是 App 使用者，不可對到管理員名稱。
	orderStatusQuery = `SELECT l.id, l.order_id, l.from_status, l.to_status, l.operator_type, l.operator_id, l.remark, l.created_at,
		` + operatorName + ` AS operator_name
		FROM order_status_logs l
		LEFT JOIN backend_users b ON l.operator_type = 'admin' AND b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	// 帳號：backend_user_id 有值時取 backend_users.username；為 NULL 時登入輸入可能是打錯的密碼，
	// 只在資料庫內取前 2 個字元加上 ***，原始輸入不離開資料庫。
	backendLoginQuery = `SELECT l.id, l.backend_user_id,
		CASE WHEN l.backend_user_id IS NULL THEN left(l.username, 2) || '***' ELSE b.username END AS username,
		l.success, l.reason, l.ip, l.forwarded_for, l.user_agent, l.created_at
		FROM backend_login_logs l
		LEFT JOIN backend_users b ON b.id = l.backend_user_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	listingOperationQuery = `SELECT l.id, l.listing_id AS target_id, l.action, l.status_before, l.status_after, l.operator_id, l.created_at,
		` + operatorName + ` AS operator_name
		FROM listing_operation_logs l
		LEFT JOIN backend_users b ON b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	merchantOperationQuery = `SELECT l.id, l.merchant_id AS target_id, l.action, l.status_before, l.status_after, l.operator_id, l.created_at,
		` + operatorName + ` AS operator_name
		FROM merchant_operation_logs l
		LEFT JOIN backend_users b ON b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	kycAccessQuery = `SELECT l.id, l.user_id, l.resource, l.operator_id, l.created_at,
		` + operatorName + ` AS operator_name
		FROM user_kyc_access_logs l
		LEFT JOIN backend_users b ON b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	kycReviewQuery = `SELECT l.id, l.user_id, l.action, l.reason, l.operator_id, l.created_at,
		` + operatorName + ` AS operator_name
		FROM user_kyc_review_logs l
		LEFT JOIN backend_users b ON b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`

	orderSuspensionQuery = `SELECT l.id, l.user_id, l.action, l.reason, l.operator_id, l.created_at,
		` + operatorName + ` AS operator_name
		FROM user_order_suspension_logs l
		LEFT JOIN backend_users b ON b.id = l.operator_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1 OFFSET $2`
)

// AuditLogRepository 稽核紀錄的唯讀分頁查詢；排序一律為建立時間新到舊、同時間再依 ID 新到舊。
// limit、offset 須由呼叫端先驗證範圍。
type AuditLogRepository interface {
	// Count 回傳來源的總筆數；來源不合法時回 ErrUnknownSource。
	Count(ctx context.Context, source Source) (int64, error)
	ListOrderStatus(ctx context.Context, limit, offset int64) ([]OrderStatusRow, error)
	ListBackendLogin(ctx context.Context, limit, offset int64) ([]BackendLoginRow, error)
	ListListingOperation(ctx context.Context, limit, offset int64) ([]OperationRow, error)
	ListMerchantOperation(ctx context.Context, limit, offset int64) ([]OperationRow, error)
	ListKYCAccess(ctx context.Context, limit, offset int64) ([]KYCAccessRow, error)
	ListKYCReview(ctx context.Context, limit, offset int64) ([]UserActionRow, error)
	ListOrderSuspension(ctx context.Context, limit, offset int64) ([]UserActionRow, error)
}

type auditLogRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) AuditLogRepository {
	return &auditLogRepository{db: db}
}

func (r *auditLogRepository) Count(ctx context.Context, source Source) (int64, error) {
	query, ok := countQueries[source]
	if !ok {
		return 0, ErrUnknownSource
	}
	var n int64
	err := r.db.QueryRowCtx(ctx, &n, query)
	return n, err
}

func (r *auditLogRepository) ListOrderStatus(ctx context.Context, limit, offset int64) ([]OrderStatusRow, error) {
	return list[OrderStatusRow](ctx, r.db, orderStatusQuery, limit, offset)
}

func (r *auditLogRepository) ListBackendLogin(ctx context.Context, limit, offset int64) ([]BackendLoginRow, error) {
	return list[BackendLoginRow](ctx, r.db, backendLoginQuery, limit, offset)
}

func (r *auditLogRepository) ListListingOperation(ctx context.Context, limit, offset int64) ([]OperationRow, error) {
	return list[OperationRow](ctx, r.db, listingOperationQuery, limit, offset)
}

func (r *auditLogRepository) ListMerchantOperation(ctx context.Context, limit, offset int64) ([]OperationRow, error) {
	return list[OperationRow](ctx, r.db, merchantOperationQuery, limit, offset)
}

func (r *auditLogRepository) ListKYCAccess(ctx context.Context, limit, offset int64) ([]KYCAccessRow, error) {
	return list[KYCAccessRow](ctx, r.db, kycAccessQuery, limit, offset)
}

func (r *auditLogRepository) ListKYCReview(ctx context.Context, limit, offset int64) ([]UserActionRow, error) {
	return list[UserActionRow](ctx, r.db, kycReviewQuery, limit, offset)
}

func (r *auditLogRepository) ListOrderSuspension(ctx context.Context, limit, offset int64) ([]UserActionRow, error) {
	return list[UserActionRow](ctx, r.db, orderSuspensionQuery, limit, offset)
}

func list[T any](ctx context.Context, db sqlx.SqlConn, query string, limit, offset int64) ([]T, error) {
	var rows []T
	err := db.QueryRowsCtx(ctx, &rows, query, limit, offset)
	return rows, err
}
