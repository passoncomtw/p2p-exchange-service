// 後台充值列表（鏈上與信用卡）的整合測試：暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type depositListBody struct {
	List  []map[string]any `json:"list"`
	Total int64            `json:"total"`
}

func (h *cwHarness) list(t *testing.T, path string) depositListBody {
	t.Helper()
	res := h.expect(t, path, http.StatusOK, http.MethodGet, path, h.tokens["finance"], "")
	var body depositListBody
	if err := json.Unmarshal(res.data, &body); err != nil {
		t.Fatalf("%s: %v (%s)", path, err, res.raw)
	}
	return body
}

func (h *cwHarness) newPlainUser(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id, `INSERT INTO app_users (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		fmt.Sprintf("dep44_u%d", cwSeq.Add(1))); err != nil {
		t.Fatal(err)
	}
	return id
}

func (h *cwHarness) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := h.conn.ExecCtx(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

var cryptoDepositKeys = []string{"id", "orderNo", "userId", "username", "depositAddress", "currency", "amount", "txHash", "status", "createdAt", "confirmedAt"}

var fiatDepositKeys = []string{"id", "merchantTradeNo", "userId", "username", "amount", "paidAmount", "exchangeRate", "lockedUsdt", "creditedUsdt",
	"ecpayOrderNo", "status", "createdAt", "expiresAt", "paidAt"}

func TestBackendCryptoDepositList(t *testing.T) {
	h := newCWHarness(t)
	user := h.newPlainUser(t)
	// created_at 由舊到新：CD1（舊）… CD4（新）
	rows := []struct {
		orderNo, tx, address, status string
		ageMin                       int
	}{
		{"CD1", "tx1", "TADDR1", "confirmed", 40},
		{"CD2", "tx2", "TADDR1", "pending", 30},
		{"CD3", "tx3", "", "failed", 20},
		{"CD4", "tx4", "TADDR1", "confirmed", 10},
	}
	for _, r := range rows {
		h.exec(t, `INSERT INTO crypto_deposits (order_no, user_id, currency, amount, tx_hash, deposit_address, from_address, status, confirmed_at, created_at)
			VALUES ($1, $2, 'USDT', 150.500000000000000000, $3, $4, 'TFROM', $5::varchar, CASE WHEN $5::varchar = 'confirmed' THEN NOW() END, NOW() - make_interval(mins => $6))`,
			r.orderNo, user, r.tx, r.address, r.status, r.ageMin)
	}

	t.Run("權限", func(t *testing.T) {
		h.expect(t, "no token", http.StatusUnauthorized, http.MethodGet, "/backend/crypto-deposits", "", "")
		h.expect(t, "cs", http.StatusForbidden, http.MethodGet, "/backend/crypto-deposits", h.tokens["cs"], "")
		h.expect(t, "super", http.StatusOK, http.MethodGet, "/backend/crypto-deposits", h.tokens["super"], "")
		h.expect(t, "finance", http.StatusOK, http.MethodGet, "/backend/crypto-deposits", h.tokens["finance"], "")
	})

	t.Run("全部、排序與欄位白名單", func(t *testing.T) {
		body := h.list(t, "/backend/crypto-deposits")
		if body.Total != 4 || len(body.List) != 4 {
			t.Fatalf("total=%d len=%d, want 4/4", body.Total, len(body.List))
		}
		for i, want := range []string{"CD4", "CD3", "CD2", "CD1"} {
			if body.List[i]["orderNo"] != want {
				t.Fatalf("order[%d]=%v, want %s", i, body.List[i]["orderNo"], want)
			}
		}
		res := h.expect(t, "keys", http.StatusOK, http.MethodGet, "/backend/crypto-deposits?limit=1", h.tokens["super"], "")
		var one struct {
			List []json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(res.data, &one); err != nil || len(one.List) != 1 {
			t.Fatalf("limit=1: %v %s", err, res.raw)
		}
		requireKeys(t, "crypto deposit item", one.List[0], cryptoDepositKeys...)
		first := body.List[0]
		if first["depositAddress"] != "TADDR1" || first["amount"] != "150.5" || first["txHash"] != "tx4" || first["status"] != "confirmed" || first["username"] == "" {
			t.Fatalf("unexpected first item: %v", first)
		}
		if first["confirmedAt"] == nil {
			t.Fatalf("confirmed deposit should have confirmedAt: %v", first)
		}
		failed := body.List[1]
		if failed["depositAddress"] != nil || failed["confirmedAt"] != nil {
			t.Fatalf("hot-wallet failed deposit should have null address and confirmedAt: %v", failed)
		}
	})

	t.Run("分頁", func(t *testing.T) {
		body := h.list(t, "/backend/crypto-deposits?limit=2&offset=2")
		if body.Total != 4 || len(body.List) != 2 || body.List[0]["orderNo"] != "CD2" || body.List[1]["orderNo"] != "CD1" {
			t.Fatalf("page 2 unexpected: total=%d list=%v", body.Total, body.List)
		}
		if body := h.list(t, "/backend/crypto-deposits?limit=2&offset=10"); body.Total != 4 || len(body.List) != 0 {
			t.Fatalf("beyond last page: total=%d len=%d", body.Total, len(body.List))
		}
	})

	t.Run("狀態篩選", func(t *testing.T) {
		for status, want := range map[string]int{"confirmed": 2, "pending": 1, "failed": 1, "all": 4} {
			body := h.list(t, "/backend/crypto-deposits?status="+status)
			if int(body.Total) != want || len(body.List) != want {
				t.Fatalf("status=%s total=%d len=%d, want %d", status, body.Total, len(body.List), want)
			}
			for _, item := range body.List {
				if status != "all" && item["status"] != status {
					t.Fatalf("status=%s returned %v", status, item["status"])
				}
			}
		}
		h.expect(t, "invalid status", http.StatusBadRequest, http.MethodGet, "/backend/crypto-deposits?status=bogus", h.tokens["super"], "")
	})
}

func TestBackendFiatDepositList(t *testing.T) {
	h := newCWHarness(t)
	insert := func(tradeNo, status string, ageMin int, extra string) int64 {
		user := h.newPlainUser(t)
		h.exec(t, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status, created_at, updated_at)
			VALUES ($1, 'TWD', 1000, $2, $3, NOW() - make_interval(mins => $4), NOW())`, user, tradeNo, status, ageMin)
		if extra != "" {
			h.exec(t, `UPDATE fiat_deposits SET `+extra+` WHERE merchant_trade_no = $1`, tradeNo)
		}
		return user
	}
	// 由舊到新：每種對外狀態情境一筆
	insert("FD_LEGACY", "failed", 90, "")
	insert("FD_EXPIRED", "expired", 80, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() - interval '1 hour'")
	insert("FD_FAILED", "failed", 70, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, paid_amount = 1000, ecpay_order_no = 'EC_FAILED', expires_at = NOW() + interval '10 minutes'")
	insert("FD_PAID", "paid", 60, `exchange_rate = 32.5, locked_usdt = 30.769230769230769230, credited_usdt = 30.769230769230769230, paid_amount = 1000,
		ecpay_order_no = 'EC_PAID', paid_at = NOW() - interval '59 minutes', expires_at = NOW() + interval '10 minutes'`)
	insert("FD_OVERDUE", "pending", 50, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() - interval '1 minute'")
	insert("FD_NOTIFIED", "pending", 40, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() + interval '10 minutes', notified_at = NOW()")
	insert("FD_MISSING", "pending", 30, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() + interval '10 minutes'")
	h.exec(t, `INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount) VALUES (NULL, 'FD_MISSING', 'EC_M', 'callback_missing', 1000)`)
	insert("FD_OTHERANOMALY", "pending", 20, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() + interval '10 minutes'")
	h.exec(t, `INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount) VALUES (NULL, 'FD_OTHERANOMALY', 'EC_O', 'late_payment', 1000)`)
	insert("FD_WAITING", "pending", 10, "exchange_rate = 32.5, locked_usdt = 30.769230769230769230, expires_at = NOW() + interval '10 minutes'")

	wantStatus := map[string]string{
		"FD_LEGACY": "incomplete", "FD_EXPIRED": "incomplete", "FD_FAILED": "incomplete", "FD_PAID": "credited",
		"FD_OVERDUE": "awaiting_result", "FD_NOTIFIED": "awaiting_result", "FD_MISSING": "awaiting_result",
		"FD_OTHERANOMALY": "waiting_payment", "FD_WAITING": "waiting_payment",
	}

	t.Run("權限", func(t *testing.T) {
		h.expect(t, "no token", http.StatusUnauthorized, http.MethodGet, "/backend/fiat-deposits", "", "")
		h.expect(t, "cs", http.StatusForbidden, http.MethodGet, "/backend/fiat-deposits", h.tokens["cs"], "")
		h.expect(t, "super", http.StatusOK, http.MethodGet, "/backend/fiat-deposits", h.tokens["super"], "")
		h.expect(t, "finance", http.StatusOK, http.MethodGet, "/backend/fiat-deposits", h.tokens["finance"], "")
	})

	t.Run("狀態映射、排序與欄位", func(t *testing.T) {
		body := h.list(t, "/backend/fiat-deposits?limit=100")
		if int(body.Total) != len(wantStatus) || len(body.List) != len(wantStatus) {
			t.Fatalf("total=%d len=%d, want %d", body.Total, len(body.List), len(wantStatus))
		}
		if body.List[0]["merchantTradeNo"] != "FD_WAITING" || body.List[len(body.List)-1]["merchantTradeNo"] != "FD_LEGACY" {
			t.Fatalf("expected newest first, got %v ... %v", body.List[0]["merchantTradeNo"], body.List[len(body.List)-1]["merchantTradeNo"])
		}
		byNo := map[string]map[string]any{}
		for _, item := range body.List {
			byNo[item["merchantTradeNo"].(string)] = item
		}
		for no, want := range wantStatus {
			if got := byNo[no]["status"]; got != want {
				t.Errorf("%s status=%v, want %s", no, got, want)
			}
		}

		paid := byNo["FD_PAID"]
		for k, want := range map[string]any{
			"amount": "1000", "paidAmount": "1000", "exchangeRate": "32.5", "lockedUsdt": "30.76923076923076923",
			"creditedUsdt": "30.76923076923076923", "ecpayOrderNo": "EC_PAID",
		} {
			if paid[k] != want {
				t.Errorf("FD_PAID %s=%v, want %v", k, paid[k], want)
			}
		}
		if paid["paidAt"] == nil || paid["expiresAt"] == nil || paid["createdAt"] == nil || paid["username"] == "" {
			t.Errorf("FD_PAID missing time or user fields: %v", paid)
		}
		legacy := byNo["FD_LEGACY"]
		for _, k := range []string{"paidAmount", "exchangeRate", "lockedUsdt", "creditedUsdt", "ecpayOrderNo", "expiresAt", "paidAt"} {
			if legacy[k] != nil {
				t.Errorf("FD_LEGACY %s=%v, want null", k, legacy[k])
			}
		}

		res := h.expect(t, "keys", http.StatusOK, http.MethodGet, "/backend/fiat-deposits?limit=1", h.tokens["super"], "")
		var one struct {
			List []json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(res.data, &one); err != nil || len(one.List) != 1 {
			t.Fatalf("limit=1: %v %s", err, res.raw)
		}
		requireKeys(t, "fiat deposit item", one.List[0], fiatDepositKeys...)
	})

	t.Run("分頁", func(t *testing.T) {
		body := h.list(t, "/backend/fiat-deposits?limit=4&offset=4")
		if int(body.Total) != len(wantStatus) || len(body.List) != 4 {
			t.Fatalf("total=%d len=%d", body.Total, len(body.List))
		}
		if body.List[0]["merchantTradeNo"] != "FD_OVERDUE" {
			t.Fatalf("page starts at %v, want FD_OVERDUE", body.List[0]["merchantTradeNo"])
		}
		if body := h.list(t, "/backend/fiat-deposits?limit=4&offset=100"); int(body.Total) != len(wantStatus) || len(body.List) != 0 {
			t.Fatalf("beyond last page: total=%d len=%d", body.Total, len(body.List))
		}
	})

	t.Run("狀態篩選與 total", func(t *testing.T) {
		counts := map[string]int{}
		for _, s := range wantStatus {
			counts[s]++
		}
		for status, want := range counts {
			body := h.list(t, "/backend/fiat-deposits?status="+status)
			if int(body.Total) != want || len(body.List) != want {
				t.Fatalf("status=%s total=%d len=%d, want %d", status, body.Total, len(body.List), want)
			}
			for _, item := range body.List {
				if item["status"] != status {
					t.Fatalf("status=%s returned %v", status, item["status"])
				}
			}
		}
		if body := h.list(t, "/backend/fiat-deposits?status=awaiting_result&limit=1&offset=1"); body.Total != 3 || len(body.List) != 1 {
			t.Fatalf("filtered pagination: total=%d len=%d", body.Total, len(body.List))
		}
		h.expect(t, "invalid status", http.StatusBadRequest, http.MethodGet, "/backend/fiat-deposits?status=pending", h.tokens["super"], "")
	})

	// 後台不顯示 ATM 取號結果（虛擬帳號只回本人），回應欄位不變。
	t.Run("ATM 取號欄位不出現在後台", func(t *testing.T) {
		h.exec(t, `UPDATE fiat_deposits SET payment_method = 'atm', bank_code = '812', virtual_account = '9103522175887271',
			payment_expire_at = NOW() + interval '1 day' WHERE merchant_trade_no = 'FD_WAITING'`)
		res := h.expect(t, "atm row", http.StatusOK, http.MethodGet, "/backend/fiat-deposits?limit=100", h.tokens["super"], "")
		for _, leaked := range []string{"bankCode", "virtualAccount", "paymentExpireAt", "paymentMethod", "9103522175887271"} {
			if strings.Contains(res.raw, leaked) {
				t.Fatalf("backend fiat deposit list contains %q: %s", leaked, res.raw)
			}
		}
		var one struct {
			List []json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(res.data, &one); err != nil || len(one.List) != len(wantStatus) {
			t.Fatalf("list: %v %s", err, res.raw)
		}
		requireKeys(t, "fiat deposit item", one.List[0], fiatDepositKeys...)
	})
}
