package exchangerate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// 以 2026-12-09 實際取得的回應為樣本（匯率表只保留 TWD_USD 與其前後各一筆）。
const (
	currencyBody = `{"code":"000000","message":null,"messageDetail":null,"data":[` +
		`{"pair":"KYD_USD","rate":0.8318,"symbol":"CI$","fullName":"Cayman Islands dollar"},` +
		`{"pair":"TWD_USD","rate":32.97,"symbol":"NT$","fullName":"New Taiwan dollar","displayName":"New Taiwan Dollar"},` +
		`{"pair":"BRL_USD","rate":5.72,"symbol":"R$","fullName":"Brazilian Real"}],"success":true}`
	fiatPriceBody = `{"code":"000000","message":null,"messageDetail":null,"data":{"country":"TW","fiatCurrency":"TWD",` +
		`"cryptoCurrency":"USDT","businessType":"BUY","bestPrice":"36.26042088"},"success":true}`
)

func currencyWithRate(rate string) string {
	return `{"code":"000000","data":[{"pair":"TWD_USD","rate":` + rate + `}],"success":true}`
}

func fiatPriceWith(price string) string {
	return `{"code":"000000","data":{"fiatCurrency":"TWD","cryptoCurrency":"USDT","bestPrice":` + price + `},"success":true}`
}

type fakeServer struct {
	*httptest.Server
	lastRequest *http.Request
}

// newFakeServer 以 TLS 假 server 回應；client 只信任該 server 的測試憑證，不關閉 TLS 驗證。
func newFakeServer(t *testing.T, handler http.HandlerFunc) *fakeServer {
	t.Helper()
	fs := &fakeServer{}
	fs.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fs.lastRequest = r.Clone(context.Background())
		handler(w, r)
	}))
	t.Cleanup(fs.Close)
	return fs
}

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func (fs *fakeServer) provider(source Source, timeout time.Duration) Provider {
	fetcher := newHTTPFetcher(fs.URL+"/path?x=1", fs.Client().Transport, timeout)
	if source == SourceBinanceCurrency {
		return newCurrencyProvider(fetcher)
	}
	return newFiatPriceProvider(fetcher)
}

func fetch(t *testing.T, source Source, handler http.HandlerFunc) (Quote, error, *fakeServer) {
	t.Helper()
	fs := newFakeServer(t, handler)
	q, err := fs.provider(source, time.Second).Fetch(context.Background())
	return q, err, fs
}

func requireKind(t *testing.T, err error, kind ErrorKind) {
	t.Helper()
	if !IsKind(err, kind) {
		t.Fatalf("expected %s error, got %v", kind, err)
	}
}

func TestFetchSuccess(t *testing.T) {
	cases := []struct {
		source        Source
		body          string
		rate, rawRate string
	}{
		{SourceBinanceCurrency, currencyBody, "32.97", "32.97"},
		{SourceBinanceFiatPrice, fiatPriceBody, "36.26042088", "36.26042088"},
		{SourceBinanceFiatPrice, fiatPriceWith(`"36.260420885"`), "36.26042089", "36.260420885"},
	}
	for _, c := range cases {
		t.Run(string(c.source)+" "+c.rate, func(t *testing.T) {
			q, err, fs := fetch(t, c.source, respond(http.StatusOK, c.body))
			if err != nil {
				t.Fatalf("fetch: %v", err)
			}
			if !q.Rate.Equal(decimal.RequireFromString(c.rate)) || !q.RawRate.Equal(decimal.RequireFromString(c.rawRate)) {
				t.Fatalf("rate=%s raw=%s, want %s / %s", q.Rate, q.RawRate, c.rate, c.rawRate)
			}
			r := fs.lastRequest
			if r.Method != http.MethodGet || r.URL.Path != "/path" || r.URL.RawQuery != "x=1" {
				t.Fatalf("unexpected request %s %s", r.Method, r.URL)
			}
			if r.Header.Get("User-Agent") != userAgent || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Fatalf("request must carry only a generic user agent, got headers %v", r.Header)
			}
		})
	}
}

func TestFetchRangeBoundaries(t *testing.T) {
	for _, ok := range []string{"10", "100", "9.999999995", "100.000000004"} {
		if _, err, _ := fetch(t, SourceBinanceFiatPrice, respond(http.StatusOK, fiatPriceWith(`"`+ok+`"`))); err != nil {
			t.Fatalf("%s: expected accepted, got %v", ok, err)
		}
	}
	for _, bad := range []string{"0", "0.0", "9.99999999", "100.00000001", "1000", "0.03033060"} {
		_, err, _ := fetch(t, SourceBinanceFiatPrice, respond(http.StatusOK, fiatPriceWith(`"`+bad+`"`)))
		requireKind(t, err, KindOutOfRange)
	}
	// 方向相反（USD/TWD）的數值同樣超出範圍。
	_, err, _ := fetch(t, SourceBinanceCurrency, respond(http.StatusOK, currencyWithRate("0.0303")))
	requireKind(t, err, KindOutOfRange)
}

func TestFetchRejectsMalformedResponses(t *testing.T) {
	cases := []struct {
		name   string
		source Source
		body   string
		kind   ErrorKind
	}{
		{"invalid json", SourceBinanceFiatPrice, `{"code":"000000",`, KindBadFormat},
		{"success false", SourceBinanceFiatPrice, strings.Replace(fiatPriceBody, `"success":true`, `"success":false`, 1), KindAPIFailure},
		{"success missing", SourceBinanceFiatPrice, strings.Replace(fiatPriceBody, `,"success":true`, ``, 1), KindAPIFailure},
		{"error code", SourceBinanceCurrency, strings.Replace(currencyBody, `"000000"`, `"100001"`, 1), KindAPIFailure},
		{"data null", SourceBinanceFiatPrice, `{"code":"000000","data":null,"success":true}`, KindBadFormat},
		{"data missing", SourceBinanceCurrency, `{"code":"000000","success":true}`, KindBadFormat},
		{"currency data object", SourceBinanceCurrency, fiatPriceBody, KindBadFormat},
		{"fiat data list", SourceBinanceFiatPrice, currencyBody, KindBadFormat},
		{"scientific notation", SourceBinanceCurrency, currencyWithRate("3.297e1"), KindBadFormat},
		{"scientific notation string", SourceBinanceFiatPrice, fiatPriceWith(`"3.6E1"`), KindBadFormat},
		{"negative", SourceBinanceCurrency, currencyWithRate("-32.97"), KindBadFormat},
		{"negative string", SourceBinanceFiatPrice, fiatPriceWith(`"-36.2"`), KindBadFormat},
		{"rate quoted", SourceBinanceCurrency, currencyWithRate(`"32.97"`), KindBadFormat},
		{"bestPrice number", SourceBinanceFiatPrice, fiatPriceWith(`36.26`), KindBadFormat},
		{"bestPrice null", SourceBinanceFiatPrice, fiatPriceWith(`null`), KindBadFormat},
		{"bestPrice blank", SourceBinanceFiatPrice, fiatPriceWith(`" 36.26"`), KindBadFormat},
		{"too many decimals", SourceBinanceFiatPrice, fiatPriceWith(`"36.1234567890123456789"`), KindBadFormat},
		{"pair missing", SourceBinanceCurrency, `{"code":"000000","data":[{"pair":"USD_TWD","rate":0.0303}],"success":true}`, KindBadFormat},
		{"pair duplicated", SourceBinanceCurrency, `{"code":"000000","data":[{"pair":"TWD_USD","rate":32.9},{"pair":"TWD_USD","rate":33.1}],"success":true}`, KindBadFormat},
		{"reversed currencies", SourceBinanceFiatPrice, strings.Replace(strings.Replace(fiatPriceBody, `"fiatCurrency":"TWD"`, `"fiatCurrency":"USDT"`, 1), `"cryptoCurrency":"USDT"`, `"cryptoCurrency":"TWD"`, 1), KindBadFormat},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err, _ := fetch(t, c.source, respond(http.StatusOK, c.body))
			requireKind(t, err, c.kind)
		})
	}
}

func TestFetchHTTPFailures(t *testing.T) {
	t.Run("non 200", func(t *testing.T) {
		_, err, _ := fetch(t, SourceBinanceFiatPrice, respond(http.StatusServiceUnavailable, fiatPriceBody))
		requireKind(t, err, KindHTTPStatus)
		if err.Error() != "http_status: 503" {
			t.Fatalf("summary = %q", err.Error())
		}
	})
	t.Run("redirect same host", func(t *testing.T) {
		_, err, _ := fetch(t, SourceBinanceFiatPrice, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/path" {
				http.Redirect(w, r, "/elsewhere", http.StatusFound)
				return
			}
			respond(http.StatusOK, fiatPriceBody)(w, r)
		})
		requireKind(t, err, KindRedirect)
	})
	t.Run("redirect other host", func(t *testing.T) {
		other := newFakeServer(t, respond(http.StatusOK, fiatPriceBody))
		_, err, _ := fetch(t, SourceBinanceFiatPrice, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/path", http.StatusMovedPermanently)
		})
		requireKind(t, err, KindRedirect)
		if other.lastRequest != nil {
			t.Fatalf("redirect target must not be requested")
		}
	})
	t.Run("too large", func(t *testing.T) {
		_, err, _ := fetch(t, SourceBinanceCurrency, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":"000000","data":[`))
			_, _ = w.Write([]byte(strings.Repeat(`{"pair":"XXX_USD","rate":1},`, maxBodyBytes/27+1)))
			_, _ = w.Write([]byte(`{"pair":"TWD_USD","rate":32.97}],"success":true}`))
		})
		requireKind(t, err, KindTooLarge)
	})
	t.Run("timeout", func(t *testing.T) {
		release := make(chan struct{})
		fs := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		defer close(release)
		start := time.Now()
		_, err := fs.provider(SourceBinanceFiatPrice, 100*time.Millisecond).Fetch(context.Background())
		requireKind(t, err, KindTimeout)
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Fatalf("timeout took %s", elapsed)
		}
	})
	t.Run("caller cancelled", func(t *testing.T) {
		fs := newFakeServer(t, respond(http.StatusOK, fiatPriceBody))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := fs.provider(SourceBinanceFiatPrice, time.Second).Fetch(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		fs := newFakeServer(t, respond(http.StatusOK, fiatPriceBody))
		p := fs.provider(SourceBinanceFiatPrice, time.Second)
		fs.Close()
		_, err := p.Fetch(context.Background())
		requireKind(t, err, KindNetwork)
	})
}

// TestErrorSummaryExcludesBody 失敗摘要不含回應內容。
func TestErrorSummaryExcludesBody(t *testing.T) {
	const marker = "BODY-MARKER-should-not-leak"
	bodies := map[Source]string{
		SourceBinanceFiatPrice: `{"code":"` + marker + `","data":{"bestPrice":"` + marker + `"},"success":false}`,
		SourceBinanceCurrency:  `{"code":"000000","data":[{"pair":"TWD_USD","rate":"` + marker + `"}],"success":true}`,
	}
	for source, body := range bodies {
		_, err, _ := fetch(t, source, respond(http.StatusOK, body))
		if err == nil || strings.Contains(err.Error(), marker) {
			t.Fatalf("%s: summary must not include the response, got %v", source, err)
		}
	}
	_, err, _ := fetch(t, SourceBinanceFiatPrice, respond(http.StatusBadGateway, marker))
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Fatalf("summary must not include the response, got %v", err)
	}
}

func TestProductionProvidersUseFixedHTTPSURLs(t *testing.T) {
	providers := NewBinanceProviders()
	if len(providers) != len(Sources) {
		t.Fatalf("expected one provider per source")
	}
	for i, p := range providers {
		bp := p.(*binanceProvider)
		if bp.source != Sources[i] {
			t.Fatalf("provider %d source %s", i, bp.source)
		}
		if !strings.HasPrefix(bp.fetcher.url, "https://www.binance.com/bapi/") {
			t.Fatalf("unexpected url %s", bp.fetcher.url)
		}
		c := bp.fetcher.client
		if c.Timeout != RequestTimeout || c.Jar != nil || c.CheckRedirect == nil {
			t.Fatalf("client must time out, refuse redirects and keep no cookies: %+v", c)
		}
		tr := c.Transport.(*http.Transport)
		if tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
			t.Fatalf("TLS verification must stay on")
		}
	}
	if !IsValidSource(string(DefaultSource)) || IsValidSource("") || IsValidSource("https://evil.example") {
		t.Fatalf("source whitelist mismatch")
	}
}
