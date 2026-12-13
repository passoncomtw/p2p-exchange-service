package server

// 商家訂單詳情、處理紀錄與 App／商家並發放行的整合測試（bizHarness，TEST_DATABASE_DSN 未設定時略過）。
// 綠界付款資料以測試資料寫入（本版之前的舊訂單：轉為 paid 並改為 ecpay 管道，寫入實付金額、付款狀態紀錄與付款嘗試）。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
)

const testVirtualAccount = "9103522175887271"

// paidECPayOrder 買方在商家掛單以 300 元下單，再以舊資料寫入 paid 與綠界測試資料：實付 299 元、
// 一筆已確認付款的 ATM 付款嘗試（含虛擬帳號）與一筆作廢的信用卡付款嘗試。回傳訂單 ID 與綠界交易編號。
func (h *bizHarness) paidECPayOrder(t *testing.T, buyer, listingID int64) (int64, string) {
	t.Helper()
	order, err := h.takeListing(buyer, listingID, "300")
	if err != nil {
		t.Fatalf("take listing: %v", err)
	}
	seq := time.Now().UnixNano() % 1_000_000_000_000
	gatewayTradeNo := fmt.Sprintf("G%015d", seq)
	h.exec(t, `UPDATE orders SET status = 'paid', paid_at = NOW(), release_deadline = NOW() + INTERVAL '15 minutes',
		payment_channel = 'ecpay', paid_amount = 299 WHERE id = $1 AND status = 'matched'`, order.ID)
	h.exec(t, `INSERT INTO order_status_logs (order_id, from_status, to_status, operator_type, operator_id, created_at)
		VALUES ($1, 'matched', 'paid', 'buyer', $2, NOW())`, order.ID, buyer)
	h.exec(t, `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status, gateway_trade_no, bank_code,
		virtual_account, expire_at, paid_at) VALUES ($1, 'atm', $2, 300, 'paid', $3, '812', $4, NOW(), NOW())`,
		order.ID, fmt.Sprintf("A%015d", seq), gatewayTradeNo, testVirtualAccount)
	h.exec(t, `INSERT INTO order_payments (order_id, method, merchant_trade_no, amount, status)
		VALUES ($1, 'credit', $2, 300, 'void')`, order.ID, fmt.Sprintf("C%015d", seq))
	return order.ID, gatewayTradeNo
}

// TestMerchantOrderDetailAndLogs 商家只能查詢本人為賣方的訂單詳情與處理紀錄；他人的訂單與不存在的訂單回相同的 404；
// 詳情含付款方式與綠界交易編號，不含虛擬帳號、銀行代碼與付款連結。
func TestMerchantOrderDetailAndLogs(t *testing.T) {
	h := newBizHarness(t)
	a, b := h.newActiveMerchant(t, "1000"), h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)
	listingA := h.createListing(t, a, "100")
	orderID, gatewayTradeNo := h.paidECPayOrder(t, buyer, listingA)

	detailPath := fmt.Sprintf("/merchant/orders/%d", orderID)
	logsPath := detailPath + "/logs"
	resp := h.expectStatus(t, "own detail", http.StatusOK, http.MethodGet, detailPath, a.token, nil)
	for _, forbidden := range []string{testVirtualAccount, "virtualAccount", "bankCode", "paymentUrl", "formParams", "pageUrl", "expireAt"} {
		if strings.Contains(string(resp.Data), forbidden) {
			t.Fatalf("detail exposes %q: %s", forbidden, resp.Data)
		}
	}
	var detail merchant_interface.OrderDetailResponse
	if err := json.Unmarshal(resp.Data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ID != orderID || detail.SellerID != a.appUserID || detail.Status != "paid" ||
		detail.PaymentMethod == nil || *detail.PaymentMethod != "atm" ||
		detail.GatewayTradeNo == nil || *detail.GatewayTradeNo != gatewayTradeNo ||
		detail.PaidAmount == nil || !detail.PaidAmount.Equal(decimal.NewFromInt(299)) ||
		detail.ReleasableAmount == nil || !detail.ReleasableAmount.Equal(decimal.RequireFromString("9.966666666666666666")) ||
		detail.ReleasedAmount != nil {
		t.Fatalf("detail = %s", resp.Data)
	}

	var logs merchant_interface.OrderLogsResponse
	h.mustDo(t, http.MethodGet, logsPath, a.token, nil, &logs)
	if len(logs.List) == 0 || logs.List[len(logs.List)-1].ToStatus != "paid" {
		t.Fatalf("logs = %+v", logs.List)
	}

	// 他人的訂單、不存在的訂單：詳情與紀錄皆回與不存在相同的 404。
	missingDetail := h.expectStatus(t, "missing detail", http.StatusNotFound, http.MethodGet, "/merchant/orders/999999999999", a.token, nil)
	missingLogs := h.expectStatus(t, "missing logs", http.StatusNotFound, http.MethodGet, "/merchant/orders/999999999999/logs", a.token, nil)
	peerDetail := h.expectStatus(t, "peer detail", http.StatusNotFound, http.MethodGet, detailPath, b.token, nil)
	peerLogs := h.expectStatus(t, "peer logs", http.StatusNotFound, http.MethodGet, logsPath, b.token, nil)
	if peerDetail.Code != missingDetail.Code || peerDetail.Message != missingDetail.Message || string(peerDetail.Data) != string(missingDetail.Data) ||
		peerLogs.Code != missingLogs.Code || peerLogs.Message != missingLogs.Message || string(peerLogs.Data) != string(missingLogs.Data) {
		t.Fatalf("peer and missing responses differ: %+v / %+v, %+v / %+v", peerDetail, missingDetail, peerLogs, missingLogs)
	}
	h.expectStatus(t, "no token", http.StatusUnauthorized, http.MethodGet, detailPath, "", nil)
	h.expectStatus(t, "no token logs", http.StatusUnauthorized, http.MethodGet, logsPath, "", nil)
	h.expectStatus(t, "bad id", http.StatusBadRequest, http.MethodGet, "/merchant/orders/abc", a.token, nil)

	// manual 訂單：付款方式與綠界交易編號為 null。
	manual, err := h.takeListing(buyer, listingA, "30")
	if err != nil {
		t.Fatal(err)
	}
	resp = h.expectStatus(t, "manual detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/merchant/orders/%d", manual.ID), a.token, nil)
	if !strings.Contains(string(resp.Data), `"paymentMethod":null`) || !strings.Contains(string(resp.Data), `"gatewayTradeNo":null`) ||
		!strings.Contains(string(resp.Data), `"paidAmount":null`) {
		t.Fatalf("manual detail = %s", resp.Data)
	}
}

// TestAppAndMerchantConfirmReleaseOnce App 與商家端並發放行同一訂單：只成功一次，放行與退回各一次，帳務一致。
func TestAppAndMerchantConfirmReleaseOnce(t *testing.T) {
	h := newBizHarness(t)
	a := h.newActiveMerchant(t, "1000")
	buyer := h.newAppUser(t)
	listingA := h.createListing(t, a, "100")

	for round := 0; round < 3; round++ {
		orderID, _ := h.paidECPayOrder(t, buyer, listingA)
		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make([]bool, 8)
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				if i%2 == 0 {
					results[i] = h.orderSvc.Confirm(context.Background(), a.appUserID, orderID) == nil
					return
				}
				status, _ := h.do(t, http.MethodPut, fmt.Sprintf("/merchant/orders/%d/confirm", orderID), a.token, nil)
				results[i] = status == http.StatusOK
			}(i)
		}
		close(start)
		wg.Wait()
		ok := 0
		for _, r := range results {
			if r {
				ok++
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: successful confirms = %d", round, ok)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM escrow_records WHERE order_id = $1 AND action = 'release' AND amount = 9.966666666666666666`, orderID); n != 1 {
			t.Fatalf("round %d: release records = %d", round, n)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM escrow_records WHERE order_id = $1 AND action = 'refund' AND amount = 0.033333333333333334`, orderID); n != 1 {
			t.Fatalf("round %d: refund records = %d", round, n)
		}
		if n := h.count(t, `SELECT COUNT(*) FROM wallet_ledgers WHERE ref_order_no = (SELECT order_no FROM orders WHERE id = $1)
			AND type = 'transfer_in'`, orderID); n != 1 {
			t.Fatalf("round %d: transfers = %d", round, n)
		}
	}

	released := decimal.RequireFromString("9.966666666666666666").Mul(decimal.NewFromInt(3))
	returned := decimal.RequireFromString("0.033333333333333334").Mul(decimal.NewFromInt(3))
	h.requireBalance(t, "buyer", buyer, released.String(), "0")
	h.requireBalance(t, "merchant", a.appUserID, "900", decimal.NewFromInt(100).Sub(released).String())
	if st := h.listingState(t, listingA); !decimal.RequireFromString(st.Remaining).Equal(decimal.NewFromInt(70).Add(returned)) || st.Status != "active" {
		t.Fatalf("listing = %+v", st)
	}

	// 後台掛單列表的成交數量為實際放行數量。
	for offset := int64(0); ; offset += 100 {
		page, err := h.backendAdmin.ListListings(context.Background(), backend_interface.BackendListListingsRequest{Status: "active", Limit: 100, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.List {
			if item.ID == listingA {
				if !item.FilledAmount.Equal(released) {
					t.Fatalf("filled amount = %s, want %s", item.FilledAmount, released)
				}
				return
			}
		}
		if len(page.List) < 100 {
			t.Fatal("listing not found in backend list")
		}
	}
}
