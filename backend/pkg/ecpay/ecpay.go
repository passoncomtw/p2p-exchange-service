package ecpay

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// ChoosePayment 的可用值（AioCheckOut V5）。
const (
	ChoosePaymentAll    = "ALL"
	ChoosePaymentATM    = "ATM"
	ChoosePaymentCredit = "Credit"
)

// dotNetURLEncodeReplacer 把 Go url.QueryEscape 的結果轉成綠界規定的 .NET URLEncode 結果：
// .NET 不編碼 ! * ( )，但會編碼 ~（Go 視為保留字元不編碼）；空白兩者皆為 +。
var dotNetURLEncodeReplacer = strings.NewReplacer(
	"%21", "!",
	"%2A", "*",
	"%28", "(",
	"%29", ")",
	"~", "%7E",
)

// CheckMacValue 計算 ECPay 交易驗證碼（SHA256）
//
// 演算法（綠界「檢查碼機制」）：
//  1. 將所有參數（排除 CheckMacValue 本身）依 key 字母序排列
//  2. 組成 HashKey=<key>&k1=v1&...&HashIV=<iv>
//  3. 依 .NET URLEncode 規則編碼（空格→+，! * ( ) 不編碼，~ 編碼為 %7e）
//  4. 轉小寫
//  5. SHA256 → 轉大寫
func CheckMacValue(params map[string]string, hashKey, hashIV string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "CheckMacValue" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString("HashKey=")
	sb.WriteString(hashKey)
	for _, k := range keys {
		sb.WriteByte('&')
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(params[k])
	}
	sb.WriteString("&HashIV=")
	sb.WriteString(hashIV)

	encoded := dotNetURLEncodeReplacer.Replace(url.QueryEscape(sb.String()))
	encoded = strings.ToLower(encoded)

	h := sha256.Sum256([]byte(encoded))
	return strings.ToUpper(fmt.Sprintf("%x", h))
}

// VerifyCheckMacValue 驗證 ECPay 傳來參數的 CheckMacValue（不分大小寫，固定時間比較）。
func VerifyCheckMacValue(params map[string]string, hashKey, hashIV string) bool {
	received, ok := params["CheckMacValue"]
	if !ok {
		return false
	}
	expected := CheckMacValue(params, hashKey, hashIV)
	return subtle.ConstantTimeCompare([]byte(strings.ToUpper(received)), []byte(expected)) == 1
}

// CheckoutRequest AioCheckOut V5 的交易欄位。
//
// ChoosePayment 為 ATM 時才會送出 ExpireDate（繳費期限天數）與 PaymentInfoURL（取號結果通知網址）；
// 空字串的選填欄位（ClientBackURL、PaymentInfoURL）不送出。
type CheckoutRequest struct {
	MerchantID        string
	MerchantTradeNo   string
	MerchantTradeDate string // "yyyy/MM/dd HH:mm:ss"
	TotalAmount       int64
	TradeDesc         string
	ItemName          string
	ReturnURL         string
	ClientBackURL     string
	ChoosePayment     string
	ExpireDays        int
	PaymentInfoURL    string
}

// BuildAioCheckOut 組出 AioCheckOut V5 的表單參數（含 CheckMacValue）。
func BuildAioCheckOut(req CheckoutRequest, hashKey, hashIV string) map[string]string {
	params := map[string]string{
		"MerchantID":        req.MerchantID,
		"MerchantTradeNo":   req.MerchantTradeNo,
		"MerchantTradeDate": req.MerchantTradeDate,
		"PaymentType":       "aio",
		"TotalAmount":       fmt.Sprintf("%d", req.TotalAmount),
		"TradeDesc":         req.TradeDesc,
		"ItemName":          req.ItemName,
		"ReturnURL":         req.ReturnURL,
		"ChoosePayment":     req.ChoosePayment,
		"EncryptType":       "1",
	}
	if req.ClientBackURL != "" {
		params["ClientBackURL"] = req.ClientBackURL
	}
	if req.ChoosePayment == ChoosePaymentATM {
		if req.ExpireDays > 0 {
			params["ExpireDate"] = fmt.Sprintf("%d", req.ExpireDays)
		}
		if req.PaymentInfoURL != "" {
			params["PaymentInfoURL"] = req.PaymentInfoURL
		}
	}
	params["CheckMacValue"] = CheckMacValue(params, hashKey, hashIV)
	return params
}

// AioCheckOutParams 組出 ECPay AioCheckOut V5 所需的表單參數（ChoosePayment=ALL）。
//
// 呼叫方負責填入交易特定欄位（MerchantTradeNo, TotalAmount, TradeDesc,
// ItemName, ReturnURL, ClientBackURL）；其餘固定欄位由此函式補全。
func AioCheckOutParams(
	merchantID string,
	merchantTradeNo string,
	merchantTradeDate string, // "yyyy/MM/dd HH:mm:ss"
	totalAmount int,
	tradeDesc string,
	itemName string,
	returnURL string,
	clientBackURL string,
	hashKey string,
	hashIV string,
) map[string]string {
	params := map[string]string{
		"MerchantID":        merchantID,
		"MerchantTradeNo":   merchantTradeNo,
		"MerchantTradeDate": merchantTradeDate,
		"PaymentType":       "aio",
		"TotalAmount":       fmt.Sprintf("%d", totalAmount),
		"TradeDesc":         tradeDesc,
		"ItemName":          itemName,
		"ReturnURL":         returnURL,
		"ClientBackURL":     clientBackURL,
		"ChoosePayment":     ChoosePaymentAll,
		"EncryptType":       "1",
	}
	params["CheckMacValue"] = CheckMacValue(params, hashKey, hashIV)
	return params
}
