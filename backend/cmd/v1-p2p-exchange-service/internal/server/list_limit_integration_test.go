package server

// App 與商戶訂單、流水列表 limit 收斂的 PostgreSQL 整合測試（拋棄式資料庫）；TEST_DATABASE_DSN 未設定時略過。

import (
	"net/http"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
)

// listLimitRows 複製的列數，超過每頁上限 100。
const listLimitRows = 120

// TestListLimitClamp limit 負數、0 用預設 20；超過 100 取 100；offset 負數視為 0。四個列表皆回 200。
func TestListLimitClamp(t *testing.T) {
	h := newAppFieldsHarness(t)
	m := h.newActiveMerchant(t, "1000")
	user := h.fundedAppUser(t, "1")
	orderID := h.mustTake(t, user, h.createListing(t, m, "100"), "300")

	// 以既有的一筆訂單與流水複製出超過上限的資料（新 id 與訂單編號，狀態為已完成，不影響餘額）。
	h.exec(t, `INSERT INTO orders SELECT (jsonb_populate_record(o, jsonb_build_object(
		'id', nextval(pg_get_serial_sequence('orders', 'id')), 'order_no', o.order_no || '-' || g, 'status', 'completed'))).*
		FROM orders o, generate_series(1, $2) g WHERE o.id = $1`, orderID, listLimitRows)
	h.exec(t, `INSERT INTO wallet_ledgers SELECT (jsonb_populate_record(l, jsonb_build_object(
		'id', nextval(pg_get_serial_sequence('wallet_ledgers', 'id'))))).*
		FROM wallet_ledgers l, generate_series(1, $3) g
		WHERE l.wallet_id IN (SELECT id FROM wallets WHERE user_id IN ($1, $2) AND currency = 'USDT')`, user, m.appUserID, listLimitRows)

	cases := []struct {
		query string
		want  int
	}{
		{"?limit=-5", 20},
		{"?limit=0", 20},
		{"?limit=1000", 100},
		{"?limit=100&offset=-3", 100},
		{"?limit=7&offset=-1", 7},
	}
	for _, c := range cases {
		var orders app_interface.ListOrdersResponse
		h.mustAppGet(t, user, "/app/orders"+c.query, &orders)
		if len(orders.List) != c.want {
			t.Fatalf("/app/orders%s = %d rows, want %d", c.query, len(orders.List), c.want)
		}
		var ledgers app_interface.AppListWalletLedgersResponse
		h.mustAppGet(t, user, "/app/wallets/USDT/ledgers"+c.query, &ledgers)
		if len(ledgers.List) != c.want {
			t.Fatalf("/app/wallets/USDT/ledgers%s = %d rows, want %d", c.query, len(ledgers.List), c.want)
		}

		var merchantOrders app_interface.ListOrdersResponse
		h.mustDo(t, http.MethodGet, "/merchant/orders"+c.query, m.token, nil, &merchantOrders)
		if len(merchantOrders.List) != c.want {
			t.Fatalf("/merchant/orders%s = %d rows, want %d", c.query, len(merchantOrders.List), c.want)
		}
		var merchantLedgers app_interface.ListWalletLedgersResponse
		h.mustDo(t, http.MethodGet, "/merchant/wallets/USDT/ledgers"+c.query, m.token, nil, &merchantLedgers)
		if len(merchantLedgers.List) != c.want {
			t.Fatalf("/merchant/wallets/USDT/ledgers%s = %d rows, want %d", c.query, len(merchantLedgers.List), c.want)
		}
	}
}
