// Package ordersuspensionrepo 存取 App 使用者的暫停下單狀態（app_users.order_suspended_*）與操作紀錄。
package ordersuspensionrepo

import (
	"context"
	"slices"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

type OrderSuspensionRepository interface {
	// FindForShareInTx 在交易內依 user id 升冪逐列以 SELECT ... FOR SHARE 讀取暫停狀態並持有共享鎖到交易結束，
	// 讓同時進行的暫停（條件式 UPDATE）必須等下單交易結束，反之亦然。
	// 重複的 id 只讀一次；任一使用者不存在時回傳 sqlx.ErrNotFound。
	FindForShareInTx(ctx context.Context, session sqlx.Session, userIDs ...int64) ([]entity.OrderSuspension, error)
	// LockForTakeInTx 吃單交易使用：依 user id 升冪逐列鎖定並讀取暫停狀態，持有到交易結束。
	// 吃單者的列以 FOR NO KEY UPDATE 鎖定，讓同一吃單者的建單依序執行（進行中與取消筆數檢查不會並發穿過）；
	// 掛單者的列以 FOR SHARE 鎖定，與暫停的條件式 UPDATE 互斥。兩種鎖都不阻擋外鍵檢查（FOR KEY SHARE），
	// 因此其他交易寫入參照 app_users 的資料（訂單、提幣申請）不會被擋住。
	// 兩人為同一 id 時只鎖一次（以吃單者模式）；任一使用者不存在時回傳 sqlx.ErrNotFound。
	LockForTakeInTx(ctx context.Context, session sqlx.Session, takerID, ownerID int64) ([]entity.OrderSuspension, error)
	// SuspendInTx 以條件式 UPDATE 把未暫停的 App 會員改為暫停，回傳影響列數；
	// 0 代表會員不存在（含商家專屬帳號）或已是暫停狀態，以 ExistsInTx 區分。
	SuspendInTx(ctx context.Context, session sqlx.Session, userID, operatorID int64, reason string) (int64, error)
	// ResumeInTx 以條件式 UPDATE 把暫停中的 App 會員恢復，回傳影響列數；
	// 0 代表會員不存在（含商家專屬帳號）或未暫停，以 ExistsInTx 區分。
	ResumeInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error)
	// ExistsInTx App 會員是否存在；商家專屬帳號視為不存在（營運的會員操作不適用於商家）。
	ExistsInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error)
	// AppendLogInTx 新增一筆暫停或恢復紀錄；created_at 由資料庫填入。
	AppendLogInTx(ctx context.Context, session sqlx.Session, log *entity.OrderSuspensionLog) error
}

const (
	suspensionStatusSelect = `SELECT id, order_suspended_at IS NOT NULL AS suspended, COALESCE(order_suspend_reason, '') AS reason
		FROM app_users WHERE id = $1`

	findForShareQuery       = suspensionStatusSelect + ` FOR SHARE`
	findForNoKeyUpdateQuery = suspensionStatusSelect + ` FOR NO KEY UPDATE`

	suspendQuery = `UPDATE app_users
		SET order_suspended_at = NOW(), order_suspend_reason = $2, order_suspended_by = $3, updated_at = NOW()
		WHERE id = $1 AND order_suspended_at IS NULL` + notMerchantCondition

	resumeQuery = `UPDATE app_users
		SET order_suspended_at = NULL, order_suspend_reason = NULL, order_suspended_by = NULL, updated_at = NOW()
		WHERE id = $1 AND order_suspended_at IS NOT NULL` + notMerchantCondition

	// notMerchantCondition 營運的會員暫停與恢復不適用於商家專屬帳號。
	notMerchantCondition = ` AND NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = app_users.id)`

	appendLogQuery = `INSERT INTO user_order_suspension_logs (user_id, action, reason, operator_id) VALUES ($1, $2, $3, $4)`
)

type orderSuspensionRepository struct{}

func New() OrderSuspensionRepository {
	return &orderSuspensionRepository{}
}

func (r *orderSuspensionRepository) FindForShareInTx(ctx context.Context, session sqlx.Session, userIDs ...int64) ([]entity.OrderSuspension, error) {
	ids := slices.Clone(userIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)

	out := make([]entity.OrderSuspension, 0, len(ids))
	for _, id := range ids {
		var s entity.OrderSuspension
		if err := session.QueryRowCtx(ctx, &s, findForShareQuery, id); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *orderSuspensionRepository) LockForTakeInTx(ctx context.Context, session sqlx.Session, takerID, ownerID int64) ([]entity.OrderSuspension, error) {
	ids := []int64{takerID, ownerID}
	slices.Sort(ids)
	ids = slices.Compact(ids)

	out := make([]entity.OrderSuspension, 0, len(ids))
	for _, id := range ids {
		query := findForShareQuery
		if id == takerID {
			query = findForNoKeyUpdateQuery
		}
		var s entity.OrderSuspension
		if err := session.QueryRowCtx(ctx, &s, query, id); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *orderSuspensionRepository) SuspendInTx(ctx context.Context, session sqlx.Session, userID, operatorID int64, reason string) (int64, error) {
	return execRowsAffected(ctx, session, suspendQuery, userID, reason, operatorID)
}

func (r *orderSuspensionRepository) ResumeInTx(ctx context.Context, session sqlx.Session, userID int64) (int64, error) {
	return execRowsAffected(ctx, session, resumeQuery, userID)
}

func (r *orderSuspensionRepository) ExistsInTx(ctx context.Context, session sqlx.Session, userID int64) (bool, error) {
	var exists bool
	err := session.QueryRowCtx(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM app_users WHERE id = $1`+notMerchantCondition+`)`, userID)
	return exists, err
}

func (r *orderSuspensionRepository) AppendLogInTx(ctx context.Context, session sqlx.Session, log *entity.OrderSuspensionLog) error {
	_, err := session.ExecCtx(ctx, appendLogQuery, log.UserID, log.Action, log.Reason, log.OperatorID)
	return err
}

func execRowsAffected(ctx context.Context, session sqlx.Session, query string, args ...any) (int64, error) {
	result, err := session.ExecCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
