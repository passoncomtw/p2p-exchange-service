package entity

import "time"

// CryptoDepositAddress 對應 crypto_deposit_addresses 表（使用者專屬充值地址）。
// Address 由帳戶層 xpub 以 xpub/0/{DerivationIndex} 派生；XPubFingerprint 為派生時使用的 xpub 指紋。
type CryptoDepositAddress struct {
	ID              int64     `db:"id"`
	UserID          int64     `db:"user_id"`
	Chain           string    `db:"chain"`
	Address         string    `db:"address"`
	DerivationIndex int64     `db:"derivation_index"`
	XPubFingerprint string    `db:"xpub_fingerprint"`
	CreatedAt       time.Time `db:"created_at"`
}
