package kyc_service

import (
	"context"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
)

// RequireVerifiedInTx 吃單交易內檢查吃單者已通過實名（商家專屬帳號視為通過）。
// 以一般讀取判斷（已通過本版不可撤銷，不需要列鎖；若日後開放撤銷，須改為與撤銷互斥的列鎖讀取）。
// 未通過或查無使用者回 ErrVerificationRequired；查詢失敗原樣回傳，由呼叫端轉為 500 並回滾交易。
func RequireVerifiedInTx(ctx context.Context, repo kycrepo.KYCRepository, session sqlx.Session, uid int64) error {
	if uid <= 0 {
		return ErrVerificationRequired
	}
	verified, err := repo.IsVerifiedInTx(ctx, session, uid)
	if err != nil {
		return err
	}
	if !verified {
		return ErrVerificationRequired
	}
	return nil
}
