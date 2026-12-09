// Package ecpaytest 提供測試用的假綠界查詢訂單伺服器（https），不連線任何外部服務。
package ecpaytest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"p2p-exchange/pkg/ecpay"
)

// Trade 假伺服器對某個 MerchantTradeNo 回應的查詢結果。
type Trade struct {
	MerchantID  string // 空字串時使用伺服器的 MerchantID
	TradeNo     string
	TradeAmt    int64
	TradeStatus string
	PaymentType string
}

// Server 假綠界伺服器：驗證請求簽章，依設定回應已簽章的查詢結果。
type Server struct {
	*httptest.Server

	merchantID string
	hashKey    string
	hashIV     string

	mu      sync.Mutex
	trades  map[string]Trade
	queries map[string]int
	status  int    // 非 0 時一律回此 HTTP 狀態
	tamper  bool   // true 時回應簽章錯誤
	rawBody string // 非空時直接回此內容
}

// NewServer 啟動假伺服器，測試結束時自動關閉。
func NewServer(t *testing.T, merchantID, hashKey, hashIV string) *Server {
	t.Helper()
	s := &Server{merchantID: merchantID, hashKey: hashKey, hashIV: hashIV, trades: map[string]Trade{}, queries: map[string]int{}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.Close)
	return s
}

// Client 回傳連到本伺服器的查詢客戶端。
func (s *Server) Client(t *testing.T) *ecpay.Client {
	t.Helper()
	c, err := ecpay.NewClient(ecpay.ClientConfig{BaseURL: s.URL, MerchantID: s.merchantID, HashKey: s.hashKey, HashIV: s.hashIV},
		s.Server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// SetTrade 設定某交易號的查詢結果。
func (s *Server) SetTrade(merchantTradeNo string, trade Trade) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trades[merchantTradeNo] = trade
}

// FailWith 之後的查詢一律回指定 HTTP 狀態；0 表示恢復正常。
func (s *Server) FailWith(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

// TamperSignature 之後的回應帶錯誤的 CheckMacValue。
func (s *Server) TamperSignature(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tamper = on
}

// RespondRaw 之後的回應一律為 body（空字串表示恢復正常）。
func (s *Server) RespondRaw(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rawBody = body
}

// Queries 回傳某交易號被查詢的次數。
func (s *Server) Queries(merchantTradeNo string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queries[merchantTradeNo]
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/Cashier/QueryTradeInfo/V5" {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	params := map[string]string{}
	for k := range r.PostForm {
		params[k] = r.PostForm.Get(k)
	}
	if !ecpay.VerifyCheckMacValue(params, s.hashKey, s.hashIV) || params["MerchantID"] != s.merchantID || params["TimeStamp"] == "" {
		http.Error(w, "bad request signature", http.StatusBadRequest)
		return
	}

	tradeNo := params["MerchantTradeNo"]
	s.mu.Lock()
	s.queries[tradeNo]++
	trade, ok := s.trades[tradeNo]
	status, tamper, raw := s.status, s.tamper, s.rawBody
	s.mu.Unlock()

	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if raw != "" {
		_, _ = w.Write([]byte(raw))
		return
	}
	if !ok {
		trade = Trade{TradeStatus: "10200095"}
	}
	merchantID := trade.MerchantID
	if merchantID == "" {
		merchantID = s.merchantID
	}
	resp := map[string]string{
		"MerchantID":           merchantID,
		"MerchantTradeNo":      tradeNo,
		"StoreID":              "",
		"TradeNo":              trade.TradeNo,
		"TradeAmt":             strconv.FormatInt(trade.TradeAmt, 10),
		"PaymentDate":          "2026/12/09 10:00:00",
		"PaymentType":          trade.PaymentType,
		"HandlingCharge":       "0",
		"PaymentTypeChargeFee": "0",
		"TradeDate":            "2026/12/09 09:59:00",
		"TradeStatus":          trade.TradeStatus,
		"ItemName":             "test item",
		"CustomField1":         "",
	}
	resp["CheckMacValue"] = ecpay.CheckMacValue(resp, s.hashKey, s.hashIV)
	if tamper {
		resp["CheckMacValue"] = strings.Repeat("0", 64)
	}
	_, _ = w.Write([]byte(EncodeResponse(resp)))
}

// EncodeResponse 以 key=value&... 編碼（依 key 排序，值以 PathEscape 編碼）。
func EncodeResponse(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+url.PathEscape(fields[k]))
	}
	return strings.Join(parts, "&")
}
