package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
)

// refreshUser 已通過實名的使用者；測試 Redis 跨測試共用，先清除此使用者 ID 的重取計數。
func (h *payHarness) refreshUser(t *testing.T) kycUser {
	t.Helper()
	u := h.depositUser(t)
	key := "fiat_deposit:refresh:" + strconv.FormatInt(u.id, 10)
	rc := pageRedis(t)
	if err := rc.Del(context.Background(), key).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rc.Del(context.Background(), key).Err() })
	return u
}

func refreshPath(id int64) string {
	return fmt.Sprintf("/app/wallets/fiat/deposits/%d/payment-url", id)
}

// refreshURL 重取付款頁連結並回傳付款頁路徑（去掉 PublicBaseURL）。
func (h *payHarness) refreshURL(t *testing.T, label string, u kycUser, id int64) string {
	t.Helper()
	res := h.want(t, label, http.StatusOK, http.MethodPost, refreshPath(id), u.token, "")
	requireKeys(t, label, res.data, "id", "paymentUrl")
	var out struct {
		ID         int64  `json:"id"`
		PaymentURL string `json:"paymentUrl"`
	}
	if err := json.Unmarshal(res.data, &out); err != nil || out.ID != id ||
		!strings.HasPrefix(out.PaymentURL, payTestPublicBase+fiatdeposit_service.DepositPagePathPrefix) {
		t.Fatalf("%s: response %s", label, res.raw)
	}
	return out.PaymentURL[len(payTestPublicBase):]
}

func (h *payHarness) pageOpened(t *testing.T, tradeNo string) bool {
	t.Helper()
	return h.count(t, `SELECT COUNT(*) FROM fiat_deposits WHERE merchant_trade_no = $1 AND page_opened_at IS NOT NULL`, tradeNo) == 1
}

// TestFiatDepositRefreshPaymentURL 重取付款頁連結：未開啟過可取得新連結且可開啟（舊連結之後失效）；開啟過、逾期或已結案 409；
// 他人與不存在同一 404；id 格式錯誤 400；未通過實名 403；每位使用者 10 分鐘內第 6 次起 429（固定時間窗）；不改訂單與錢包。
func TestFiatDepositRefreshPaymentURL(t *testing.T) {
	h := newPayHarness(t)
	ctx := context.Background()
	rc := pageRedis(t)

	owner := h.refreshUser(t)
	stranger := h.refreshUser(t)
	d := h.createDeposit(t, owner, "1000")
	originalPath := d.PaymentURL[len(payTestPublicBase):]

	// 未開啟過：取得新連結，5 分鐘內有效；訂單與錢包不變。
	newPath := h.refreshURL(t, "refresh", owner, d.ID)
	if newPath == originalPath {
		t.Fatal("refresh returned the original link")
	}
	token := strings.TrimPrefix(newPath, fiatdeposit_service.DepositPagePathPrefix)
	depositKey := "fiat_deposit:page:" + strings.TrimPrefix(pageKey(token), "order_payment:page:")
	if ttl := rc.TTL(ctx, depositKey).Val(); ttl <= 4*time.Minute || ttl > 5*time.Minute {
		t.Fatalf("refreshed link ttl = %v", ttl)
	}
	if h.pageOpened(t, d.MerchantTradeNo) || h.depositStatus(t, d.MerchantTradeNo) != "pending" {
		t.Fatal("refresh changed the deposit")
	}
	h.assertUSDT(t, "after refresh", owner, "1000", depositLocked)
	h.assertLedgers(t, "after refresh", d.MerchantTradeNo, 1, 0, 0)

	// 開啟新連結：送出表單並記錄開啟時間；同時有效的舊連結之後不再送出表單。
	fields := h.parsePageFormWith(t, h.openPage(t, http.MethodGet, newPath), depositPageNotice)
	if fields["MerchantTradeNo"] != d.MerchantTradeNo || !h.pageOpened(t, d.MerchantTradeNo) {
		t.Fatalf("refreshed page form = %v", fields)
	}
	if res := h.openPage(t, http.MethodGet, originalPath); res.status != http.StatusNotFound {
		t.Fatalf("original link after page opened = %d", res.status)
	}
	// 開啟過：409。
	h.want(t, "refresh after opened", http.StatusConflict, http.MethodPost, refreshPath(d.ID), owner.token, "")

	// 他人與不存在：同一 404；id 格式錯誤 400；未登入 401。
	notOwner := h.want(t, "stranger", http.StatusNotFound, http.MethodPost, refreshPath(d.ID), stranger.token, "")
	missing := h.want(t, "missing", http.StatusNotFound, http.MethodPost, refreshPath(987654321), stranger.token, "")
	if notOwner.raw != missing.raw {
		t.Fatalf("not-owner and missing responses differ: %q vs %q", notOwner.raw, missing.raw)
	}
	for _, bad := range []string{"abc", "0", "-1", "1.5"} {
		h.want(t, "bad id "+bad, http.StatusBadRequest, http.MethodPost, "/app/wallets/fiat/deposits/"+bad+"/payment-url", owner.token, "")
	}
	h.want(t, "no token", http.StatusUnauthorized, http.MethodPost, refreshPath(d.ID), "", "")

	// 未通過實名：403（body code 40303），與建立充值相同。
	unverified := h.newUser(t)
	if res := h.want(t, "unverified", http.StatusForbidden, http.MethodPost, refreshPath(d.ID), unverified.token, ""); res.code != kyc_service.CodeVerificationRequired {
		t.Fatalf("unverified body code = %d", res.code)
	}

	// 已逾付款期限但仍為 pending：409；逾期程序結案後：409。
	late := h.refreshUser(t)
	ld := h.createDeposit(t, late, "1000")
	h.pastDue(t, ld.MerchantTradeNo, "1 second")
	h.want(t, "refresh past due", http.StatusConflict, http.MethodPost, refreshPath(ld.ID), late.token, "")
	h.unpaidRunner(t).RunOnce(ctx)
	if s := h.depositStatus(t, ld.MerchantTradeNo); s != "expired" {
		t.Fatalf("past due status = %s", s)
	}
	h.want(t, "refresh expired", http.StatusConflict, http.MethodPost, refreshPath(ld.ID), late.token, "")

	// 已付款結案：409。
	paid := h.refreshUser(t)
	pd := h.createDeposit(t, paid, "1000")
	h.setPaid(pd.MerchantTradeNo, "2612120000005001", 1000, "Credit_CreditCard")
	if body := h.notifyDeposit(t, paidNotify(pd.MerchantTradeNo, "2612120000005001", 1000)); body != "1|OK" {
		t.Fatalf("paid notify = %q", body)
	}
	h.want(t, "refresh paid", http.StatusConflict, http.MethodPost, refreshPath(pd.ID), paid.token, "")

	// 限流：同一使用者 10 分鐘內前 5 次成功、第 6 次起 429；計數不因後續呼叫延長存活時間；其他使用者不受影響。
	busy := h.refreshUser(t)
	bd := h.createDepositWith(t, busy, "1000", "atm")
	counter := "fiat_deposit:refresh:" + strconv.FormatInt(busy.id, 10)
	for i := 1; i <= 5; i++ {
		h.refreshURL(t, fmt.Sprintf("refresh #%d", i), busy, bd.ID)
	}
	firstTTL := rc.PTTL(ctx, counter).Val()
	if firstTTL <= 9*time.Minute || firstTTL > 10*time.Minute {
		t.Fatalf("rate limit window ttl = %v", firstTTL)
	}
	for i := 6; i <= 7; i++ {
		h.want(t, fmt.Sprintf("refresh #%d", i), http.StatusTooManyRequests, http.MethodPost, refreshPath(bd.ID), busy.token, "")
	}
	if ttl := rc.PTTL(ctx, counter).Val(); ttl > firstTTL {
		t.Fatalf("rate limit window extended: %v -> %v", firstTTL, ttl)
	}
	other := h.refreshUser(t)
	od := h.createDeposit(t, other, "1000")
	h.refreshURL(t, "other user", other, od.ID)

	h.assertUSDT(t, "busy", busy, "1000", depositLocked)
	h.assertFrozenAccounted(t, owner, late, paid, busy, other)
}

// TestFiatDepositConcurrentPageTokens 同一訂單同時有多個有效連結（建立時的連結加兩次重取）並同時開啟：只有一個送出表單，
// 其餘一律 404；之後重取回 409。
func TestFiatDepositConcurrentPageTokens(t *testing.T) {
	h := newPayHarness(t)
	for round := 0; round < 5; round++ {
		u := h.refreshUser(t)
		d := h.createDepositWith(t, u, "1000", []string{"credit", "atm"}[round%2])
		paths := []string{d.PaymentURL[len(payTestPublicBase):]}
		for i := 0; i < 2; i++ {
			paths = append(paths, h.refreshURL(t, fmt.Sprintf("round %d refresh %d", round, i), u, d.ID))
		}
		results := make([]pageResult, len(paths))
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i, p := range paths {
			wg.Add(1)
			go func(i int, p string) {
				defer wg.Done()
				<-start
				results[i] = h.openPage(t, http.MethodGet, p)
			}(i, p)
		}
		close(start)
		wg.Wait()
		served := 0
		for i, res := range results {
			switch res.status {
			case http.StatusOK:
				served++
				if !strings.Contains(res.body, d.MerchantTradeNo) {
					t.Fatalf("round %d token %d served another form", round, i)
				}
			case http.StatusNotFound:
			default:
				t.Fatalf("round %d token %d status %d", round, i, res.status)
			}
		}
		if served != 1 || !h.pageOpened(t, d.MerchantTradeNo) {
			t.Fatalf("round %d: %d forms served", round, served)
		}
		h.want(t, "refresh after concurrent open", http.StatusConflict, http.MethodPost, refreshPath(d.ID), u.token, "")
		// 每位使用者同時只能有一筆待付款：結束此筆再進下一輪。
		h.pastDue(t, d.MerchantTradeNo, "1 second")
		h.unpaidRunner(t).RunOnce(context.Background())
		h.assertUSDT(t, fmt.Sprintf("round %d", round), u, "1000", "0")
	}
}
