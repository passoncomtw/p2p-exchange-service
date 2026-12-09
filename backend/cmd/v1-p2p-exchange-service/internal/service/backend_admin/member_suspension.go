package backend_admin_service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	apierrors "p2p-exchange/internal/errors"
)

// suspendReasonMaxLength 暫停原因去除前後空白後的字數上限（與 app_users.order_suspend_reason 的 VARCHAR(100) 一致）。
const suspendReasonMaxLength = 100

var (
	ErrSuspendReasonInvalid    = apierrors.New(http.StatusBadRequest, "請填寫暫停原因（1 至 100 字）")
	ErrMemberAlreadySuspended  = apierrors.New(http.StatusConflict, "此使用者已是暫停下單狀態")
	ErrMemberOrderingNotPaused = apierrors.New(http.StatusConflict, "此使用者未暫停下單")
)

func (s *backendAdminService) SuspendMemberOrdering(ctx context.Context, operatorID, memberID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > suspendReasonMaxLength {
		return ErrSuspendReasonInvalid
	}
	return s.changeMemberOrdering(ctx, operatorID, memberID, entity.OrderSuspensionActionSuspend, reason)
}

func (s *backendAdminService) ResumeMemberOrdering(ctx context.Context, operatorID, memberID int64) error {
	return s.changeMemberOrdering(ctx, operatorID, memberID, entity.OrderSuspensionActionResume, "")
}

// changeMemberOrdering 在同一交易內以條件式 UPDATE 變更暫停狀態並寫入操作紀錄；
// 狀態未變更（影響 0 列）時不寫紀錄，依使用者是否存在回 404 或 409。
// 條件式 UPDATE 取得的列鎖與下單交易的 FOR SHARE 互斥，並發時兩者依序生效。
func (s *backendAdminService) changeMemberOrdering(ctx context.Context, operatorID, memberID int64, action, reason string) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		var (
			changed int64
			err     error
		)
		if action == entity.OrderSuspensionActionSuspend {
			changed, err = s.suspensionRepo.SuspendInTx(ctx, session, memberID, operatorID, reason)
		} else {
			changed, err = s.suspensionRepo.ResumeInTx(ctx, session, memberID)
		}
		if err != nil {
			return err
		}
		if changed == 0 {
			exists, err := s.suspensionRepo.ExistsInTx(ctx, session, memberID)
			if err != nil {
				return err
			}
			if !exists {
				return apierrors.ErrNotFound
			}
			if action == entity.OrderSuspensionActionSuspend {
				return ErrMemberAlreadySuspended
			}
			return ErrMemberOrderingNotPaused
		}
		return s.suspensionRepo.AppendLogInTx(ctx, session, &entity.OrderSuspensionLog{
			UserID:     memberID,
			Action:     action,
			Reason:     reason,
			OperatorID: operatorID,
		})
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return appErr
		}
		logx.WithContext(ctx).Errorf("[backend-member-ordering] %s user=%d operator=%d failed: %v", action, memberID, operatorID, err)
		return apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-member-ordering] %s user=%d operator=%d", action, memberID, operatorID)
	return nil
}
