// 付款異常標記已處理（POST /backend/payment-anomalies/:id/resolve）與列表篩選的整合測試：
// 暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

var paymentAnomalyItemKeys = []string{"id", "orderId", "merchantTradeNo", "gatewayTradeNo", "type", "amount", "status",
	"resolvedByName", "resolvedAt", "resolveNote", "createdAt"}

type anomalyListBody struct {
	List []struct {
		ID             int64   `json:"id"`
		OrderID        *int64  `json:"orderId"`
		Type           string  `json:"type"`
		Status         string  `json:"status"`
		ResolvedByName *string `json:"resolvedByName"`
		ResolvedAt     *string `json:"resolvedAt"`
		ResolveNote    *string `json:"resolveNote"`
	} `json:"list"`
	Total int64 `json:"total"`
}

// anomalyFixture 一筆訂單、一個錢包、一筆充值訂單，以及數筆訂單與信用卡充值的付款異常。
type anomalyFixture struct {
	orderID int64
}

func (h *cwHarness) newAnomalyFixture(t *testing.T) anomalyFixture {
	t.Helper()
	ctx := context.Background()
	seller := h.newPlainUser(t)
	buyer := h.newPlainUser(t)
	var paymentMethodID, listingID, orderID int64
	if err := h.conn.QueryRowCtx(ctx, &paymentMethodID,
		`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, 'b', 'a', '000') RETURNING id`, seller); err != nil {
		t.Fatal(err)
	}
	if err := h.conn.QueryRowCtx(ctx, &listingID,
		`INSERT INTO listings (user_id, type, total_amount, remaining_amount, price, min_order_fiat, max_order_fiat, payment_method_id)
		 VALUES ($1, 'sell', 1000, 1000, 30, 1, 100000, $2) RETURNING id`, seller, paymentMethodID); err != nil {
		t.Fatal(err)
	}
	if err := h.conn.QueryRowCtx(ctx, &orderID,
		`INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price, fiat_amount, total_amount,
			payment_method_id, status, payment_deadline)
		 VALUES ($1, $2, 'sell', $3, $4, 10, 30, 300, 300, $5, 'cancelled', NOW()) RETURNING id`,
		fmt.Sprintf("P2PPA%015d", cwSeq.Add(1)), listingID, seller, buyer, paymentMethodID); err != nil {
		t.Fatal(err)
	}
	h.exec(t, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', 100, 5)`, buyer)
	h.exec(t, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status) VALUES ($1, 'TWD', 1000, $2, 'expired')`,
		buyer, fmt.Sprintf("FDPA%012d", cwSeq.Add(1)))
	return anomalyFixture{orderID: orderID}
}

// insertAnomaly 新增一筆待處理的付款異常；orderID 為 0 時代表信用卡充值（order_id 為 NULL）。
func (h *cwHarness) insertAnomaly(t *testing.T, orderID int64, kind string) int64 {
	t.Helper()
	var order any
	if orderID != 0 {
		order = orderID
	}
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount) VALUES ($1, $2, $3, $4, 300) RETURNING id`,
		order, fmt.Sprintf("PA%016d", cwSeq.Add(1)), fmt.Sprintf("EC%016d", cwSeq.Add(1)), kind); err != nil {
		t.Fatal(err)
	}
	return id
}

func resolvePath(id int64) string {
	return fmt.Sprintf("/backend/payment-anomalies/%d/resolve", id)
}

func noteBody(note string) string {
	raw, _ := json.Marshal(map[string]string{"note": note})
	return string(raw)
}

// fundsSnapshot 錢包、流水、訂單與充值訂單的完整內容摘要；標記處理前後必須相同。
func (h *cwHarness) fundsSnapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"wallets", "wallet_ledgers", "orders", "fiat_deposits"} {
		var digest string
		if err := h.conn.QueryRowCtx(context.Background(), &digest,
			`SELECT COALESCE(md5(string_agg(t::text, '|' ORDER BY t.id)), '') FROM `+table+` t`); err != nil {
			t.Fatalf("snapshot %s: %v", table, err)
		}
		out[table] = digest
	}
	return out
}

func (h *cwHarness) anomalyStatus(t *testing.T, id int64) string {
	t.Helper()
	var status string
	if err := h.conn.QueryRowCtx(context.Background(), &status, `SELECT status FROM payment_anomalies WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return status
}

func (h *cwHarness) anomalyList(t *testing.T, token, query string) anomalyListBody {
	t.Helper()
	res := h.expect(t, "anomaly list "+query, http.StatusOK, http.MethodGet, "/backend/payment-anomalies"+query, token, "")
	var body anomalyListBody
	if err := json.Unmarshal(res.data, &body); err != nil {
		t.Fatalf("anomaly list: %v (%s)", err, res.raw)
	}
	return body
}

// TestPaymentAnomalyResolve 標記處理：說明驗證、不存在、角色與來源權限、並發只有一筆成功，且不動任何資金相關資料。
func TestPaymentAnomalyResolve(t *testing.T) {
	h := newCWHarness(t)
	f := h.newAnomalyFixture(t)
	before := h.fundsSnapshot(t)

	t.Run("說明空白或超過 200 字回 400，且不改狀態", func(t *testing.T) {
		id := h.insertAnomaly(t, f.orderID, "late_payment")
		for label, body := range map[string]string{
			"empty":       noteBody(""),
			"blank":       noteBody(" \t\n "),
			"201 runes":   noteBody(strings.Repeat("處", 201)),
			"no note key": `{}`,
		} {
			h.expect(t, label, http.StatusBadRequest, http.MethodPost, resolvePath(id), h.tokens["super"], body)
		}
		if got := h.anomalyStatus(t, id); got != "pending" {
			t.Fatalf("status = %s, want pending", got)
		}
		h.expect(t, "200 runes", http.StatusOK, http.MethodPost, resolvePath(id), h.tokens["super"], noteBody("  "+strings.Repeat("處", 200)+"  "))
		var note string
		if err := h.conn.QueryRowCtx(context.Background(), &note, `SELECT resolve_note FROM payment_anomalies WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if note != strings.Repeat("處", 200) {
			t.Fatalf("stored note was not trimmed: %q", note)
		}
	})

	t.Run("不存在回 404", func(t *testing.T) {
		h.expect(t, "missing", http.StatusNotFound, http.MethodPost, resolvePath(987654321), h.tokens["super"], noteBody("已確認"))
	})

	t.Run("客服不可處理信用卡充值的異常，財務一律不可", func(t *testing.T) {
		topUp := h.insertAnomaly(t, 0, "callback_missing")
		order := h.insertAnomaly(t, f.orderID, "amount_mismatch")
		h.expect(t, "cs on top-up", http.StatusForbidden, http.MethodPost, resolvePath(topUp), h.tokens["cs"], noteBody("已確認"))
		h.expect(t, "finance on top-up", http.StatusForbidden, http.MethodPost, resolvePath(topUp), h.tokens["finance"], noteBody("已確認"))
		h.expect(t, "finance on order", http.StatusForbidden, http.MethodPost, resolvePath(order), h.tokens["finance"], noteBody("已確認"))
		if h.anomalyStatus(t, topUp) != "pending" || h.anomalyStatus(t, order) != "pending" {
			t.Fatal("forbidden resolve must not change status")
		}
		h.expect(t, "cs on order", http.StatusOK, http.MethodPost, resolvePath(order), h.tokens["cs"], noteBody("客服已處理"))
		h.expect(t, "super on top-up", http.StatusOK, http.MethodPost, resolvePath(topUp), h.tokens["super"], noteBody("超管已處理"))
		var resolvedBy int64
		if err := h.conn.QueryRowCtx(context.Background(), &resolvedBy, `SELECT resolved_by FROM payment_anomalies WHERE id = $1`, order); err != nil {
			t.Fatal(err)
		}
		if resolvedBy != h.admins["cs"] {
			t.Fatalf("resolved_by = %d, want cs %d", resolvedBy, h.admins["cs"])
		}
		h.expect(t, "resolve again", http.StatusConflict, http.MethodPost, resolvePath(order), h.tokens["super"], noteBody("再處理一次"))
	})

	t.Run("並發處理同一筆只有一筆成功、其餘 409", func(t *testing.T) {
		for round := 0; round < 5; round++ {
			id := h.insertAnomaly(t, f.orderID, "late_payment")
			start := make(chan struct{})
			codes := make([]int, 2)
			var wg sync.WaitGroup
			for i, role := range []string{"super", "cs"} {
				wg.Add(1)
				go func(i int, role string) {
					defer wg.Done()
					<-start
					codes[i] = h.do(t, http.MethodPost, resolvePath(id), h.tokens[role], noteBody("並發 "+role)).status
				}(i, role)
			}
			close(start)
			wg.Wait()
			ok, conflict := 0, 0
			for _, code := range codes {
				switch code {
				case http.StatusOK:
					ok++
				case http.StatusConflict:
					conflict++
				}
			}
			if ok != 1 || conflict != 1 {
				t.Fatalf("round %d: codes = %v, want one 200 and one 409", round, codes)
			}
			if n := h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE id = $1 AND status = 'resolved'`, id); n != 1 {
				t.Fatalf("round %d: resolved rows = %d", round, n)
			}
		}
	})

	t.Run("錢包、流水、訂單與充值訂單不變", func(t *testing.T) {
		after := h.fundsSnapshot(t)
		for table, digest := range before {
			if after[table] != digest {
				t.Fatalf("%s changed after resolving anomalies", table)
			}
		}
	})
}

// TestPaymentAnomalyListFilters 列表：依處理狀態與類型篩選、total 隨篩選、處理欄位與白名單、篩選值不合法回 400。
func TestPaymentAnomalyListFilters(t *testing.T) {
	h := newCWHarness(t)
	f := h.newAnomalyFixture(t)
	pendingOrder := h.insertAnomaly(t, f.orderID, "late_payment")
	resolvedOrder := h.insertAnomaly(t, f.orderID, "amount_mismatch")
	pendingTopUp := h.insertAnomaly(t, 0, "callback_missing")
	h.expect(t, "resolve", http.StatusOK, http.MethodPost, resolvePath(resolvedOrder), h.tokens["cs"], noteBody("已與買方確認"))

	all := h.anomalyList(t, h.tokens["cs"], "")
	if all.Total != 3 || len(all.List) != 3 {
		t.Fatalf("all = %+v", all)
	}

	pending := h.anomalyList(t, h.tokens["cs"], "?status=pending")
	if pending.Total != 2 || len(pending.List) != 2 {
		t.Fatalf("pending = %+v", pending)
	}
	for _, item := range pending.List {
		if item.Status != "pending" || item.ResolvedByName != nil || item.ResolvedAt != nil || item.ResolveNote != nil {
			t.Fatalf("pending item = %+v", item)
		}
	}

	resolved := h.anomalyList(t, h.tokens["super"], "?status=resolved&limit=1")
	if resolved.Total != 1 || len(resolved.List) != 1 {
		t.Fatalf("resolved = %+v", resolved)
	}
	got := resolved.List[0]
	if got.ID != resolvedOrder || got.Status != "resolved" || got.ResolvedByName == nil || *got.ResolvedByName != "審核cs" ||
		got.ResolvedAt == nil || got.ResolveNote == nil || *got.ResolveNote != "已與買方確認" {
		t.Fatalf("resolved item = %+v", got)
	}

	res := h.expect(t, "resolved raw", http.StatusOK, http.MethodGet, "/backend/payment-anomalies?status=resolved", h.tokens["super"], "")
	var raw struct {
		List []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(res.data, &raw); err != nil || len(raw.List) != 1 {
		t.Fatalf("raw list: %v (%s)", err, res.raw)
	}
	requireKeys(t, "resolved item", raw.List[0], paymentAnomalyItemKeys...)

	byType := h.anomalyList(t, h.tokens["super"], "?type=callback_missing")
	if byType.Total != 1 || len(byType.List) != 1 || byType.List[0].ID != pendingTopUp || byType.List[0].OrderID != nil {
		t.Fatalf("by type = %+v", byType)
	}
	both := h.anomalyList(t, h.tokens["super"], "?status=pending&type=late_payment")
	if both.Total != 1 || len(both.List) != 1 || both.List[0].ID != pendingOrder {
		t.Fatalf("status and type = %+v", both)
	}
	none := h.anomalyList(t, h.tokens["super"], "?status=resolved&type=callback_missing")
	if none.Total != 0 || len(none.List) != 0 {
		t.Fatalf("no match = %+v", none)
	}

	for _, query := range []string{"?status=open", "?status=all", "?type=refund", "?type=late_payment%27%20OR%201%3D1"} {
		h.expect(t, "invalid "+query, http.StatusBadRequest, http.MethodGet, "/backend/payment-anomalies"+query, h.tokens["super"], "")
	}
	h.expect(t, "finance list", http.StatusForbidden, http.MethodGet, "/backend/payment-anomalies", h.tokens["finance"], "")
}
