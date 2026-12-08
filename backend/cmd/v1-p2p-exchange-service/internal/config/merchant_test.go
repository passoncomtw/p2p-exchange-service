package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func merchantTestConfig() Config {
	var c Config
	c.App.AccessSecret = "app-secret"
	c.Backend.AccessSecret = "backend-secret"
	c.Database.DSN = "postgresql://test:test@localhost/test"
	c.Redis.Addr = "localhost:6379"
	c.Merchant.AccessSecret = strings.Repeat("m", MinMerchantSecretLength)
	c.Merchant.AccessExpire = 3600
	c.Merchant.TOTPEncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, MerchantTOTPKeyBytes))
	return c
}

// TestMerchantSettingsValid 設定齊全且合法時啟用，並解出 32 bytes 加密金鑰。
func TestMerchantSettingsValid(t *testing.T) {
	s := merchantTestConfig().MerchantSettings()
	if !s.Enabled || len(s.TOTPKey) != MerchantTOTPKeyBytes || s.AccessExpire != 3600 {
		t.Fatalf("expected enabled settings, got enabled=%v reason=%q", s.Enabled, s.DisabledReason)
	}
}

// TestMerchantSettingsFailClosed 任一設定缺漏或不合法時停用，且停用的設定不帶任何密鑰；
// 商家設定不合法不影響服務啟動（Validate 仍通過）。
func TestMerchantSettingsFailClosed(t *testing.T) {
	cases := map[string]func(c *Config){
		"secret missing":        func(c *Config) { c.Merchant.AccessSecret = "" },
		"secret too short":      func(c *Config) { c.Merchant.AccessSecret = strings.Repeat("m", MinMerchantSecretLength-1) },
		"secret equals app":     func(c *Config) { c.App.AccessSecret = c.Merchant.AccessSecret },
		"secret equals backend": func(c *Config) { c.Backend.AccessSecret = c.Merchant.AccessSecret },
		"key missing":           func(c *Config) { c.Merchant.TOTPEncryptionKey = "" },
		"key not base64":        func(c *Config) { c.Merchant.TOTPEncryptionKey = "not-base64!!" },
		"key 16 bytes":          func(c *Config) { c.Merchant.TOTPEncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, 16)) },
		"key 33 bytes":          func(c *Config) { c.Merchant.TOTPEncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, 33)) },
		"expire zero":           func(c *Config) { c.Merchant.AccessExpire = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := merchantTestConfig()
			mutate(&c)
			s := c.MerchantSettings()
			if s.Enabled || s.AccessSecret != "" || s.TOTPKey != nil || s.DisabledReason == "" {
				t.Fatalf("expected disabled settings without secrets, got %+v", s)
			}
			if strings.Contains(s.DisabledReason, c.Merchant.AccessSecret) && c.Merchant.AccessSecret != "" {
				t.Fatal("disabled reason leaks the secret")
			}
			if name != "secret equals app" && name != "secret equals backend" {
				if err := c.Validate(); err != nil {
					t.Fatalf("invalid merchant settings must not block startup: %v", err)
				}
			}
		})
	}
}
