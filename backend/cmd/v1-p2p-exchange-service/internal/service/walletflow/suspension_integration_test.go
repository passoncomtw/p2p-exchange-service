package walletflow

// 暫停與恢復下單（issue #38）的 PostgreSQL 整合測試，沿用 flow_integration_test.go 的 harness 與 TEST_DATABASE_DSN。
// 暫停與恢復一律經由後台服務（backend_admin），下單經由 order / listing 服務。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	backend_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_admin"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ordersuspension"
	apierrors "p2p-exchange/internal/errors"
)

const suspendReason = "交易糾紛處理中"

const suspendedMessage = "您的下單功能已暫停，原因：" + suspendReason

func (h *harness) adminService() backend_admin_service.BackendAdminService {
	return backend_admin_service.New(h.conn, &config.Config{}, listingrepo.New(h.conn), orderrepo.New(h.conn),
		h.wallets, userrepo.New(h.conn), fiatwithdrawrepo.New(h.conn), h.suspensions)
}

var operatorSeq atomic.Int64

// newOperator 建立一位客服（cs）後台帳號作為操作人。
func (h *harness) newOperator(t *testing.T) int64 {
	t.Helper()
	name := fmt.Sprintf("op_%d_%d", time.Now().UnixNano(), operatorSeq.Add(1))
	var id int64
	if err := h.conn.QueryRowCtx(context.Background(), &id,
		`INSERT INTO backend_users (username, password_hash, role) VALUES ($1, 'x', 'cs') RETURNING id`, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func (h *harness) mustSuspend(t *testing.T, admin backend_admin_service.BackendAdminService, operator int64, u user) {
	t.Helper()
	if err := admin.SuspendMemberOrdering(context.Background(), operator, u.id, suspendReason); err != nil {
		t.Fatalf("suspend user %d: %v", u.id, err)
	}
}

type suspensionLog struct {
	Action     string    `db:"action"`
	Reason     string    `db:"reason"`
	OperatorID int64     `db:"operator_id"`
	CreatedAt  time.Time `db:"created_at"`
}

func (h *harness) suspensionLogs(t *testing.T, u user) []suspensionLog {
	t.Helper()
	var rows []suspensionLog
	if err := h.conn.QueryRowsCtx(context.Background(), &rows,
		`SELECT action, reason, operator_id, created_at FROM user_order_suspension_logs WHERE user_id = $1 ORDER BY id`, u.id); err != nil {
		t.Fatal(err)
	}
	return rows
}

func (h *harness) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := h.conn.QueryRowCtx(context.Background(), &n, query, args...); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

// snapshot 使用者的錢包、流水筆數、掛單與訂單筆數，用來確認被拒絕的下單沒有任何殘留。
type snapshot struct {
	available, frozen string
	ledgers           int
	listings, orders  int64
}

func (h *harness) snapshotOf(t *testing.T, u user) snapshot {
	t.Helper()
	avail, frozen := h.balanceOf(t, u)
	return snapshot{
		available: avail.String(),
		frozen:    frozen.String(),
		ledgers:   len(h.ledgers(t, u)),
		listings:  h.count(t, `SELECT COUNT(*) FROM listings WHERE user_id = $1`, u.id),
		orders:    h.count(t, `SELECT COUNT(*) FROM orders WHERE buyer_id = $1 OR seller_id = $1`, u.id),
	}
}

func (h *harness) requireUnchanged(t *testing.T, label string, u user, before snapshot) {
	t.Helper()
	if after := h.snapshotOf(t, u); after != before {
		t.Fatalf("%s: user %d changed %+v -> %+v", label, u.id, before, after)
	}
}

func buyRequest(u user, total string) app_interface.CreateListingRequest {
	req := sellRequest(u, total)
	req.Type = "buy"
	return req
}

// TestSuspendedUserCannotTakeOrPost 暫停中的使用者吃 sell / buy 掛單與建立 sell / buy 掛單一律回 403 並帶原因；
// 本人與掛單者的錢包、流水、掛單與訂單都沒有任何殘留。
func TestSuspendedUserCannotTakeOrPost(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)

	seller, buyer, suspended := h.newUser(t, "100"), h.newUser(t, "0"), h.newUser(t, "100")
	sellID := h.createSellListing(t, seller, "100")
	buyResp, err := h.listingSvc.Create(ctx, buyer.id, buyRequest(buyer, "50"))
	if err != nil {
		t.Fatal(err)
	}
	h.mustSuspend(t, admin, operator, suspended)

	before := h.snapshotOf(t, suspended)
	sellerBefore, buyerBefore := h.snapshotOf(t, seller), h.snapshotOf(t, buyer)

	attempts := map[string]func() error{
		"take sell listing": func() error {
			_, err := h.orderSvc.Create(ctx, suspended.id, app_interface.CreateOrderRequest{ListingID: sellID, CryptoAmount: amt("10")})
			return err
		},
		"take buy listing": func() error {
			_, err := h.orderSvc.Create(ctx, suspended.id, app_interface.CreateOrderRequest{ListingID: buyResp.ID, CryptoAmount: amt("10")})
			return err
		},
		"post sell listing": func() error {
			_, err := h.listingSvc.Create(ctx, suspended.id, sellRequest(suspended, "10"))
			return err
		},
		"post buy listing": func() error {
			_, err := h.listingSvc.Create(ctx, suspended.id, buyRequest(suspended, "10"))
			return err
		},
	}
	for name, attempt := range attempts {
		requireAppError(t, name, attempt(), 403, suspendedMessage)
	}

	h.requireUnchanged(t, "suspended user", suspended, before)
	h.requireUnchanged(t, "seller", seller, sellerBefore)
	h.requireUnchanged(t, "buyer", buyer, buyerBefore)
	h.requireListing(t, "sell listing", sellID, "active", "100")
	h.requireListing(t, "buy listing", buyResp.ID, "active", "50")
	h.requireConserved(t, "after rejected attempts", seller, buyer, suspended)
}

// TestTakingSuspendedOwnersListingRejected 掛單者被暫停：既有掛單維持 active、鎖定額度不動，
// 他人吃單回 400 且訊息不含原因；吃 buy 掛單的賣方也不會被鎖定額度。
func TestTakingSuspendedOwnersListingRejected(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)

	seller, buyer, taker := h.newUser(t, "100"), h.newUser(t, "0"), h.newUser(t, "100")
	sellID := h.createSellListing(t, seller, "100")
	buyResp, err := h.listingSvc.Create(ctx, buyer.id, buyRequest(buyer, "50"))
	if err != nil {
		t.Fatal(err)
	}
	h.mustSuspend(t, admin, operator, seller)
	h.mustSuspend(t, admin, operator, buyer)

	// 暫停不改既有掛單狀態、不動錢包。
	h.requireListing(t, "sell listing after suspend", sellID, "active", "100")
	h.requireListing(t, "buy listing after suspend", buyResp.ID, "active", "50")
	h.requireBalance(t, "seller after suspend", seller, "0", "100")

	takerBefore := h.snapshotOf(t, taker)
	sellerBefore, buyerBefore := h.snapshotOf(t, seller), h.snapshotOf(t, buyer)
	for name, listingID := range map[string]int64{"sell": sellID, "buy": buyResp.ID} {
		_, err := h.orderSvc.Create(ctx, taker.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt("10")})
		requireAppError(t, "take "+name+" listing of suspended owner", err, 400, ordersuspension.ErrListingUnavailable.Message)
		if strings.Contains(err.Error(), suspendReason) {
			t.Fatalf("message to other users must not reveal the reason: %q", err.Error())
		}
	}

	h.requireUnchanged(t, "taker", taker, takerBefore)
	h.requireUnchanged(t, "seller", seller, sellerBefore)
	h.requireUnchanged(t, "buyer", buyer, buyerBefore)
	h.requireListing(t, "sell listing", sellID, "active", "100")
	h.requireListing(t, "buy listing", buyResp.ID, "active", "50")
	h.requireConserved(t, "after rejected takes", seller, buyer, taker)
}

// TestSuspendedUsersCanFinishExistingFlows 暫停只擋新的下單：既有訂單的付款、放行、取消、逾時與掛單下架照常。
func TestSuspendedUsersCanFinishExistingFlows(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)

	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")
	listingID := h.createSellListing(t, seller, "100")
	paid := h.placeOrder(t, buyer, listingID, "30")
	cancelledByBuyer := h.placeOrder(t, buyer, listingID, "20")
	cancelledBySeller := h.placeOrder(t, buyer, listingID, "15")
	expired := h.placeOrder(t, buyer, listingID, "10")

	h.mustSuspend(t, admin, operator, seller)
	h.mustSuspend(t, admin, operator, buyer)

	h.mustPay(t, buyer, paid)
	if err := h.orderSvc.Confirm(ctx, seller.id, paid.id); err != nil {
		t.Fatalf("confirm by suspended seller: %v", err)
	}
	if err := h.cancelOrder(buyer.id, cancelledByBuyer); err != nil {
		t.Fatalf("cancel by suspended buyer: %v", err)
	}
	if err := h.cancelOrder(seller.id, cancelledBySeller); err != nil {
		t.Fatalf("cancel by suspended seller: %v", err)
	}
	h.expireAndProcess(t, expired)
	for o, want := range map[placedOrder]string{paid: "completed", cancelledByBuyer: "cancelled", cancelledBySeller: "cancelled", expired: "timeout"} {
		if got := h.orderStatus(t, o.id); got != want {
			t.Fatalf("order %d status = %s, want %s", o.id, got, want)
		}
	}
	if err := h.listingSvc.Cancel(ctx, seller.id, listingID); err != nil {
		t.Fatalf("cancel listing by suspended seller: %v", err)
	}

	h.requireListing(t, "after listing cancel", listingID, "cancelled", "70")
	h.requireBalance(t, "seller", seller, "70", "0")
	h.requireBalance(t, "buyer", buyer, "30", "0")
	h.requireConserved(t, "after existing flows", seller, buyer)
}

// TestResumeRestoresOrdering 恢復後可再吃單與建立掛單；會員列表反映暫停狀態、原因與時間。
func TestResumeRestoresOrdering(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)

	seller, member := h.newUser(t, "100"), h.newUser(t, "100")
	listingID := h.createSellListing(t, seller, "100")
	username := h.username(t, member)

	h.mustSuspend(t, admin, operator, member)
	item := h.memberItem(t, admin, username)
	if !item.OrderSuspended || item.OrderSuspendReason != suspendReason || item.OrderSuspendedAt == nil {
		t.Fatalf("member list while suspended = %+v", item)
	}
	if _, err := time.Parse(time.RFC3339, *item.OrderSuspendedAt); err != nil {
		t.Fatalf("orderSuspendedAt %q is not RFC 3339: %v", *item.OrderSuspendedAt, err)
	}
	_, err := h.orderSvc.Create(ctx, member.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt("10")})
	requireAppError(t, "take while suspended", err, 403, suspendedMessage)

	if err := admin.ResumeMemberOrdering(ctx, operator, member.id); err != nil {
		t.Fatalf("resume: %v", err)
	}
	item = h.memberItem(t, admin, username)
	if item.OrderSuspended || item.OrderSuspendReason != "" || item.OrderSuspendedAt != nil {
		t.Fatalf("member list after resume = %+v", item)
	}

	h.placeOrder(t, member, listingID, "10")
	ownID := h.createSellListing(t, member, "50")
	h.requireListing(t, "listing taken after resume", listingID, "active", "90")
	h.requireListing(t, "listing posted after resume", ownID, "active", "50")
	h.requireBalance(t, "member after resume", member, "50", "50")
	h.requireConserved(t, "after resume", seller, member)
}

// TestSuspendResumeValidationConflictsAndLogs 原因驗證、重複操作 409 且不重複寫紀錄、查無使用者 404；
// 每次成功的暫停與恢復各寫一筆紀錄，含操作人與時間。
func TestSuspendResumeValidationConflictsAndLogs(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)
	member := h.newUser(t, "0")

	for name, reason := range map[string]string{
		"empty":       "",
		"whitespace":  "   \t ",
		"101 runes":   strings.Repeat("字", 101),
		"101 trimmed": "  " + strings.Repeat("a", 101) + "  ",
	} {
		err := admin.SuspendMemberOrdering(ctx, operator, member.id, reason)
		requireAppError(t, "invalid reason "+name, err, 400, "")
	}
	if logs := h.suspensionLogs(t, member); len(logs) != 0 {
		t.Fatalf("invalid reasons must not write logs, got %+v", logs)
	}

	missing := h.count(t, `SELECT COALESCE(MAX(id), 0) + 1000 FROM app_users`)
	requireAppError(t, "suspend unknown user", admin.SuspendMemberOrdering(ctx, operator, missing, suspendReason), 404, "")
	requireAppError(t, "resume unknown user", admin.ResumeMemberOrdering(ctx, operator, missing), 404, "")
	requireAppError(t, "resume not suspended", admin.ResumeMemberOrdering(ctx, operator, member.id), 409, "")

	maxReason := "  " + strings.Repeat("字", 100) + "  "
	start := h.dbNow(t)
	if err := admin.SuspendMemberOrdering(ctx, operator, member.id, maxReason); err != nil {
		t.Fatalf("suspend with 100-rune reason: %v", err)
	}
	requireAppError(t, "suspend twice", admin.SuspendMemberOrdering(ctx, operator, member.id, "其他原因"), 409, "")
	if err := admin.ResumeMemberOrdering(ctx, operator, member.id); err != nil {
		t.Fatalf("resume: %v", err)
	}
	requireAppError(t, "resume twice", admin.ResumeMemberOrdering(ctx, operator, member.id), 409, "")
	end := h.dbNow(t)

	logs := h.suspensionLogs(t, member)
	if len(logs) != 2 {
		t.Fatalf("logs = %+v, want exactly one suspend and one resume", logs)
	}
	want := []struct{ action, reason string }{{"suspend", strings.TrimSpace(maxReason)}, {"resume", ""}}
	for i, l := range logs {
		if l.Action != want[i].action || l.Reason != want[i].reason || l.OperatorID != operator {
			t.Fatalf("log %d = %+v, want action=%s reason=%q operator=%d", i, l, want[i].action, want[i].reason, operator)
		}
		if l.CreatedAt.Before(start) || l.CreatedAt.After(end) {
			t.Fatalf("log %d created_at %s outside [%s, %s]", i, l.CreatedAt, start, end)
		}
	}
}

// TestSuspendWaitsForInFlightOrder 下單交易已持有使用者列的共享鎖（與建單相同的檢查）時，
// 暫停必須等該交易結束才生效：下單先成立，暫停隨後成功。
func TestSuspendWaitsForInFlightOrder(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "0")

	locked, release := make(chan struct{}), make(chan struct{})
	txDone := make(chan error, 1)
	go func() {
		txDone <- h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
			if err := ordersuspension.RequireTakeAllowedInTx(ctx, h.suspensions, s, buyer.id, seller.id); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	suspendDone := make(chan error, 1)
	go func() { suspendDone <- admin.SuspendMemberOrdering(ctx, operator, buyer.id, suspendReason) }()
	select {
	case err := <-suspendDone:
		t.Fatalf("suspend must wait for the in-flight order transaction, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	close(release)
	if err := <-txDone; err != nil {
		t.Fatalf("in-flight order transaction: %v", err)
	}
	if err := <-suspendDone; err != nil {
		t.Fatalf("suspend after order transaction: %v", err)
	}
	if logs := h.suspensionLogs(t, buyer); len(logs) != 1 {
		t.Fatalf("logs = %+v, want one suspend", logs)
	}
}

// TestOrderWaitsForInFlightSuspend 暫停交易已更新使用者列但尚未提交時，建單與建立掛單必須等待，
// 提交後讀到暫停狀態而被拒絕，不留下任何資料。
func TestOrderWaitsForInFlightSuspend(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	operator := h.newOperator(t)
	seller, buyer := h.newUser(t, "100"), h.newUser(t, "100")
	listingID := h.createSellListing(t, seller, "100")
	buyerBefore := h.snapshotOf(t, buyer)

	locked, release := make(chan struct{}), make(chan struct{})
	txDone := make(chan error, 1)
	go func() {
		txDone <- h.conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
			if n, err := h.suspensions.SuspendInTx(ctx, s, buyer.id, operator, suspendReason); err != nil || n != 1 {
				return fmt.Errorf("suspend in tx: rows=%d err=%v", n, err)
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	results := make(chan error, 2)
	go func() {
		_, err := h.orderSvc.Create(ctx, buyer.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt("10")})
		results <- err
	}()
	go func() {
		_, err := h.listingSvc.Create(ctx, buyer.id, sellRequest(buyer, "10"))
		results <- err
	}()
	select {
	case err := <-results:
		t.Fatalf("ordering must wait for the in-flight suspend, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	close(release)
	if err := <-txDone; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		requireAppError(t, "ordering after suspend committed", <-results, 403, suspendedMessage)
	}
	h.requireUnchanged(t, "buyer", buyer, buyerBefore)
	h.requireListing(t, "listing", listingID, "active", "100")
	h.requireConserved(t, "after rejected ordering", seller, buyer)
}

// TestConcurrentSuspendAndOrder 暫停與吃單、建立掛單同時進行（多輪）：每個下單請求只會成功或以 403 被拒，
// 不會出現死結或其他錯誤；被拒的請求不留下資料，額度守恆。
func TestConcurrentSuspendAndOrder(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin := h.adminService()
	operator := h.newOperator(t)

	for round := 0; round < 15; round++ {
		seller, member := h.newUser(t, "1000"), h.newUser(t, "1000")
		listingID := h.createSellListing(t, seller, "1000")

		var (
			wg                 sync.WaitGroup
			start              = make(chan struct{})
			placed, posted     atomic.Int64
			rejected           atomic.Int64
			unexpected         atomic.Value
			suspendErr         error
			attemptsPerRequest = 3
		)
		classify := func(err error) bool {
			if err == nil {
				return true
			}
			var appErr *apierrors.AppError
			if errors.As(err, &appErr) && appErr.Code == 403 && appErr.Message == suspendedMessage {
				rejected.Add(1)
				return false
			}
			unexpected.Store(fmt.Sprintf("round %d: unexpected error %v", round, err))
			return false
		}
		for i := 0; i < attemptsPerRequest; i++ {
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				_, err := h.orderSvc.Create(ctx, member.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt("10")})
				if classify(err) {
					placed.Add(1)
				}
			}()
			go func() {
				defer wg.Done()
				<-start
				_, err := h.listingSvc.Create(ctx, member.id, sellRequest(member, "10"))
				if classify(err) {
					posted.Add(1)
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			suspendErr = admin.SuspendMemberOrdering(ctx, operator, member.id, suspendReason)
		}()
		close(start)
		wg.Wait()

		if msg := unexpected.Load(); msg != nil {
			t.Fatal(msg)
		}
		if suspendErr != nil {
			t.Fatalf("round %d: suspend: %v", round, suspendErr)
		}
		if got := placed.Load() + posted.Load() + rejected.Load(); got != int64(2*attemptsPerRequest) {
			t.Fatalf("round %d: %d outcomes, want %d", round, got, 2*attemptsPerRequest)
		}
		// 資料只來自成功的請求。
		if n := h.count(t, `SELECT COUNT(*) FROM orders WHERE buyer_id = $1`, member.id); n != placed.Load() {
			t.Fatalf("round %d: %d orders, want %d", round, n, placed.Load())
		}
		if n := h.count(t, `SELECT COUNT(*) FROM listings WHERE user_id = $1`, member.id); n != posted.Load() {
			t.Fatalf("round %d: %d listings, want %d", round, n, posted.Load())
		}
		remaining := fmt.Sprint(1000 - 10*placed.Load())
		h.requireListing(t, fmt.Sprintf("round %d listing", round), listingID, "active", remaining)
		h.requireConserved(t, fmt.Sprintf("round %d", round), seller, member)

		// 暫停已提交：之後的下單一律被拒。
		_, err := h.orderSvc.Create(ctx, member.id, app_interface.CreateOrderRequest{ListingID: listingID, CryptoAmount: amt("10")})
		requireAppError(t, fmt.Sprintf("round %d after suspend", round), err, 403, suspendedMessage)
	}
}

func (h *harness) username(t *testing.T, u user) string {
	t.Helper()
	var name string
	if err := h.conn.QueryRowCtx(context.Background(), &name, `SELECT username FROM app_users WHERE id = $1`, u.id); err != nil {
		t.Fatal(err)
	}
	return name
}

func (h *harness) memberItem(t *testing.T, admin backend_admin_service.BackendAdminService, username string) backend_interface.MemberItem {
	t.Helper()
	resp, err := admin.ListMembers(context.Background(), username, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range resp.List {
		if item.Username == username {
			return item
		}
	}
	t.Fatalf("member %s not listed", username)
	return backend_interface.MemberItem{}
}

func (h *harness) dbNow(t *testing.T) time.Time {
	t.Helper()
	var row struct {
		Now time.Time `db:"now"`
	}
	if err := h.conn.QueryRowCtx(context.Background(), &row, `SELECT clock_timestamp() AS now`); err != nil {
		t.Fatal(err)
	}
	return row.Now
}
