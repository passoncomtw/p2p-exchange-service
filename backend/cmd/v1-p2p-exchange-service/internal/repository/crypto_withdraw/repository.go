package cryptowithdrawrepo

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// defaultScanLimit ListApproved / ListSending 未指定（或給了非正數）limit 時的預設上限。
const defaultScanLimit = 100

// cryptoWithdrawalColumns 查詢共用欄位；金額以 ::text 取出避免浮點誤差。
const cryptoWithdrawalColumns = `id, order_no, user_id, currency, amount::text, fee::text, network_fee::text, to_address, tx_hash, status,
	approval_mode, reviewed_by, reviewed_at, reject_reason, tx_expiration, broadcast_at, confirmed_at, created_at, updated_at`

// ReviewTab 後台下發列表的分頁籤。
type ReviewTab string

const (
	// ReviewTabPendingReview 待審核。
	ReviewTabPendingReview ReviewTab = "pending_review"
	// ReviewTabAuto 門檻以下自動通過的紀錄。
	ReviewTabAuto ReviewTab = "auto"
	// ReviewTabProcessed 已由後台人工通過或駁回的紀錄。
	ReviewTabProcessed ReviewTab = "processed"
	// ReviewTabAll 全部。
	ReviewTabAll ReviewTab = "all"
)

// reviewTabConditions 各分頁籤的篩選條件（固定字串，不含使用者輸入）。
var reviewTabConditions = map[ReviewTab]string{
	ReviewTabPendingReview: `w.status = 'pending_review'`,
	ReviewTabAuto:          `w.approval_mode = 'auto'`,
	ReviewTabProcessed:     `w.reviewed_by IS NOT NULL`,
	ReviewTabAll:           `TRUE`,
}

// IsValidReviewTab 是否為已定義的分頁籤。
func IsValidReviewTab(tab ReviewTab) bool {
	_, ok := reviewTabConditions[tab]
	return ok
}

// CryptoWithdrawRepository 存取 crypto_withdrawals 表（鏈上 USDT 提幣記錄）。
//
// 狀態機：
//
//	pending_review → approved（後台通過）／rejected（後台駁回，解除鎖定）
//	approved → sending（出金程序認領；簽章後先寫入 tx_hash 再廣播）
//	sending、broadcasting（既有資料）→ confirmed（固化收據成功並扣除）／failed（解除鎖定）
//
// 所有狀態轉換一律用條件式 UPDATE 帶上「目前狀態」守衛，並以 RowsAffected 或 RETURNING 判斷是否真的完成轉換。
type CryptoWithdrawRepository interface {
	// CreateInTx 在呼叫端傳入的交易 session 內建立提幣（訂單編號由資料庫產生），回傳寫入後的完整記錄。
	// autoApprove 為 true 時狀態為 approved、通過方式 auto；否則為 pending_review。狀態不採用 w.Status。
	// 提幣必須與額度鎖定在同一個交易內，避免鎖定成功卻沒有對應單據（或反之）。
	CreateInTx(ctx context.Context, session sqlx.Session, w *entity.CryptoWithdrawal, autoApprove bool) (*entity.CryptoWithdrawal, error)
	// CountPendingReviewByUserInTx 在交易內回傳使用者待審核的提幣筆數。
	// 呼叫端須先鎖定該使用者的錢包列，讓同一使用者的建單依序計數。
	CountPendingReviewByUserInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error)
	// ListApproved 取出已通過、待出金的提幣（建立時間由舊到新），limit <= 0 時使用預設上限。
	ListApproved(ctx context.Context, limit int) ([]*entity.CryptoWithdrawal, error)
	// ListSending 取出已認領、待鏈上確認的提幣（sending 與既有的 broadcasting），limit <= 0 時使用預設上限。
	ListSending(ctx context.Context, limit int) ([]*entity.CryptoWithdrawal, error)
	// ClaimForSendingInTx 原子認領一筆已通過的提幣準備出金（approved → sending），回傳異動筆數。
	//
	// 回傳 0 代表該筆已被其他流程認領或不是已通過狀態，呼叫端「必須」直接跳過，不得再呼叫任何鏈上 API：
	// 鏈上轉帳不可回滾，重複廣播等於熱錢包真實對外多付一次錢。
	// 這是唯一可信的併發防線，Redis 鎖只是減少無謂重試的最佳化。
	ClaimForSendingInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error)
	// RecordSignedTxInTx 在簽章後、廣播前寫入 tx_hash、tx_expiration 與 broadcast_at，回傳異動筆數。
	// 只更新狀態為 sending 且尚未有 tx_hash 的記錄；回傳 1 以外的值時呼叫端不得廣播。
	RecordSignedTxInTx(ctx context.Context, session sqlx.Session, id int64, txHash string, expiration, broadcastAt time.Time) (int64, error)
	// UpdateFailedInTx 把已認領（sending 或既有的 broadcasting）的記錄轉為 failed，寫入失敗原因，回傳異動筆數。
	// 回傳 0 代表狀態已被其他流程推進，呼叫端必須視為冪等成功並「不再解除鎖定」。
	UpdateFailedInTx(ctx context.Context, session sqlx.Session, id int64, reason *string) (int64, error)
	// ConfirmInTx 把已認領（sending 或既有的 broadcasting）的記錄轉為 confirmed，回傳異動筆數。
	// 回傳 0 代表該筆已被其他流程確認過，呼叫端必須視為冪等成功並「不再扣除」。
	ConfirmInTx(ctx context.Context, session sqlx.Session, id int64, confirmedAt time.Time) (int64, error)
	// ApproveInTx 人工通過待審核的提幣（pending_review → approved，通過方式 manual），寫入審核人與時間。
	// 不是待審核狀態時回傳 sqlx.ErrNotFound。
	ApproveInTx(ctx context.Context, session sqlx.Session, id, reviewerID int64, reviewedAt time.Time) (*entity.CryptoWithdrawal, error)
	// RejectInTx 駁回待審核的提幣（pending_review → rejected），寫入審核人、時間與原因，回傳駁回後的記錄。
	// 不是待審核狀態時回傳 sqlx.ErrNotFound；呼叫端須在同一交易內解除全額鎖定。
	RejectInTx(ctx context.Context, session sqlx.Session, id, reviewerID int64, reason string, reviewedAt time.Time) (*entity.CryptoWithdrawal, error)
	// Exists 回傳該提幣是否存在。
	Exists(ctx context.Context, id int64) (bool, error)
	// ListByUserID 分頁查詢使用者的提幣記錄，依建立時間新到舊排序。
	ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.CryptoWithdrawal, error)
	// CountByUserID 回傳使用者提幣記錄總筆數。
	CountByUserID(ctx context.Context, userID int64) (int64, error)
	// ListForReview 後台下發列表：依分頁籤篩選，建立時間新到舊排序，含使用者帳號與審核人名稱。
	ListForReview(ctx context.Context, tab ReviewTab, limit, offset int64) ([]*entity.CryptoWithdrawalReviewRow, error)
	// CountForReview 回傳分頁籤的總筆數。
	CountForReview(ctx context.Context, tab ReviewTab) (int64, error)
}

type cryptoWithdrawRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) CryptoWithdrawRepository {
	return &cryptoWithdrawRepository{db: db}
}

func (r *cryptoWithdrawRepository) CreateInTx(ctx context.Context, session sqlx.Session, w *entity.CryptoWithdrawal, autoApprove bool) (*entity.CryptoWithdrawal, error) {
	// 狀態由 SQL 依 autoApprove 決定，不採用呼叫端傳入的值；之後的狀態只能由審核與出金流程推進。
	query := `INSERT INTO crypto_withdrawals (user_id, currency, amount, fee, network_fee, to_address, status)
		 VALUES ($1, $2, $3, $4, $5, $6, 'pending_review')
		 RETURNING ` + cryptoWithdrawalColumns
	if autoApprove {
		query = `INSERT INTO crypto_withdrawals (user_id, currency, amount, fee, network_fee, to_address, status, approval_mode)
		 VALUES ($1, $2, $3, $4, $5, $6, 'approved', 'auto')
		 RETURNING ` + cryptoWithdrawalColumns
	}
	var row entity.CryptoWithdrawal
	if err := session.QueryRowCtx(ctx, &row, query, w.UserID, w.Currency, w.Amount, w.Fee, w.NetworkFee, w.ToAddress); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *cryptoWithdrawRepository) CountPendingReviewByUserInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error) {
	var count int64
	err := session.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1 AND status = 'pending_review'`,
		userID,
	)
	return count, err
}

func (r *cryptoWithdrawRepository) ListApproved(ctx context.Context, limit int) ([]*entity.CryptoWithdrawal, error) {
	if limit <= 0 {
		limit = defaultScanLimit
	}
	var rows []*entity.CryptoWithdrawal
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+cryptoWithdrawalColumns+` FROM crypto_withdrawals
		 WHERE status = 'approved' ORDER BY created_at ASC LIMIT $1`,
		limit,
	)
	return rows, err
}

func (r *cryptoWithdrawRepository) ListSending(ctx context.Context, limit int) ([]*entity.CryptoWithdrawal, error) {
	if limit <= 0 {
		limit = defaultScanLimit
	}
	var rows []*entity.CryptoWithdrawal
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+cryptoWithdrawalColumns+` FROM crypto_withdrawals
		 WHERE status IN ('sending', 'broadcasting') ORDER BY created_at ASC LIMIT $1`,
		limit,
	)
	return rows, err
}

func (r *cryptoWithdrawRepository) ClaimForSendingInTx(ctx context.Context, session sqlx.Session, id int64) (int64, error) {
	// 條件式 UPDATE（WHERE status = 'approved'）：同一筆記錄同時被兩個執行緒認領時，
	// PostgreSQL 的列鎖讓第二個交易看到已轉為 'sending' 的值，異動 0 列。
	// 待審核、已駁回的提幣不會被認領，呼叫端必須在觸發任何鏈上 API 之前先取得 RowsAffected = 1。
	res, err := session.ExecCtx(ctx,
		`UPDATE crypto_withdrawals SET status = 'sending', updated_at = NOW()
		 WHERE id = $1 AND status = 'approved'`,
		id,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *cryptoWithdrawRepository) RecordSignedTxInTx(ctx context.Context, session sqlx.Session, id int64, txHash string, expiration, broadcastAt time.Time) (int64, error) {
	res, err := session.ExecCtx(ctx,
		`UPDATE crypto_withdrawals SET tx_hash = $2, tx_expiration = $3, broadcast_at = $4, updated_at = NOW()
		 WHERE id = $1 AND status = 'sending' AND tx_hash IS NULL`,
		id, txHash, expiration, broadcastAt,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *cryptoWithdrawRepository) UpdateFailedInTx(ctx context.Context, session sqlx.Session, id int64, reason *string) (int64, error) {
	res, err := session.ExecCtx(ctx,
		`UPDATE crypto_withdrawals SET status = 'failed', reject_reason = $2, updated_at = NOW()
		 WHERE id = $1 AND status IN ('sending', 'broadcasting')`,
		id, reason,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *cryptoWithdrawRepository) ConfirmInTx(ctx context.Context, session sqlx.Session, id int64, confirmedAt time.Time) (int64, error) {
	// 條件式 UPDATE：重複觸發時不會異動任何列，由 RowsAffected 讓呼叫端判斷是否真的完成了狀態轉換。
	res, err := session.ExecCtx(ctx,
		`UPDATE crypto_withdrawals SET status = 'confirmed', confirmed_at = $2, updated_at = NOW()
		 WHERE id = $1 AND status IN ('sending', 'broadcasting')`,
		id, confirmedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *cryptoWithdrawRepository) ApproveInTx(ctx context.Context, session sqlx.Session, id, reviewerID int64, reviewedAt time.Time) (*entity.CryptoWithdrawal, error) {
	var row entity.CryptoWithdrawal
	err := session.QueryRowCtx(ctx, &row,
		`UPDATE crypto_withdrawals
		 SET status = 'approved', approval_mode = 'manual', reviewed_by = $2, reviewed_at = $3, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending_review'
		 RETURNING `+cryptoWithdrawalColumns,
		id, reviewerID, reviewedAt,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *cryptoWithdrawRepository) RejectInTx(ctx context.Context, session sqlx.Session, id, reviewerID int64, reason string, reviewedAt time.Time) (*entity.CryptoWithdrawal, error) {
	var row entity.CryptoWithdrawal
	err := session.QueryRowCtx(ctx, &row,
		`UPDATE crypto_withdrawals
		 SET status = 'rejected', reviewed_by = $2, reviewed_at = $3, reject_reason = $4, updated_at = NOW()
		 WHERE id = $1 AND status = 'pending_review'
		 RETURNING `+cryptoWithdrawalColumns,
		id, reviewerID, reviewedAt, reason,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *cryptoWithdrawRepository) Exists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowCtx(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM crypto_withdrawals WHERE id = $1)`, id)
	return exists, err
}

func (r *cryptoWithdrawRepository) ListByUserID(ctx context.Context, userID int64, limit, offset int64) ([]*entity.CryptoWithdrawal, error) {
	var rows []*entity.CryptoWithdrawal
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+cryptoWithdrawalColumns+` FROM crypto_withdrawals
		 WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`,
		userID, limit, offset,
	)
	return rows, err
}

func (r *cryptoWithdrawRepository) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`,
		userID,
	)
	return count, err
}

// reviewColumns 後台列表欄位：提幣欄位加上使用者帳號與審核人名稱（未設定名稱時以帳號代替）。
const reviewColumns = `w.id, w.order_no, w.user_id, w.currency, w.amount::text AS amount, w.fee::text AS fee,
	w.network_fee::text AS network_fee, w.to_address, w.tx_hash,
	w.status, w.approval_mode, w.reviewed_by, w.reviewed_at, w.reject_reason, w.tx_expiration, w.broadcast_at, w.confirmed_at,
	w.created_at, w.updated_at, u.username, COALESCE(NULLIF(b.name, ''), b.username) AS reviewer_name`

func (r *cryptoWithdrawRepository) ListForReview(ctx context.Context, tab ReviewTab, limit, offset int64) ([]*entity.CryptoWithdrawalReviewRow, error) {
	cond, ok := reviewTabConditions[tab]
	if !ok {
		return nil, fmt.Errorf("unknown review tab %q", tab)
	}
	var rows []*entity.CryptoWithdrawalReviewRow
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT `+reviewColumns+`
		 FROM crypto_withdrawals w
		 JOIN app_users u ON u.id = w.user_id
		 LEFT JOIN backend_users b ON b.id = w.reviewed_by
		 WHERE `+cond+`
		 ORDER BY w.created_at DESC, w.id DESC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	return rows, err
}

func (r *cryptoWithdrawRepository) CountForReview(ctx context.Context, tab ReviewTab) (int64, error) {
	cond, ok := reviewTabConditions[tab]
	if !ok {
		return 0, fmt.Errorf("unknown review tab %q", tab)
	}
	var count int64
	err := r.db.QueryRowCtx(ctx, &count, `SELECT COUNT(*) FROM crypto_withdrawals w WHERE `+cond)
	return count, err
}
