package config

import (
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "internal/constants/config.yaml", "the config file")

// httpPortEnv 非空時覆寫設定檔的 REST 監聽埠（容器映像以此固定監聽埠）。
const httpPortEnv = "HTTP_PORT"

// TronConf 平台 Tron 熱錢包設定（欄位、環境變數、default 值與 legacy internal/config.TronConf 完全一致，
// 兩邊共用同一組環境變數注入）。全部欄位皆為 optional：功能可處於關閉狀態，不納入 Validate() 必填檢查。
type TronConf struct {
	Network             string `json:",default=nile"`
	TronGridURL         string `json:",optional,env=TRON_GRID_URL"`
	TronGridAPIKey      string `json:",optional,env=TRON_GRID_API_KEY"`
	HotWalletAddress    string `json:",optional,env=TRON_HOT_WALLET_ADDRESS"`
	HotWalletPrivateKey string `json:",optional,env=TRON_HOT_WALLET_PRIVATE_KEY"`
	USDTContractAddress string `json:",default=TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj,env=TRON_USDT_CONTRACT_ADDRESS"`
	// TrustedDepositContracts 信任的充值 TRC-20 合約地址清單；未設定時自動使用 USDTContractAddress。
	// 可在 config.yaml 設定多個合約（例如測試鏈同時接受多種測試 USDT）。
	TrustedDepositContracts []string `json:",optional"`
	ConfirmationBlocks      int      `json:",default=6"`
	// ScanIntervalSeconds 充值掃描間隔（秒）。
	ScanIntervalSeconds int `json:",default=60"`
	// DepositAddressScanBatch 每輪掃描的專屬地址數上限（依最後掃描時間由舊到新輪替）。
	DepositAddressScanBatch int `json:",default=100"`
	WithdrawIntervalSeconds int `json:",default=10"`
	// DepositXPub 配發使用者專屬充值地址的帳戶層擴充公鑰（機敏值，只由環境變數注入，不設預設值）。
	// 未設定時地址配發停用；格式錯誤或與既有地址不一致時啟動失敗（見 cryptodeposit_service.NewDepositAddressAllocator）。
	DepositXPub string `json:",optional,env=TRON_DEPOSIT_XPUB"`
}

// IsEnabled 回傳 Tron 功能是否已設定（熱錢包地址與私鑰皆必填）
func (c TronConf) IsEnabled() bool {
	return c.HotWalletAddress != "" && c.HotWalletPrivateKey != ""
}

// ECPayConf ECPay 金流設定（欄位、環境變數、default 值與 legacy internal/config.ECPayConf 完全一致，
// HashKey/HashIV 透過環境變數注入，不得 commit）。全部欄位皆為 optional，不納入 Validate() 必填檢查。
type ECPayConf struct {
	MerchantID    string `json:",optional,env=ECPAY_MERCHANT_ID"`
	HashKey       string `json:",optional,env=ECPAY_HASH_KEY"`
	HashIV        string `json:",optional,env=ECPAY_HASH_IV"`
	BaseURL       string `json:",default=https://payment-stage.ecpay.com.tw"`
	ReturnURL     string `json:",optional,env=ECPAY_RETURN_URL"`
	ClientBackURL string `json:",optional,env=ECPAY_CLIENT_BACK_URL"`
	// PublicBaseURL 本 API 對外的 https 基底網址（例如 https://api.example.com），
	// 用來組出購買訂單付款的綠界回調網址；未設定時新建訂單不走綠界付款。
	PublicBaseURL string `json:",optional,env=ECPAY_PUBLIC_BASE_URL"`
	// AllowSimulatedPaid 是否接受綠界後台「模擬付款」的通知（SimulatePaid=1），預設不接受；
	// 服務模式為正式（Mode=pro）時一律不接受（見 Config.AcceptsSimulatedPayment）。
	AllowSimulatedPaid bool `json:",optional,env=ECPAY_ALLOW_SIMULATED_PAID"`
}

// IsEnabled 回傳 ECPay 功能是否已設定（MerchantID、HashKey、HashIV 皆必填）
func (c ECPayConf) IsEnabled() bool {
	return c.MerchantID != "" && c.HashKey != "" && c.HashIV != ""
}

// OrderPaymentEnabled 回傳新建的購買訂單是否走綠界付款（ECPay 已設定且 PublicBaseURL 非空）。
func (c ECPayConf) OrderPaymentEnabled() bool {
	return c.IsEnabled() && c.PublicBaseURL != ""
}

// PublicURL 以 PublicBaseURL 組出對外網址（path 以 / 開頭）。
func (c ECPayConf) PublicURL(path string) string {
	return strings.TrimRight(c.PublicBaseURL, "/") + path
}

type Config struct {
	rest.RestConf
	// Demo 版本旗標，預設開啟：鏈上與金流只允許測試環境（見 validateDemoTargets）。轉正式上線時才設 DEMO_MODE=false。
	Demo bool `json:",default=true,env=DEMO_MODE"`
	// App JWT 設定（AccessSecret 敏感，透過環境變數注入，與 legacy 共用同一組密鑰）
	App struct {
		AccessSecret string `json:",env=APP_JWT_ACCESS_SECRET"`
		AccessExpire int64
	}
	// Backend JWT 設定（AccessSecret 敏感，透過環境變數注入，與 legacy 共用同一組密鑰）
	Backend struct {
		AccessSecret string `json:",env=BACKEND_JWT_ACCESS_SECRET"`
		AccessExpire int64
	}
	// Merchant 商家登入設定（選用）。AccessSecret 與 TOTPEncryptionKey 透過環境變數注入；
	// 任一未設定或不合法時服務照常啟動，但商家登入與營運開通、重設端點回 503（見 MerchantSettings）。
	Merchant struct {
		AccessSecret      string `json:",optional,env=MERCHANT_JWT_ACCESS_SECRET"`
		AccessExpire      int64  `json:",default=86400"`
		TOTPEncryptionKey string `json:",optional,env=MERCHANT_TOTP_ENCRYPTION_KEY"`
	}
	// KYC 實名資料加密設定（選用）。EncryptionKey 透過環境變數注入；未設定或不合法時服務照常啟動，
	// 但送審、後台實名詳情、照片與審核回 503，實名限制仍生效（見 KYCSettings）。
	KYC struct {
		EncryptionKey string `json:",optional,env=KYC_ENCRYPTION_KEY"`
	}
	// Database 連線設定（DSN 含帳密，透過環境變數注入，不得 commit，與 legacy 共用同一個 DB）
	Database struct {
		DSN string `json:"dsn,env=DATABASE_DSN"`
	} `json:"database"`
	// Redis 連線設定（Addr/Password 敏感，透過環境變數注入，與 legacy 共用同一個 Redis）
	Redis struct {
		Addr     string `json:"addr,env=REDIS_ADDR"`
		Password string `json:"password,optional,env=REDIS_PASSWORD"`
		PoolSize int    `json:"poolSize"`
	} `json:"redis"`
	// Nats 為 optional 區塊：URL 空字串時 NATS 功能關閉（mq.NewNats 回傳 nil），服務仍可啟動。
	// 機敏欄位（CredsPath/User/Password）透過環境變數注入，與 legacy 使用相同的環境變數名稱。
	Nats struct {
		URL          string `json:",optional,env=NATS_URL"`
		CredsPath    string `json:",optional,env=NATS_CREDS_PATH"`
		User         string `json:",optional,env=NATS_USER"`
		Password     string `json:",optional,env=NATS_PASSWORD"`
		StreamName   string `json:",optional"`
		ConsumerName string `json:",optional"`
	}
	// Tron / ECPay 皆為 optional 區塊：未設定時 IsEnabled() 為 false，功能關閉但服務仍可啟動，
	// 不加入 Validate() 的必填檢查（本機開發不需要 ECPay/Tron 憑證也要能啟動）。
	Tron  TronConf
	ECPay ECPayConf
}

// AcceptsSimulatedPayment 是否接受綠界後台「模擬付款」的通知：ECPay.AllowSimulatedPaid 開啟且服務模式不是正式（pro）。
// 正式模式下一律視同旗標關閉。
func (c Config) AcceptsSimulatedPayment() bool {
	return c.ECPay.AllowSimulatedPaid && c.Mode != service.ProMode
}

// Validate 檢查敏感欄位是否已透過環境變數注入；config.yaml 本身不再提供實際值，
// 缺任何一項就代表對應的環境變數沒設，寧可啟動失敗也不要用空字串連線。
func (c Config) Validate() error {
	switch {
	case c.App.AccessSecret == "":
		return fmt.Errorf("config: App.AccessSecret is empty — set APP_JWT_ACCESS_SECRET")
	case c.Backend.AccessSecret == "":
		return fmt.Errorf("config: Backend.AccessSecret is empty — set BACKEND_JWT_ACCESS_SECRET")
	case c.App.AccessSecret == c.Backend.AccessSecret:
		// 相同密鑰會讓 App token 通過後台的簽章驗證，兩者必須不同。
		return fmt.Errorf("config: App.AccessSecret and Backend.AccessSecret must differ")
	case c.Database.DSN == "":
		return fmt.Errorf("config: Database.DSN is empty — set DATABASE_DSN")
	case c.Redis.Addr == "":
		return fmt.Errorf("config: Redis.Addr is empty — set REDIS_ADDR")
	}
	if err := c.validateTronGridURL(); err != nil {
		return err
	}
	return c.validateDemoTargets()
}

// validateTronGridURL Tron 功能啟用時，TronGridURL 須為含 host、不含帳密的 http(s) 網址；
// 服務模式為正式（pro）或已設定 API key 時只接受 https（loopback 位址除外）。
// 錯誤訊息不含網址內容（網址可能夾帶憑證）。
func (c Config) validateTronGridURL() error {
	if !c.Tron.IsEnabled() {
		return nil
	}
	u, err := url.Parse(c.Tron.TronGridURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("config: Tron.TronGridURL must be an http(s) URL with a host — set TRON_GRID_URL")
	}
	if u.User != nil {
		return fmt.Errorf("config: Tron.TronGridURL must not contain user info")
	}
	requireTLS := c.Mode == service.ProMode || c.Tron.TronGridAPIKey != ""
	if requireTLS && u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("config: Tron.TronGridURL must use https in pro mode or when an API key is set")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func NewConfig() *Config {
	var config Config
	conf.MustLoad(*configFile, &config) // conf.MustLoad 會自動呼叫 Config.Validate()
	logx.Must(config.overridePort(os.Getenv(httpPortEnv)))
	return &config
}

// overridePort 以 value 覆寫 REST 監聽埠，空字串時沿用設定檔。
func (c *Config) overridePort(value string) error {
	if value == "" {
		return nil
	}
	port, err := strconv.Atoi(value)
	if err != nil || port <= 0 {
		return fmt.Errorf("config: %s must be a positive integer, got %q", httpPortEnv, value)
	}
	c.Port = port
	return nil
}
