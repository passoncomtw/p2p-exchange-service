package entity

import "time"

// CryptoWithdrawal 對應 crypto_withdrawals 表（鏈上 USDT 提領記錄）。
// Status: pending（等待處理）/ broadcasting（已認領；簽章後寫入 tx_hash 再廣播）/ confirmed（固化收據成功，已扣款）/
// failed（簽章前失敗、固化收據失敗，或交易已過期且不可能上鏈；餘額解凍）。
type CryptoWithdrawal struct {
	ID        int64   `db:"id"`
	UserID    int64   `db:"user_id"`
	Currency  string  `db:"currency"`
	Amount    string  `db:"amount"`
	ToAddress string  `db:"to_address"`
	TxHash    *string `db:"tx_hash"`
	Status    string  `db:"status"`
	// TxExpiration 已簽章交易的到期時間；未簽章為 nil。
	TxExpiration *time.Time `db:"tx_expiration"`
	BroadcastAt  *time.Time `db:"broadcast_at"`
	ConfirmedAt  *time.Time `db:"confirmed_at"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
}
