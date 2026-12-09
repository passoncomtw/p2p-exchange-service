package ecpay

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// 綠界官方測試帳號固定值（Sandbox）
const (
	testHashKey = "5294y06JbISpM5x9"
	testHashIV  = "v77hoKGq4kWxNNIS"
)

// TestCheckMacValue_OfficialVector 綠界「檢查碼機制」文件（developers.ecpay.com.tw/?p=2902）的官方範例：
// 含中文、空白、網址字元，結果須與文件公布的 CheckMacValue 完全相同。
func TestCheckMacValue_OfficialVector(t *testing.T) {
	params := map[string]string{
		"TradeDesc":         "促銷方案",
		"PaymentType":       "aio",
		"MerchantTradeDate": "2023/03/12 15:30:23",
		"MerchantTradeNo":   "ecpay20230312153023",
		"MerchantID":        "3002607",
		"ReturnURL":         "https://www.ecpay.com.tw/receive.php",
		"ItemName":          "Apple iphone 15",
		"TotalAmount":       "30000",
		"ChoosePayment":     "ALL",
		"EncryptType":       "1",
	}
	const want = "6C51C9E6888DE861FD62FB1DD17029FC742634498FD813DC43D4243B5685B840"
	if got := CheckMacValue(params, "pwFHCqoQZGmho4w6", "EkRm7iFT261dpevs"); got != want {
		t.Fatalf("CheckMacValue = %s, want %s", got, want)
	}
}

// TestCheckMacValue_DotNetEncoding 依官方 URLEncode 對照表（.NET 欄）：! * ( ) - _ . 不編碼、~ 編碼為 %7e、空白為 +。
// 以手動組出的期望編碼字串計算雜湊，與 CheckMacValue 比對。
func TestCheckMacValue_DotNetEncoding(t *testing.T) {
	params := map[string]string{"ItemName": "a!b*c(d)e~f g-h_i.j@k"}
	encoded := "hashkey%3dk%26itemname%3da!b*c(d)e%7ef+g-h_i.j%40k%26hashiv%3dv"
	sum := sha256.Sum256([]byte(encoded))
	want := strings.ToUpper(hex.EncodeToString(sum[:]))
	if got := CheckMacValue(params, "k", "v"); got != want {
		t.Fatalf("CheckMacValue = %s, want %s", got, want)
	}
}

// TestCheckMacValue_ExcludesCheckMacValue 驗證計算時會自動排除 CheckMacValue 欄位本身。
func TestCheckMacValue_ExcludesCheckMacValue(t *testing.T) {
	params := map[string]string{
		"MerchantID":    "2000132",
		"TotalAmount":   "100",
		"CheckMacValue": "SHOULD_BE_IGNORED",
	}
	paramsNoCheckMac := map[string]string{
		"MerchantID":  "2000132",
		"TotalAmount": "100",
	}

	got := CheckMacValue(params, testHashKey, testHashIV)
	expected := CheckMacValue(paramsNoCheckMac, testHashKey, testHashIV)

	if got != expected {
		t.Errorf("CheckMacValue should exclude CheckMacValue field: got %q, want %q", got, expected)
	}
}

// TestVerifyCheckMacValue 驗證簽名驗證邏輯。
func TestVerifyCheckMacValue(t *testing.T) {
	params := map[string]string{
		"MerchantID":  "2000132",
		"TotalAmount": "100",
		"TradeDesc":   "test",
	}
	mac := CheckMacValue(params, testHashKey, testHashIV)

	// 正確簽名
	paramsWithMac := make(map[string]string, len(params)+1)
	for k, v := range params {
		paramsWithMac[k] = v
	}
	paramsWithMac["CheckMacValue"] = mac

	if !VerifyCheckMacValue(paramsWithMac, testHashKey, testHashIV) {
		t.Error("VerifyCheckMacValue should return true for correct signature")
	}

	// 大小寫不敏感
	paramsWithMac["CheckMacValue"] = strings.ToLower(mac)
	if !VerifyCheckMacValue(paramsWithMac, testHashKey, testHashIV) {
		t.Error("VerifyCheckMacValue should be case-insensitive")
	}

	// 錯誤簽名
	paramsWithMac["CheckMacValue"] = "WRONG"
	if VerifyCheckMacValue(paramsWithMac, testHashKey, testHashIV) {
		t.Error("VerifyCheckMacValue should return false for wrong signature")
	}

	// 缺少 CheckMacValue 欄位
	if VerifyCheckMacValue(params, testHashKey, testHashIV) {
		t.Error("VerifyCheckMacValue should return false when CheckMacValue is missing")
	}
}

// TestVerifyCheckMacValue_TamperedParams 驗證參數被竄改時簽名驗證失敗。
func TestVerifyCheckMacValue_TamperedParams(t *testing.T) {
	params := map[string]string{
		"MerchantID":  "2000132",
		"TotalAmount": "100",
	}
	mac := CheckMacValue(params, testHashKey, testHashIV)
	params["CheckMacValue"] = mac
	params["TotalAmount"] = "999" // 竄改金額

	if VerifyCheckMacValue(params, testHashKey, testHashIV) {
		t.Error("VerifyCheckMacValue should return false when params are tampered")
	}
}

// TestAioCheckOutParams 驗證 AioCheckOutParams 回傳的 map 包含必要欄位與有效的 CheckMacValue。
func TestAioCheckOutParams(t *testing.T) {
	result := AioCheckOutParams(
		"2000132",
		"test20210114001",
		"2021/01/14 09:30:00",
		100,
		"測試交易",
		"商品 A",
		"https://example.com/return",
		"https://example.com/back",
		testHashKey,
		testHashIV,
	)

	// 必要欄位
	requiredFields := []string{
		"MerchantID", "MerchantTradeNo", "MerchantTradeDate",
		"PaymentType", "TotalAmount", "TradeDesc", "ItemName",
		"ReturnURL", "ClientBackURL", "ChoosePayment", "EncryptType",
		"CheckMacValue",
	}
	for _, f := range requiredFields {
		if _, ok := result[f]; !ok {
			t.Errorf("AioCheckOutParams missing field %q", f)
		}
	}

	// 內嵌的 CheckMacValue 必須能通過驗證
	if !VerifyCheckMacValue(result, testHashKey, testHashIV) {
		t.Error("AioCheckOutParams: embedded CheckMacValue failed verification")
	}
}

// TestBuildAioCheckOut_ATMAndCredit ATM 送出繳費期限與取號通知網址；信用卡不送 ATM 專用欄位；空的選填欄位不送出。
func TestBuildAioCheckOut_ATMAndCredit(t *testing.T) {
	base := CheckoutRequest{
		MerchantID:        "2000132",
		MerchantTradeNo:   "OABC123",
		MerchantTradeDate: "2026/12/09 10:00:00",
		TotalAmount:       300,
		TradeDesc:         "desc",
		ItemName:          "item",
		ReturnURL:         "https://api.example.com/webhook/ecpay/order-notify",
		ExpireDays:        1,
		PaymentInfoURL:    "https://api.example.com/webhook/ecpay/order-payment-info",
	}

	atm := base
	atm.ChoosePayment = ChoosePaymentATM
	got := BuildAioCheckOut(atm, testHashKey, testHashIV)
	if got["ChoosePayment"] != "ATM" || got["ExpireDate"] != "1" || got["PaymentInfoURL"] != base.PaymentInfoURL || got["TotalAmount"] != "300" {
		t.Fatalf("ATM params = %v", got)
	}
	if _, ok := got["ClientBackURL"]; ok {
		t.Fatal("empty ClientBackURL must not be sent")
	}
	if !VerifyCheckMacValue(got, testHashKey, testHashIV) {
		t.Fatal("ATM params signature invalid")
	}

	credit := base
	credit.ChoosePayment = ChoosePaymentCredit
	got = BuildAioCheckOut(credit, testHashKey, testHashIV)
	if got["ChoosePayment"] != "Credit" {
		t.Fatalf("Credit params = %v", got)
	}
	for _, k := range []string{"ExpireDate", "PaymentInfoURL"} {
		if _, ok := got[k]; ok {
			t.Fatalf("credit params must not contain %s", k)
		}
	}
	if !VerifyCheckMacValue(got, testHashKey, testHashIV) {
		t.Fatal("Credit params signature invalid")
	}
}
