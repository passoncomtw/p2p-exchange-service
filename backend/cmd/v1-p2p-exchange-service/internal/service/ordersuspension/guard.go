// Package ordersuspension 在下單交易內檢查使用者是否被後台暫停下單。
//
// 「下單」包含吃單（建立訂單）與建立掛單；付款、放行、取消、逾時與出入金不受影響。
// 檢查必須在下單交易內、掛單列之後與錢包之前執行，持有使用者列的鎖到交易結束（建立掛單為 FOR SHARE；
// 吃單時吃單者為 FOR NO KEY UPDATE、掛單者為 FOR SHARE），與後台暫停的條件式 UPDATE 互斥：
// 兩者並發時只會是「下單先成立」或「下單被拒」。
package ordersuspension

import (
	"context"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	apierrors "p2p-exchange/internal/errors"
)

// ErrListingUnavailable 掛單者被暫停下單時，他人吃該掛單得到的錯誤；刻意不透露掛單者被暫停或原因。
var ErrListingUnavailable = apierrors.New(http.StatusBadRequest, "listing is not available")

// SuspendedError 本人被暫停下單時的錯誤，訊息含後台填寫的原因（只回給本人）。
func SuspendedError(reason string) *apierrors.AppError {
	return apierrors.New(http.StatusForbidden, "您的下單功能已暫停，原因："+reason)
}

// RequireTakeAllowedInTx 吃單：吃單者與掛單者都不可被暫停。
// 兩人的使用者列依 id 升冪鎖定（吃單者 FOR NO KEY UPDATE、掛單者 FOR SHARE），持有到交易結束；
// 同一吃單者的建單因此依序執行，呼叫端在此之後查詢的進行中與取消筆數不會被並發建單穿過。
// 查不到使用者或查詢失敗一律拒絕。
func RequireTakeAllowedInTx(ctx context.Context, repo ordersuspensionrepo.OrderSuspensionRepository, session sqlx.Session, takerID, ownerID int64) error {
	statuses, err := repo.LockForTakeInTx(ctx, session, takerID, ownerID)
	if err != nil {
		return rejectLookupError(err)
	}
	for _, s := range statuses {
		if s.UserID == takerID && s.Suspended {
			return SuspendedError(s.Reason)
		}
	}
	for _, s := range statuses {
		if s.UserID == ownerID && s.Suspended {
			return ErrListingUnavailable
		}
	}
	return nil
}

// RequirePostAllowedInTx 建立掛單：掛單者不可被暫停。查不到使用者或查詢失敗一律拒絕。
func RequirePostAllowedInTx(ctx context.Context, repo ordersuspensionrepo.OrderSuspensionRepository, session sqlx.Session, userID int64) error {
	statuses, err := repo.FindForShareInTx(ctx, session, userID)
	if err != nil {
		return rejectLookupError(err)
	}
	for _, s := range statuses {
		if s.Suspended {
			return SuspendedError(s.Reason)
		}
	}
	return nil
}

// rejectLookupError 使用者不存在回 403；其餘錯誤原樣回傳，由呼叫端轉為 500 並回滾交易。
func rejectLookupError(err error) error {
	if errors.Is(err, sqlx.ErrNotFound) {
		return apierrors.ErrForbidden
	}
	return err
}
