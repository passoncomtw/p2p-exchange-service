package ecpay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// queryTradeInfoPath 綠界「查詢訂單」端點（測試與正式環境同路徑，主機不同）。
	queryTradeInfoPath = "/Cashier/QueryTradeInfo/V5"
	// QueryTimeout 查詢綠界的整體逾時（含連線、TLS 交握與讀取回應）。
	QueryTimeout = 10 * time.Second
	// maxQueryResponseBytes 查詢回應的讀取上限。
	maxQueryResponseBytes = 64 << 10

	// TradeStatusPaid 查詢訂單回應的 TradeStatus：訂單已成立且已付款。
	TradeStatusPaid = "1"
)

// ClientConfig 查詢綠界所需的商店設定。BaseURL 必須為 https。
type ClientConfig struct {
	BaseURL    string
	MerchantID string
	HashKey    string
	HashIV     string
}

// TradeInfo 綠界「查詢訂單」回應中本服務使用的欄位（回應已通過 CheckMacValue 驗證）。
type TradeInfo struct {
	MerchantID      string
	MerchantTradeNo string
	TradeNo         string
	TradeAmt        int64
	TradeStatus     string
	PaymentType     string
	PaymentDate     string
}

// TradeInfoQuerier 向綠界查詢一筆交易的付款狀態。
type TradeInfoQuerier interface {
	QueryTradeInfo(ctx context.Context, merchantTradeNo string) (*TradeInfo, error)
}

// Client 呼叫綠界查詢訂單 API 的客戶端：只連 https 的 BaseURL、整體逾時 10 秒、不跟隨轉址。
type Client struct {
	endpoint string
	conf     ClientConfig
	http     *http.Client
	now      func() time.Time
}

// NewClient 建立查詢客戶端。transport 為 nil 時使用 http.DefaultTransport；測試可注入假伺服器的 transport。
func NewClient(conf ClientConfig, transport http.RoundTripper) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(conf.BaseURL, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("ecpay: BaseURL must be an https origin")
	}
	if conf.MerchantID == "" || conf.HashKey == "" || conf.HashIV == "" {
		return nil, errors.New("ecpay: MerchantID, HashKey and HashIV are required")
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &Client{
		endpoint: u.String() + queryTradeInfoPath,
		conf:     conf,
		http: &http.Client{
			Transport: transport,
			Timeout:   QueryTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now: time.Now,
	}, nil
}

// QueryTradeInfo 以 MerchantTradeNo 查詢綠界交易。回應的 CheckMacValue 驗證失敗、HTTP 狀態非 200
// 或欄位格式不符時回錯誤；是否已付款與欄位是否相符由呼叫端判斷。
func (c *Client) QueryTradeInfo(ctx context.Context, merchantTradeNo string) (*TradeInfo, error) {
	params := map[string]string{
		"MerchantID":      c.conf.MerchantID,
		"MerchantTradeNo": merchantTradeNo,
		"TimeStamp":       strconv.FormatInt(c.now().Unix(), 10),
	}
	params["CheckMacValue"] = CheckMacValue(params, c.conf.HashKey, c.conf.HashIV)
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ecpay: query trade info: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ecpay: query trade info: http status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxQueryResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ecpay: read query response: %w", err)
	}
	if len(body) > maxQueryResponseBytes {
		return nil, errors.New("ecpay: query response too large")
	}
	return parseTradeInfo(string(body), c.conf.HashKey, c.conf.HashIV)
}

// parseTradeInfo 解析查詢回應（key=value 以 & 串接）並驗證 CheckMacValue。
// 值以 PathUnescape 解碼：%XX 還原，+ 維持原字元（不視為空白）。
func parseTradeInfo(body, hashKey, hashIV string) (*TradeInfo, error) {
	fields := make(map[string]string)
	for _, pair := range strings.Split(strings.TrimSpace(body), "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		k, err := url.PathUnescape(key)
		if err != nil {
			return nil, errors.New("ecpay: malformed query response")
		}
		v, err := url.PathUnescape(value)
		if err != nil {
			return nil, errors.New("ecpay: malformed query response")
		}
		fields[k] = v
	}
	if !VerifyCheckMacValue(fields, hashKey, hashIV) {
		return nil, errors.New("ecpay: query response CheckMacValue mismatch")
	}
	amount, err := strconv.ParseInt(fields["TradeAmt"], 10, 64)
	if err != nil {
		return nil, errors.New("ecpay: query response TradeAmt is not an integer")
	}
	return &TradeInfo{
		MerchantID:      fields["MerchantID"],
		MerchantTradeNo: fields["MerchantTradeNo"],
		TradeNo:         fields["TradeNo"],
		TradeAmt:        amount,
		TradeStatus:     fields["TradeStatus"],
		PaymentType:     fields["PaymentType"],
		PaymentDate:     fields["PaymentDate"],
	}, nil
}
