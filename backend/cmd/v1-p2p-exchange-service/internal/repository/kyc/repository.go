// Package kycrepo 存取 App 使用者的實名認證資料（user_kyc）、審核紀錄與查看紀錄。
//
// 個資欄位（姓名、身分證字號、照片）一律以密文存取，且讀寫個資的查詢只走 database/sql 的原始連線（RawDB），
// 不經 go-zero sqlx：go-zero 會把 SQL 連同參數值寫進慢查詢與錯誤日誌。
// 只有不帶個資參數的交易內狀態讀取（IsVerifiedInTx，參數只有 user id）使用 go-zero 的交易 session。
package kycrepo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// ErrNotFound 查無實名資料（或對象為商家專屬帳號）。
var ErrNotFound = sqlx.ErrNotFound

type KYCRepository interface {
	// IsVerifiedInTx 在呼叫端交易內以一般讀取（不加鎖）判斷使用者是否可使用受限功能：
	// 商家專屬帳號或實名已通過為 true；查無使用者或未通過為 false。已通過本版不可撤銷，因此不需要列鎖。
	IsVerifiedInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error)
	// IsVerified 同 IsVerifiedInTx，不在交易內。
	IsVerified(ctx context.Context, userID int64) (bool, error)
	// FindUserState 讀取使用者本人的實名狀態（含身分證字號密文，供遮罩顯示）。
	FindUserState(ctx context.Context, userID int64) (*entity.KYCUserState, error)
	// Submit 以條件式寫入送審：沒有資料時新增、已駁回時覆寫並回到 pending；
	// 審核中、已通過或為商家專屬帳號時不寫入並回傳 false。
	Submit(ctx context.Context, s *entity.KYCSubmission) (bool, error)
	// Review 在同一交易內以條件式 UPDATE 把 pending 改為 approved 或 rejected，並寫入審核紀錄；
	// 未變更時不寫紀錄，exists 表示該使用者是否有（非商家的）實名資料。
	Review(ctx context.Context, userID, operatorID int64, action, reason string) (changed, exists bool, err error)
	// List 後台列表（不含個資密文、排除商家專屬帳號），status 為空字串時不過濾。
	List(ctx context.Context, status string, limit, offset int64) ([]entity.KYCListRow, error)
	// Count 後台列表總筆數，條件同 List。
	Count(ctx context.Context, status string) (int64, error)
	// FindDetailWithAccessLog 在同一交易內讀取詳情、寫入查看紀錄並讀取審核紀錄；
	// 交易提交成功才回傳資料（查看紀錄寫入失敗即不回資料）。查無回 ErrNotFound 且不寫紀錄。
	FindDetailWithAccessLog(ctx context.Context, userID, operatorID int64) (*entity.KYCDetail, []entity.KYCReviewLog, error)
	// FindPhotoWithAccessLog 同 FindDetailWithAccessLog，讀取單張照片；resource 為 photo_front 或 photo_back。
	FindPhotoWithAccessLog(ctx context.Context, userID, operatorID int64, resource string) (*entity.KYCPhoto, error)
}

const (
	notMerchant = ` NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = k.user_id)`

	isVerifiedQuery = `SELECT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = $1)
		OR EXISTS (SELECT 1 FROM user_kyc k WHERE k.user_id = $1 AND k.status = 'approved')`

	userStateQuery = `SELECT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = u.id),
		COALESCE(k.status, ''), COALESCE(k.reject_reason, ''), k.submitted_at, k.reviewed_at, k.id_number_enc
		FROM app_users u LEFT JOIN user_kyc k ON k.user_id = u.id WHERE u.id = $1`

	submitQuery = `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc,
			front_photo_enc, front_photo_mime, back_photo_enc, back_photo_mime, submitted_at, updated_at)
		SELECT $1::bigint, 'pending', $2::bytea, $3::bytea, $4::bytea, $5::varchar, $6::bytea, $7::varchar, NOW(), NOW()
		WHERE NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = $1::bigint)
		ON CONFLICT (user_id) DO UPDATE SET
			status = 'pending',
			name_enc = EXCLUDED.name_enc,
			id_number_enc = EXCLUDED.id_number_enc,
			front_photo_enc = EXCLUDED.front_photo_enc,
			front_photo_mime = EXCLUDED.front_photo_mime,
			back_photo_enc = EXCLUDED.back_photo_enc,
			back_photo_mime = EXCLUDED.back_photo_mime,
			submitted_at = NOW(),
			reviewed_at = NULL,
			reviewed_by = NULL,
			reject_reason = NULL,
			updated_at = NOW()
		WHERE user_kyc.status = 'rejected'`

	reviewQuery = `UPDATE user_kyc k SET status = $2, reviewed_at = NOW(), reviewed_by = $3, reject_reason = $4::varchar, updated_at = NOW()
		WHERE k.user_id = $1 AND k.status = 'pending' AND` + notMerchant

	existsQuery = `SELECT EXISTS (SELECT 1 FROM user_kyc k WHERE k.user_id = $1 AND` + notMerchant + `)`

	appendReviewLogQuery = `INSERT INTO user_kyc_review_logs (user_id, action, reason, operator_id) VALUES ($1, $2, $3, $4)`

	listColumns = `k.user_id, u.username, u.phone, k.status, k.submitted_at, k.reviewed_at, b.username, k.reject_reason`
	listFrom    = ` FROM user_kyc k
		JOIN app_users u ON u.id = k.user_id
		LEFT JOIN backend_users b ON b.id = k.reviewed_by
		WHERE ($1 = '' OR k.status = $1) AND` + notMerchant

	listQuery  = `SELECT ` + listColumns + `, k.name_enc` + listFrom + ` ORDER BY k.submitted_at DESC, k.user_id DESC LIMIT $2 OFFSET $3`
	countQuery = `SELECT COUNT(*)` + listFrom

	detailQuery = `SELECT ` + listColumns + `, k.name_enc, k.id_number_enc, k.front_photo_mime, k.back_photo_mime` + `
		FROM user_kyc k
		JOIN app_users u ON u.id = k.user_id
		LEFT JOIN backend_users b ON b.id = k.reviewed_by
		WHERE k.user_id = $1 AND` + notMerchant

	reviewLogsQuery = `SELECT l.action, l.reason, l.operator_id, COALESCE(b.username, ''), l.created_at
		FROM user_kyc_review_logs l LEFT JOIN backend_users b ON b.id = l.operator_id
		WHERE l.user_id = $1 ORDER BY l.created_at DESC, l.id DESC`

	frontPhotoQuery = `SELECT k.front_photo_enc, k.front_photo_mime FROM user_kyc k WHERE k.user_id = $1 AND` + notMerchant
	backPhotoQuery  = `SELECT k.back_photo_enc, k.back_photo_mime FROM user_kyc k WHERE k.user_id = $1 AND` + notMerchant

	appendAccessLogQuery = `INSERT INTO user_kyc_access_logs (user_id, resource, operator_id) VALUES ($1, $2, $3)`
)

type kycRepository struct {
	conn sqlx.SqlConn
}

func New(conn sqlx.SqlConn) KYCRepository {
	return &kycRepository{conn: conn}
}

// raw 取得不記錄 SQL 與參數的 database/sql 連線池（與 go-zero 共用同一個連線池）。
func (r *kycRepository) raw() (*sql.DB, error) {
	return r.conn.RawDB()
}

func (r *kycRepository) IsVerifiedInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error) {
	var verified bool
	if err := session.QueryRowCtx(ctx, &verified, isVerifiedQuery, userID); err != nil {
		return false, err
	}
	return verified, nil
}

func (r *kycRepository) IsVerified(ctx context.Context, userID int64) (bool, error) {
	db, err := r.raw()
	if err != nil {
		return false, err
	}
	var verified bool
	if err := db.QueryRowContext(ctx, isVerifiedQuery, userID).Scan(&verified); err != nil {
		return false, err
	}
	return verified, nil
}

func (r *kycRepository) FindUserState(ctx context.Context, userID int64) (*entity.KYCUserState, error) {
	db, err := r.raw()
	if err != nil {
		return nil, err
	}
	s := entity.KYCUserState{UserExists: true}
	err = db.QueryRowContext(ctx, userStateQuery, userID).
		Scan(&s.IsMerchant, &s.Status, &s.RejectReason, &s.SubmittedAt, &s.ReviewedAt, &s.IDNumberEnc)
	if errors.Is(err, sql.ErrNoRows) {
		return &entity.KYCUserState{Status: entity.KYCStatusNone}, nil
	}
	if err != nil {
		return nil, err
	}
	if s.Status == "" {
		s.Status = entity.KYCStatusNone
	}
	return &s, nil
}

func (r *kycRepository) Submit(ctx context.Context, s *entity.KYCSubmission) (bool, error) {
	db, err := r.raw()
	if err != nil {
		return false, err
	}
	res, err := db.ExecContext(ctx, submitQuery, s.UserID, s.NameEnc, s.IDNumberEnc,
		s.FrontPhotoEnc, s.FrontPhotoMIME, s.BackPhotoEnc, s.BackPhotoMIME)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *kycRepository) Review(ctx context.Context, userID, operatorID int64, action, reason string) (changed, exists bool, err error) {
	db, err := r.raw()
	if err != nil {
		return false, false, err
	}
	status := entity.KYCStatusApproved
	var rejectReason any
	if action == entity.KYCReviewActionReject {
		status = entity.KYCStatusRejected
		rejectReason = reason
	}
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, reviewQuery, userID, status, operatorID, rejectReason)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			changed = false
			return tx.QueryRowContext(ctx, existsQuery, userID).Scan(&exists)
		}
		changed, exists = true, true
		_, err = tx.ExecContext(ctx, appendReviewLogQuery, userID, action, reason, operatorID)
		return err
	})
	if err != nil {
		return false, false, err
	}
	return changed, exists, nil
}

func (r *kycRepository) List(ctx context.Context, status string, limit, offset int64) ([]entity.KYCListRow, error) {
	db, err := r.raw()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, listQuery, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.KYCListRow
	for rows.Next() {
		var item entity.KYCListRow
		if err := rows.Scan(append(listScanTargets(&item.KYCListItem), &item.NameEnc)...); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *kycRepository) Count(ctx context.Context, status string) (int64, error) {
	db, err := r.raw()
	if err != nil {
		return 0, err
	}
	var n int64
	if err := db.QueryRowContext(ctx, countQuery, status).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *kycRepository) FindDetailWithAccessLog(ctx context.Context, userID, operatorID int64) (*entity.KYCDetail, []entity.KYCReviewLog, error) {
	db, err := r.raw()
	if err != nil {
		return nil, nil, err
	}
	var (
		detail entity.KYCDetail
		logs   []entity.KYCReviewLog
	)
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		targets := append(listScanTargets(&detail.KYCListItem),
			&detail.NameEnc, &detail.IDNumberEnc, &detail.FrontPhotoMIME, &detail.BackPhotoMIME)
		if err := tx.QueryRowContext(ctx, detailQuery, userID).Scan(targets...); err != nil {
			return notFound(err)
		}
		if _, err := tx.ExecContext(ctx, appendAccessLogQuery, userID, entity.KYCAccessDetail, operatorID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, reviewLogsQuery, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l entity.KYCReviewLog
			if err := rows.Scan(&l.Action, &l.Reason, &l.OperatorID, &l.OperatorName, &l.CreatedAt); err != nil {
				return err
			}
			logs = append(logs, l)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, nil, err
	}
	return &detail, logs, nil
}

func (r *kycRepository) FindPhotoWithAccessLog(ctx context.Context, userID, operatorID int64, resource string) (*entity.KYCPhoto, error) {
	var query string
	switch resource {
	case entity.KYCAccessPhotoFront:
		query = frontPhotoQuery
	case entity.KYCAccessPhotoBack:
		query = backPhotoQuery
	default:
		return nil, errors.New("kycrepo: unknown photo resource")
	}
	db, err := r.raw()
	if err != nil {
		return nil, err
	}
	var photo entity.KYCPhoto
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, query, userID).Scan(&photo.Enc, &photo.MIME); err != nil {
			return notFound(err)
		}
		_, err := tx.ExecContext(ctx, appendAccessLogQuery, userID, resource, operatorID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &photo, nil
}

func listScanTargets(item *entity.KYCListItem) []any {
	return []any{&item.UserID, &item.Username, &item.Phone, &item.Status, &item.SubmittedAt,
		&item.ReviewedAt, &item.ReviewerName, &item.RejectReason}
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// inTx 以原始連線執行交易（資料庫預設的 READ COMMITTED，不指定隔離級別）：fn 回傳錯誤或提交失敗時回滾並回傳錯誤。
// 交易內每個查詢都帶 ctx，請求取消時查詢中止並回滾。
func inTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
