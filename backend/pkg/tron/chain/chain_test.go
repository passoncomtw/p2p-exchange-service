package chain_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/shopspring/decimal"

	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/chain"
	"p2p-exchange/pkg/tron/trontest"
)

// testAccount 以固定私鑰產生的轉出帳戶（僅供測試）。
func testAccount(t *testing.T, seed byte) (chain.Account, []byte) {
	t.Helper()
	key := bytes.Repeat([]byte{seed}, 32)
	addr := tron.PublicKeyToTronAddress(secp256k1.PrivKeyFromBytes(key).PubKey())
	b58, err := tron.BytesToTronBase58(addr)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Account{Address: b58, PrivateKeyHex: hex.EncodeToString(key)}, addr
}

func newService(t *testing.T, node *trontest.Node) *chain.Service {
	t.Helper()
	svc, err := chain.New(chain.Config{Network: chain.NetworkNile, Endpoint: node.URL})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestNewResolvesEndpoints(t *testing.T) {
	tests := []struct {
		name     string
		cfg      chain.Config
		endpoint string
		usdt     string
	}{
		{"nile 預設", chain.Config{Network: chain.NetworkNile}, chain.NileEndpoint, chain.NileUSDTContract},
		{"nile 自訂端點", chain.Config{Network: chain.NetworkNile, Endpoint: chain.NileExEndpoint}, chain.NileExEndpoint, chain.NileUSDTContract},
		{"主網預設", chain.Config{Network: chain.NetworkMainnet, APIKey: "k"}, chain.MainnetEndpoint, chain.MainnetUSDTContract},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, err := chain.New(tt.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if svc.Endpoint() != tt.endpoint || svc.USDTContract() != tt.usdt || svc.Network() != tt.cfg.Network {
				t.Fatalf("endpoint=%s usdt=%s network=%s", svc.Endpoint(), svc.USDTContract(), svc.Network())
			}
		})
	}
}

func TestNewRejectsMismatchedConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  chain.Config
	}{
		{"nile 連主網節點", chain.Config{Network: chain.NetworkNile, Endpoint: chain.MainnetEndpoint}},
		{"主網連 nile 節點", chain.Config{Network: chain.NetworkMainnet, APIKey: "k", Endpoint: chain.NileEndpoint}},
		{"主網缺 API key", chain.Config{Network: chain.NetworkMainnet}},
		{"nile 用主網 USDT", chain.Config{Network: chain.NetworkNile, USDTContract: chain.MainnetUSDTContract}},
		{"未知網路", chain.Config{Network: "shasta"}},
		{"端點含帳密", chain.Config{Network: chain.NetworkNile, Endpoint: "https://u:p@nile.trongrid.io"}},
		{"端點不是 http(s)", chain.Config{Network: chain.NetworkNile, Endpoint: "nile.trongrid.io"}},
		{"USDT 合約格式錯誤", chain.Config{Network: chain.NetworkNile, USDTContract: "Tbad"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := chain.New(tt.cfg); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestValidateAddress(t *testing.T) {
	svc, err := chain.New(chain.Config{Network: chain.NetworkNile})
	if err != nil {
		t.Fatal(err)
	}
	if !svc.ValidateAddress(chain.MainnetUSDTContract) {
		t.Fatal("valid address rejected")
	}
	bad := chain.MainnetUSDTContract[:len(chain.MainnetUSDTContract)-1] + "u"
	for _, addr := range []string{"", "T123", bad, "41a614f803b6fd780986a42c78ec9c7f77e6ded13c"} {
		if svc.ValidateAddress(addr) {
			t.Fatalf("invalid address %q accepted", addr)
		}
	}
}

func TestBalances(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	acc, addr := testAccount(t, 0x11)
	node.SetAccount(addr, trontest.JSON(trontest.AccountJSON(12_345_678)))
	node.SetTRC20Account(acc.Address, trontest.JSON(trontest.TRC20AccountJSON(chain.NileUSDTContract, "100500000")))
	ctx := context.Background()

	trx, err := svc.TRXBalance(ctx, acc.Address)
	if err != nil || !trx.Equal(decimal.RequireFromString("12.345678")) {
		t.Fatalf("TRXBalance = %s, %v", trx, err)
	}
	usdt, err := svc.USDTBalance(ctx, acc.Address)
	if err != nil || !usdt.Equal(decimal.RequireFromString("100.5")) {
		t.Fatalf("USDTBalance = %s, %v", usdt, err)
	}
	if _, err := svc.TRXBalance(ctx, "Tbad"); err == nil {
		t.Fatal("expected invalid address error")
	}

	node.SetAccount(addr, trontest.Status(http.StatusServiceUnavailable))
	if _, err := svc.TRXBalance(ctx, acc.Address); err == nil {
		t.Fatal("expected node error")
	}
}

// broadcastRecorder 記錄假節點收到的廣播內容。
func broadcastRecorder(node *trontest.Node) *[]map[string]json.RawMessage {
	var got []map[string]json.RawMessage
	node.SetBroadcast(func(m map[string]json.RawMessage) trontest.Reply {
		got = append(got, m)
		return trontest.JSON(`{"result":true}`)
	})
	return &got
}

func TestTransferTRX(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	sent := broadcastRecorder(node)

	txID, err := svc.TransferTRX(context.Background(), from, to.Address, decimal.RequireFromString("1.5"))
	if err != nil || !tron.IsTxID(txID) {
		t.Fatalf("TransferTRX = %q, %v", txID, err)
	}
	if len(*sent) != 1 {
		t.Fatalf("broadcast count = %d", len(*sent))
	}
	var sigs []string
	_ = json.Unmarshal((*sent)[0]["signature"], &sigs)
	var gotID string
	_ = json.Unmarshal((*sent)[0]["txID"], &gotID)
	if len(sigs) != 1 || len(sigs[0]) != 130 || gotID != txID {
		t.Fatalf("broadcast txID=%s signatures=%v", gotID, sigs)
	}
}

func TestTransferTRXRefusesTamperedTx(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	_, attacker := testAccount(t, 0x33)
	sent := broadcastRecorder(node)
	node.SetCreateTx(func(req trontest.TRXTransferRequest) trontest.Reply {
		s := trontest.LegitTRXSpec(req, time.Now())
		s.To = attacker
		return trontest.TRXCreateReply(s, s)
	})

	txID, err := svc.TransferTRX(context.Background(), from, to.Address, decimal.NewFromInt(1))
	if err == nil || txID != "" {
		t.Fatalf("TransferTRX = %q, %v; want refusal", txID, err)
	}
	if len(*sent) != 0 {
		t.Fatal("tampered transaction must not be broadcast")
	}
}

func TestTransferUSDT(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	sent := broadcastRecorder(node)

	txID, err := svc.TransferUSDT(context.Background(), from, to.Address, decimal.RequireFromString("25.5"))
	if err != nil || !tron.IsTxID(txID) || len(*sent) != 1 {
		t.Fatalf("TransferUSDT = %q, %v, broadcasts=%d", txID, err, len(*sent))
	}
}

func TestTransferUSDTRefusesTamperedTx(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	sent := broadcastRecorder(node)
	node.SetTrigger(func(req trontest.TriggerRequest) trontest.Reply {
		s := trontest.LegitSpec(req, time.Now())
		s.Amount = new(big.Int).Mul(req.Amount, big.NewInt(10))
		return trontest.TriggerReply(s, s)
	})

	if txID, err := svc.TransferUSDT(context.Background(), from, to.Address, decimal.NewFromInt(1)); err == nil || txID != "" {
		t.Fatalf("TransferUSDT = %q, %v; want refusal", txID, err)
	}
	if len(*sent) != 0 {
		t.Fatal("tampered transaction must not be broadcast")
	}
}

func TestTransferRejectsBadInput(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	other, _ := testAccount(t, 0x33)
	ctx := context.Background()
	one := decimal.NewFromInt(1)

	wrongKey := chain.Account{Address: from.Address, PrivateKeyHex: other.PrivateKeyHex}
	cases := []struct {
		name   string
		from   chain.Account
		to     string
		amount decimal.Decimal
	}{
		{"私鑰與地址不符", wrongKey, to.Address, one},
		{"私鑰格式錯誤", chain.Account{Address: from.Address, PrivateKeyHex: "zz"}, to.Address, one},
		{"收款地址錯誤", from, "Tbad", one},
		{"轉給自己", from, from.Address, one},
		{"金額為 0", from, to.Address, decimal.Zero},
		{"金額為負", from, to.Address, decimal.NewFromInt(-1)},
		{"超過 6 位小數", from, to.Address, decimal.RequireFromString("0.0000001")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := svc.TransferTRX(ctx, c.from, c.to, c.amount); err == nil {
				t.Fatal("TransferTRX: expected error")
			}
			if _, err := svc.TransferUSDT(ctx, c.from, c.to, c.amount); err == nil {
				t.Fatal("TransferUSDT: expected error")
			}
		})
	}
	for _, call := range node.Calls() {
		if call == trontest.PathCreateTx || call == trontest.PathTrigger || call == trontest.PathBroadcast {
			t.Fatalf("invalid input reached the node: %s", call)
		}
	}
}

func TestBroadcastFailureStillReturnsTxID(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	from, _ := testAccount(t, 0x11)
	to, _ := testAccount(t, 0x22)
	node.SetBroadcast(func(map[string]json.RawMessage) trontest.Reply {
		return trontest.JSON(`{"result":false,"code":"SERVER_BUSY"}`)
	})

	txID, err := svc.TransferTRX(context.Background(), from, to.Address, decimal.NewFromInt(1))
	if err == nil || !tron.IsTxID(txID) {
		t.Fatalf("TransferTRX = %q, %v; want txID with error", txID, err)
	}
}

func TestTransactionStatus(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	svc := newService(t, node)
	ctx := context.Background()
	ok, failed, pending := trontest.TxID("ok"), trontest.TxID("failed"), trontest.TxID("pending")
	node.SetTxInfo(ok, trontest.JSON(trontest.SuccessInfoJSON(ok)))
	node.SetTxInfo(failed, trontest.JSON(trontest.FailedInfoJSON(failed, "REVERT")))

	for txID, want := range map[string]chain.TxStatus{ok: chain.TxConfirmed, failed: chain.TxFailed, pending: chain.TxPending} {
		got, err := svc.TransactionStatus(ctx, txID)
		if err != nil || got != want {
			t.Fatalf("TransactionStatus(%s) = %s, %v; want %s", txID, got, err, want)
		}
	}
	if _, err := svc.TransactionStatus(ctx, strings.Repeat("z", 64)); err == nil {
		t.Fatal("expected invalid txID error")
	}
}
