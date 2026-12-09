package config

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func kycTestConfig() Config {
	c := merchantTestConfig()
	c.KYC.EncryptionKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, KYCKeyBytes))
	return c
}

// TestKYCSettingsValid 合法金鑰時啟用並解出 32 bytes。
func TestKYCSettingsValid(t *testing.T) {
	s := kycTestConfig().KYCSettings()
	if !s.Enabled || len(s.Key) != KYCKeyBytes || s.DisabledReason != "" {
		t.Fatalf("expected enabled settings, got enabled=%v reason=%q", s.Enabled, s.DisabledReason)
	}
}

// TestKYCSettingsFailClosed 金鑰缺漏、格式不符或與商家二次驗證金鑰相同時停用且不帶金鑰；不影響服務啟動。
func TestKYCSettingsFailClosed(t *testing.T) {
	cases := map[string]func(c *Config){
		"missing":      func(c *Config) { c.KYC.EncryptionKey = "" },
		"not base64":   func(c *Config) { c.KYC.EncryptionKey = "not-base64!!" },
		"16 bytes":     func(c *Config) { c.KYC.EncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, 16)) },
		"33 bytes":     func(c *Config) { c.KYC.EncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, 33)) },
		"same as totp": func(c *Config) { c.KYC.EncryptionKey = c.Merchant.TOTPEncryptionKey },
		// 未使用的尾端位元不同（非標準編碼）但解出相同的 32 bytes。
		"same bytes as totp, different encoding": func(c *Config) {
			canonical := base64.StdEncoding.EncodeToString(make([]byte, MerchantTOTPKeyBytes))
			c.Merchant.TOTPEncryptionKey = canonical
			c.KYC.EncryptionKey = canonical[:len(canonical)-2] + "B="
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := kycTestConfig()
			mutate(&c)
			s := c.KYCSettings()
			if s.Enabled || s.Key != nil || s.DisabledReason == "" {
				t.Fatalf("expected disabled settings without key, got enabled=%v reason=%q", s.Enabled, s.DisabledReason)
			}
			if err := c.Validate(); err != nil {
				t.Fatalf("invalid kyc settings must not block startup: %v", err)
			}
		})
	}
}
