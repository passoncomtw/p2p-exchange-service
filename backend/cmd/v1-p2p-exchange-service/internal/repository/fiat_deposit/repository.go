package fiatdepositrepo

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// fiatDepositColumns 查詢共用欄位；amount 以 ::text 取出避免浮點誤差。
const fiatDepositColumns = `id, user_id, currency, amount::text, ecpay_order_no, merchant_trade_no, status, payment_type, paid_at,
	exchange_rate, rate_record_id, rate_source, locked_usdt, credited_usdt, paid_amount, expires_at, notified_at, created_at, updated_at,
	payment_method, bank_code, virtual_account, payment_expire_at, page_opened_at`

// ExpiredDeposit 已逾付款期限的 pending 充值訂單。PastGrace 為逾期已超過寬限時間（以資料庫時間判斷）。
type ExpiredDeposit struct {
	entity.FiatDeposit
	PastGrace bool `db:"past_grace"`
}

// SettlePayment 綠界查詢確認的付款內容，寫入充值訂單。
type SettlePayment struct {
	GatewayTradeNo string
	PaymentType    string
	PaidAmount     int64
	CreditedUSDT   decimal.Decimal // 只在轉為 paid 時寫入
	PaidAt         time.Time       // 只在轉為 paid 時寫入
}

// FiatDepositRepository 存取 fiat_deposits 表（綠界充值訂單，信用卡或 ATM）。
//
// 狀態轉換一律為條件式 UPDATE（WHERE status = 'pending'），回傳異動筆數：0 代表已被其他流程結案，
// 呼叫端必須在同一交易內重讀並不再異動錢包。
type FiatDepositRepository interface {
	// CreateInTx 新增一筆 pending 充值訂單（含付款方式），expires_at 為資料庫時間加 ttlMinutes 分鐘；回填 ID、CreatedAt 與 ExpiresAt。
	// 同一使用者已有 pending 時違反唯一索引 uq_fiat_deposits_one_pending。
	CreateInTx(ctx context.Context, session sqlx.Session, d *entity.FiatDeposit, ttlMinutes int) error
	// HasPendingInTx 回傳使用者是否已有 pending 充值訂單。
	HasPendingInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error)
	// FindByID 依主鍵查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.FiatDeposit, error)
	// FindByIDInTx 在交易內依主鍵重讀（不加鎖）。
	FindByIDInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.FiatDeposit, error)
	// FindByIDForUser 以單一查詢依主鍵與使用者查詢；不存在或不屬於該使用者一律回傳 sqlx.ErrNotFound。
	FindByIDForUser(ctx context.Context, id, userID int64) (*entity.FiatDeposit, error)
	// FindByMerchantTradeNo 依平台產生的交易號查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByMerchantTradeNo(ctx context.Context, tradeNo string) (*entity.FiatDeposit, error)
	// ListByUserID 分頁查詢使用者的充值訂單，依建立時間新到舊排序。
	ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.FiatDeposit, error)
	// CountByUserID 回傳使用者充值訂單總筆數。
	CountByUserID(ctx context.Context, userID int64) (int64, error)
	// MarkPaidInTx pending → paid，寫入綠界交易編號、付款方式、實付金額、入帳數量與付款時間。
	MarkPaidInTx(ctx context.Context, session sqlx.Session, id int64, p SettlePayment) (int64, error)
	// MarkFailedInTx pending → failed（已確認付款但不入帳），寫入綠界交易編號、付款方式與實付金額。
	MarkFailedInTx(ctx context.Context, session sqlx.Session, id int64, p SettlePayment) (int64, error)
	// ExpireInTx pending → expired，只在 expires_at 已到（資料庫時間）時成立。
	ExpireInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)
	// CancelInTx pending → cancelled；只在訂單屬於指定使用者且付款頁尚未開啟過時成立。
	CancelInTx(ctx context.Context, session sqlx.Session, id, userID int64) (int64, error)
	// AdminCancelInTx 後台強制取消：pending → cancelled，不限使用者；付款頁已開啟過的訂單不可取消。
	AdminCancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)
	// AdminForceCancelInTx 後台強制取消：pending → cancelled，不限使用者，不論付款頁是否開啟過。
	// 供管理員取消「等待結果」狀態的訂單。
	AdminForceCancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)
	// RecordATMInfo 以單一條件式 UPDATE 寫入 ATM 取號結果（銀行代碼、虛擬帳號、繳費期限），並把付款期限 expires_at
	// 延長為繳費期限加 atmExpiryGrace（上限為資料庫時間加 atmExpiryCap）；只延長不縮短：計算值早於原 expires_at 時維持原值
	// （PostgreSQL 的 GREATEST 忽略 NULL，寫入值不會是 NULL）。只在 pending、ATM 且尚未取號時成立，不改狀態、不碰錢包。回傳異動筆數：0 代表已取號過或訂單已非 pending（已付款、未完成或已逾期）。
	//
	// 條件不含 expires_at：已過原付款期限但逾期程序尚未處理的訂單仍可延長。與 ExpireInTx 的互斥由同一列的列鎖保證：
	// 先提交者成立，後執行者在 READ COMMITTED 下對新版本重新評估條件（status 或 expires_at 已不符）而影響 0 列。
	RecordATMInfo(ctx context.Context, id int64, bankCode, virtualAccount string, paymentExpireAt time.Time) (int64, error)
	// MarkPageOpened 付款頁開啟時以條件式 UPDATE 記錄 page_opened_at；只在 pending 且從未開啟過時成立，
	// 回傳異動筆數：0 代表付款頁已開啟過（或訂單已非 pending），不得再送出付款表單（同一交易號綠界只接受一次）。
	MarkPageOpened(ctx context.Context, id int64) (int64, error)
	// MarkNotified 記錄收到付款未成功通知的時間；只更新 pending，不結案。
	MarkNotified(ctx context.Context, id int64) error
	// ListForAdmin 後台信用卡充值列表：依對外狀態篩選（status 為空代表全部），建立時間新到舊排序，含使用者帳號與對外狀態。
	ListForAdmin(ctx context.Context, status string, limit, offset int64) ([]*entity.FiatDepositAdminRow, error)
	// CountForAdmin 回傳後台信用卡充值列表在該對外狀態篩選下的總筆數。
	CountForAdmin(ctx context.Context, status string) (int64, error)
	// ListExpiredPending 依付款期限由舊到新取最多 limit 筆已逾期的 pending 充值訂單。
	ListExpiredPending(ctx context.Context, grace time.Duration, limit int) ([]*ExpiredDeposit, error)
}

type fiatDepositRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) FiatDepositRepository {
	return &fiatDepositRepository{db: db}
}

func (r *fiatDepositRepository) CreateInTx(ctx context.Context, session sqlx.Session, d *entity.FiatDeposit, ttlMinutes int) error {
	var row struct {
		ID        int64     `db:"id"`
		CreatedAt time.Time `db:"created_at"`
		ExpiresAt time.Time `db:"expires_at"`
	}
	err := session.QueryRowCtx(ctx, &row,
		`INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status,
		   exchange_rate, rate_record_id, rate_source, locked_usdt, expires_at, payment_method)
		 VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7, $8, NOW() + make_interval(mins => $9), $10)
		 RETURNING id, created_at, expires_at`,
		d.UserID, d.Currency, d.Amount, d.MerchantTradeNo,
		d.ExchangeRate, d.RateRecordID, d.RateSource, d.LockedUSDT, ttlMinutes, d.PaymentMethod,
	)
	if err != nil {
		return err
	}
	d.ID, d.Status, d.CreatedAt, d.UpdatedAt = row.ID, entity.FiatDepositStatusPending, row.CreatedAt, row.CreatedAt
	d.ExpiresAt = &row.ExpiresAt
	return nil
}

func (r *fiatDepositRepository) HasPendingInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error) {
	var exists bool
	err := session.QueryRowCtx(ctx, &exists,
		`SELECT EXISTS (SELECT 1 FROM fiat_deposits WHERE user_id = $1 AND status = 'pending')`, userID)
	return exists, err
}

func (r *fiatDepositRepository) FindByID(ctx context.Context, id int64) (*entity.FiatDeposit, error) {
	return r.FindByIDInTx(ctx, r.db, id)
}

func (r *fiatDepositRepository) FindByIDInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.FiatDeposit, error) {
	var d entity.FiatDeposit
	if err := session.QueryRowCtx(ctx, &d, `SELECT `+fiatDepositColumns+` FROM fiat_deposits WHERE id = $1`, id); err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *fiatDepositRepository) FindByIDForUser(ctx context.Context, id, userID int64) (*entity.FiatDeposit, error) {
	var d entity.FiatDeposit
	err := r.db.QueryRowCtx(ctx, &d,
		`SELECT `+fiatDepositColumns+` FROM fiat_deposits WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *fiatDepositRepository) FindByMerchantTradeNo(ctx context.Context, tradeNo string) (*entity.FiatDeposit, error) {
	var d entity.FiatDeposit
	err := r.db.QueryRowCtx(ctx, &d,
		`SELECT `+fiatDepositColumns+` FROM fiat_deposits WHERE merchant_trade_no = $1`,
		tradeNo,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *fiatDepositRepository) ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.FiatDeposit, error) {
	var rows []*entity.FiatDeposit
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+fiatDepositColumns+`
		 FROM fiat_deposits WHERE user_id = $1
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2 OFFSET $3`,
		userID, limit, offset,
	)
	return rows, err
}

func (r *fiatDepositRepository) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM fiat_deposits WHERE user_id = $1`,
		userID,
	)
	return count, err
}

func (r *fiatDepositRepository) MarkPaidInTx(ctx context.Context, session sqlx.Session, id int64, p SettlePayment) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'paid', ecpay_order_no = $2, payment_type = $3, paid_amount = $4,
		   credited_usdt = $5, paid_at = $6, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending'`,
		id, p.GatewayTradeNo, p.PaymentType, p.PaidAmount, p.CreditedUSDT, p.PaidAt,
	))
}

func (r *fiatDepositRepository) MarkFailedInTx(ctx context.Context, session sqlx.Session, id int64, p SettlePayment) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'failed', ecpay_order_no = $2, payment_type = $3, paid_amount = $4, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending'`,
		id, p.GatewayTradeNo, p.PaymentType, p.PaidAmount,
	))
}

func (r *fiatDepositRepository) ExpireInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'expired', updated_at = NOW()
		 WHERE id = $1 AND status = 'pending' AND expires_at <= NOW()`,
		id,
	))
}

func (r *fiatDepositRepository) CancelInTx(ctx context.Context, session sqlx.Session, id, userID int64) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'cancelled', updated_at = NOW()
		 WHERE id = $1 AND user_id = $2 AND status = 'pending' AND page_opened_at IS NULL`,
		id, userID,
	))
}

func (r *fiatDepositRepository) AdminCancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'cancelled', updated_at = NOW()
		 WHERE id = $1 AND status = 'pending' AND page_opened_at IS NULL`,
		id,
	))
}

func (r *fiatDepositRepository) AdminForceCancelInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	return affected(session.ExecCtx(ctx,
		`UPDATE fiat_deposits SET status = 'cancelled', updated_at = NOW()
		 WHERE id = $1 AND status = 'pending'`,
		id,
	))
}

// ATM 取號後的付款期限：繳費期限之後再保留 atmExpiryGrace 等待付款通知，最長不超過取號當下加 atmExpiryCap，且不早於原付款期限。
const (
	atmExpiryGrace = "60 minutes"
	atmExpiryCap   = "3 days"
)

// RecordATMInfo 走 database/sql 的原始連線（RawDB，與 go-zero 共用同一個連線池）而不經 go-zero sqlx：
// go-zero 會把 SQL 連同參數值寫進語句、慢查詢與錯誤日誌，參數含銀行代碼與虛擬帳號。
func (r *fiatDepositRepository) RecordATMInfo(ctx context.Context, id int64, bankCode, virtualAccount string, paymentExpireAt time.Time) (int64, error) {
	db, err := r.db.RawDB()
	if err != nil {
		return 0, err
	}
	return affected(db.ExecContext(ctx,
		`UPDATE fiat_deposits SET bank_code = $2, virtual_account = $3, payment_expire_at = $4,
		   expires_at = GREATEST(expires_at, LEAST($4::timestamptz + interval '`+atmExpiryGrace+`', NOW() + interval '`+atmExpiryCap+`')),
		   updated_at = NOW()
		 WHERE id = $1 AND status = 'pending' AND payment_method = 'atm' AND virtual_account IS NULL`,
		id, bankCode, virtualAccount, paymentExpireAt,
	))
}

func (r *fiatDepositRepository) MarkPageOpened(ctx context.Context, id int64) (int64, error) {
	return affected(r.db.ExecCtx(ctx,
		`UPDATE fiat_deposits SET page_opened_at = NOW(), updated_at = NOW()
		 WHERE id = $1 AND status = 'pending' AND page_opened_at IS NULL`, id))
}

func (r *fiatDepositRepository) MarkNotified(ctx context.Context, id int64) error {
	_, err := r.db.ExecCtx(ctx,
		`UPDATE fiat_deposits SET notified_at = NOW(), updated_at = NOW() WHERE id = $1 AND status = 'pending'`, id)
	return err
}

func (r *fiatDepositRepository) ListExpiredPending(ctx context.Context, grace time.Duration, limit int) ([]*ExpiredDeposit, error) {
	var rows []*ExpiredDeposit
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+fiatDepositColumns+`, expires_at <= NOW() - make_interval(secs => $1) AS past_grace
		 FROM fiat_deposits
		 WHERE status = 'pending' AND expires_at <= NOW()
		 ORDER BY expires_at, id
		 LIMIT $2`,
		grace.Seconds(), limit,
	)
	return rows, err
}

func affected(res interface{ RowsAffected() (int64, error) }, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// 後台對外狀態（與 fiat_deposits.status 不同，供營運辨識）。
const (
	AdminStatusWaitingPayment = "waiting_payment" // 待付款
	AdminStatusAwaitingResult = "awaiting_result" // 等待結果
	AdminStatusCredited       = "credited"        // 已入帳
	AdminStatusIncomplete     = "incomplete"      // 未完成（付款失敗或逾期結案）
	AdminStatusCancelled      = "cancelled"       // 已取消
)

// IsValidAdminStatus 是否為後台信用卡充值列表可用的對外狀態。
func IsValidAdminStatus(status string) bool {
	switch status {
	case AdminStatusWaitingPayment, AdminStatusAwaitingResult, AdminStatusCredited, AdminStatusIncomplete, AdminStatusCancelled:
		return true
	}
	return false
}

// adminDisplayStatusSQL 對外狀態推導（固定字串，不含使用者輸入）：
// pending 且已收到付款未成功通知、存在 callback_missing 異常或已逾付款期限者為等待結果，其餘 pending 為待付款。
const adminDisplayStatusSQL = `CASE
	WHEN d.status = 'paid' THEN 'credited'
	WHEN d.status = 'cancelled' THEN 'cancelled'
	WHEN d.status IN ('failed', 'expired') THEN 'incomplete'
	WHEN d.notified_at IS NOT NULL
		OR (d.expires_at IS NOT NULL AND d.expires_at <= NOW())
		OR EXISTS (SELECT 1 FROM payment_anomalies pa WHERE pa.merchant_trade_no = d.merchant_trade_no AND pa.type = 'callback_missing')
	THEN 'awaiting_result'
	ELSE 'waiting_payment'
END`

const adminListFrom = `FROM fiat_deposits d JOIN app_users u ON u.id = d.user_id`

func (r *fiatDepositRepository) ListForAdmin(ctx context.Context, status string, limit, offset int64) ([]*entity.FiatDepositAdminRow, error) {
	var rows []*entity.FiatDepositAdminRow
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT t.* FROM (
		   SELECT d.id, d.user_id, d.currency, d.amount::text AS amount, d.ecpay_order_no, d.merchant_trade_no, d.status, d.payment_type, d.paid_at,
		     d.exchange_rate, d.rate_record_id, d.rate_source, d.locked_usdt, d.credited_usdt, d.paid_amount, d.expires_at, d.notified_at,
		     d.created_at, d.updated_at, d.payment_method, d.bank_code, d.virtual_account, d.payment_expire_at, d.page_opened_at,
		     u.username, `+adminDisplayStatusSQL+` AS display_status
		   `+adminListFrom+`
		 ) t
		 WHERE ($1 = '' OR t.display_status = $1)
		 ORDER BY t.created_at DESC, t.id DESC LIMIT $2 OFFSET $3`,
		status, limit, offset,
	)
	return rows, err
}

func (r *fiatDepositRepository) CountForAdmin(ctx context.Context, status string) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM (SELECT `+adminDisplayStatusSQL+` AS display_status `+adminListFrom+`) t
		 WHERE ($1 = '' OR t.display_status = $1)`,
		status,
	)
	return count, err
}
