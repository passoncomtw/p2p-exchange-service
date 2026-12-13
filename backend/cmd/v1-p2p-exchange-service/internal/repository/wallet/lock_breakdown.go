package walletrepo

import (
	"context"

	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
)

// LockBreakdown 使用者 USDT 鎖定額度依來源的拆分（十進位字串）；三者合計即錢包的 frozen_balance。
//   - WithdrawLocked：本人尚未終結（confirmed、rejected、failed 以外）的鏈上提幣申請總額（建立時自可用轉入鎖定的數量）。
//   - OrderLocked：出售鎖定，(a) 本人為賣方（不分掛單類型）的進行中訂單數量，加上 (b) 本人 active、paused 的 sell 掛單剩餘量。
//     sell 掛單建立時鎖定總量，吃單只扣掛單剩餘量、不另外鎖定，因此 (a) 與 (b) 不重複；buy 掛單由吃單的賣方在下單時鎖定，計入 (a)。
//   - DepositLocked：本人 pending 信用卡充值鎖定的 locked_usdt（NULL 視為 0）。鏈上充值不鎖定，不列入。
type LockBreakdown struct {
	WithdrawLocked string `db:"withdraw_locked"`
	OrderLocked    string `db:"order_locked"`
	DepositLocked  string `db:"deposit_locked"`
}

// lockBreakdownQuery $1 為使用者 id；各來源只計 USDT。
const lockBreakdownQuery = `SELECT
	(SELECT COALESCE(SUM(amount), 0) FROM crypto_withdrawals
	  WHERE user_id = $1 AND currency = 'USDT' AND status NOT IN ('confirmed', 'rejected', 'failed'))::text AS withdraw_locked,
	((SELECT COALESCE(SUM(crypto_amount), 0) FROM orders
	   WHERE seller_id = $1 AND crypto_currency = 'USDT' AND status IN ` + orderrepo.ActiveStatusesSQL + `)
	 + (SELECT COALESCE(SUM(remaining_amount), 0) FROM listings
	   WHERE user_id = $1 AND type = 'sell' AND crypto_currency = 'USDT' AND status IN ('active', 'paused')))::text AS order_locked,
	(SELECT COALESCE(SUM(COALESCE(locked_usdt, 0)), 0) FROM fiat_deposits
	  WHERE user_id = $1 AND status = 'pending')::text AS deposit_locked`

func (r *walletRepository) FindUSDTLockBreakdown(ctx context.Context, userID int64) (*LockBreakdown, error) {
	var b LockBreakdown
	if err := r.db.QueryRowCtx(ctx, &b, lockBreakdownQuery, userID); err != nil {
		return nil, err
	}
	return &b, nil
}
