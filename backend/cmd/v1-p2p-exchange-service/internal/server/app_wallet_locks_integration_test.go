package server

// App 錢包鎖定明細（GET /app/wallets）的 PostgreSQL 整合測試（拋棄式資料庫，套用全部 migration）。
// 信用卡充值需要 TEST_REDIS_ADDR（付款頁連結），未設定時略過；TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/tron/trontest"
)

// usdtLocks GET /app/wallets 回傳的 USDT 錢包（鎖定明細與鎖定額度）；每個錢包的三欄都須為字串，沒有 USDT 錢包時失敗。
func (h *appFieldsHarness) usdtLocks(t *testing.T, uid int64) app_interface.AppWalletItem {
	t.Helper()
	var wallets app_interface.AppListWalletsResponse
	raw := h.mustAppGet(t, uid, "/app/wallets", &wallets)
	var body struct {
		Data struct {
			List []map[string]any `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	var usdt *app_interface.AppWalletItem
	for i, w := range wallets.List {
		for _, key := range []string{"withdrawLocked", "orderLocked", "depositLocked"} {
			if _, ok := body.Data.List[i][key].(string); !ok {
				t.Fatalf("%s wallet %s = %#v, want a decimal string", w.Currency, key, body.Data.List[i][key])
			}
		}
		if w.Currency == bizCurrency {
			usdt = &wallets.List[i]
		}
	}
	if usdt == nil {
		t.Fatalf("user %d has no USDT wallet: %s", uid, raw)
	}
	return *usdt
}

// containsKey JSON 內容是否含有指定的鍵。
func containsKey(raw json.RawMessage, key string) bool {
	return strings.Contains(string(raw), `"`+key+`"`)
}

func requireDecimal(t *testing.T, label, got, want string) {
	t.Helper()
	if !decimal.RequireFromString(got).Equal(decimal.RequireFromString(want)) {
		t.Fatalf("%s = %s, want %s", label, got, want)
	}
}

// requireLocks 比對三欄明細，並確認三欄合計等於回應與資料庫的 frozen_balance。
func (h *appFieldsHarness) requireLocks(t *testing.T, label string, uid int64, withdraw, order, deposit string) {
	t.Helper()
	w := h.usdtLocks(t, uid)
	requireDecimal(t, label+" withdrawLocked", w.WithdrawLocked, withdraw)
	requireDecimal(t, label+" orderLocked", w.OrderLocked, order)
	requireDecimal(t, label+" depositLocked", w.DepositLocked, deposit)
	sum := decimal.RequireFromString(w.WithdrawLocked).Add(decimal.RequireFromString(w.OrderLocked)).Add(decimal.RequireFromString(w.DepositLocked))
	requireDecimal(t, label+" frozenBalance in response", w.FrozenBalance, sum.String())
	var frozen string
	if err := h.conn.QueryRowCtx(context.Background(), &frozen,
		`SELECT frozen_balance::text FROM wallets WHERE user_id = $1 AND currency = $2`, uid, bizCurrency); err != nil {
		t.Fatal(err)
	}
	requireDecimal(t, label+" frozen_balance in database", frozen, sum.String())
}

// newCardDepositService 信用卡充值服務（綠界為測試用佔位設定，不連線任何外部服務；付款頁連結存於 TEST_REDIS_ADDR）。
func newCardDepositService(t *testing.T, h *appFieldsHarness) fiatdeposit_service.FiatDepositService {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set; skipping card deposit lock integration test")
	}
	client := rdb.NewFromConfig(rdb.Config{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	cfg := &config.Config{}
	cfg.ECPay.MerchantID = "2000132"
	cfg.ECPay.HashKey = "testplaceholder1"
	cfg.ECPay.HashIV = "testplaceholder2"
	cfg.ECPay.BaseURL = "https://payment-stage.ecpay.com.tw"
	cfg.ECPay.PublicBaseURL = "https://api.example.test"
	return fiatdeposit_service.New(fiatdeposit_service.Params{
		Config:      cfg,
		DB:          h.conn,
		Repo:        fiatdepositrepo.New(h.conn),
		WalletRepo:  walletrepo.New(h.conn, nil),
		SettingRepo: systemsettingrepo.New(h.conn),
		Rates:       exchangerate_service.New(h.conn, exchangeraterepo.New(h.conn)),
		RDB:         client,
	})
}

// TestAppWalletLockBreakdown 非商家使用者同時有：上架中的 sell 掛單（舊資料）與該掛單的一筆 matched 訂單、
// 吃 buy 掛單的訂單、自動通過與待審核兩筆提幣、待付款信用卡充值。三欄依來源拆分且合計等於 frozen_balance；
// 取消訂單、下架掛單後仍相等；他人的資料不出現在本人的明細。
func TestAppWalletLockBreakdown(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()
	deposits := newCardDepositService(t, h)
	withdrawals := cryptowithdraw_service.New(h.conn, walletrepo.New(h.conn, nil), cryptowithdrawrepo.New(h.conn), systemsettingrepo.New(h.conn), nil)
	h.exec(t, `UPDATE system_settings SET withdraw_fee = 1, withdraw_network_fee = 0, withdraw_auto_approve_threshold = 100 WHERE id = 1`)

	user := h.fundedAppUser(t, "1000")
	taker := h.fundedAppUser(t, "50")
	m := h.newActiveMerchant(t, "0")
	buyListing := h.createBuyListing(t, m, "100")

	// 出售鎖定：sell 掛單 100，被吃 10 後剩餘 90，訂單 10 仍鎖在本人錢包；吃 buy 掛單另鎖 10。
	sellListing, sellOrder := h.legacySellListing(t, user, taker, "100", "300")
	buyOrder := h.mustTake(t, user, buyListing, "300")
	if _, err := withdrawals.RequestWithdraw(ctx, user, bizTronAddress, "20", "", "0"); err != nil {
		t.Fatalf("auto-approved withdrawal: %v", err)
	}
	if _, err := withdrawals.RequestWithdraw(ctx, user, bizTronAddress, "150", "", "0"); err != nil {
		t.Fatalf("pending-review withdrawal: %v", err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1 AND status IN ('approved', 'pending_review')`, user); n != 2 {
		t.Fatalf("withdrawals in approved/pending_review = %d, want 2", n)
	}
	if _, err := deposits.CreateDeposit(ctx, user, "1000", ""); err != nil {
		t.Fatalf("card deposit: %v", err)
	}
	var depositLocked string
	if err := h.conn.QueryRowCtx(ctx, &depositLocked,
		`SELECT locked_usdt::text FROM fiat_deposits WHERE user_id = $1 AND status = 'pending'`, user); err != nil {
		t.Fatal(err)
	}
	if !decimal.RequireFromString(depositLocked).IsPositive() {
		t.Fatalf("locked_usdt = %s", depositLocked)
	}

	h.requireLocks(t, "all sources", user, "170", "110", depositLocked)
	h.requireLocks(t, "taker of the legacy listing", taker, "0", "0", "0")
	h.requireLocks(t, "buy listing owner", m.appUserID, "0", "0", "0")

	// 他人的資料不出現：另一位使用者也有提幣與 sell 掛單時，本人的明細不變。
	other := h.fundedAppUser(t, "500")
	h.legacySellListing(t, other, taker, "40", "300")
	if _, err := withdrawals.RequestWithdraw(ctx, other, bizTronAddress, "30", "", "0"); err != nil {
		t.Fatal(err)
	}
	h.requireLocks(t, "after other user's activity", user, "170", "110", depositLocked)
	h.requireLocks(t, "other user", other, "30", "40", "0")

	// 取消 sell 訂單：數量回到掛單剩餘量，出售鎖定不變；取消 buy 訂單：解除 10。
	if err := h.orderSvc.Cancel(ctx, taker, app_interface.CancelOrderRequest{ID: sellOrder, Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	h.requireLocks(t, "after sell order cancel", user, "170", "110", depositLocked)
	if err := h.orderSvc.Cancel(ctx, user, app_interface.CancelOrderRequest{ID: buyOrder, Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	h.requireLocks(t, "after buy order cancel", user, "170", "100", depositLocked)

	// 下架 sell 掛單：剩餘量解除鎖定。
	if err := h.listings.Cancel(ctx, user, sellListing, noListingGuard); err != nil {
		t.Fatalf("delist: %v", err)
	}
	h.requireLocks(t, "after delist", user, "170", "0", depositLocked)
	if code, raw := h.appGet(t, user, "/app/wallets"); code != http.StatusOK {
		t.Fatalf("GET /app/wallets: %d %s", code, raw)
	}
}

// TestAppWalletLocksOtherCurrency 非 USDT 錢包的三欄為 "0"；商戶錢包回應不含鎖定明細。
func TestAppWalletLocksOtherCurrency(t *testing.T) {
	h := newAppFieldsHarness(t)
	user := h.fundedAppUser(t, "10")
	if _, _, err := h.wallets.Deposit(context.Background(), user, "TWD", "500"); err != nil {
		t.Fatal(err)
	}
	var wallets app_interface.AppListWalletsResponse
	h.mustAppGet(t, user, "/app/wallets", &wallets)
	if len(wallets.List) != 2 {
		t.Fatalf("wallets = %+v", wallets.List)
	}
	for _, w := range wallets.List {
		if w.Currency != "TWD" {
			continue
		}
		if w.WithdrawLocked != "0" || w.OrderLocked != "0" || w.DepositLocked != "0" {
			t.Fatalf("TWD locks = %+v, want all \"0\"", w)
		}
	}

	m := h.newActiveMerchant(t, "10")
	_, resp := h.do(t, http.MethodGet, "/merchant/wallets", m.token, nil)
	for _, key := range []string{"withdrawLocked", "orderLocked", "depositLocked"} {
		if containsKey(resp.Data, key) {
			t.Fatalf("merchant wallets has App-only field %s: %s", key, resp.Data)
		}
	}
}

// TestAppWalletLocksAfterNetworkFeeWithdrawal 同一錢包另有 sell 掛單鎖定時，手續費 1、網路費 0.5 的提幣經出金程序完成後，
// 鎖定明細三欄合計仍等於 frozen_balance：提幣鎖定歸 0，出售鎖定不受三筆扣除影響。
func TestAppWalletLocksAfterNetworkFeeWithdrawal(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()
	withdrawals := cryptowithdraw_service.New(h.conn, walletrepo.New(h.conn, nil), cryptowithdrawrepo.New(h.conn), systemsettingrepo.New(h.conn), nil)
	h.exec(t, `UPDATE system_settings SET withdraw_fee = 1, withdraw_network_fee = 0.5, withdraw_auto_approve_threshold = 100 WHERE id = 1`)

	user := h.fundedAppUser(t, "200")
	taker := h.fundedAppUser(t, "50")
	h.legacySellListing(t, user, taker, "100", "300")
	item, err := withdrawals.RequestWithdraw(ctx, user, e2eRecipient, "20", "1", "0.5")
	if err != nil {
		t.Fatalf("withdrawal: %v", err)
	}
	h.requireLocks(t, "before send", user, "20", "100", "0")

	node := trontest.NewNode()
	t.Cleanup(node.Close)
	node.SetTRC20Account(e2eHotAddr, trontest.JSON(trontest.TRC20AccountJSON(e2eUSDTAddr, "1000000000")))
	node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		spec := trontest.LegitSpec(req, time.Now())
		return trontest.TriggerReply(spec, spec)
	})
	cfg := &config.Config{Tron: config.TronConf{
		Network:                 "nile",
		TronGridURL:             node.URL,
		HotWalletAddress:        e2eHotAddr,
		HotWalletPrivateKey:     "0101010101010101010101010101010101010101010101010101010101010101",
		USDTContractAddress:     e2eUSDTAddr,
		WithdrawIntervalSeconds: 1,
	}}
	runner := cryptowithdraw_service.NewTronWithdrawRunner(h.conn, nil, cryptowithdrawrepo.New(h.conn), walletrepo.New(h.conn, nil), cfg, nil)
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); runner.Run(runCtx) }()
	defer func() { cancel(); <-done }()

	var txHash string
	waitFor(t, "withdrawal broadcast", func() bool {
		var row struct {
			TxHash *string `db:"tx_hash"`
		}
		if err := h.conn.QueryRowCtx(ctx, &row, `SELECT tx_hash FROM crypto_withdrawals WHERE id = $1`, item.ID); err != nil {
			t.Fatal(err)
		}
		if row.TxHash == nil {
			return false
		}
		txHash = *row.TxHash
		return true
	})
	node.SetTxInfo(txHash, trontest.JSON(trontest.SuccessInfoJSON(txHash)))
	waitFor(t, "withdrawal confirmed", func() bool {
		return h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE id = $1 AND status = 'confirmed'`, item.ID) == 1
	})
	cancel()
	<-done

	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND l.type IN ('crypto_withdraw', 'fee_deduct', 'network_fee_deduct')`, user); n != 3 {
		t.Fatalf("deduction ledgers = %d, want 3", n)
	}
	h.requireLocks(t, "after confirmed withdrawal", user, "0", "100", "0")
}
