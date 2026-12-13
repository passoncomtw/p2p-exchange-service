package config

import (
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func demoBaseConfig() Config {
	var c Config
	c.Demo = true
	c.App.AccessSecret = "app-secret"
	c.Backend.AccessSecret = "backend-secret"
	c.Database.DSN = "postgresql://test:test@localhost/test"
	c.Redis.Addr = "localhost:6379"
	c.Tron.Network = "nile"
	c.Tron.USDTContractAddress = "TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"
	c.Tron.TronGridURL = "https://nile.trongrid.io"
	c.Tron.HotWalletAddress = "T-hot-wallet"
	c.Tron.HotWalletPrivateKey = "unused"
	c.ECPay.BaseURL = "https://payment-stage.ecpay.com.tw"
	return c
}

// TestDemoTargetsValidation Demo 版本只允許測試鏈與綠界測試站；關閉 Demo 後不檢查。
func TestDemoTargetsValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		ok     bool
	}{
		{"nile and ecpay stage", func(c *Config) {}, true},
		{"self-hosted node", func(c *Config) { c.Tron.TronGridURL = "http://node.internal:8090" }, true},
		{"mainnet network", func(c *Config) { c.Tron.Network = "mainnet" }, false},
		{"mainnet usdt contract", func(c *Config) { c.Tron.USDTContractAddress = mainnetUSDTTRC20 }, false},
		{"trongrid mainnet node", func(c *Config) { c.Tron.TronGridURL = "https://api.trongrid.io" }, false},
		{"mainnet node upper case", func(c *Config) { c.Tron.TronGridURL = "https://API.TronGrid.io/" }, false},
		{"tronstack mainnet node", func(c *Config) { c.Tron.TronGridURL = "https://api.tronstack.io" }, false},
		{"mainnet node with tron disabled", func(c *Config) {
			c.Tron.TronGridURL = "https://api.trongrid.io"
			c.Tron.HotWalletPrivateKey = ""
		}, true},
		{"ecpay production", func(c *Config) { c.ECPay.BaseURL = "https://payment.ecpay.com.tw" }, false},
		{"ecpay empty", func(c *Config) { c.ECPay.BaseURL = "" }, false},
		{"production with demo off", func(c *Config) {
			c.Demo = false
			c.Tron.Network = "mainnet"
			c.Tron.USDTContractAddress = mainnetUSDTTRC20
			c.Tron.TronGridURL = "https://api.trongrid.io"
			c.ECPay.BaseURL = "https://payment.ecpay.com.tw"
		}, true},
	}
	for _, tc := range cases {
		c := demoBaseConfig()
		tc.mutate(&c)
		err := c.Validate()
		if (err == nil) != tc.ok {
			t.Errorf("%s: Validate() = %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

// TestDemoDefaultsOn 設定檔未指定時 Demo 預設開啟，且預設值即通過 Demo 檢查。
func TestDemoDefaultsOn(t *testing.T) {
	t.Setenv("APP_JWT_ACCESS_SECRET", "test-app-secret")
	t.Setenv("BACKEND_JWT_ACCESS_SECRET", "test-backend-secret")
	t.Setenv("DATABASE_DSN", "postgresql://test:test@localhost/test")
	t.Setenv("REDIS_ADDR", "localhost:6379")

	var c Config
	if err := conf.Load("../constants/config.yaml", &c); err != nil {
		t.Fatalf("conf.Load: %v", err)
	}
	if !c.Demo {
		t.Fatal("Demo = false, want default true")
	}
}

// TestDemoErrorDoesNotLeakURL 錯誤訊息不含網址內容。
func TestDemoErrorDoesNotLeakURL(t *testing.T) {
	c := demoBaseConfig()
	c.ECPay.BaseURL = "https://user:secret-token@payment.ecpay.com.tw"
	err := c.Validate()
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("Validate() = %v, want error without URL content", err)
	}
}
