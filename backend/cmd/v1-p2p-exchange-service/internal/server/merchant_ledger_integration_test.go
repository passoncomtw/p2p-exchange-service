package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
)

func (h *bizHarness) merchantLedgers(t *testing.T, m *activeMerchant, query url.Values) app_interface.ListWalletLedgersResponse {
	t.Helper()
	path := "/merchant/wallets/USDT/ledgers"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var out app_interface.ListWalletLedgersResponse
	h.mustDo(t, http.MethodGet, path, m.token, nil, &out)
	return out
}

// TestMerchantLedgerFilters 商家流水：分類篩選（充值、掛單鎖定與解除、放行、提幣）、關聯單號前綴搜尋、分頁與 total，
// 且只含登入商家本人的流水。
func TestMerchantLedgerFilters(t *testing.T) {
	h := newBizHarness(t)
	ctx := context.Background()
	m := h.newActiveMerchant(t, "1000")
	other := h.newActiveMerchant(t, "1000")

	const (
		tradeNo      = "P000000000099001"
		orderNo      = "P2P20261209000099001"
		withdrawalNo = "CW20261209000099001"
	)
	listingID := h.createListing(t, m, "100")
	var walletID int64
	if err := h.conn.QueryRowCtx(ctx, &walletID, `SELECT id FROM wallets WHERE user_id = $1 AND currency = 'USDT'`, m.appUserID); err != nil {
		t.Fatal(err)
	}
	// 提幣：建立時鎖定（ref 為提幣單號，屬於 withdraw 分類，而不是掛單鎖定）。
	var created app_interface.CryptoWithdrawalItem
	h.mustDo(t, http.MethodPost, "/merchant/wallets/crypto/withdraw", m.token,
		map[string]any{"toAddress": bizTronAddress, "amount": "20", "expectedFee": "1", "expectedNetworkFee": "0", "totpCode": h.freshCode(t, m)}, &created)
	// 其餘類型以測試資料寫入：信用卡充值三種、放行轉出、轉入、提幣出金、手續費與網路費。
	h.exec(t, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no) VALUES
		($1, 'fiat_dep_lock', 100, 100, $2), ($1, 'fiat_dep_credit', 98, 1000, $2), ($1, 'fiat_dep_release', -100, 0, $2),
		($1, 'transfer_out', -30, 70, $3), ($1, 'transfer_in', 5, 1005, $3),
		($1, 'crypto_withdraw', -18.5, 1.5, $4), ($1, 'fee_deduct', -1, 0.5, $4), ($1, 'network_fee_deduct', -0.5, 0, $4)`, walletID, tradeNo, orderNo, withdrawalNo)
	h.exec(t, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		SELECT id, 'fiat_dep_lock', 1, 1, $2 FROM wallets WHERE user_id = $1 AND currency = 'USDT'`, other.appUserID, tradeNo)

	count := func(category string) int64 {
		switch category {
		case "deposit":
			return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1 AND type IN ('deposit','crypto_deposit','fiat_deposit','fiat_dep_lock','fiat_dep_credit','fiat_dep_release')`, walletID)
		case "lock":
			return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1 AND type IN ('freeze','unfreeze') AND ref_order_no NOT LIKE 'CW%'`, walletID)
		case "release":
			return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1 AND type = 'transfer_out'`, walletID)
		case "receive":
			return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1 AND type = 'transfer_in'`, walletID)
		default:
			return h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1 AND (type IN ('withdraw','crypto_withdraw','fiat_withdraw','fee_deduct','network_fee_deduct') OR (type IN ('freeze','unfreeze') AND ref_order_no LIKE 'CW%'))`, walletID)
		}
	}

	t.Run("未登入 401", func(t *testing.T) {
		h.expectStatus(t, "no token", http.StatusUnauthorized, http.MethodGet, "/merchant/wallets/USDT/ledgers", "", nil)
	})

	t.Run("全部：total 與資料庫一致且不含其他商家", func(t *testing.T) {
		all := h.merchantLedgers(t, m, url.Values{"limit": {"100"}})
		if want := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1`, walletID); all.Total != want || int64(len(all.List)) != want {
			t.Fatalf("total=%d len=%d, want %d", all.Total, len(all.List), want)
		}
	})

	t.Run("分類篩選", func(t *testing.T) {
		wantKinds := map[string][]string{
			"deposit":  {"deposit", "fiat_dep_lock", "fiat_dep_credit", "fiat_dep_release"},
			"lock":     {"freeze"},
			"release":  {"transfer_out"},
			"receive":  {"transfer_in"},
			"withdraw": {"freeze", "crypto_withdraw", "fee_deduct", "network_fee_deduct"},
		}
		for category, types := range wantKinds {
			body := h.merchantLedgers(t, m, url.Values{"category": {category}, "limit": {"100"}})
			if want := count(category); body.Total != want || int64(len(body.List)) != want || want == 0 {
				t.Fatalf("category=%s total=%d len=%d, want %d", category, body.Total, len(body.List), want)
			}
			for _, item := range body.List {
				found := false
				for _, ty := range types {
					found = found || item.Type == ty
				}
				if !found {
					t.Fatalf("category=%s returned type %s", category, item.Type)
				}
			}
		}
		// 提幣的鎖定屬於 withdraw、不屬於 lock；掛單的鎖定屬於 lock。
		lock := h.merchantLedgers(t, m, url.Values{"category": {"lock"}})
		if lock.Total != 1 || lock.List[0].RefOrderNo == nil || *lock.List[0].RefOrderNo != "L"+strconv.FormatInt(listingID, 10) {
			t.Fatalf("lock category = %+v, want only the listing freeze", lock)
		}
		h.expectStatus(t, "invalid category", http.StatusBadRequest, http.MethodGet, "/merchant/wallets/USDT/ledgers?category=bogus", m.token, nil)
	})

	t.Run("關聯單號搜尋", func(t *testing.T) {
		if body := h.merchantLedgers(t, m, url.Values{"ref": {tradeNo}}); body.Total != 3 {
			t.Fatalf("ref=%s total = %d, want 3 (own ledgers only)", tradeNo, body.Total)
		}
		if body := h.merchantLedgers(t, m, url.Values{"ref": {"P2P202612"}}); body.Total != 2 {
			t.Fatalf("prefix P2P202612 total = %d, want 2", body.Total)
		}
		if body := h.merchantLedgers(t, m, url.Values{"ref": {created.OrderNo}}); body.Total != 1 {
			t.Fatalf("withdrawal freeze by order no total = %d, want 1", body.Total)
		}
		if body := h.merchantLedgers(t, m, url.Values{"ref": {"%"}}); body.Total != 0 {
			t.Fatalf("ref=%% matched %d rows, want 0", body.Total)
		}
		if body := h.merchantLedgers(t, m, url.Values{"ref": {tradeNo}, "category": {"deposit"}}); body.Total != 3 {
			t.Fatalf("ref + category total = %d, want 3", body.Total)
		}
		if body := h.merchantLedgers(t, m, url.Values{"ref": {tradeNo}, "category": {"release"}}); body.Total != 0 {
			t.Fatalf("ref + other category total = %d, want 0", body.Total)
		}
		h.expectStatus(t, "ref too long", http.StatusBadRequest, http.MethodGet, "/merchant/wallets/USDT/ledgers?ref=P000000000000000000000000000000X", m.token, nil)
	})

	t.Run("分頁：每頁 20 筆預設與 100 上限", func(t *testing.T) {
		h.exec(t, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
			SELECT $1, 'transfer_in', 1, 1, 'PG' || g FROM generate_series(1, 120) g`, walletID)
		total := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE wallet_id = $1`, walletID)
		first := h.merchantLedgers(t, m, nil)
		if first.Total != total || len(first.List) != 20 {
			t.Fatalf("default page total=%d len=%d, want %d/20", first.Total, len(first.List), total)
		}
		second := h.merchantLedgers(t, m, url.Values{"limit": {"20"}, "offset": {"20"}})
		if len(second.List) != 20 || *second.List[0].RefOrderNo == *first.List[19].RefOrderNo {
			t.Fatalf("second page overlaps first: %+v", second.List[0])
		}
		if capped := h.merchantLedgers(t, m, url.Values{"limit": {"1000"}}); len(capped.List) != 100 {
			t.Fatalf("limit=1000 len = %d, want 100", len(capped.List))
		}
	})
}
