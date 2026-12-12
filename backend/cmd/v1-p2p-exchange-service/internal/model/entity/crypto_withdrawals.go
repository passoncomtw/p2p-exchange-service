package entity

import "time"

// 鏈上 USDT 提幣狀態（crypto_withdrawals.status）。
const (
	// CryptoWithdrawStatusPendingReview 已鎖定額度，等待後台審核。
	CryptoWithdrawStatusPendingReview = "pending_review"
	// CryptoWithdrawStatusApproved 已通過（自動或人工），等待出金程序認領。
	CryptoWithdrawStatusApproved = "approved"
	// CryptoWithdrawStatusSending 已認領；簽章後寫入 tx_hash 再廣播，等待固化收據。
	CryptoWithdrawStatusSending = "sending"
	// CryptoWithdrawStatusBroadcasting 升級前已認領的既有提領，依固化收據完成或失敗。
	CryptoWithdrawStatusBroadcasting = "broadcasting"
	// CryptoWithdrawStatusConfirmed 固化收據成功，鎖定額度已扣除。
	CryptoWithdrawStatusConfirmed = "confirmed"
	// CryptoWithdrawStatusFailed 出金失敗，鎖定額度已全額退回可用。
	CryptoWithdrawStatusFailed = "failed"
	// CryptoWithdrawStatusRejected 後台駁回，鎖定額度已全額退回可用。
	CryptoWithdrawStatusRejected = "rejected"
)

// 提幣通過方式（crypto_withdrawals.approval_mode）。
const (
	CryptoWithdrawApprovalAuto   = "auto"
	CryptoWithdrawApprovalManual = "manual"
	CryptoWithdrawApprovalLegacy = "legacy"
)

// CryptoWithdrawal 對應 crypto_withdrawals 表（鏈上 USDT 提幣記錄）。
//
// Amount 為使用者申請、自可用額度鎖定的總額；Fee 為建立時的平台手續費；NetworkFee 為建立時的鏈上網路費；
// 鏈上送出 Amount - Fee - NetworkFee。改版前的既有列 NetworkFee 為 0。
type CryptoWithdrawal struct {
	ID       int64  `db:"id"`
	OrderNo  string `db:"order_no"`
	UserID   int64  `db:"user_id"`
	Currency string `db:"currency"`
	Amount   string `db:"amount"`
	Fee      string `db:"fee"`
	// NetworkFee 建立時取自系統設定的鏈上網路費（USDT），從 Amount 內扣。
	NetworkFee string  `db:"network_fee"`
	ToAddress  string  `db:"to_address"`
	TxHash     *string `db:"tx_hash"`
	Status     string  `db:"status"`
	// ApprovalMode auto / manual / legacy；待審核與駁回為 nil。
	ApprovalMode *string    `db:"approval_mode"`
	ReviewedBy   *int64     `db:"reviewed_by"`
	ReviewedAt   *time.Time `db:"reviewed_at"`
	RejectReason *string    `db:"reject_reason"`
	// TxExpiration 已簽章交易的到期時間；未簽章為 nil。
	TxExpiration *time.Time `db:"tx_expiration"`
	BroadcastAt  *time.Time `db:"broadcast_at"`
	ConfirmedAt  *time.Time `db:"confirmed_at"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
}

// CryptoWithdrawalReviewRow 後台下發列表的單筆：提幣記錄加上使用者帳號與審核人名稱。
type CryptoWithdrawalReviewRow struct {
	CryptoWithdrawal
	Username     string  `db:"username"`
	ReviewerName *string `db:"reviewer_name"`
}
