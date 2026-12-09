package entity

// CryptoDepositAdminRow 後台鏈上充值列表的單筆：充值記錄加上使用者帳號。
type CryptoDepositAdminRow struct {
	CryptoDeposit
	Username string `db:"username"`
}

// FiatDepositAdminRow 後台信用卡充值列表的單筆：充值訂單加上使用者帳號與對外狀態。
// DisplayStatus 由資料庫依訂單狀態、付款未成功通知、callback_missing 異常與付款期限推導。
type FiatDepositAdminRow struct {
	FiatDeposit
	Username      string `db:"username"`
	DisplayStatus string `db:"display_status"`
}
