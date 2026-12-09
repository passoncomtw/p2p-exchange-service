package config

import (
	"encoding/base64"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// MinMerchantSecretLength 商家 JWT 密鑰最少字元數。
	MinMerchantSecretLength = 32
	// MerchantTOTPKeyBytes 二次驗證秘密加密金鑰（AES-256）的位元組數。
	MerchantTOTPKeyBytes = 32
)

// MerchantSettings 驗證後的商家設定。Enabled 為 false 時，商家登入、/merchant/* 與營運開通、重設端點一律回 503，
// 且不得以 AccessSecret 建立任何 JWT 驗證或簽發（此時 AccessSecret 與 TOTPKey 皆為空）。
type MerchantSettings struct {
	Enabled      bool
	AccessSecret string
	AccessExpire int64
	TOTPKey      []byte
	// DisabledReason 停用原因（不含任何密鑰內容），供啟動 log 使用。
	DisabledReason string
}

// MerchantSettings 驗證商家設定：兩個密鑰都必須設定、AccessSecret 至少 32 字元且不得與 App 或後台密鑰相同、
// 加密金鑰須為 base64 編碼的 32 bytes、AccessExpire 須為正數。任一不符即回傳停用的設定。
func (c Config) MerchantSettings() MerchantSettings {
	disabled := func(reason string) MerchantSettings {
		return MerchantSettings{DisabledReason: reason}
	}
	m := c.Merchant
	switch {
	case m.AccessSecret == "":
		return disabled("MERCHANT_JWT_ACCESS_SECRET is not set")
	case len(m.AccessSecret) < MinMerchantSecretLength:
		return disabled("MERCHANT_JWT_ACCESS_SECRET is shorter than 32 characters")
	case m.AccessSecret == c.App.AccessSecret || m.AccessSecret == c.Backend.AccessSecret:
		return disabled("MERCHANT_JWT_ACCESS_SECRET must differ from the App and Backend JWT secrets")
	case m.AccessExpire <= 0:
		return disabled("Merchant.AccessExpire must be positive")
	case m.TOTPEncryptionKey == "":
		return disabled("MERCHANT_TOTP_ENCRYPTION_KEY is not set")
	}
	key, err := base64.StdEncoding.DecodeString(m.TOTPEncryptionKey)
	if err != nil || len(key) != MerchantTOTPKeyBytes {
		return disabled("MERCHANT_TOTP_ENCRYPTION_KEY must be base64-encoded 32 bytes")
	}
	return MerchantSettings{
		Enabled:      true,
		AccessSecret: m.AccessSecret,
		AccessExpire: m.AccessExpire,
		TOTPKey:      key,
	}
}

// NewMerchantSettings 供 fx 注入；停用時於啟動 log 說明原因。
func NewMerchantSettings(cfg *Config) MerchantSettings {
	s := cfg.MerchantSettings()
	if s.Enabled {
		logx.Info("[merchant] merchant login enabled")
	} else {
		logx.Errorf("[merchant] merchant login and onboarding disabled (endpoints return 503): %s", s.DisabledReason)
	}
	return s
}
