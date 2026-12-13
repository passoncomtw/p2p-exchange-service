// 提幣建立與後台審核的整合測試（暫存資料庫，TEST_DATABASE_DSN 未設定時略過）。
package cryptowithdraw_service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	apierrors "p2p-exchange/internal/errors"
)

func appErrorCode(err error) int {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return 0
}

// TestCreateThresholdAndInsufficientBalance 門檻上下的狀態與鎖定；可用額度不足時提幣與鎖定都不成立。
func TestCreateThresholdAndInsufficientBalance(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "1000")

	atThreshold := h.create(t, uid, "100")
	if atThreshold.Status != "approved" || atThreshold.ApprovalMode == nil || *atThreshold.ApprovalMode != "auto" ||
		!sameAmount(t, atThreshold.Fee, "1") || atThreshold.ReviewedBy != nil {
		t.Fatalf("at threshold: %+v", atThreshold)
	}
	above := h.create(t, uid, "100.000001")
	if above.Status != "pending_review" || above.ApprovalMode != nil || above.ReviewedBy != nil {
		t.Fatalf("above threshold: %+v", above)
	}
	if len(above.OrderNo) != 22 || above.OrderNo[:2] != "CW" || above.OrderNo == atThreshold.OrderNo {
		t.Fatalf("order_no = %q / %q", above.OrderNo, atThreshold.OrderNo)
	}
	assertBalances(t, h.row(above), "799.999999", "200.000001")

	before := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`, uid)
	_, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "800", "", "0")
	if appErrorCode(err) != 400 {
		t.Fatalf("insufficient balance: %v", err)
	}
	if after := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`, uid); after != before {
		t.Fatalf("withdrawals %d -> %d after insufficient balance", before, after)
	}
	assertBalances(t, h.row(above), "799.999999", "200.000001")

	// 鎖定流水帶提幣訂單編號。
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND l.type = 'freeze' AND l.ref_order_no IN ($2, $3)`, uid, atThreshold.OrderNo, above.OrderNo); n != 2 {
		t.Fatalf("freeze ledgers with order_no = %d", n)
	}
}

// TestCreateConcurrentPendingReviewLimit 已有 2 筆待審核時並發建立需審核的提幣：最終恰 3 筆待審核，鎖定只對成功的那筆。
func TestCreateConcurrentPendingReviewLimit(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "10000")
	h.create(t, uid, "150")
	h.create(t, uid, "150")

	const workers = 6
	var (
		wg      sync.WaitGroup
		start   = make(chan struct{})
		mu      sync.Mutex
		success int
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "150", "", "0")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				success++
			case appErrorCode(err) != 400:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if success != 1 {
		t.Fatalf("successful creates = %d, want 1", success)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1 AND status = 'pending_review'`, uid); n != 3 {
		t.Fatalf("pending_review = %d, want 3", n)
	}
	assertBalances(t, h.row(h.find(t, h.count(t, `SELECT MAX(id) FROM crypto_withdrawals WHERE user_id = $1`, uid))), "9550", "450")

	// 門檻以下的提幣不受待審核上限影響。
	if w := h.create(t, uid, "50"); w.Status != "approved" {
		t.Fatalf("auto withdrawal status = %s", w.Status)
	}
}

// TestReviewConcurrency 並發 approve/approve、approve/reject：只有一個成功，其餘 409；錢包只變動一次。
func TestReviewConcurrency(t *testing.T) {
	for _, pair := range [][2]string{{"approve", "approve"}, {"approve", "reject"}, {"reject", "reject"}} {
		t.Run(pair[0]+"/"+pair[1], func(t *testing.T) {
			h := newDBHarness(t)
			uid := h.newUser(t, "500")
			w := h.create(t, uid, "300")

			var (
				wg    sync.WaitGroup
				start = make(chan struct{})
				errs  [2]error
			)
			for i, action := range pair {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					if action == "approve" {
						errs[i] = h.review.Approve(context.Background(), h.admins["super"], w.ID)
					} else {
						errs[i] = h.review.Reject(context.Background(), h.admins["finance"], w.ID, "風險控管")
					}
				}()
			}
			close(start)
			wg.Wait()

			ok, conflict := 0, 0
			for _, err := range errs {
				switch {
				case err == nil:
					ok++
				case appErrorCode(err) == 409:
					conflict++
				default:
					t.Fatalf("unexpected error: %v", err)
				}
			}
			if ok != 1 || conflict != 1 {
				t.Fatalf("ok=%d conflict=%d errs=%v", ok, conflict, errs)
			}
			got := h.find(t, w.ID)
			r := h.row(w)
			switch got.Status {
			case "approved":
				if r.Unfreezes != 0 || got.ApprovalMode == nil || *got.ApprovalMode != "manual" || got.ReviewedBy == nil || *got.ReviewedBy != h.admins["super"] {
					t.Fatalf("approved: %+v row=%+v", got, r)
				}
				assertBalances(t, r, "200", "300")
			case "rejected":
				if r.Unfreezes != 1 || got.ReviewedBy == nil || *got.ReviewedBy != h.admins["finance"] {
					t.Fatalf("rejected: %+v row=%+v", got, r)
				}
				assertBalances(t, r, "500", "0")
			default:
				t.Fatalf("status = %s", got.Status)
			}
		})
	}
}

// TestRejectRestoresFullAmount 駁回：全額退回可用、記錄原因與審核人；解除鎖定流水帶訂單編號；不寫手續費。
// 原因空白回 400；不存在回 404；已處理回 409。
func TestRejectRestoresFullAmount(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "500")
	w := h.create(t, uid, "300")

	if err := h.review.Reject(context.Background(), h.admins["finance"], w.ID, "   "); appErrorCode(err) != 400 {
		t.Fatalf("blank reason: %v", err)
	}
	if err := h.review.Reject(context.Background(), h.admins["finance"], w.ID, strings.Repeat("字", 101)); appErrorCode(err) != 400 {
		t.Fatalf("long reason: %v", err)
	}
	if err := h.review.Reject(context.Background(), h.admins["finance"], w.ID+1000, "x"); appErrorCode(err) != 404 {
		t.Fatalf("missing: %v", err)
	}
	if err := h.review.Reject(context.Background(), h.admins["finance"], w.ID, "  收款地址有誤  "); err != nil {
		t.Fatal(err)
	}
	got := h.find(t, w.ID)
	if got.Status != "rejected" || got.RejectReason == nil || *got.RejectReason != "收款地址有誤" ||
		got.ReviewedBy == nil || *got.ReviewedBy != h.admins["finance"] || got.ReviewedAt == nil {
		t.Fatalf("rejected: %+v", got)
	}
	r := h.row(w)
	if r.Unfreezes != 1 || r.FeeDeducts != 0 || r.Deducts != 0 {
		t.Fatalf("row: %+v", r)
	}
	assertBalances(t, r, "500", "0")
	if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers l JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND l.type = 'unfreeze' AND l.ref_order_no = $2 AND l.amount = 300`, uid, w.OrderNo); n != 1 {
		t.Fatalf("unfreeze ledger = %d", n)
	}
	if err := h.review.Approve(context.Background(), h.admins["super"], w.ID); appErrorCode(err) != 409 {
		t.Fatalf("approve after reject: %v", err)
	}
	if err := h.review.Approve(context.Background(), h.admins["super"], w.ID+1000); appErrorCode(err) != 404 {
		t.Fatalf("approve missing: %v", err)
	}
}

// TestSettingsChangeKeepsExistingFee 建立後修改手續費：既有提幣的手續費不變，出金送出 amount - 原手續費；
// 帶舊的 expectedFee 建立新提幣回 409。
func TestSettingsChangeKeepsExistingFee(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "500")
	w := h.create(t, uid, "300")
	h.setFee(t, "3", "100")

	if err := h.review.Approve(context.Background(), h.admins["super"], w.ID); err != nil {
		t.Fatal(err)
	}
	if got := h.find(t, w.ID); !sameAmount(t, got.Fee, "1") || got.Status != "approved" {
		t.Fatalf("after settings change: %+v", got)
	}
	sent := h.captureTrigger()
	h.process(h.find(t, w.ID))
	if got := sent.Load(); got == nil || got.Cmp(mustSun(t, "299")) != 0 {
		t.Fatalf("sent = %v, want 299", got)
	}

	if _, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "50", "1", "0"); appErrorCode(err) != 409 {
		t.Fatalf("stale expectedFee: %v", err)
	}
	item, err := h.svc.RequestWithdraw(context.Background(), uid, recipientAddr, "50", "3", "0")
	if err != nil || item.Fee != "3" || item.ReceiveAmount != "47" {
		t.Fatalf("current expectedFee: %+v %v", item, err)
	}
}

// TestLegacyBinaryCompatibility 舊版程式的寫入與查詢：INSERT 'pending' 被 CHECK 拒絕；
// 以 pending／broadcasting 查詢撈不到新版建立的提幣；broadcasting 只允許既有資料（legacy）。
func TestLegacyBinaryCompatibility(t *testing.T) {
	h := newDBHarness(t)
	uid := h.newUser(t, "1000")
	auto := h.create(t, uid, "50")
	review := h.create(t, uid, "150")

	if _, err := h.conn.ExecCtx(context.Background(),
		`INSERT INTO crypto_withdrawals (user_id, currency, amount, to_address, status) VALUES ($1, 'USDT', 10, $2, 'pending')`,
		uid, recipientAddr); err == nil {
		t.Fatal("legacy INSERT with status 'pending' must be rejected")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE id IN ($1, $2) AND status IN ('pending', 'broadcasting')`,
		auto.ID, review.ID); n != 0 {
		t.Fatalf("legacy queries see %d new withdrawals", n)
	}
	// 舊版的認領語句（pending → broadcasting）不會命中新提幣。
	res, err := h.conn.ExecCtx(context.Background(),
		`UPDATE crypto_withdrawals SET status = 'broadcasting', updated_at = NOW() WHERE id = $1 AND status = 'pending'`, auto.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 0 {
		t.Fatalf("legacy claim affected %d", n)
	}
	if _, err := h.conn.ExecCtx(context.Background(),
		`UPDATE crypto_withdrawals SET status = 'broadcasting' WHERE id = $1`, auto.ID); err == nil {
		t.Fatal("broadcasting must be limited to legacy rows")
	}
	if _, err := h.conn.ExecCtx(context.Background(),
		`UPDATE crypto_withdrawals SET status = 'rejected' WHERE id = $1`, review.ID); err == nil {
		t.Fatal("rejected without reviewer and reason must be rejected")
	}
}
