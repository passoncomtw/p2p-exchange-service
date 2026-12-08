package ecpay_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
)

const (
	merchantID = "2000132"
	hashKey    = "testplaceholder1"
	hashIV     = "testplaceholder2"
)

func TestQueryTradeInfoVerifiedResponse(t *testing.T) {
	srv := ecpaytest.NewServer(t, merchantID, hashKey, hashIV)
	srv.SetTrade("OTEST0001", ecpaytest.Trade{TradeNo: "2612091000000001", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid, PaymentType: "ATM_TAISHIN"})
	info, err := srv.Client(t).QueryTradeInfo(context.Background(), "OTEST0001")
	if err != nil {
		t.Fatal(err)
	}
	if info.MerchantID != merchantID || info.MerchantTradeNo != "OTEST0001" || info.TradeNo != "2612091000000001" ||
		info.TradeAmt != 300 || info.TradeStatus != ecpay.TradeStatusPaid || info.PaymentType != "ATM_TAISHIN" {
		t.Fatalf("info = %+v", info)
	}
	if srv.Queries("OTEST0001") != 1 {
		t.Fatalf("queries = %d", srv.Queries("OTEST0001"))
	}
}

func TestQueryTradeInfoRejectsBadResponses(t *testing.T) {
	srv := ecpaytest.NewServer(t, merchantID, hashKey, hashIV)
	srv.SetTrade("OTEST0002", ecpaytest.Trade{TradeNo: "1", TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	client := srv.Client(t)

	srv.TamperSignature(true)
	if _, err := client.QueryTradeInfo(context.Background(), "OTEST0002"); err == nil {
		t.Fatal("tampered response signature accepted")
	}
	srv.TamperSignature(false)

	srv.FailWith(http.StatusForbidden)
	if _, err := client.QueryTradeInfo(context.Background(), "OTEST0002"); err == nil {
		t.Fatal("non-200 response accepted")
	}
	srv.FailWith(0)

	srv.RespondRaw("MerchantID=2000132&TradeStatus=1&CheckMacValue=%zz")
	if _, err := client.QueryTradeInfo(context.Background(), "OTEST0002"); err == nil {
		t.Fatal("malformed response accepted")
	}
}

// TestQueryTradeInfoDoesNotFollowRedirect 綠界回 3xx 時不得跟隨到其他位置，視為查詢失敗。
func TestQueryTradeInfoDoesNotFollowRedirect(t *testing.T) {
	var followed bool
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer target.Close()
	redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/Cashier/QueryTradeInfo/V5", http.StatusFound)
	}))
	defer redirector.Close()

	client, err := ecpay.NewClient(ecpay.ClientConfig{BaseURL: redirector.URL, MerchantID: merchantID, HashKey: hashKey, HashIV: hashIV},
		redirector.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.QueryTradeInfo(context.Background(), "OTEST0003"); err == nil {
		t.Fatal("redirect response accepted")
	}
	if followed {
		t.Fatal("client followed the redirect")
	}
}

func TestNewClientRequiresHTTPSAndKeys(t *testing.T) {
	for _, base := range []string{"http://payment-stage.ecpay.com.tw", "payment-stage.ecpay.com.tw", "https://", "https://u:p@host", "https://host?x=1"} {
		if _, err := ecpay.NewClient(ecpay.ClientConfig{BaseURL: base, MerchantID: merchantID, HashKey: hashKey, HashIV: hashIV}, nil); err == nil {
			t.Fatalf("base %q accepted", base)
		}
	}
	if _, err := ecpay.NewClient(ecpay.ClientConfig{BaseURL: "https://payment-stage.ecpay.com.tw"}, nil); err == nil ||
		!strings.Contains(err.Error(), "required") {
		t.Fatalf("missing keys accepted: %v", err)
	}
	if _, err := ecpay.NewClient(ecpay.ClientConfig{BaseURL: "https://payment-stage.ecpay.com.tw/", MerchantID: merchantID, HashKey: hashKey, HashIV: hashIV}, nil); err != nil {
		t.Fatal(err)
	}
}
