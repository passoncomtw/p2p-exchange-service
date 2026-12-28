//go:build nile

// 以 Nile 測試網的真實節點驗證專屬地址充值的讀鏈、固化收據驗證與入帳（#25）。
//
// 只讀取鏈上既有交易，不需要錢包與私鑰：自 USDT 合約最近的轉帳事件挑一個收款地址，當作會員的專屬地址。
// 執行方式：TEST_DATABASE_DSN=... go test -tags nile -run TestNile ./cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/
package cryptodeposit_service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/pkg/tron"
)

const (
	nileNodeURL      = "https://nile.trongrid.io"
	nileUSDTContract = "TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"
	// nileMaxTransfers 一個候選地址在回看範圍內的轉入筆數上限，避免挑到大量轉帳的地址而觸發節點限流。
	nileMaxTransfers = 5
)

// nileContractEvent TronGrid 合約事件清單中的 Transfer 事件。
type nileContractEvent struct {
	TransactionID string `json:"transaction_id"`
	Timestamp     int64  `json:"block_timestamp"`
	Result        struct {
		To    string `json:"to"`
		Value string `json:"value"`
	} `json:"result"`
}

func nileRecentTransfers(t *testing.T) []nileContractEvent {
	t.Helper()
	url := fmt.Sprintf("%s/v1/contracts/%s/events?event_name=Transfer&only_confirmed=true&limit=100", nileNodeURL, nileUSDTContract)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key := os.Getenv("TRON_GRID_API_KEY"); key != "" {
		req.Header.Set("TRON-PRO-API-KEY", key)
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("query Nile contract events: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		Data []nileContractEvent `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("Nile contract events: status=%d err=%v", resp.StatusCode, err)
	}
	return body.Data
}

// parseEventAddress 事件清單的地址為 0x 開頭的 20 位元組十六進位，補上 Tron 前綴 41。
func parseEventAddress(t *testing.T, address string) []byte {
	t.Helper()
	if body, ok := strings.CutPrefix(address, "0x"); ok {
		address = "41" + body
	}
	raw, err := tron.ParseAddress(address)
	if err != nil {
		t.Fatalf("parse recipient %q: %v", address, err)
	}
	return raw
}

// nileDeposit 一個真實收款地址與其在回看範圍內的轉入清單。
type nileDeposit struct {
	address   string
	raw       []byte
	since     int64
	transfers []tron.TRC20Transfer
}

// findNileDeposit 自最近的轉帳挑出收款地址，並以正式的清單查詢取得其轉入。
func findNileDeposit(t *testing.T, client *tron.Client) nileDeposit {
	t.Helper()
	seen := map[string]bool{}
	for _, event := range nileRecentTransfers(t) {
		if seen[event.Result.To] || event.Result.Value == "0" {
			continue
		}
		seen[event.Result.To] = true
		raw := parseEventAddress(t, event.Result.To)
		address, err := tron.BytesToTronBase58(raw)
		if err != nil {
			t.Fatal(err)
		}
		transfers, err := client.GetIncomingTRC20Transfers(context.Background(), address, nileUSDTContract, event.Timestamp)
		if err != nil {
			t.Fatalf("list incoming transfers of %s: %v", address, err)
		}
		if len(transfers) > 0 && len(transfers) <= nileMaxTransfers {
			return nileDeposit{address: address, raw: raw, since: event.Timestamp, transfers: transfers}
		}
	}
	t.Fatal("no recent Nile USDT transfer suitable for the test")
	return nileDeposit{}
}

// TestNileDepositCredited 真實節點上的 USDT 轉入：以固化收據的金額入帳、流水可追溯交易雜湊、多輪掃描不重複入帳。
// 專屬地址由 xpub 派生，無法指定為鏈上既有的收款地址，因此自單一地址的處理函式開始執行；派生核對由假節點的測試涵蓋。
func TestNileDepositCredited(t *testing.T) {
	h := newAddressScanHarness(t)
	h.client = tron.NewClient(nileNodeURL, os.Getenv("TRON_GRID_API_KEY"))
	contract, err := tron.ParseAddress(nileUSDTContract)
	if err != nil {
		t.Fatal(err)
	}
	deposit := findNileDeposit(t, h.client)
	row := &entity.CryptoDepositAddressScan{UserID: h.newUser(), Address: deposit.address}

	scan := func() int64 {
		return nextScanCursor(deposit.since, deposit.transfers, func(tx tron.TRC20Transfer) error {
			return h.runner.processAddressTransfer(context.Background(), h.client, contract, deposit.raw, row, tx.TransactionID)
		})
	}

	if next := scan(); next <= deposit.since {
		t.Fatalf("cursor = %d, want later than %d (a transfer was not processed)", next, deposit.since)
	}

	txIDs := map[string]bool{}
	for _, tx := range deposit.transfers {
		txIDs[tx.TransactionID] = true
	}
	want := decimal.Zero
	for txID := range txIDs {
		info, found, err := h.client.GetSolidTransactionInfo(context.Background(), txID)
		if err != nil || !found {
			t.Fatalf("solid receipt of %s: found=%v err=%v", txID, found, err)
		}
		amount := tron.USDTFromSunInt(info.TRC20TransfersTo(contract, deposit.raw).Amount)
		want = want.Add(amount)
		if n := h.count(`SELECT COUNT(*) FROM crypto_deposits d
			JOIN wallet_ledgers l ON l.ref_order_no = d.order_no AND l.tx_hash = d.tx_hash AND l.type = 'crypto_deposit'
			WHERE d.user_id = $1 AND d.tx_hash = $2 AND d.deposit_address = $3 AND d.status = 'confirmed' AND l.amount = $4::numeric`,
			row.UserID, txID, deposit.address, amount.String()); n != 1 {
			t.Fatalf("traceable deposits of %s = %d, want 1", txID, n)
		}
		t.Logf("credited %s USDT, tx %s", amount, txID)
	}
	if !want.IsPositive() {
		t.Fatalf("expected amount = %s, want positive", want)
	}
	h.assertFunds(row.UserID, want.String(), int64(len(txIDs)))

	scan()
	h.assertFunds(row.UserID, want.String(), int64(len(txIDs)))
}

// TestNileScanRound 正式掃描流程對真實節點執行兩輪：新配發的地址沒有轉入時不入帳，且游標正常寫入。
func TestNileScanRound(t *testing.T) {
	h := newAddressScanHarness(t)
	h.client = tron.NewClient(nileNodeURL, os.Getenv("TRON_GRID_API_KEY"))
	h.cfg.Tron.USDTContractAddress = nileUSDTContract
	uid, address, _ := h.newDepositor()

	for round := 1; round <= 2; round++ {
		h.scan()
		if _, ok := h.cursor(address); !ok {
			t.Fatalf("round %d: scan cursor not saved, node query failed", round)
		}
	}
	h.assertFunds(uid, "0", 0)
}
