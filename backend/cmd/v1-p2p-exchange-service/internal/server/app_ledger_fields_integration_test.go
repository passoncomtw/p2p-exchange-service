package server

// App 錢包流水 merchantName 的 PostgreSQL 整合測試（拋棄式資料庫，套用全部 migration）。
// 信用卡充值需要 TEST_REDIS_ADDR，未設定時略過；TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"net/http"
	"strings"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
)

// orderNoOf 訂單編號。
func (h *appFieldsHarness) orderNoOf(t *testing.T, orderID int64) string {
	t.Helper()
	var orderNo string
	if err := h.conn.QueryRowCtx(context.Background(), &orderNo, `SELECT order_no FROM orders WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	return orderNo
}

// TestAppLedgerMerchantName 訂單流水回掛單擁有者的商家名稱（sell 與 buy 掛單）；擁有者非商家、提幣、充值與掛單鎖定流水為空字串；
// 回應不含任何手機號碼；商戶流水回應不含 merchantName。
func TestAppLedgerMerchantName(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()
	deposits := newCardDepositService(t, h)
	withdrawals := cryptowithdraw_service.New(h.conn, walletrepo.New(h.conn, nil), cryptowithdrawrepo.New(h.conn), systemsettingrepo.New(h.conn), nil)

	user, userPhone := h.phoneUser(t, "1000")
	sellMerchant := h.newActiveMerchant(t, "1000")
	buyMerchant := h.newActiveMerchant(t, "0")
	legacyOwner, legacyPhone := h.phoneUser(t, "1000")

	// sell 掛單（商家）完成：本人收到 transfer_in。
	sellOrder := h.mustTake(t, user, h.createListing(t, sellMerchant, "100"), "300")
	if err := h.orderSvc.Confirm(ctx, sellMerchant.appUserID, sellOrder); err != nil {
		t.Fatal(err)
	}
	// buy 掛單（商家）吃單後取消：本人有 freeze 與 unfreeze。
	buyOrder := h.mustTake(t, user, h.createBuyListing(t, buyMerchant, "100"), "300")
	if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: buyOrder, Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	// 非商家擁有的舊 sell 掛單完成：本人收到 transfer_in，擁有者非商家。
	_, legacyOrder := h.legacySellListing(t, legacyOwner, user, "100", "300")
	if err := h.orderSvc.Confirm(ctx, legacyOwner, legacyOrder); err != nil {
		t.Fatal(err)
	}
	// 本人的舊 sell 掛單：掛單鎖定流水（L 開頭）。
	h.legacySellListing(t, user, h.fundedAppUser(t, "1"), "50", "300")
	// 提幣與信用卡充值流水。
	if _, err := withdrawals.RequestWithdraw(ctx, user, bizTronAddress, "20", "", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := deposits.CreateDeposit(ctx, user, "1000", ""); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		h.orderNoOf(t, sellOrder):   h.merchantNameOf(t, sellMerchant),
		h.orderNoOf(t, buyOrder):    h.merchantNameOf(t, buyMerchant),
		h.orderNoOf(t, legacyOrder): "",
	}
	var ledgers app_interface.AppListWalletLedgersResponse
	raw := h.mustAppGet(t, user, "/app/wallets/USDT/ledgers?limit=100", &ledgers)
	if strings.Contains(raw, userPhone) || strings.Contains(raw, legacyPhone) {
		t.Fatalf("ledger response contains a phone number: %s", raw)
	}
	seen := map[string]int{}
	for _, l := range ledgers.List {
		ref := ""
		if l.RefOrderNo != nil {
			ref = *l.RefOrderNo
		}
		name, isOrder := want[ref]
		if !isOrder {
			if l.MerchantName != "" {
				t.Fatalf("non-order ledger %s %s merchantName = %q, want empty", l.Type, ref, l.MerchantName)
			}
			seen[l.Type]++
			continue
		}
		if l.MerchantName != name {
			t.Fatalf("order ledger %s %s merchantName = %q, want %q", l.Type, ref, l.MerchantName, name)
		}
		seen[l.Type+":"+ref]++
	}
	for _, key := range []string{
		"transfer_in:" + h.orderNoOf(t, sellOrder),
		"freeze:" + h.orderNoOf(t, buyOrder),
		"unfreeze:" + h.orderNoOf(t, buyOrder),
		"transfer_in:" + h.orderNoOf(t, legacyOrder),
		"freeze", "fiat_dep_lock",
	} {
		if seen[key] == 0 {
			t.Fatalf("ledger %s missing: %+v", key, ledgers.List)
		}
	}
	if want[h.orderNoOf(t, sellOrder)] == "" || want[h.orderNoOf(t, buyOrder)] == "" {
		t.Fatal("merchant names must not be empty")
	}

	// 商戶流水回應不含 App 欄位。
	_, resp := h.do(t, http.MethodGet, "/merchant/wallets/USDT/ledgers", sellMerchant.token, nil)
	if containsKey(resp.Data, "merchantName") {
		t.Fatalf("merchant ledgers has App-only field merchantName: %s", resp.Data)
	}
}
