// 後台總覽指標（GET /backend/dashboard）與營運帳務流水（GET /backend/ledgers）的整合測試：
// 暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
)

var dashboardKeys = []string{"username", "role", "pendingKycCount", "overdueReleaseCount", "todayTradeAmount", "todayTradeCount",
	"activeOrderCount", "pendingAnomalyCount", "pendingWithdrawalCount", "pendingFiatWithdrawalCount"}

var ledgerItemKeys = []string{"id", "userId", "ownerName", "currency", "type", "amount", "balanceAfter", "balanceKind", "ref", "refKind", "createdAt"}

type dashboardBody struct {
	PendingKycCount            int64  `json:"pendingKycCount"`
	OverdueReleaseCount        int64  `json:"overdueReleaseCount"`
	TodayTradeAmount           string `json:"todayTradeAmount"`
	TodayTradeCount            int64  `json:"todayTradeCount"`
	ActiveOrderCount           int64  `json:"activeOrderCount"`
	PendingAnomalyCount        int64  `json:"pendingAnomalyCount"`
	PendingWithdrawalCount     int64  `json:"pendingWithdrawalCount"`
	PendingFiatWithdrawalCount int64  `json:"pendingFiatWithdrawalCount"`
}

func (h *cwHarness) dashboard(t *testing.T, token string) dashboardBody {
	t.Helper()
	res := h.expect(t, "dashboard", http.StatusOK, http.MethodGet, "/backend/dashboard", token, "")
	var body dashboardBody
	if err := json.Unmarshal(res.data, &body); err != nil {
		t.Fatalf("dashboard: %v (%s)", err, res.raw)
	}
	return body
}

// insertOrder 以台北今日起點為基準插入一筆訂單；completedOffsetSec 為 nil 時不寫 completed_at。
func (h *cwHarness) insertOrder(t *testing.T, listingID, sellerID, buyerID, paymentMethodID int64, status, fiat string, completedOffsetSec *int, overdue bool) {
	t.Helper()
	h.exec(t, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price, fiat_amount, total_amount,
			payment_method_id, status, payment_deadline, release_deadline, completed_at)
		VALUES ($1, $2, 'sell', $3, $4, 10, 30, $5::numeric, $5::numeric, $6, $7::varchar, NOW() + interval '1 hour',
			CASE WHEN $8::boolean THEN NOW() - interval '1 hour' WHEN $7::varchar = 'paid' THEN NOW() + interval '1 hour' END,
			CASE WHEN $9::int IS NULL THEN NULL ELSE (date_trunc('day', NOW() AT TIME ZONE 'Asia/Taipei') AT TIME ZONE 'Asia/Taipei') + make_interval(secs => $9::int) END)`,
		fmt.Sprintf("P2P20261209%012d", cwSeq.Add(1)), listingID, sellerID, buyerID, fiat, paymentMethodID, status, overdue, completedOffsetSec)
}

func intPtr(v int) *int { return &v }

// dbDashboard 以獨立的 SQL（資料庫端換算台北時區）直接查出各指標，作為 API 回應的對照基準。
func (h *cwHarness) dbDashboard(t *testing.T) (amount string, count, active, anomalies, withdrawals, fiatWithdrawals, overdue, kyc int64) {
	t.Helper()
	ctx := context.Background()
	const todayStart = `(date_trunc('day', NOW() AT TIME ZONE 'Asia/Taipei') AT TIME ZONE 'Asia/Taipei')`
	if err := h.conn.QueryRowCtx(ctx, &amount,
		`SELECT COALESCE(SUM(fiat_amount), 0)::text FROM orders WHERE status = 'completed' AND completed_at >= `+todayStart+` AND completed_at < `+todayStart+` + interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	count = h.count(t, `SELECT COUNT(*) FROM orders WHERE status = 'completed' AND completed_at >= `+todayStart+` AND completed_at < `+todayStart+` + interval '1 day'`)
	active = h.count(t, `SELECT COUNT(*) FROM orders WHERE status IN ('matched', 'paid', 'releasing')`)
	anomalies = h.count(t, `SELECT COUNT(*) FROM payment_anomalies WHERE status = 'pending'`)
	withdrawals = h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE status = 'pending_review'`)
	fiatWithdrawals = h.count(t, `SELECT COUNT(*) FROM fiat_withdrawals WHERE status = 'pending'`)
	overdue = h.count(t, `SELECT COUNT(*) FROM orders WHERE status = 'paid' AND release_deadline < NOW()`)
	kyc = h.count(t, `SELECT COUNT(*) FROM user_kyc k WHERE k.status = 'pending' AND NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = k.user_id)`)
	return
}

func requireSameDecimal(t *testing.T, label, got, want string) {
	t.Helper()
	g, err1 := decimal.NewFromString(got)
	w, err2 := decimal.NewFromString(want)
	if err1 != nil || err2 != nil || !g.Equal(w) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
}

func (h *cwHarness) requireDashboardMatchesDB(t *testing.T, label string, got dashboardBody) {
	t.Helper()
	amount, count, active, anomalies, withdrawals, fiatWithdrawals, overdue, kyc := h.dbDashboard(t)
	requireSameDecimal(t, label+" todayTradeAmount", got.TodayTradeAmount, amount)
	for name, pair := range map[string][2]int64{
		"todayTradeCount": {got.TodayTradeCount, count}, "activeOrderCount": {got.ActiveOrderCount, active},
		"pendingAnomalyCount": {got.PendingAnomalyCount, anomalies}, "pendingWithdrawalCount": {got.PendingWithdrawalCount, withdrawals},
		"pendingFiatWithdrawalCount": {got.PendingFiatWithdrawalCount, fiatWithdrawals},
		"overdueReleaseCount":        {got.OverdueReleaseCount, overdue}, "pendingKycCount": {got.PendingKycCount, kyc},
	} {
		if pair[0] != pair[1] {
			t.Fatalf("%s %s = %d, want %d (database)", label, name, pair[0], pair[1])
		}
	}
}

// TestBackendDashboardMetrics 總覽指標：權限、欄位白名單，以及插入資料前後每個指標都與資料庫直查結果一致。
// 成交口徑為 completed 且 completed_at 落在台北時間今日 [00:00, 次日 00:00)，邊界以起點含、終點不含驗證。
func TestBackendDashboardMetrics(t *testing.T) {
	h := newCWHarness(t)

	t.Run("權限與欄位白名單", func(t *testing.T) {
		h.expect(t, "no token", http.StatusUnauthorized, http.MethodGet, "/backend/dashboard", "", "")
		for _, role := range []string{"super", "cs", "finance"} {
			res := h.expect(t, role, http.StatusOK, http.MethodGet, "/backend/dashboard", h.tokens[role], "")
			requireKeys(t, "dashboard "+role, res.data, dashboardKeys...)
		}
	})

	before := h.dashboard(t, h.tokens["super"])
	h.requireDashboardMatchesDB(t, "before", before)

	seller := h.newPlainUser(t)
	buyer := h.newPlainUser(t)
	var paymentMethodID, listingID int64
	if err := h.conn.QueryRowCtx(context.Background(), &paymentMethodID,
		`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, 'b', 'a', '000') RETURNING id`, seller); err != nil {
		t.Fatal(err)
	}
	if err := h.conn.QueryRowCtx(context.Background(), &listingID,
		`INSERT INTO listings (user_id, type, total_amount, remaining_amount, price, min_order_fiat, max_order_fiat, payment_method_id)
		 VALUES ($1, 'sell', 1000, 1000, 30, 1, 100000, $2) RETURNING id`, seller, paymentMethodID); err != nil {
		t.Fatal(err)
	}

	const dayOffset = 24 * 3600
	// 計入今日：起點當下（含）、今日中午、今日最後一秒。
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "completed", "1000.5", intPtr(0), false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "completed", "2000", intPtr(12*3600), false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "completed", "300.25", intPtr(dayOffset-1), false)
	// 不計入：昨日最後一秒、次日起點（終點不含）。
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "completed", "7777", intPtr(-1), false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "completed", "8888", intPtr(dayOffset), false)
	// 進行中：matched、paid、paid 放行逾時、releasing；cancelled 與 timeout 不計。
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "matched", "100", nil, false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "paid", "100", nil, false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "paid", "100", nil, true)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "releasing", "100", nil, false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "cancelled", "100", nil, false)
	h.insertOrder(t, listingID, seller, buyer, paymentMethodID, "timeout", "100", nil, false)

	h.exec(t, `INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount) VALUES (NULL, 'DASH_A1', 'EC1', 'late_payment', 100)`)
	h.exec(t, `INSERT INTO payment_anomalies (order_id, merchant_trade_no, gateway_trade_no, type, amount) VALUES (NULL, 'DASH_A2', 'EC2', 'amount_mismatch', 100)`)

	for i := 0; i < 2; i++ {
		h.exec(t, `INSERT INTO crypto_withdrawals (user_id, amount, to_address, status) VALUES ($1, 50, 'TADDR', 'pending_review')`, buyer)
	}
	h.exec(t, `INSERT INTO crypto_withdrawals (user_id, amount, to_address, status) VALUES ($1, 50, 'TADDR', 'failed')`, buyer)

	for _, status := range []string{"pending", "approved", "rejected"} {
		h.exec(t, `INSERT INTO fiat_withdrawals (user_id, currency, amount, bank_code, bank_account, account_name, status)
			VALUES ($1, 'TWD', 100, '004', '123456', 'a', $2)`, buyer, status)
	}

	h.exec(t, `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc, front_photo_enc, front_photo_mime, back_photo_enc, back_photo_mime)
		VALUES ($1, 'pending', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png')`, buyer)

	after := h.dashboard(t, h.tokens["finance"])
	h.requireDashboardMatchesDB(t, "after", after)

	t.Run("增量符合插入的資料", func(t *testing.T) {
		wantAmount := decimal.RequireFromString(before.TodayTradeAmount).Add(decimal.RequireFromString("3300.75"))
		requireSameDecimal(t, "todayTradeAmount", after.TodayTradeAmount, wantAmount.String())
		for name, pair := range map[string][2]int64{
			"todayTradeCount":            {after.TodayTradeCount - before.TodayTradeCount, 3},
			"activeOrderCount":           {after.ActiveOrderCount - before.ActiveOrderCount, 4},
			"overdueReleaseCount":        {after.OverdueReleaseCount - before.OverdueReleaseCount, 1},
			"pendingAnomalyCount":        {after.PendingAnomalyCount - before.PendingAnomalyCount, 2},
			"pendingWithdrawalCount":     {after.PendingWithdrawalCount - before.PendingWithdrawalCount, 2},
			"pendingKycCount":            {after.PendingKycCount - before.PendingKycCount, 1},
			"pendingFiatWithdrawalCount": {after.PendingFiatWithdrawalCount - before.PendingFiatWithdrawalCount, 1},
		} {
			if pair[0] != pair[1] {
				t.Fatalf("%s delta = %d, want %d", name, pair[0], pair[1])
			}
		}
	})

	t.Run("處理後指標隨之下降", func(t *testing.T) {
		h.exec(t, `UPDATE crypto_withdrawals SET status = 'failed' WHERE status = 'pending_review' AND user_id = $1`, buyer)
		h.exec(t, `UPDATE orders SET status = 'cancelled' WHERE status = 'matched'`)
		h.requireDashboardMatchesDB(t, "after processing", h.dashboard(t, h.tokens["cs"]))
	})

	t.Run("付款異常標記已處理後待處理異常少一筆", func(t *testing.T) {
		var anomalyID int64
		if err := h.conn.QueryRowCtx(context.Background(), &anomalyID,
			`SELECT id FROM payment_anomalies WHERE merchant_trade_no = 'DASH_A1'`); err != nil {
			t.Fatal(err)
		}
		pendingBefore := h.dashboard(t, h.tokens["super"]).PendingAnomalyCount
		h.expect(t, "resolve anomaly", http.StatusOK, http.MethodPost,
			fmt.Sprintf("/backend/payment-anomalies/%d/resolve", anomalyID), h.tokens["super"], `{"note":"已與綠界確認"}`)
		got := h.dashboard(t, h.tokens["super"])
		if got.PendingAnomalyCount != pendingBefore-1 {
			t.Fatalf("pendingAnomalyCount = %d, want %d", got.PendingAnomalyCount, pendingBefore-1)
		}
		h.requireDashboardMatchesDB(t, "after resolving anomaly", got)
	})
}

type ledgerItem struct {
	ID           int64   `json:"id"`
	UserID       int64   `json:"userId"`
	OwnerName    string  `json:"ownerName"`
	Currency     string  `json:"currency"`
	Type         string  `json:"type"`
	Amount       string  `json:"amount"`
	BalanceAfter string  `json:"balanceAfter"`
	BalanceKind  string  `json:"balanceKind"`
	Ref          *string `json:"ref"`
	RefKind      string  `json:"refKind"`
	CreatedAt    string  `json:"createdAt"`
}

type ledgerListBody struct {
	List   []ledgerItem     `json:"list"`
	Total  int64            `json:"total"`
	Counts map[string]int64 `json:"counts"`
}

func (h *cwHarness) ledgers(t *testing.T, query url.Values) ledgerListBody {
	t.Helper()
	path := "/backend/ledgers"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	res := h.expect(t, path, http.StatusOK, http.MethodGet, path, h.tokens["finance"], "")
	var body ledgerListBody
	if err := json.Unmarshal(res.data, &body); err != nil {
		t.Fatalf("%s: %v (%s)", path, err, res.raw)
	}
	return body
}

func (it ledgerItem) refValue() string {
	if it.Ref == nil {
		return ""
	}
	return *it.Ref
}

// TestBackendLedgers 營運帳務流水：權限、欄位白名單、分頁、類型篩選、單號前綴搜尋、追溯（ref 與 refKind），
// 並以真實的錢包 repository 寫入信用卡充值、掛單鎖定、訂單與提幣流水，確認 balanceKind 與各流水的數值。
func TestBackendLedgers(t *testing.T) {
	h := newCWHarness(t)
	ctx := context.Background()
	wallets := walletrepo.New(h.conn, nil)
	tx := func(fn func(session sqlx.Session) error) {
		t.Helper()
		if err := h.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error { return fn(session) }); err != nil {
			t.Fatal(err)
		}
	}

	user := h.newPlainUser(t)
	other := h.newPlainUser(t)
	// 商家：開通後的商戶名稱應取代使用者帳號顯示。
	var merchantUser int64
	if err := h.conn.QueryRowCtx(ctx, &merchantUser, `INSERT INTO app_users (username, password_hash) VALUES ('merchant_led_1', '!merchant') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	h.exec(t, `INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash, created_by)
		VALUES ($1, '帳務商行', '測試有限公司', '00000000', '王', '0912345678', 'led@example.com', 'x', $2)`, merchantUser, h.admins["super"])

	const (
		tradeNoPaid   = "P000000000000001" // 信用卡充值：建立、入帳、移除鎖定
		tradeNoFailed = "P000000000000002" // 信用卡充值：建立、移除鎖定（未完成）
		orderNo       = "P2P20261209000000000001"
		withdrawalNo  = "CW20261209000000000001"
		cryptoNo      = "CD20261209000000000001"
	)
	usdt := func(s string) decimal.Decimal { return decimal.RequireFromString(s) }
	if _, err := h.conn.ExecCtx(ctx, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', 0, 0)`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := h.conn.ExecCtx(ctx, `INSERT INTO wallets (user_id, currency, available_balance, frozen_balance) VALUES ($1, 'USDT', 500, 0)`, merchantUser); err != nil {
		t.Fatal(err)
	}

	tx(func(s sqlx.Session) error {
		return wallets.LockIncreaseInTx(ctx, s, user, "USDT", usdt("100"), "fiat_dep_lock", tradeNoPaid)
	})
	tx(func(s sqlx.Session) error {
		return wallets.DepositWithLedgerTypeInTx(ctx, s, user, "USDT", "98.5", "fiat_dep_credit", tradeNoPaid)
	})
	tx(func(s sqlx.Session) error {
		return wallets.LockReleaseInTx(ctx, s, user, "USDT", usdt("100"), "fiat_dep_release", tradeNoPaid)
	})
	tx(func(s sqlx.Session) error {
		return wallets.LockIncreaseInTx(ctx, s, user, "USDT", usdt("50"), "fiat_dep_lock", tradeNoFailed)
	})
	tx(func(s sqlx.Session) error {
		return wallets.LockReleaseInTx(ctx, s, user, "USDT", usdt("50"), "fiat_dep_release", tradeNoFailed)
	})
	tx(func(s sqlx.Session) error {
		return wallets.DepositWithLedgerTypeInTx(ctx, s, user, "USDT", "5", "crypto_deposit", cryptoNo)
	})
	tx(func(s sqlx.Session) error { return wallets.FreezeInTx(ctx, s, merchantUser, "USDT", "200", "L7") })
	tx(func(s sqlx.Session) error { return wallets.FreezeInTx(ctx, s, merchantUser, "USDT", "30", orderNo) })
	tx(func(s sqlx.Session) error {
		return wallets.TransferInTx(ctx, s, merchantUser, other, "USDT", usdt("30"), orderNo)
	})
	tx(func(s sqlx.Session) error {
		return wallets.FreezeInTx(ctx, s, merchantUser, "USDT", "40", withdrawalNo)
	})
	tx(func(s sqlx.Session) error {
		return wallets.DeductFrozenForWithdrawalInTx(ctx, s, merchantUser, "USDT", usdt("38.5"), usdt("1"), usdt("0.5"), withdrawalNo, "txhash1")
	})
	h.exec(t, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		SELECT id, 'transfer_in', 1, 1, 'ZZ-UNKNOWN-REF' FROM wallets WHERE user_id = $1 AND currency = 'USDT'`, other)

	t.Run("權限", func(t *testing.T) {
		h.expect(t, "no token", http.StatusUnauthorized, http.MethodGet, "/backend/ledgers", "", "")
		h.expect(t, "cs", http.StatusForbidden, http.MethodGet, "/backend/ledgers", h.tokens["cs"], "")
		h.expect(t, "super", http.StatusOK, http.MethodGet, "/backend/ledgers", h.tokens["super"], "")
		h.expect(t, "finance", http.StatusOK, http.MethodGet, "/backend/ledgers", h.tokens["finance"], "")
	})

	t.Run("總筆數與資料庫一致、排序與欄位白名單", func(t *testing.T) {
		body := h.ledgers(t, nil)
		if want := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers`); body.Total != want {
			t.Fatalf("total = %d, want %d", body.Total, want)
		}
		if want := min(body.Total, 20); int64(len(body.List)) != want {
			t.Fatalf("default page size = %d, want %d", len(body.List), want)
		}
		for i := 1; i < len(body.List); i++ {
			prev, cur := body.List[i-1], body.List[i]
			if prev.CreatedAt < cur.CreatedAt || (prev.CreatedAt == cur.CreatedAt && prev.ID <= cur.ID) {
				t.Fatalf("not ordered by created_at DESC, id DESC: %+v then %+v", prev, cur)
			}
		}
		res := h.expect(t, "keys", http.StatusOK, http.MethodGet, "/backend/ledgers?limit=1", h.tokens["super"], "")
		var one struct {
			List []json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(res.data, &one); err != nil || len(one.List) != 1 {
			t.Fatalf("limit=1: %v %s", err, res.raw)
		}
		requireKeys(t, "ledger item", one.List[0], ledgerItemKeys...)
	})

	t.Run("分頁", func(t *testing.T) {
		all := h.ledgers(t, url.Values{"limit": {"100"}})
		page := h.ledgers(t, url.Values{"limit": {"5"}, "offset": {"5"}})
		if page.Total != all.Total || len(page.List) != 5 {
			t.Fatalf("page total=%d len=%d, all total=%d", page.Total, len(page.List), all.Total)
		}
		for i, item := range page.List {
			if item.ID != all.List[5+i].ID {
				t.Fatalf("page item %d = %d, want %d", i, item.ID, all.List[5+i].ID)
			}
		}
		if beyond := h.ledgers(t, url.Values{"offset": {"100000"}}); beyond.Total != all.Total || len(beyond.List) != 0 {
			t.Fatalf("beyond last page: total=%d len=%d", beyond.Total, len(beyond.List))
		}
	})

	t.Run("信用卡充值三種流水可追溯到充值訂單", func(t *testing.T) {
		for _, tradeNo := range []string{tradeNoPaid, tradeNoFailed} {
			body := h.ledgers(t, url.Values{"ref": {tradeNo}})
			want := 3
			if tradeNo == tradeNoFailed {
				want = 2
			}
			if int(body.Total) != want || len(body.List) != want {
				t.Fatalf("ref=%s total=%d len=%d, want %d", tradeNo, body.Total, len(body.List), want)
			}
			for _, item := range body.List {
				if item.refValue() != tradeNo || item.RefKind != "fiat_deposit" || item.OwnerName == "" || item.UserID != user {
					t.Fatalf("ref=%s item not traceable: %+v", tradeNo, item)
				}
			}
		}
		// 與充值訂單的 merchantTradeNo 是同一個值：建立一筆充值訂單後以其交易號可搜到對應流水。
		h.exec(t, `INSERT INTO fiat_deposits (user_id, currency, amount, merchant_trade_no, status) VALUES ($1, 'TWD', 1000, $2, 'failed')`, user, tradeNoFailed)
		var joined int64
		if err := h.conn.QueryRowCtx(ctx, &joined, `SELECT COUNT(*) FROM wallet_ledgers l JOIN fiat_deposits d ON d.merchant_trade_no = l.ref_order_no WHERE d.merchant_trade_no = $1`, tradeNoFailed); err != nil || joined != 2 {
			t.Fatalf("ledger join fiat_deposits = %d, %v", joined, err)
		}
	})

	t.Run("類型篩選與流水數值", func(t *testing.T) {
		lock := h.ledgers(t, url.Values{"type": {"fiat_dep_lock"}})
		if lock.Total != 2 || len(lock.List) != 2 {
			t.Fatalf("fiat_dep_lock total=%d len=%d", lock.Total, len(lock.List))
		}
		for _, item := range lock.List {
			if item.Type != "fiat_dep_lock" || item.BalanceKind != "locked" || item.RefKind != "fiat_deposit" {
				t.Fatalf("unexpected lock item: %+v", item)
			}
		}
		requireSameDecimal(t, "lock amount", lock.List[1].Amount, "100")
		requireSameDecimal(t, "lock balanceAfter", lock.List[1].BalanceAfter, "100")

		credit := h.ledgers(t, url.Values{"type": {"fiat_dep_credit"}})
		if credit.Total != 1 || credit.List[0].BalanceKind != "available" {
			t.Fatalf("credit = %+v", credit)
		}
		requireSameDecimal(t, "credit amount", credit.List[0].Amount, "98.5")
		requireSameDecimal(t, "credit balanceAfter", credit.List[0].BalanceAfter, "98.5")

		release := h.ledgers(t, url.Values{"type": {"fiat_dep_release"}})
		if release.Total != 2 || release.List[1].BalanceKind != "locked" {
			t.Fatalf("release = %+v", release)
		}
		requireSameDecimal(t, "release amount", release.List[1].Amount, "-100")
		requireSameDecimal(t, "release balanceAfter", release.List[1].BalanceAfter, "0")

		networkFee := h.ledgers(t, url.Values{"type": {"network_fee_deduct"}})
		if networkFee.Total != 1 || networkFee.List[0].BalanceKind != "locked" || networkFee.List[0].RefKind != "withdrawal" {
			t.Fatalf("network fee = %+v", networkFee)
		}
		requireSameDecimal(t, "network fee amount", networkFee.List[0].Amount, "-0.5")
		requireSameDecimal(t, "network fee balanceAfter", networkFee.List[0].BalanceAfter, "200") // 另有掛單 L7 鎖定 200

		for _, ledgerType := range []string{"deposit", "freeze", "unfreeze", "transfer_in", "transfer_out", "crypto_withdraw", "fee_deduct", "network_fee_deduct", "crypto_deposit"} {
			body := h.ledgers(t, url.Values{"type": {ledgerType}, "limit": {"100"}})
			if want := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE type = $1`, ledgerType); body.Total != want || int64(len(body.List)) != want {
				t.Fatalf("type=%s total=%d len=%d, want %d", ledgerType, body.Total, len(body.List), want)
			}
			for _, item := range body.List {
				if item.Type != ledgerType {
					t.Fatalf("type=%s returned %s", ledgerType, item.Type)
				}
			}
		}
		h.expect(t, "invalid type", http.StatusBadRequest, http.MethodGet, "/backend/ledgers?type=bogus", h.tokens["super"], "")
	})

	t.Run("refKind 與商家名稱", func(t *testing.T) {
		wantKinds := map[string]string{"L7": "listing", orderNo: "order", withdrawalNo: "withdrawal", cryptoNo: "crypto_deposit", "ZZ-UNKNOWN-REF": "unknown"}
		for ref, kind := range wantKinds {
			body := h.ledgers(t, url.Values{"ref": {ref}})
			if len(body.List) == 0 {
				t.Fatalf("ref=%s found nothing", ref)
			}
			for _, item := range body.List {
				if item.RefKind != kind {
					t.Fatalf("ref=%s refKind = %s, want %s (%+v)", ref, item.RefKind, kind, item)
				}
			}
		}
		// 提幣訂單：鎖定、出金（crypto_withdraw）、手續費（fee_deduct）與網路費（network_fee_deduct）皆指向同一個提幣單。
		if body := h.ledgers(t, url.Values{"ref": {withdrawalNo}}); body.Total != 4 {
			t.Fatalf("withdrawal ledgers = %d, want 4 (freeze, crypto_withdraw, fee_deduct, network_fee_deduct)", body.Total)
		}
		// 訂單：鎖定、轉出（賣方）、轉入（買方）。
		if body := h.ledgers(t, url.Values{"ref": {orderNo}}); body.Total != 3 {
			t.Fatalf("order ledgers = %d, want 3 (freeze, transfer_out, transfer_in)", body.Total)
		}
		for _, item := range h.ledgers(t, url.Values{"type": {"freeze"}}).List {
			if item.UserID == merchantUser && item.OwnerName != "帳務商行" {
				t.Fatalf("merchant ledger ownerName = %q, want merchant name", item.OwnerName)
			}
		}
		for _, item := range h.ledgers(t, url.Values{"type": {"deposit"}, "limit": {"100"}}).List {
			if item.Ref != nil || item.RefKind != "none" {
				t.Fatalf("seed deposit without ref: %+v", item)
			}
		}
	})

	t.Run("單號搜尋為前綴比對並跳脫萬用字元", func(t *testing.T) {
		if body := h.ledgers(t, url.Values{"ref": {"P0000000000000"}}); body.Total != 5 {
			t.Fatalf("prefix P0000000000000 total = %d, want 5", body.Total)
		}
		if body := h.ledgers(t, url.Values{"ref": {"P2P202612"}}); body.Total != 3 {
			t.Fatalf("prefix P2P202612 total = %d, want 3", body.Total)
		}
		if body := h.ledgers(t, url.Values{"ref": {"%"}}); body.Total != 0 {
			t.Fatalf("ref=%% matched %d rows, want 0 (wildcard must be escaped)", body.Total)
		}
		if body := h.ledgers(t, url.Values{"ref": {"P_P"}}); body.Total != 0 {
			t.Fatalf("ref=P_P matched %d rows, want 0 (wildcard must be escaped)", body.Total)
		}
		if body := h.ledgers(t, url.Values{"ref": {"p2p"}}); body.Total != 0 {
			t.Fatalf("ref=p2p matched %d rows, want 0 (case sensitive)", body.Total)
		}
		if body := h.ledgers(t, url.Values{"ref": {tradeNoPaid}, "type": {"fiat_dep_credit"}}); body.Total != 1 {
			t.Fatalf("ref + type total = %d, want 1", body.Total)
		}
		long := "P000000000000000000000000000000X"
		h.expect(t, "ref too long", http.StatusBadRequest, http.MethodGet, "/backend/ledgers?ref="+long, h.tokens["super"], "")
	})

	t.Run("各類型筆數 counts", func(t *testing.T) {
		all := h.ledgers(t, nil)
		var sum int64
		for ledgerType, got := range all.Counts {
			if want := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE type = $1`, ledgerType); got != want {
				t.Fatalf("counts[%s] = %d, want %d (database)", ledgerType, got, want)
			}
			sum += got
		}
		if len(all.Counts) != 15 || sum != all.Total {
			t.Fatalf("counts has %d types and sums to %d, want 15 types summing to total %d", len(all.Counts), sum, all.Total)
		}
		// 沒有資料的類型也要回 0，畫面才能顯示每個選項的筆數。
		if n, ok := all.Counts["fiat_withdraw"]; !ok || n != 0 {
			t.Fatalf("counts[fiat_withdraw] = %d (present %v), want 0 present", n, ok)
		}
		// 類型篩選不影響 counts；單號搜尋會縮小 counts。
		filtered := h.ledgers(t, url.Values{"type": {"fiat_dep_lock"}})
		for ledgerType, want := range all.Counts {
			if filtered.Counts[ledgerType] != want {
				t.Fatalf("type filter changed counts[%s]: %d, want %d", ledgerType, filtered.Counts[ledgerType], want)
			}
		}
		byRef := h.ledgers(t, url.Values{"ref": {tradeNoPaid}})
		if byRef.Counts["fiat_dep_lock"] != 1 || byRef.Counts["fiat_dep_credit"] != 1 || byRef.Counts["fiat_dep_release"] != 1 || byRef.Counts["freeze"] != 0 {
			t.Fatalf("ref counts = %+v, want one each of the three fiat_dep types", byRef.Counts)
		}
	})

	t.Run("limit 上限 100、下限回預設", func(t *testing.T) {
		wallet := h.count(t, `SELECT id FROM wallets WHERE user_id = $1 AND currency = 'USDT'`, user)
		h.exec(t, `INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
			SELECT $1, 'transfer_in', 1, 1, 'BULK' || g FROM generate_series(1, 110) g`, wallet)
		if body := h.ledgers(t, url.Values{"limit": {"1000"}}); len(body.List) != 100 {
			t.Fatalf("limit=1000 len = %d, want 100", len(body.List))
		}
		if body := h.ledgers(t, url.Values{"limit": {"0"}}); len(body.List) != 20 {
			t.Fatalf("limit=0 len = %d, want 20", len(body.List))
		}
		if body := h.ledgers(t, url.Values{"limit": {"-5"}, "offset": {"-1"}}); len(body.List) != 20 {
			t.Fatalf("negative limit/offset len = %d, want 20", len(body.List))
		}
	})
}
