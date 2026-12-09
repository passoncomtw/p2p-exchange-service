// Package exchangerate 自幣安公開端點取得 USDT／新台幣匯率（1 USDT 可換多少 TWD）。
//
// 兩個來源（issue #36）：
//   - binance_currency：資產服務的法幣匯率表，取 TWD_USD（1 USD 可換多少 TWD），以 1 USDT = 1 USD 換算。
//   - binance_fiat_price：法幣購買報價，直接為 TWD/USDT。
//
// 網址為寫死的 https 常數，不接受外部輸入；請求不帶 cookie、憑證或任何識別資訊。
// 回應以字面值比對後轉為 decimal，不經過 float64；格式、成功旗標或數值範圍任一不符即視為失敗。
package exchangerate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// Source 匯率來源；值存於 system_settings.rate_source 與 exchange_rate_syncs.source。
type Source string

const (
	SourceBinanceCurrency  Source = "binance_currency"
	SourceBinanceFiatPrice Source = "binance_fiat_price"

	// DefaultSource 與 migrations/016_exchange_rates.sql 的欄位預設值一致。
	DefaultSource = SourceBinanceFiatPrice
)

// Sources 依顯示順序列出全部來源；與 migration 016 的 CHECK 約束一致。
var Sources = []Source{SourceBinanceCurrency, SourceBinanceFiatPrice}

// IsValidSource 是否為系統定義的來源。
func IsValidSource(s string) bool {
	for _, src := range Sources {
		if string(src) == s {
			return true
		}
	}
	return false
}

const (
	currencyURL  = "https://www.binance.com/bapi/asset/v1/public/asset-service/product/currency"
	fiatPriceURL = "https://www.binance.com/bapi/fiat/v1/public/fiatpayment/agent/get-price?fiatCurrency=TWD&cryptoCurrency=USDT&country=TW"

	// RequestTimeout 單次請求（含讀取回應）的上限。
	RequestTimeout = 10 * time.Second
	// RateScale 換算後匯率保存的小數位數，與 exchange_rate_syncs.rate NUMERIC(20, 8) 一致。
	RateScale = 8
)

// 合理範圍（含端點），與 migration 016 的 CHECK 約束一致；超出即視為該次同步失敗。
var (
	MinRate = decimal.NewFromInt(10)
	MaxRate = decimal.NewFromInt(100)
)

// Quote 一次成功取得的匯率。
type Quote struct {
	// Rate 1 USDT 可換多少 TWD，四捨五入至 RateScale 位，落在 MinRate 至 MaxRate。
	Rate decimal.Decimal
	// RawRate 端點回傳的原始值（binance_currency 為 TWD/USD，binance_fiat_price 為 TWD/USDT）。
	RawRate decimal.Decimal
}

// Provider 單一匯率來源。
type Provider interface {
	Source() Source
	// Fetch 取得一次匯率；失敗時回傳 *FetchError（呼叫端的 ctx 被取消時回傳 context 錯誤）。
	Fetch(ctx context.Context) (Quote, error)
}

// ErrorKind 失敗分類。
type ErrorKind string

const (
	KindTimeout    ErrorKind = "timeout"
	KindNetwork    ErrorKind = "network"
	KindRedirect   ErrorKind = "redirect"
	KindHTTPStatus ErrorKind = "http_status"
	KindTooLarge   ErrorKind = "too_large"
	KindAPIFailure ErrorKind = "api_failure"
	KindBadFormat  ErrorKind = "bad_format"
	KindOutOfRange ErrorKind = "out_of_range"
)

// FetchError 分類後的失敗原因。Error() 為可保存的摘要，不含回應內容。
type FetchError struct {
	Kind   ErrorKind
	Detail string
}

func (e *FetchError) Error() string {
	if e.Detail == "" {
		return string(e.Kind)
	}
	return string(e.Kind) + ": " + e.Detail
}

func fetchError(kind ErrorKind, format string, args ...any) *FetchError {
	return &FetchError{Kind: kind, Detail: fmt.Sprintf(format, args...)}
}

// IsKind err 是否為指定分類的 FetchError。
func IsKind(err error, kind ErrorKind) bool {
	var fe *FetchError
	return errors.As(err, &fe) && fe.Kind == kind
}

// NewBinanceProviders 回傳兩個幣安來源，共用一個不跟隨轉址、不帶 cookie 的 HTTP client。
func NewBinanceProviders() []Provider {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return []Provider{
		newCurrencyProvider(newHTTPFetcher(currencyURL, transport, RequestTimeout)),
		newFiatPriceProvider(newHTTPFetcher(fiatPriceURL, transport, RequestTimeout)),
	}
}

func newCurrencyProvider(fetcher httpFetcher) Provider {
	return &binanceProvider{
		source:  SourceBinanceCurrency,
		fetcher: fetcher,
		parse:   parseCurrency,
	}
}

func newFiatPriceProvider(fetcher httpFetcher) Provider {
	return &binanceProvider{
		source:  SourceBinanceFiatPrice,
		fetcher: fetcher,
		parse:   parseFiatPrice,
	}
}

type binanceProvider struct {
	source  Source
	fetcher httpFetcher
	parse   func(body []byte) (decimal.Decimal, error)
}

func (p *binanceProvider) Source() Source { return p.source }

func (p *binanceProvider) Fetch(ctx context.Context) (Quote, error) {
	body, err := p.fetcher.get(ctx)
	if err != nil {
		return Quote{}, err
	}
	raw, err := p.parse(body)
	if err != nil {
		return Quote{}, err
	}
	return toQuote(raw)
}

// toQuote 以 1 USDT = 1 USD 換算（兩個來源的原始值皆已是每單位的 TWD），檢查合理範圍。
func toQuote(raw decimal.Decimal) (Quote, error) {
	rate := raw.Round(RateScale)
	if rate.LessThan(MinRate) || rate.GreaterThan(MaxRate) {
		return Quote{}, fetchError(KindOutOfRange, "%s not in %s..%s", rate.String(), MinRate, MaxRate)
	}
	return Quote{Rate: rate, RawRate: raw}, nil
}
