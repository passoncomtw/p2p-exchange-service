package server

// 放行逾時與營運訂單管理（issue #43）的整合測試：後台路由經正式的 backendRoutes 與授權中介層，
// 資料庫與 Redis 為 payHarness 的暫存環境（TEST_DATABASE_DSN、TEST_REDIS_ADDR 未設定時略過）。
//
// 每個情境建立自己的賣方、買方與掛單（單價 30），斷言只針對該情境的資料。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/ecpay/ecpaytest"
)

const forceCancelReason = "買方聯繫客服表示無法付款"

func (h *payHarness) forceCancel(t *testing.T, role string, orderID int64, reason string) kycResult {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"reason": reason})
	return h.call(t, http.MethodPost, fmt.Sprintf("/backend/orders/%d/force-cancel", orderID), h.tokens[role], string(body))
}

func (h *payHarness) remind(t *testing.T, role string, orderID int64) kycResult {
	t.Helper()
	return h.call(t, http.MethodPost, fmt.Sprintf("/backend/orders/%d/remind", orderID), h.tokens[role], "")
}

func (h *payHarness) backendList(t *testing.T, query string) backend_interface.BackendListOrdersResponse {
	t.Helper()
	res := h.want(t, "backend list "+query, http.StatusOK, http.MethodGet, "/backend/orders?"+query, h.tokens["cs"], "")
	var out backend_interface.BackendListOrdersResponse
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (h *payHarness) backendDetail(t *testing.T, orderID int64) (backend_interface.BackendOrderDetailResponse, kycResult) {
	t.Helper()
	res := h.want(t, "backend detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/orders/%d", orderID), h.tokens["cs"], "")
	var out backend_interface.BackendOrderDetailResponse
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	return out, res
}

func (h *payHarness) overdueCount(t *testing.T) int64 {
	t.Helper()
	res := h.want(t, "dashboard", http.StatusOK, http.MethodGet, "/backend/dashboard", h.tokens["finance"], "")
	var out backend_interface.DashboardResponse
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	return out.OverdueReleaseCount
}

func listed(list []backend_interface.BackendOrderItem, orderID int64) bool {
	for _, o := range list {
		if o.ID == orderID {
			return true
		}
	}
	return false
}

// terminalLogs 訂單離開 matched 的狀態紀錄筆數（取消、逾時、付款），用來確認只轉換與釋放一次。
func (h *payHarness) terminalLogs(t *testing.T, orderID int64) int64 {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'matched'`, orderID)
}

// cancelledByTakerToday 以正式的每日取消計數查詢計算吃單者今日的取消與逾時筆數。
func (h *payHarness) cancelledByTakerToday(t *testing.T, uid int64) int64 {
	t.Helper()
	var n int64
	err := h.conn.TransactCtx(context.Background(), func(ctx context.Context, session sqlx.Session) error {
		var err error
		n, err = orderrepo.New(h.conn).CountCancelledByTakerTodayInTx(ctx, session, uid)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestForceCancelMatchedOrder 超級管理員強制取消待付款訂單：額度退回掛單、取消人為 NULL（不計入買方的每日取消次數）、
// 取消原因買賣雙方可見、狀態紀錄含操作管理員；財務 403；原因不合規定 400；重複取消 409。
func TestForceCancelMatchedOrder(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)

	if res := h.forceCancel(t, "finance", orderID, forceCancelReason); res.status != http.StatusForbidden {
		t.Fatalf("finance force cancel = %d (%s)", res.status, res.raw)
	}
	for _, reason := range []string{"", "   ", strings.Repeat("字", 101)} {
		if res := h.forceCancel(t, "super", orderID, reason); res.status != http.StatusBadRequest {
			t.Fatalf("reason %q = %d (%s)", reason, res.status, res.raw)
		}
	}
	if s := h.orderStatus(t, orderID); s != "matched" {
		t.Fatalf("rejected requests changed the order to %s", s)
	}
	if res := h.forceCancel(t, "super", 999999999, forceCancelReason); res.status != http.StatusNotFound {
		t.Fatalf("missing order = %d", res.status)
	}

	h.want(t, "force cancel", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/orders/%d/force-cancel", orderID),
		h.tokens["super"], fmt.Sprintf(`{"reason":"  %s  "}`, forceCancelReason))

	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'cancelled' AND cancelled_by_user_id IS NULL
		AND cancel_reason = $2 AND cancelled_at IS NOT NULL`, orderID, forceCancelReason); n != 1 {
		t.Fatal("order must be cancelled with the reason and no cancelling user")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'matched' AND to_status = 'cancelled'
		AND operator_type = 'admin' AND operator_id = $2 AND remark = $3`, orderID, h.admins["super"], forceCancelReason); n != 1 {
		t.Fatal("status log must record the admin and the reason")
	}
	if n := h.terminalLogs(t, orderID); n != 1 {
		t.Fatalf("%d terminal status logs", n)
	}
	if n := h.cancelledByTakerToday(t, p.buyer.id); n != 0 {
		t.Fatalf("force cancel counted %d against the buyer's daily cancellations", n)
	}
	for _, u := range []kycUser{p.buyer, p.seller} {
		res := h.want(t, "party detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), u.token, "")
		if !strings.Contains(string(res.data), `"status":"cancelled"`) || !strings.Contains(string(res.data), `"cancelReason":"`+forceCancelReason+`"`) {
			t.Fatalf("user %d does not see the cancellation: %s", u.id, res.raw)
		}
	}
	detail, _ := h.backendDetail(t, orderID)
	last := detail.Logs[len(detail.Logs)-1]
	if last.OperatorType != "admin" || last.AdminName == nil || *last.AdminName != "kyc35_super" || last.Remark == nil || *last.Remark != forceCancelReason {
		t.Fatalf("detail logs = %+v", detail.Logs)
	}
	h.assertReleaseInvariants(t, p)
	h.assertListingConserved(t, p)

	if res := h.forceCancel(t, "super", orderID, forceCancelReason); res.status != http.StatusConflict {
		t.Fatalf("second force cancel = %d", res.status)
	}
	h.assertReleaseInvariants(t, p)
}

// TestForceCancelRejectedOutsideMatched 舊資料的已付款、已完成、舊資料的已逾時訂單不可強制取消（409），狀態與資金不變。
func TestForceCancelRejectedOutsideMatched(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)

	paid := h.createOrder(t, p)
	h.seedLegacyPaid(t, p, paid, 300)

	completed := h.createOrder(t, p)
	h.seedLegacyPaid(t, p, completed, 300)
	h.confirm(t, p.seller.token, completed, http.StatusOK)

	// 付款逾時已移除；舊資料的 timeout 列以「買方取消釋放額度後改標 timeout」重現，額度與舊逾時相同。
	timedOut := h.createOrder(t, p)
	h.want(t, "cancel before legacy timeout", http.StatusOK, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", timedOut), p.buyer.token, `{"reason":"x"}`)
	if _, err := h.db.Exec(context.Background(), `UPDATE orders SET status = 'timeout' WHERE id = $1`, timedOut); err != nil {
		t.Fatal(err)
	}

	want := map[int64]string{paid: "paid", completed: "completed", timedOut: "timeout"}
	for orderID, status := range want {
		if s := h.orderStatus(t, orderID); s != status {
			t.Fatalf("order %d setup status %s, want %s", orderID, s, status)
		}
	}
	h.assertReleaseInvariants(t, p)
	for orderID, status := range want {
		if res := h.forceCancel(t, "super", orderID, forceCancelReason); res.status != http.StatusConflict {
			t.Fatalf("%s order force cancel = %d (%s)", status, res.status, res.raw)
		}
		if s := h.orderStatus(t, orderID); s != status {
			t.Fatalf("order %d changed to %s", orderID, s)
		}
	}
	h.assertReleaseInvariants(t, p)
}

// TestForceCancelVoidsPendingPayment 有待付款綠界付款嘗試的 matched 訂單：財務強制取消 403 且不變；客服強制取消成功，
// 付款嘗試在同一交易作廢、額度退回掛單、狀態紀錄為該客服；之後送達的付款通知只記一筆逾期付款異常，訂單維持 cancelled，資金不變。
func TestForceCancelVoidsPendingPayment(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	form := h.startPayment(t, p, orderID, "atm")

	if res := h.forceCancel(t, "finance", orderID, forceCancelReason); res.status != http.StatusForbidden {
		t.Fatalf("finance force cancel = %d (%s)", res.status, res.raw)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1 AND status = 'pending'`, orderID); n != 1 || h.orderStatus(t, orderID) != "matched" {
		t.Fatal("rejected force cancel changed the order or the payment attempt")
	}

	if res := h.forceCancel(t, "cs", orderID, forceCancelReason); res.status != http.StatusOK {
		t.Fatalf("cs force cancel = %d (%s)", res.status, res.raw)
	}
	if s := h.orderStatus(t, orderID); s != "cancelled" {
		t.Fatalf("status = %s", s)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'cancelled'
		AND operator_type = 'admin' AND operator_id = $2`, orderID, h.admins["cs"]); n != 1 {
		t.Fatal("status log must record the cs admin")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1 AND status <> 'void'`, orderID); n != 0 {
		t.Fatalf("%d payment attempts not voided", n)
	}
	h.assertReleaseInvariants(t, p)
	h.assertListingConserved(t, p)

	gatewaySeq++
	gatewayTradeNo := fmt.Sprintf("2612094%09d", gatewaySeq)
	h.gateway.SetTrade(form.MerchantTradeNo, ecpaytest.Trade{TradeNo: gatewayTradeNo, TradeAmt: 300, TradeStatus: ecpay.TradeStatusPaid})
	for i := 0; i < 2; i++ {
		if body := h.postWebhook(t, "/webhook/ecpay/order-notify", paidNotify(form.MerchantTradeNo, gatewayTradeNo, 300), true); body != "1|OK" {
			t.Fatalf("late notify = %q", body)
		}
	}
	if n := h.anomalyCount(t, form.MerchantTradeNo, "late_payment"); n != 1 {
		t.Fatalf("late anomalies = %d", n)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'cancelled' AND paid_amount IS NULL`, orderID); n != 1 {
		t.Fatal("late notify changed the cancelled order")
	}
	h.assertReleaseInvariants(t, p)
	h.assertListingConserved(t, p)
}

// TestForceCancelRaces 強制取消與商家放行、買方取消、建立付款嘗試並發：只有一方讓訂單離開 matched，
// 額度只釋放一次，掛單量與錢包守恆；與建立付款嘗試並發時強制取消一定成功，且不會留下待付款的付款嘗試。
func TestForceCancelRaces(t *testing.T) {
	h := newPayHarness(t)
	const rounds = 4

	t.Run("merchant confirm", func(t *testing.T) {
		p := h.parties(t)
		for i := 0; i < rounds; i++ {
			orderID := h.createOrder(t, p)
			var wg sync.WaitGroup
			var fc, confirm kycResult
			wg.Add(2)
			go func() { defer wg.Done(); fc = h.forceCancel(t, "super", orderID, forceCancelReason) }()
			go func() {
				defer wg.Done()
				confirm = h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/confirm", orderID), p.seller.token, "")
			}()
			wg.Wait()
			status := h.orderStatus(t, orderID)
			switch {
			case fc.status == http.StatusOK && confirm.status != http.StatusOK && status == "cancelled":
			case fc.status == http.StatusConflict && confirm.status == http.StatusOK && status == "completed":
			default:
				t.Fatalf("force cancel %d (%s), confirm %d (%s), order %s", fc.status, fc.raw, confirm.status, confirm.raw, status)
			}
			if n := h.terminalLogs(t, orderID); n != 1 {
				t.Fatalf("%d terminal status logs", n)
			}
			h.assertReleaseInvariants(t, p)
		}
	})

	t.Run("buyer cancel", func(t *testing.T) {
		p := h.parties(t)
		for i := 0; i < rounds; i++ {
			orderID := h.createOrder(t, p)
			var wg sync.WaitGroup
			var fc, buyer kycResult
			wg.Add(2)
			go func() { defer wg.Done(); fc = h.forceCancel(t, "super", orderID, forceCancelReason) }()
			go func() {
				defer wg.Done()
				buyer = h.call(t, http.MethodPut, fmt.Sprintf("/app/orders/%d/cancel", orderID), p.buyer.token, `{"reason":"x"}`)
			}()
			wg.Wait()
			if (fc.status == http.StatusOK) == (buyer.status == http.StatusOK) {
				t.Fatalf("exactly one cancel must succeed: admin %d (%s), buyer %d (%s)", fc.status, fc.raw, buyer.status, buyer.raw)
			}
			byBuyer := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'cancelled' AND cancelled_by_user_id = $2`, orderID, p.buyer.id)
			byAdmin := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'cancelled' AND cancelled_by_user_id IS NULL`, orderID)
			if (buyer.status == http.StatusOK && byBuyer != 1) || (fc.status == http.StatusOK && byAdmin != 1) {
				t.Fatalf("cancelling user does not match the winner (buyer %d, admin %d)", byBuyer, byAdmin)
			}
			if n := h.terminalLogs(t, orderID); n != 1 {
				t.Fatalf("%d terminal status logs", n)
			}
			h.assertReleaseInvariants(t, p)
		}
	})

	t.Run("create payment", func(t *testing.T) {
		p := h.parties(t)
		for i := 0; i < rounds; i++ {
			orderID := h.createOrder(t, p)
			h.markLegacyECPay(t, orderID)
			var wg sync.WaitGroup
			var fc kycResult
			var payErr error
			wg.Add(2)
			go func() { defer wg.Done(); fc = h.forceCancel(t, "super", orderID, forceCancelReason) }()
			go func() {
				defer wg.Done()
				_, payErr = h.paymentSvc.CreatePayment(context.Background(), p.buyer.id, orderID, "atm")
			}()
			wg.Wait()
			status := h.orderStatus(t, orderID)
			pending := h.count(t, `SELECT COUNT(*) FROM order_payments WHERE order_id = $1 AND status = 'pending'`, orderID)
			if fc.status != http.StatusOK || status != "cancelled" || pending != 0 {
				t.Fatalf("force cancel %d (%s), payment %v, order %s, pending %d", fc.status, fc.raw, payErr, status, pending)
			}
			h.assertReleaseInvariants(t, p)
		}
	})
}

// TestReleaseDeadlineFromSettingsAtCreate 建單時寫入放行期限 = 建單時間 + 當下的放行逾時分鐘數；
// 修改設定只影響之後建立的訂單。App 詳情回傳放行期限與是否逾時。
func TestReleaseDeadlineFromSettingsAtCreate(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)

	first := h.createOrder(t, p)
	if _, err := h.db.Exec(context.Background(), `UPDATE system_settings SET release_timeout_minutes = 30 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	second := h.createOrder(t, p)

	for orderID, minutes := range map[int64]int{first: 15, second: 30} {
		if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE id = $1 AND status = 'matched'
			AND release_deadline BETWEEN created_at + make_interval(mins => $2) - INTERVAL '1 minute'
			AND created_at + make_interval(mins => $2) + INTERVAL '1 minute'`, orderID, minutes); n != 1 {
			t.Fatalf("order %d release deadline is not created_at + %d minutes", orderID, minutes)
		}
		res := h.want(t, "app detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/app/orders/%d", orderID), p.buyer.token, "")
		var item struct {
			ReleaseDeadline *string `json:"releaseDeadline"`
			ReleaseOverdue  *bool   `json:"releaseOverdue"`
		}
		if err := json.Unmarshal(res.data, &item); err != nil || item.ReleaseDeadline == nil || item.ReleaseOverdue == nil || *item.ReleaseOverdue {
			t.Fatalf("app detail = %s", res.raw)
		}
	}
}

// TestRemindAndOverdueRelease 放行逾時的訂單出現在 overdue 分頁與總覽計數（不在 paid 分頁）；客服可催辦、5 分鐘冷卻、
// 並發只寫一筆；財務 403；逾時訂單仍可放行，放行後離開 overdue。
func TestRemindAndOverdueRelease(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	p := h.parties(t)

	orderID := h.createOrder(t, p)
	matched := h.createOrder(t, p)
	h.seedLegacyPaid(t, p, orderID, 300)

	if res := h.remind(t, "cs", orderID); res.status != http.StatusConflict {
		t.Fatalf("remind before deadline = %d", res.status)
	}
	if !listed(h.backendList(t, "tab=paid").List, orderID) || listed(h.backendList(t, "tab=overdue").List, orderID) {
		t.Fatal("order before deadline must be in the paid tab only")
	}
	if n := h.overdueCount(t); n != 0 {
		t.Fatalf("overdue count = %d", n)
	}

	if _, err := h.db.Exec(ctx, `UPDATE orders SET release_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	overdue := h.backendList(t, "tab=overdue")
	if !listed(overdue.List, orderID) || overdue.Total != 1 || listed(h.backendList(t, "tab=paid").List, orderID) {
		t.Fatalf("overdue tab = %+v", overdue)
	}
	if !overdue.List[0].ReleaseOverdue || overdue.List[0].RemindedAt != nil {
		t.Fatalf("overdue item = %+v", overdue.List[0])
	}
	if n := h.overdueCount(t); n != 1 {
		t.Fatalf("overdue count = %d", n)
	}

	for _, path := range []string{"/backend/orders", fmt.Sprintf("/backend/orders/%d", orderID)} {
		if res := h.call(t, http.MethodGet, path, h.tokens["finance"], ""); res.status != http.StatusForbidden {
			t.Fatalf("finance GET %s = %d", path, res.status)
		}
	}
	if res := h.remind(t, "finance", orderID); res.status != http.StatusForbidden {
		t.Fatalf("finance remind = %d", res.status)
	}

	const concurrent = 8
	results := make([]int, concurrent)
	var wg sync.WaitGroup
	for i := 0; i < concurrent; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = h.remind(t, "cs", orderID).status
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, s := range results {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Fatalf("concurrent remind status %d", s)
		}
	}
	if ok != 1 || h.count(t, `SELECT COUNT(*) FROM order_reminders WHERE order_id = $1 AND admin_id = $2`, orderID, h.admins["cs"]) != 1 {
		t.Fatalf("%d reminders succeeded", ok)
	}
	if res := h.remind(t, "super", orderID); res.status != http.StatusConflict {
		t.Fatalf("remind within cooldown = %d", res.status)
	}
	if _, err := h.db.Exec(ctx, `UPDATE orders SET reminded_at = NOW() - INTERVAL '6 minutes' WHERE id = $1`, orderID); err != nil {
		t.Fatal(err)
	}
	if res := h.remind(t, "super", orderID); res.status != http.StatusOK {
		t.Fatalf("remind after cooldown = %d (%s)", res.status, res.raw)
	}
	detail, _ := h.backendDetail(t, orderID)
	if len(detail.Reminders) != 2 || detail.Reminders[0].AdminName != "kyc35_cs" || detail.Reminders[1].AdminName != "kyc35_super" ||
		detail.RemindedAt == nil || !detail.ReleaseOverdue || detail.Status != "paid" {
		t.Fatalf("detail = %+v", detail)
	}
	if res := h.remind(t, "cs", matched); res.status != http.StatusConflict {
		t.Fatalf("remind matched = %d", res.status)
	}
	if res := h.remind(t, "cs", 999999999); res.status != http.StatusNotFound {
		t.Fatalf("remind missing = %d", res.status)
	}
	if s := h.orderStatus(t, orderID); s != "paid" {
		t.Fatalf("remind changed the order to %s", s)
	}

	// 放行逾時不影響放行。
	h.confirm(t, p.seller.token, orderID, http.StatusOK)
	if listed(h.backendList(t, "tab=overdue").List, orderID) || h.overdueCount(t) != 0 {
		t.Fatal("released order must leave the overdue tab")
	}
	if res := h.remind(t, "cs", orderID); res.status != http.StatusConflict {
		t.Fatalf("remind completed = %d", res.status)
	}
	h.assertReleaseInvariants(t, p)
}

// TestBackendOrderListFilters 分頁白名單、limit 與 offset 範圍、status 參數與 total。
func TestBackendOrderListFilters(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	matchedA := h.createOrder(t, p)
	matchedB := h.createOrder(t, p)
	paid := h.createOrder(t, p)
	h.seedLegacyPaid(t, p, paid, 300)

	for _, query := range []string{"tab=bogus", "tab=PAID", "limit=0", "limit=101", "offset=-1"} {
		if res := h.call(t, http.MethodGet, "/backend/orders?"+query, h.tokens["cs"], ""); res.status != http.StatusBadRequest {
			t.Fatalf("%s = %d", query, res.status)
		}
	}
	all := h.backendList(t, "limit=100")
	if all.Total != 3 || len(all.List) != 3 {
		t.Fatalf("all = %+v", all)
	}
	byStatus := h.backendList(t, "status=matched&limit=1")
	if byStatus.Total != 2 || len(byStatus.List) != 1 || byStatus.List[0].ID != matchedB {
		t.Fatalf("status=matched = %+v", byStatus)
	}
	if page := h.backendList(t, "status=matched&limit=1&offset=1"); len(page.List) != 1 || page.List[0].ID != matchedA {
		t.Fatalf("second page = %+v", page)
	}
	if tab := h.backendList(t, "tab=matched"); tab.Total != 2 {
		t.Fatalf("tab=matched = %+v", tab)
	}
	if both := h.backendList(t, "tab=matched&status=paid"); both.Total != 0 || len(both.List) != 0 {
		t.Fatalf("tab and status must both apply: %+v", both)
	}
	if paidTab := h.backendList(t, "tab=paid"); paidTab.Total != 1 || paidTab.List[0].ID != paid {
		t.Fatalf("tab=paid = %+v", paidTab)
	}
}

// TestBackendOrderDetailHidesSensitiveData 詳情含付款方式，不含虛擬帳號、銀行代碼、付款連結、收款帳號與實名資料；不存在 404。
func TestBackendOrderDetailHidesSensitiveData(t *testing.T) {
	h := newPayHarness(t)
	p := h.parties(t)
	orderID := h.createOrder(t, p)
	form := h.startPayment(t, p, orderID, "atm")
	info := map[string]string{
		"MerchantID": payTestMerchantID, "MerchantTradeNo": form.MerchantTradeNo, "RtnCode": "2", "RtnMsg": "Get VirtualAccount Succeeded",
		"TradeNo": "2612091000000077", "TradeAmt": "300", "PaymentType": "ATM_TAISHIN", "TradeDate": "2026/12/09 09:59:00",
		"BankCode": "812", "vAccount": "9103522175887271", "ExpireDate": "2026/12/10", "StoreID": "", "CustomField1": "",
	}
	if body := h.postWebhook(t, "/webhook/ecpay/order-payment-info", info, true); body != "1|OK" {
		t.Fatalf("payment info = %q", body)
	}

	detail, res := h.backendDetail(t, orderID)
	if detail.ID != orderID || detail.PaymentMethod == nil || *detail.PaymentMethod != "atm" || detail.GatewayTradeNo != nil ||
		len(detail.Logs) != 1 || detail.Logs[0].OperatorType != "system" || detail.Logs[0].AdminName != nil || len(detail.Reminders) != 0 {
		t.Fatalf("detail = %s", res.raw)
	}
	for _, forbidden := range []string{"9103522175887271", "virtualAccount", "bankCode", "paymentUrl", "pageUrl", "formParams", "expireAt",
		"accountNumber", "accountName", "bankName", "realName", "idNumber", "name_enc", "merchantTradeNo"} {
		if strings.Contains(res.raw, forbidden) {
			t.Fatalf("detail exposes %q: %s", forbidden, res.raw)
		}
	}
	if r := h.call(t, http.MethodGet, "/backend/orders/999999999", h.tokens["cs"], ""); r.status != http.StatusNotFound {
		t.Fatalf("missing detail = %d", r.status)
	}
}
