package config

import (
	"fmt"
	"net/url"
	"strings"
)

// Demo 版本只允許連到測試鏈與綠界測試站（#49）。
const (
	demoTronNetwork  = "nile"
	demoECPayHost    = "payment-stage.ecpay.com.tw"
	mainnetUSDTTRC20 = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
)

// tronMainnetHosts 已知的 Tron 主網公開節點；Demo 版本不得連線。
var tronMainnetHosts = map[string]bool{
	"api.trongrid.io":  true,
	"api.tronstack.io": true,
}

// validateDemoTargets Demo 版本（Demo=true）時，鏈上與金流設定須指向測試環境，否則啟動失敗。
// 錯誤訊息不含網址內容（網址可能夾帶憑證）。
func (c Config) validateDemoTargets() error {
	if !c.Demo {
		return nil
	}
	if c.Tron.Network != demoTronNetwork {
		return fmt.Errorf("config: demo mode requires Tron.Network=%s — set DEMO_MODE=false only for production", demoTronNetwork)
	}
	if c.Tron.USDTContractAddress == mainnetUSDTTRC20 {
		return fmt.Errorf("config: demo mode must not use the mainnet USDT contract")
	}
	if c.Tron.IsEnabled() && tronMainnetHosts[hostnameOf(c.Tron.TronGridURL)] {
		return fmt.Errorf("config: demo mode must not connect to a Tron mainnet node — set TRON_GRID_URL to a Nile node")
	}
	if hostnameOf(c.ECPay.BaseURL) != demoECPayHost {
		return fmt.Errorf("config: demo mode requires ECPay.BaseURL on %s", demoECPayHost)
	}
	return nil
}

func hostnameOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
