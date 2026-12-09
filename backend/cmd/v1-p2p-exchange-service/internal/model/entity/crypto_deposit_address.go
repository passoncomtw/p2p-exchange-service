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

// CryptoDepositAddressScan 掃描用的專屬地址列：地址本身加上掃描狀態。
// ScanCursorMs 為 nil 代表尚未掃描（起點為配發時間）；LastScannedAt 為 nil 代表從未掃描。
type CryptoDepositAddressScan struct {
	ID              int64      `db:"id"`
	UserID          int64      `db:"user_id"`
	Chain           string     `db:"chain"`
	Address         string     `db:"address"`
	DerivationIndex int64      `db:"derivation_index"`
	XPubFingerprint string     `db:"xpub_fingerprint"`
	CreatedAt       time.Time  `db:"created_at"`
	ScanCursorMs    *int64     `db:"scan_cursor_ms"`
	LastScannedAt   *time.Time `db:"last_scanned_at"`
}

// AddressRow 回傳地址本身的欄位（供重新派生比對）。
func (s *CryptoDepositAddressScan) AddressRow() *CryptoDepositAddress {
	return &CryptoDepositAddress{
		ID:              s.ID,
		UserID:          s.UserID,
		Chain:           s.Chain,
		Address:         s.Address,
		DerivationIndex: s.DerivationIndex,
		XPubFingerprint: s.XPubFingerprint,
		CreatedAt:       s.CreatedAt,
	}
}
