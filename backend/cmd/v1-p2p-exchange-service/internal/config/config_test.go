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
