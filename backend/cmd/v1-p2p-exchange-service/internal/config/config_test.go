package config

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

// TestSensitiveFieldsRequireEnv 確保敏感欄位為空時 Config.Validate() 會失敗，避免用空字串靜默連線；
// 設定對應環境變數後，conf.Load 應成功且欄位值來自環境變數。
//
// 未設環境變數的階段直接呼叫 Validate()，不經過 conf.Load：
// go-zero 的 proc.Env 會快取第一次讀到的值（含空字串），先以空環境 Load 一次會讓後續 t.Setenv 失效。
func TestSensitiveFieldsRequireEnv(t *testing.T) {
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("expected Validate to fail when sensitive fields are empty, got nil")
	}

	t.Setenv("APP_JWT_ACCESS_SECRET", "test-app-secret")
	t.Setenv("BACKEND_JWT_ACCESS_SECRET", "test-backend-secret")
	t.Setenv("DATABASE_DSN", "postgresql://test:test@localhost/test")
	t.Setenv("REDIS_ADDR", "localhost:6379")
	t.Setenv("MERCHANT_JWT_ACCESS_SECRET", strings.Repeat("e", 40))
	t.Setenv("MERCHANT_TOTP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, MerchantTOTPKeyBytes)))
	t.Setenv("TRON_DEPOSIT_XPUB", "env-injected-deposit-xpub")
	t.Setenv("ECPAY_MERCHANT_ID", "3002607")

	var c2 Config
	if err := conf.Load("../constants/config.yaml", &c2); err != nil {
		t.Fatalf("expected conf.Load to succeed with env vars set, got: %v", err)
	}
	if c2.App.AccessSecret != "test-app-secret" {
		t.Errorf("App.AccessSecret = %q, want %q", c2.App.AccessSecret, "test-app-secret")
	}
	if c2.Backend.AccessSecret != "test-backend-secret" {
		t.Errorf("Backend.AccessSecret = %q, want %q", c2.Backend.AccessSecret, "test-backend-secret")
	}
	if c2.Database.DSN != "postgresql://test:test@localhost/test" {
		t.Errorf("Database.DSN = %q, want the env-injected value", c2.Database.DSN)
	}
	// 商家密鑰同樣由環境變數注入；config.yaml 只放空字串佔位。
	if s := c2.MerchantSettings(); !s.Enabled || s.AccessSecret != strings.Repeat("e", 40) || s.AccessExpire != 86400 {
		t.Errorf("merchant settings enabled=%v reason=%q expire=%d, want enabled from env", s.Enabled, s.DisabledReason, s.AccessExpire)
	}
	// 充值地址 xpub 只由環境變數注入。
	if c2.ECPay.MerchantID != "3002607" {
		t.Errorf("ECPay.MerchantID = %q, want the env-injected value", c2.ECPay.MerchantID)
	}
	if c2.Tron.DepositXPub != "env-injected-deposit-xpub" {
		t.Errorf("Tron.DepositXPub = %q, want the env-injected value", c2.Tron.DepositXPub)
	}
}

// TestAppAndBackendSecretsMustDiffer App 與後台 JWT 密鑰相同時啟動失敗，
// 否則 App token 可通過後台路由的簽章驗證。
func TestAppAndBackendSecretsMustDiffer(t *testing.T) {
	var c Config
	c.App.AccessSecret = "same-secret"
	c.Backend.AccessSecret = "same-secret"
	c.Database.DSN = "postgresql://test:test@localhost/test"
	c.Redis.Addr = "localhost:6379"
	if err := c.Validate(); err == nil {
		t.Fatal("expected Validate to fail when App and Backend secrets are identical")
	}

	c.Backend.AccessSecret = "another-secret"
	if err := c.Validate(); err != nil {
		t.Fatalf("expected Validate to pass with distinct secrets, got %v", err)
	}
}

// TestAcceptsSimulatedPayment 模擬付款只在旗標開啟且服務模式不是正式（pro）時接受；正式模式下一律視同旗標關閉。
func TestAcceptsSimulatedPayment(t *testing.T) {
	for _, mode := range []string{"dev", "test", "rt", "pre", "pro"} {
		for _, allow := range []bool{false, true} {
			var c Config
			c.Mode = mode
			c.ECPay.AllowSimulatedPaid = allow
			want := allow && mode != "pro"
			if got := c.AcceptsSimulatedPayment(); got != want {
				t.Errorf("mode=%s allow=%v: got %v, want %v", mode, allow, got, want)
			}
		}
	}
}

// TestTronGridURLValidation Tron 啟用時 TronGridURL 須為含 host、不含帳密的 http(s) 網址；
// pro 模式或已設 API key 時只接受 https（loopback 除外）。錯誤訊息不含網址內容。
func TestTronGridURLValidation(t *testing.T) {
	base := func() Config {
		var c Config
		c.App.AccessSecret = "app-secret"
		c.Backend.AccessSecret = "backend-secret"
		c.Database.DSN = "postgresql://test:test@localhost/test"
		c.Redis.Addr = "localhost:6379"
		c.Tron.HotWalletAddress = "T-hot-wallet"
		c.Tron.HotWalletPrivateKey = "unused"
		return c
	}
	cases := []struct {
		name   string
		url    string
		mode   string
		apiKey string
		ok     bool
	}{
		{"https", "https://nile.trongrid.io", "dev", "", true},
		{"http without key in dev", "http://node.internal:8090", "dev", "", true},
		{"empty", "", "dev", "", false},
		{"no scheme", "nile.trongrid.io", "dev", "", false},
		{"ftp", "ftp://nile.trongrid.io", "dev", "", false},
		{"no host", "https://", "dev", "", false},
		{"userinfo", "https://user:secret-token@nile.trongrid.io", "dev", "", false},
		{"http in pro", "http://node.internal:8090", "pro", "", false},
		{"http with api key", "http://node.internal:8090", "dev", "k", false},
		{"https in pro with key", "https://api.trongrid.io", "pro", "k", true},
		{"loopback http with key", "http://127.0.0.1:8090", "dev", "k", true},
		{"localhost http in pro", "http://localhost:8090", "pro", "", true},
	}
	for _, tc := range cases {
		c := base()
		c.Mode = tc.mode
		c.Tron.TronGridURL = tc.url
		c.Tron.TronGridAPIKey = tc.apiKey
		err := c.Validate()
		if (err == nil) != tc.ok {
			t.Fatalf("%s: Validate() = %v, want ok=%v", tc.name, err, tc.ok)
		}
		if err != nil && strings.Contains(err.Error(), "secret-token") {
			t.Fatalf("%s: error leaks URL content", tc.name)
		}
	}

	// Tron 未啟用時不檢查網址。
	c := base()
	c.Tron.HotWalletPrivateKey = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("tron disabled: Validate() = %v", err)
	}
}

// TestOverridePort HTTP_PORT 空字串沿用設定檔，正整數覆寫，其他值回錯誤且不改動埠號。
func TestOverridePort(t *testing.T) {
	const configured = 8888
	cases := map[string]struct {
		value   string
		port    int
		wantErr bool
	}{
		"unset":       {value: "", port: configured},
		"override":    {value: "3000", port: 3000},
		"zero":        {value: "0", port: configured, wantErr: true},
		"negative":    {value: "-1", port: configured, wantErr: true},
		"not integer": {value: "30.5", port: configured, wantErr: true},
		"not number":  {value: "tcp://10.0.0.1:80", port: configured, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var c Config
			c.Port = configured
			err := c.overridePort(tc.value)
			if (err != nil) != tc.wantErr || c.Port != tc.port {
				t.Fatalf("overridePort(%q): port=%d err=%v", tc.value, c.Port, err)
			}
		})
	}
}
