// 營運後台串接缺口（#59 訂單名稱、#61 會員手機與統計與暫停下單）的整合測試：
// 暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
)

type gapsFixture struct {
	seller, buyer, listingID, paymentMethodID int64
}

func (h *cwHarness) newGapsFixture(t *testing.T) gapsFixture {
	t.Helper()
	f := gapsFixture{seller: h.newPlainUser(t), buyer: h.newPlainUser(t)}
	ctx := context.Background()
	if err := h.conn.QueryRowCtx(ctx, &f.paymentMethodID,
		`INSERT INTO payment_methods (user_id, bank_name, account_name, account_number) VALUES ($1, 'b', 'a', '000') RETURNING id`, f.seller); err != nil {
		t.Fatal(err)
	}
	if err := h.conn.QueryRowCtx(ctx, &f.listingID,
		`INSERT INTO listings (user_id, type, total_amount, remaining_amount, price, min_order_fiat, max_order_fiat, payment_method_id)
		 VALUES ($1, 'sell', 1000, 1000, 30, 1, 100000, $2) RETURNING id`, f.seller, f.paymentMethodID); err != nil {
		t.Fatal(err)
	}
	return f
}

// insertCancelled 插入今日取消的訂單；cancelledBy 為 nil 時不寫取消人（營運強制取消）。
func (h *cwHarness) insertCancelled(t *testing.T, f gapsFixture, listingType string, sellerID, buyerID int64, status string, cancelledBy *int64) {
	t.Helper()
	h.exec(t, `INSERT INTO orders (order_no, listing_id, listing_type, seller_id, buyer_id, crypto_amount, price, fiat_amount, total_amount,
			payment_method_id, status, payment_deadline, cancelled_at, cancelled_by_user_id)
		VALUES ($1, $2, $3, $4, $5, 10, 30, 300, 300, $6, $7, NOW(), NOW(), $8)`,
		fmt.Sprintf("P2P20261209%012d", cwSeq.Add(1)), f.listingID, listingType, sellerID, buyerID, f.paymentMethodID, status, cancelledBy)
}

func (h *cwHarness) memberList(t *testing.T, query string) backend_interface.BackendListMembersResponse {
	t.Helper()
	res := h.expect(t, "members "+query, http.StatusOK, http.MethodGet, "/backend/members?"+query, h.tokens["cs"], "")
	var out backend_interface.BackendListMembersResponse
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatalf("members: %v (%s)", err, res.raw)
	}
	return out
}

func findMember(list []backend_interface.MemberItem, id int64) *backend_interface.MemberItem {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

// TestBackendMemberListPhoneStatsAndSuspension 會員列表：手機號碼中間四碼遮蔽（帳號名即號碼時 username 同樣遮蔽）、
// 完成訂單數、今日取消次數（與下單限制同口徑），以及暫停與恢復後列表的下單狀態。
func TestBackendMemberListPhoneStatsAndSuspension(t *testing.T) {
	h := newCWHarness(t)
	ctx := context.Background()
	f := h.newGapsFixture(t)

	var phoneUser, legacyUser int64
	if err := h.conn.QueryRowCtx(ctx, &phoneUser,
		`INSERT INTO app_users (username, phone, password_hash) VALUES ('0912345678', '0912345678', 'x') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	// 既有帳號：帳號名不是手機號碼，也沒有 phone。
	legacyUser = f.buyer

	// 完成：phoneUser 當買方一筆、當賣方一筆；別人的完成訂單不計入。
	h.insertOrder(t, f.listingID, f.seller, phoneUser, f.paymentMethodID, "completed", "100", intPtr(0), false)
	h.insertOrder(t, f.listingID, phoneUser, f.buyer, f.paymentMethodID, "completed", "100", intPtr(0), false)
	h.insertOrder(t, f.listingID, f.seller, f.buyer, f.paymentMethodID, "completed", "100", intPtr(0), false)
	// 今日取消：phoneUser 吃 sell 掛單（買方）自己取消 1 筆、付款逾時 1 筆 -> 計入 2。
	h.insertCancelled(t, f, "sell", f.seller, phoneUser, "cancelled", &phoneUser)
	h.insertCancelled(t, f, "sell", f.seller, phoneUser, "timeout", nil)
	// 不計入：賣方（掛單方）取消、營運強制取消（無取消人）、昨日的取消。
	h.insertCancelled(t, f, "sell", f.seller, phoneUser, "cancelled", &f.seller)
	h.insertCancelled(t, f, "sell", f.seller, phoneUser, "cancelled", nil)
	h.exec(t, `UPDATE orders SET cancelled_at = NOW() - interval '2 days' WHERE id = (
		SELECT id FROM orders WHERE buyer_id = $1 AND status = 'cancelled' AND cancelled_by_user_id = $1 LIMIT 1)`, phoneUser)
	h.insertCancelled(t, f, "sell", f.seller, phoneUser, "cancelled", &phoneUser) // 今日再取消一筆，抵掉被移到昨日的那筆

	t.Run("手機遮蔽與統計", func(t *testing.T) {
		list := h.memberList(t, "keyword=0912345678")
		m := findMember(list.List, phoneUser)
		if m == nil {
			t.Fatalf("phone user not found by full number: %+v", list)
		}
		if m.Phone == nil || *m.Phone != "091****678" || m.Username != "091****678" {
			t.Fatalf("phone/username = %v/%q, want both masked 091****678", m.Phone, m.Username)
		}
		if m.CompletedOrderCount != 2 {
			t.Fatalf("completedOrderCount = %d, want 2", m.CompletedOrderCount)
		}
		if m.CancelledTodayCount != 2 {
			t.Fatalf("cancelledTodayCount = %d, want 2 (self-cancelled today + timeout)", m.CancelledTodayCount)
		}
		if m.OrderSuspended {
			t.Fatalf("new member must not be suspended: %+v", m)
		}
		// 與下單限制使用的正式查詢口徑一致。
		var limitCount int64
		err := h.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			var err error
			limitCount, err = orderrepo.New(h.conn).CountCancelledByTakerTodayInTx(ctx, session, phoneUser)
			return err
		})
		if err != nil || limitCount != m.CancelledTodayCount {
			t.Fatalf("cancelledTodayCount %d differs from order limit query %d (%v)", m.CancelledTodayCount, limitCount, err)
		}

		legacy := findMember(h.memberList(t, "limit=100").List, legacyUser)
		if legacy == nil || legacy.Phone != nil || legacy.Username == "" {
			t.Fatalf("legacy member = %+v, want phone null and plain username", legacy)
		}
		want := h.count(t, `SELECT COUNT(*) FROM orders WHERE status = 'completed' AND (buyer_id = $1 OR seller_id = $1)`, legacyUser)
		if legacy.CompletedOrderCount != want || want != 2 {
			t.Fatalf("legacy completedOrderCount = %d, database %d, want 2", legacy.CompletedOrderCount, want)
		}
	})

	t.Run("暫停與恢復後列表反映下單狀態", func(t *testing.T) {
		body := `{"reason":"交易糾紛處理中"}`
		h.expect(t, "finance cannot suspend", http.StatusForbidden, http.MethodPost, fmt.Sprintf("/backend/members/%d/suspend", phoneUser), h.tokens["finance"], body)
		h.expect(t, "blank reason", http.StatusBadRequest, http.MethodPost, fmt.Sprintf("/backend/members/%d/suspend", phoneUser), h.tokens["cs"], `{"reason":"  "}`)
		h.expect(t, "suspend", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/members/%d/suspend", phoneUser), h.tokens["cs"], body)
		h.expect(t, "suspend again", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/members/%d/suspend", phoneUser), h.tokens["cs"], body)
		m := findMember(h.memberList(t, "keyword=0912345678").List, phoneUser)
		if m == nil || !m.OrderSuspended || m.OrderSuspendReason != "交易糾紛處理中" || m.OrderSuspendedAt == nil {
			t.Fatalf("suspended member = %+v", m)
		}
		h.expect(t, "resume", http.StatusOK, http.MethodPost, fmt.Sprintf("/backend/members/%d/resume", phoneUser), h.tokens["cs"], "")
		h.expect(t, "resume again", http.StatusConflict, http.MethodPost, fmt.Sprintf("/backend/members/%d/resume", phoneUser), h.tokens["cs"], "")
		m = findMember(h.memberList(t, "keyword=0912345678").List, phoneUser)
		if m == nil || m.OrderSuspended || m.OrderSuspendedAt != nil || m.OrderSuspendReason != "" {
			t.Fatalf("resumed member = %+v", m)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM user_order_suspension_logs WHERE user_id = $1`, phoneUser); n != 2 {
			t.Fatalf("suspension logs = %d, want 2", n)
		}
	})
}

// TestBackendOrderListNamesAndPaidAmount 訂單列表：買賣雙方顯示名稱（商家為商戶名稱、帳號名即手機號碼時遮蔽）、
// 總筆數與實付金額；放行逾時分頁與總筆數一致。
func TestBackendOrderListNamesAndPaidAmount(t *testing.T) {
	h := newCWHarness(t)
	ctx := context.Background()
	f := h.newGapsFixture(t)

	var merchantUser, phoneUser int64
	if err := h.conn.QueryRowCtx(ctx, &merchantUser, `INSERT INTO app_users (username, password_hash) VALUES ('merchant_name_1', '!merchant') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	h.exec(t, `INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone, login_email, password_hash, created_by)
		VALUES ($1, '名稱商行', '測試有限公司', '00000001', '王', '0912345678', 'name@example.com', 'x', $2)`, merchantUser, h.admins["super"])
	if err := h.conn.QueryRowCtx(ctx, &phoneUser, `INSERT INTO app_users (username, phone, password_hash) VALUES ('0922333444', '0922333444', 'x') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	h.insertOrder(t, f.listingID, merchantUser, phoneUser, f.paymentMethodID, "paid", "500", nil, true)
	h.exec(t, `UPDATE orders SET paid_amount = 499, payment_channel = 'ecpay' WHERE seller_id = $1`, merchantUser)

	res := h.expect(t, "overdue tab", http.StatusOK, http.MethodGet, "/backend/orders?tab=overdue&limit=100", h.tokens["cs"], "")
	var out backend_interface.BackendListOrdersResponse
	if err := json.Unmarshal(res.data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != int64(len(out.List)) || out.Total != h.count(t, `SELECT COUNT(*) FROM orders WHERE status = 'paid' AND release_deadline < NOW()`) {
		t.Fatalf("overdue total=%d len=%d", out.Total, len(out.List))
	}
	var item *backend_interface.BackendOrderItem
	for i := range out.List {
		if out.List[i].SellerID == merchantUser {
			item = &out.List[i]
		}
	}
	if item == nil {
		t.Fatalf("overdue order not listed: %+v", out.List)
	}
	if item.SellerName != "名稱商行" || item.BuyerName != "092****444" {
		t.Fatalf("names = %q / %q, want 名稱商行 / 092****444", item.SellerName, item.BuyerName)
	}
	if item.PaidAmount == nil || item.PaidAmount.String() != "499" || !item.ReleaseOverdue {
		t.Fatalf("paidAmount/overdue = %v/%v", item.PaidAmount, item.ReleaseOverdue)
	}

	// 詳情同樣帶名稱。
	detail := h.expect(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/orders/%d", item.ID), h.tokens["cs"], "")
	var d backend_interface.BackendOrderDetailResponse
	if err := json.Unmarshal(detail.data, &d); err != nil {
		t.Fatal(err)
	}
	if d.SellerName != "名稱商行" || d.BuyerName != "092****444" {
		t.Fatalf("detail names = %q / %q", d.SellerName, d.BuyerName)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(detail.data, &keys); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"sellerName", "buyerName", "paidAmount", "remindedAt", "releaseOverdue", "logs", "reminders"} {
		if _, ok := keys[key]; !ok {
			t.Fatalf("detail missing key %q: %s", key, detail.raw)
		}
	}
}
