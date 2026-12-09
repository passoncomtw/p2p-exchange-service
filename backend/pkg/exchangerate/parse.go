package exchangerate

import (
	"bytes"
	"encoding/json"
	"regexp"

	"github.com/shopspring/decimal"
)

// 兩個端點的實際回應（2026-12-09 以唯讀 GET 取得）：
//
//	binance_currency：{"code":"000000","message":null,"messageDetail":null,
//	  "data":[{"pair":"TWD_USD","rate":32.97,"symbol":"NT$",...},...],"success":true}
//	  rate 為 JSON 數字，代表 1 USD 可換多少 TWD。
//	binance_fiat_price：{"code":"000000","message":null,"messageDetail":null,
//	  "data":{"country":"TW","fiatCurrency":"TWD","cryptoCurrency":"USDT","businessType":"BUY","bestPrice":"36.26042088"},"success":true}
//	  bestPrice 為 JSON 字串，代表 1 USDT 的 TWD 價格。
const (
	successCode      = "000000"
	currencyPair     = "TWD_USD"
	fiatCurrency     = "TWD"
	cryptoCurrency   = "USDT"
	maxCodeDetailLen = 20
)

// plainDecimal 只接受非負的一般十進位字面值：不接受正負號、科學記號、前後空白或超出欄位的位數。
var plainDecimal = regexp.MustCompile(`^[0-9]{1,20}(\.[0-9]{1,18})?$`)

var safeCode = regexp.MustCompile(`^[0-9A-Za-z_]{1,20}$`)

type envelope struct {
	Code    string          `json:"code"`
	Success *bool           `json:"success"`
	Data    json.RawMessage `json:"data"`
}

// decodeEnvelope 檢查成功旗標、代碼與 data 是否存在；失敗摘要只帶代碼（符合安全字元時），不帶回應內容。
func decodeEnvelope(body []byte) (json.RawMessage, error) {
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fetchError(KindBadFormat, "invalid json")
	}
	if env.Success == nil || !*env.Success || env.Code != successCode {
		code := "?"
		if safeCode.MatchString(env.Code) && len(env.Code) <= maxCodeDetailLen {
			code = env.Code
		}
		return nil, fetchError(KindAPIFailure, "success=%t code=%s", env.Success != nil && *env.Success, code)
	}
	data := bytes.TrimSpace(env.Data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil, fetchError(KindBadFormat, "data missing")
	}
	return data, nil
}

// parseCurrency 從匯率表取唯一一筆 TWD_USD，rate 必須是 JSON 數字字面值。
func parseCurrency(body []byte) (decimal.Decimal, error) {
	data, err := decodeEnvelope(body)
	if err != nil {
		return decimal.Decimal{}, err
	}
	var entries []struct {
		Pair string          `json:"pair"`
		Rate json.RawMessage `json:"rate"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return decimal.Decimal{}, fetchError(KindBadFormat, "data is not a list")
	}
	var found []json.RawMessage
	for _, e := range entries {
		if e.Pair == currencyPair {
			found = append(found, e.Rate)
		}
	}
	switch len(found) {
	case 0:
		return decimal.Decimal{}, fetchError(KindBadFormat, "%s missing", currencyPair)
	case 1:
	default:
		return decimal.Decimal{}, fetchError(KindBadFormat, "%s duplicated", currencyPair)
	}
	return parseLiteral(found[0], "rate")
}

// parseFiatPrice data 必須是 TWD/USDT 的報價，bestPrice 必須是 JSON 字串。
func parseFiatPrice(body []byte) (decimal.Decimal, error) {
	data, err := decodeEnvelope(body)
	if err != nil {
		return decimal.Decimal{}, err
	}
	var quote struct {
		FiatCurrency   string          `json:"fiatCurrency"`
		CryptoCurrency string          `json:"cryptoCurrency"`
		BestPrice      json.RawMessage `json:"bestPrice"`
	}
	if err := json.Unmarshal(data, &quote); err != nil {
		return decimal.Decimal{}, fetchError(KindBadFormat, "data is not an object")
	}
	if quote.FiatCurrency != fiatCurrency || quote.CryptoCurrency != cryptoCurrency {
		return decimal.Decimal{}, fetchError(KindBadFormat, "unexpected currency pair")
	}
	var price string
	if err := json.Unmarshal(quote.BestPrice, &price); err != nil {
		return decimal.Decimal{}, fetchError(KindBadFormat, "bestPrice is not a string")
	}
	return parseLiteral([]byte(price), "bestPrice")
}

// parseLiteral 字面值須完全符合 plainDecimal 才轉為 decimal。
func parseLiteral(literal []byte, field string) (decimal.Decimal, error) {
	if !plainDecimal.Match(literal) {
		return decimal.Decimal{}, fetchError(KindBadFormat, "%s is not a plain decimal", field)
	}
	d, err := decimal.NewFromString(string(literal))
	if err != nil {
		return decimal.Decimal{}, fetchError(KindBadFormat, "%s is not a plain decimal", field)
	}
	return d, nil
}
