package config

import (
	"bytes"
	"encoding/base64"

	"github.com/zeromicro/go-zero/core/logx"
)

// KYCKeyBytes 實名資料加密金鑰（AES-256）的位元組數。
const KYCKeyBytes = 32

// KYCSettings 驗證後的實名資料加密設定。Enabled 為 false 時 Key 為空：
// 送審、後台實名詳情、照片與審核一律回 503；狀態查詢、列表與功能限制照常（未通過者仍被拒絕）。
type KYCSettings struct {
	Enabled bool
	Key     []byte
	// DisabledReason 停用原因（不含任何金鑰內容），供啟動 log 使用。
	DisabledReason string
}

// KYCSettings 驗證實名加密金鑰：必須為 base64 編碼的 32 bytes，且不得與商家二次驗證加密金鑰相同。
func (c Config) KYCSettings() KYCSettings {
	disabled := func(reason string) KYCSettings {
		return KYCSettings{DisabledReason: reason}
	}
	raw := c.KYC.EncryptionKey
	if raw == "" {
		return disabled("KYC_ENCRYPTION_KEY is not set")
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != KYCKeyBytes {
		return disabled("KYC_ENCRYPTION_KEY must be base64-encoded 32 bytes")
	}
	if c.Merchant.TOTPEncryptionKey != "" {
		merchantKey, err := base64.StdEncoding.DecodeString(c.Merchant.TOTPEncryptionKey)
		if raw == c.Merchant.TOTPEncryptionKey || (err == nil && bytes.Equal(key, merchantKey)) {
			return disabled("KYC_ENCRYPTION_KEY must differ from MERCHANT_TOTP_ENCRYPTION_KEY")
		}
	}
	return KYCSettings{Enabled: true, Key: key}
}

// NewKYCSettings 供 fx 注入；停用時於啟動 log 說明原因。
func NewKYCSettings(cfg *Config) KYCSettings {
	s := cfg.KYCSettings()
	if s.Enabled {
		logx.Info("[kyc] kyc data encryption enabled")
	} else {
		logx.Errorf("[kyc] kyc submission and review disabled (endpoints return 503): %s", s.DisabledReason)
	}
	return s
}
