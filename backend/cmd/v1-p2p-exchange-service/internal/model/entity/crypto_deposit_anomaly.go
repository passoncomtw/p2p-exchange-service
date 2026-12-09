package entity

// CryptoDepositAnomaly 對應 crypto_deposit_anomalies 表：鏈上確定已發生、但無法自動入帳的轉入，留待人工處理。
// ToAddress 為收款地址（熱錢包或專屬地址）；AmountRaw 為事件金額的最小單位整數字串。
type CryptoDepositAnomaly struct {
	TxHash    string `db:"tx_hash"`
	ToAddress string `db:"to_address"`
	Reason    string `db:"reason"`
	AmountRaw string `db:"amount_raw"`
}
