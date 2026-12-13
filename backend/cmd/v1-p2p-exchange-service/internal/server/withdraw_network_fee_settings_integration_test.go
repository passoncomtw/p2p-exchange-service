package server

// 提幣網路費設定（v1.0.0 B5）的 PostgreSQL 整合測試：沿用 exchange_rate_integration_test.go 的 rateHarness
// （正式後台路由、授權中介層、handler 與服務，暫時資料庫）。

import (
	"net/http"
	"strings"
	"testing"
)

func (h *rateHarness) networkFeeBody(withdrawFee, networkFee string) string {
	return `{"paymentTimeLimitMinutes":15,"releaseTimeoutMinutes":15,"orderMinFiat":"500","orderMaxFiat":"500000",
		"maxActiveOrders":1,"maxDailyCancellations":3,"withdrawFee":"` + withdrawFee + `","withdrawNetworkFee":"` + networkFee + `",
		"withdrawAutoApproveThreshold":"100","cardDepositMinFiat":"100","cardDepositMaxFiat":"50000","rateSource":"binance_fiat_price"}`
}

func (h *rateHarness) putBody(body string) (int, map[string]any) {
	return h.do(h.routes[http.MethodPut], http.MethodPut, h.tokens["super"], body)
}

func (h *rateHarness) withdrawFees(t *testing.T) string {
	t.Helper()
	return h.scalar(t, `SELECT trim_scale(withdraw_fee)::text || '+' || trim_scale(withdraw_network_fee)::text FROM system_settings`)
}

// TestWithdrawNetworkFeeSettingBoundary 平台手續費加網路費須小於最低提幣數量：合計 10 回 400 且設定與變更紀錄不變；
// 合計 9.9999 回 200 並寫入，變更紀錄含網路費。
func TestWithdrawNetworkFeeSettingBoundary(t *testing.T) {
	h := newRateHarness(t)
	before := h.withdrawFees(t)
	changes := h.scalar(t, `SELECT COUNT(*)::text FROM system_setting_changes`)

	code, body := h.putBody(h.networkFeeBody("9.5", "0.5"))
	if code != http.StatusBadRequest {
		t.Fatalf("9.5 + 0.5: expected 400, got %d %v", code, body)
	}
	if msg, _ := body["message"].(string); !strings.Contains(msg, "withdrawNetworkFee") {
		t.Fatalf("400 message must name withdrawNetworkFee: %v", body)
	}
	if got := h.withdrawFees(t); got != before {
		t.Fatalf("rejected update changed settings: %s -> %s", before, got)
	}
	if got := h.scalar(t, `SELECT COUNT(*)::text FROM system_setting_changes`); got != changes {
		t.Fatalf("rejected update wrote a change log")
	}

	code, body = h.putBody(h.networkFeeBody("9.4999", "0.5"))
	if code != http.StatusOK {
		t.Fatalf("9.4999 + 0.5: expected 200, got %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["withdrawFee"] != "9.4999" || data["withdrawNetworkFee"] != "0.5" {
		t.Fatalf("response fees = %v + %v", data["withdrawFee"], data["withdrawNetworkFee"])
	}
	if got := h.withdrawFees(t); got != "9.4999+0.5" {
		t.Fatalf("stored fees = %s, want 9.4999+0.5", got)
	}
	if got := h.scalar(t, `SELECT (old_values->>'withdrawNetworkFee') || '->' || (new_values->>'withdrawNetworkFee')
		FROM system_setting_changes ORDER BY id DESC LIMIT 1`); got != "0->0.5" {
		t.Fatalf("change log network fee = %s, want 0->0.5", got)
	}
}

// TestWithdrawNetworkFeeSettingRequired 整份取代：少帶 withdrawNetworkFee 回 400，設定不變。
func TestWithdrawNetworkFeeSettingRequired(t *testing.T) {
	h := newRateHarness(t)
	before := h.withdrawFees(t)
	body := strings.Replace(h.networkFeeBody("1", "0.5"), `"withdrawNetworkFee":"0.5",`, "", 1)
	if code, resp := h.putBody(body); code != http.StatusBadRequest {
		t.Fatalf("missing withdrawNetworkFee: expected 400, got %d %v", code, resp)
	}
	if got := h.withdrawFees(t); got != before {
		t.Fatalf("rejected update changed settings: %s -> %s", before, got)
	}
	for _, bad := range []string{`"-0.1"`, `"abc"`, `null`, `"0.50001"`} {
		body := strings.Replace(h.networkFeeBody("1", "0.5"), `"withdrawNetworkFee":"0.5"`, `"withdrawNetworkFee":`+bad, 1)
		if code, resp := h.putBody(body); code != http.StatusBadRequest {
			t.Fatalf("withdrawNetworkFee %s: expected 400, got %d %v", bad, code, resp)
		}
	}
}
