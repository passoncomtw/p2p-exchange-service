package exchangerate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	// maxBodyBytes 回應（解壓後）大小上限；目前 binance_currency 約 19 KB。
	maxBodyBytes = 1 << 20
	// userAgent 一般瀏覽器標頭，不帶任何專案或使用者識別。
	userAgent = "Mozilla/5.0"
)

var errRedirect = errors.New("redirect refused")

// newHTTPClient 逾時 timeout、拒絕一切轉址、不設 cookie jar；TLS 驗證沿用 transport 預設（不關閉）。
func newHTTPClient(transport http.RoundTripper, timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errRedirect
		},
	}
}

type httpFetcher struct {
	url     string
	timeout time.Duration
	client  *http.Client
}

func newHTTPFetcher(url string, transport http.RoundTripper, timeout time.Duration) httpFetcher {
	return httpFetcher{url: url, timeout: timeout, client: newHTTPClient(transport, timeout)}
}

// get 發出唯讀 GET；非 200、轉址、逾時、超過大小上限皆回傳 *FetchError，不回傳回應內容。
func (f httpFetcher) get(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return nil, fetchError(KindNetwork, "build request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, classifyTransportError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fetchError(KindHTTPStatus, "%s", strconv.Itoa(resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, classifyTransportError(err)
	}
	if len(body) > maxBodyBytes {
		return nil, fetchError(KindTooLarge, "over %d bytes", maxBodyBytes)
	}
	return body, nil
}

// classifyTransportError 呼叫端取消時原樣回傳 context.Canceled，其餘分類為逾時、轉址或網路錯誤；
// 網路錯誤只保留底層原因（去除 url.Error 的方法與網址前綴）。
func classifyTransportError(err error) error {
	switch {
	case errors.Is(err, errRedirect):
		return &FetchError{Kind: KindRedirect}
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return &FetchError{Kind: KindTimeout}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &FetchError{Kind: KindTimeout}
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return &FetchError{Kind: KindNetwork, Detail: err.Error()}
}
