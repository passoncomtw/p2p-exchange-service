package tron_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/sha3"
	"google.golang.org/protobuf/encoding/protowire"

	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// ---------- 地址與事件格式的固定測試向量 ----------

// TestAddressVectors 主網 USDT 合約地址的 Base58 與十六進位對照為公開的固定值。
func TestAddressVectors(t *testing.T) {
	const base58 = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	const hexAddr = "41a614f803b6fd780986a42c78ec9c7f77e6ded13c"

	b, err := tron.TronBase58ToBytes(base58)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(b) != hexAddr {
		t.Fatalf("decode %s = %x, want %s", base58, b, hexAddr)
	}
	enc, err := tron.BytesToTronBase58(b)
	if err != nil || enc != base58 {
		t.Fatalf("encode = %q, %v; want %s", enc, err, base58)
	}
	parsed, err := tron.ParseAddress(hexAddr)
	if err != nil || hex.EncodeToString(parsed) != hexAddr {
		t.Fatalf("ParseAddress(hex) = %x, %v", parsed, err)
	}

	for _, bad := range []string{
		"TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6u",       // checksum 錯誤
		base58 + "1",                               // 多出字元
		"a614f803b6fd780986a42c78ec9c7f77e6ded13c", // 少了 41 前綴
		"",
	} {
		if _, err := tron.ParseAddress(bad); err == nil {
			t.Fatalf("ParseAddress(%q) should fail", bad)
		}
	}
}

// TestTransferEventTopicVector Transfer 事件 topic 必須等於 keccak256("Transfer(address,address,uint256)")。
func TestTransferEventTopicVector(t *testing.T) {
	for sig, want := range map[string]string{
		"Transfer(address,address,uint256)": tron.TransferEventTopic,
		"Approval(address,address,uint256)": trontest.ApprovalEventTopic,
	} {
		h := sha3.NewLegacyKeccak256()
		h.Write([]byte(sig))
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			t.Fatalf("keccak256(%s) = %s, want %s", sig, got, want)
		}
	}
}

// TestTRC20TransfersToFixedVector 以節點實際格式的收據（合約地址不帶 41 前綴、topic 為 32 位元組）解出金額與轉出方。
func TestTRC20TransfersToFixedVector(t *testing.T) {
	const receipt = `{"id":"` + "aa" + `","receipt":{"result":"SUCCESS"},"log":[{
		"address":"a614f803b6fd780986a42c78ec9c7f77e6ded13c",
		"topics":["ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef",
		          "0000000000000000000000001111111111111111111111111111111111111111",
		          "0000000000000000000000002222222222222222222222222222222222222222"],
		"data":"0000000000000000000000000000000000000000000000000000000000bc614e"}]}`
	var info tron.TransactionInfo
	if err := json.Unmarshal([]byte(receipt), &info); err != nil {
		t.Fatal(err)
	}
	contract, _ := tron.ParseAddress("41a614f803b6fd780986a42c78ec9c7f77e6ded13c")
	to, _ := trontest.Address(0x22)
	from, _ := trontest.Address(0x11)

	if !info.Succeeded() || info.Failed() {
		t.Fatal("receipt should be successful")
	}
	credit := info.TRC20TransfersTo(contract, to)
	if credit.Events != 1 || credit.Amount.Int64() != 12345678 || hex.EncodeToString(credit.From) != hex.EncodeToString(from) {
		t.Fatalf("credit = %+v", credit)
	}
}

func TestTRC20TransfersToFiltersEvents(t *testing.T) {
	contract, _ := trontest.Address(0xc0)
	other, _ := trontest.Address(0xc1)
	platform, _ := trontest.Address(0x22)
	stranger, _ := trontest.Address(0x33)
	sender, _ := trontest.Address(0x11)
	amt := big.NewInt(1_500_000)

	malformedData := trontest.TransferLog(contract, sender, platform, amt)
	malformedData.Data = malformedData.Data[:62]
	dirtyTopic := trontest.TransferLog(contract, sender, platform, amt)
	dirtyTopic.Topics[2] = "ff" + dirtyTopic.Topics[2][2:]
	prefixed := trontest.TransferLog(contract, sender, platform, big.NewInt(2_250_000))
	prefixed.Address = "41" + prefixed.Address

	tests := []struct {
		name   string
		logs   []tron.EventLog
		want   int64
		events int
	}{
		{"Approval 不算", []tron.EventLog{trontest.ApprovalLog(contract, sender, platform, amt)}, 0, 0},
		{"錯誤合約", []tron.EventLog{trontest.TransferLog(other, sender, platform, amt)}, 0, 0},
		{"錯誤收款方", []tron.EventLog{trontest.TransferLog(contract, sender, stranger, amt)}, 0, 0},
		{"data 長度錯誤", []tron.EventLog{malformedData}, 0, 0},
		{"topic 高位非零", []tron.EventLog{dirtyTopic}, 0, 0},
		{"金額為零", []tron.EventLog{trontest.TransferLog(contract, sender, platform, big.NewInt(0))}, 0, 0},
		{"兩筆加總（含 41 前綴合約地址）", []tron.EventLog{
			trontest.TransferLog(contract, sender, platform, amt),
			trontest.TransferLog(contract, sender, stranger, amt),
			prefixed,
		}, 3_750_000, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := tron.TransactionInfo{Log: tt.logs}
			info.Receipt.Result = "SUCCESS"
			got := info.TRC20TransfersTo(contract, platform)
			if got.Amount.Int64() != tt.want || got.Events != tt.events {
				t.Fatalf("got amount=%s events=%d, want %d/%d", got.Amount, got.Events, tt.want, tt.events)
			}
		})
	}
}

func TestTransactionInfoOutcome(t *testing.T) {
	tests := []struct {
		json              string
		succeeded, failed bool
	}{
		{`{"receipt":{"result":"SUCCESS"}}`, true, false},
		{`{"result":"FAILED","receipt":{"result":"REVERT"}}`, false, true},
		{`{"result":"FAILED","receipt":{"result":"SUCCESS"}}`, false, true},
		{`{"receipt":{"result":"OUT_OF_ENERGY"}}`, false, true},
		{`{"receipt":{}}`, false, false},
	}
	for _, tt := range tests {
		var info tron.TransactionInfo
		if err := json.Unmarshal([]byte(tt.json), &info); err != nil {
			t.Fatal(err)
		}
		if info.Succeeded() != tt.succeeded || info.Failed() != tt.failed {
			t.Fatalf("%s: succeeded=%v failed=%v", tt.json, info.Succeeded(), info.Failed())
		}
	}
}

// ---------- 未簽章交易驗證 ----------

type verifyFixture struct {
	owner, contract, to, other []byte
	amount                     *big.Int
	now                        time.Time
}

func newVerifyFixture() verifyFixture {
	owner, _ := trontest.Address(0x01)
	contract, _ := trontest.Address(0xc0)
	to, _ := trontest.Address(0x02)
	other, _ := trontest.Address(0x03)
	return verifyFixture{owner: owner, contract: contract, to: to, other: other,
		amount: big.NewInt(25_000_000), now: time.Now()}
}

func (f verifyFixture) spec() trontest.TriggerSpec {
	return trontest.TriggerSpec{
		Owner: f.owner, Contract: f.contract, To: f.to, Amount: f.amount,
		FeeLimit: tron.TRC20TransferFeeLimitSun, Expiration: f.now.Add(time.Minute).UnixMilli(), Timestamp: f.now.UnixMilli(),
	}
}

func (f verifyFixture) expect() tron.TRC20TransferExpectation {
	return tron.TRC20TransferExpectation{
		Owner: f.owner, Contract: f.contract, To: f.to, Amount: f.amount,
		MaxFeeLimit: tron.TRC20TransferFeeLimitSun, Now: f.now, MaxExpirationAhead: 10 * time.Minute,
	}
}

func unsigned(t *testing.T, tx map[string]any) *tron.UnsignedTx {
	t.Helper()
	b, err := json.Marshal(tx)
	if err != nil {
		t.Fatal(err)
	}
	return &tron.UnsignedTx{JSON: b}
}

func TestVerifyUnsignedTRC20TransferAcceptsLegitTx(t *testing.T) {
	f := newVerifyFixture()
	s := f.spec()
	tx := trontest.TransactionJSON(s, s)
	v, err := tron.VerifyUnsignedTRC20Transfer(unsigned(t, tx), f.expect())
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v.TxID != tx["txID"] || v.RawDataHex != tx["raw_data_hex"] || v.Expiration.UnixMilli() != s.Expiration {
		t.Fatalf("verified = %+v", v)
	}
}

func TestVerifyUnsignedTRC20TransferRejects(t *testing.T) {
	f := newVerifyFixture()
	tests := []struct {
		name  string
		build func() map[string]any
	}{
		{"txID 不等於 sha256(raw_data_hex)", func() map[string]any {
			tx := trontest.TransactionJSON(f.spec(), f.spec())
			tx["txID"] = trontest.TxID("other")
			return tx
		}},
		{"raw_data_hex 收款方被竄改（JSON 正確、txID 相符）", func() map[string]any {
			h := f.spec()
			h.To = f.other
			return trontest.TransactionJSON(f.spec(), h)
		}},
		{"raw_data_hex 金額被竄改（JSON 正確、txID 相符）", func() map[string]any {
			h := f.spec()
			h.Amount = big.NewInt(99_000_000)
			return trontest.TransactionJSON(f.spec(), h)
		}},
		{"JSON 收款方與 raw_data_hex 不一致", func() map[string]any {
			j := f.spec()
			j.To = f.other
			return trontest.TransactionJSON(j, f.spec())
		}},
		{"轉出方不是熱錢包", func() map[string]any {
			s := f.spec()
			s.Owner = f.other
			return trontest.TransactionJSON(s, s)
		}},
		{"合約不是 USDT", func() map[string]any {
			s := f.spec()
			s.Contract = f.other
			return trontest.TransactionJSON(s, s)
		}},
		{"call_value 不為 0", func() map[string]any {
			s := f.spec()
			s.CallValue = 1
			return trontest.TransactionJSON(s, s)
		}},
		{"fee_limit 超過上限", func() map[string]any {
			s := f.spec()
			s.FeeLimit = tron.TRC20TransferFeeLimitSun + 1
			return trontest.TransactionJSON(s, s)
		}},
		{"expiration 已過", func() map[string]any {
			s := f.spec()
			s.Expiration = f.now.Add(-time.Second).UnixMilli()
			return trontest.TransactionJSON(s, s)
		}},
		{"expiration 過遠", func() map[string]any {
			s := f.spec()
			s.Expiration = f.now.Add(11 * time.Minute).UnixMilli()
			return trontest.TransactionJSON(s, s)
		}},
		{"raw_data 帶 memo", func() map[string]any {
			s := f.spec()
			s.Memo = []byte("x")
			return trontest.TransactionJSON(s, s)
		}},
		{"raw_data_hex 帶 memo（JSON 不帶）", func() map[string]any {
			h := f.spec()
			h.Memo = []byte("x")
			return trontest.TransactionJSON(f.spec(), h)
		}},
		{"JSON 多出未知欄位", func() map[string]any {
			tx := trontest.TransactionJSON(f.spec(), f.spec())
			tx["raw_data"].(map[string]any)["auths"] = []any{}
			return tx
		}},
		{"raw_data_hex 重複欄位", func() map[string]any {
			tx := trontest.TransactionJSON(f.spec(), f.spec())
			// 在尾端追加第二個 fee_limit（欄位 18，varint 1）：解析器採最後一個值的節點會看到不同內容。
			raw, _ := hex.DecodeString(tx["raw_data_hex"].(string))
			raw = append(raw, 0x90, 0x01, 0x01)
			return rehash(tx, raw)
		}},
		{"raw_data_hex 兩個合約", func() map[string]any {
			tx := trontest.TransactionJSON(f.spec(), f.spec())
			raw, _ := hex.DecodeString(tx["raw_data_hex"].(string))
			return rehash(tx, appendSecondContract(t, raw))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tron.VerifyUnsignedTRC20Transfer(unsigned(t, tt.build()), f.expect())
			if err == nil {
				t.Fatal("expected verification failure")
			}
			t.Log(err)
		})
	}
}

// appendSecondContract 把 raw 中的 contract 欄位（11）再附加一次。
func appendSecondContract(t *testing.T, raw []byte) []byte {
	t.Helper()
	b := raw
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			t.Fatal(protowire.ParseError(n))
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			t.Fatal(protowire.ParseError(m))
		}
		if num == 11 {
			v, _ := protowire.ConsumeBytes(b)
			out := protowire.AppendTag(append([]byte{}, raw...), 11, protowire.BytesType)
			return protowire.AppendBytes(out, v)
		}
		b = b[m:]
	}
	t.Fatal("contract field not found")
	return nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// rehash 以新的 raw_data_hex 取代並重算 txID（模擬竄改者讓 txID 仍等於 sha256(hex)）。
func rehash(tx map[string]any, raw []byte) map[string]any {
	tx["raw_data_hex"] = hex.EncodeToString(raw)
	sum := sha256Hex(raw)
	tx["txID"] = sum
	return tx
}

// ---------- HTTP 用戶端 ----------

func TestClientTreatsNon2xxAsError(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	client := tron.NewClient(node.URL, "")
	txID := trontest.TxID("a")

	for _, code := range []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
		node.SetTxInfo(txID, trontest.Status(code))
		_, _, err := client.GetSolidTransactionInfo(context.Background(), txID)
		var statusErr *tron.HTTPStatusError
		if !errors.As(err, &statusErr) || statusErr.StatusCode != code {
			t.Fatalf("status %d: err = %v", code, err)
		}
	}

	node.SetListReply(&trontest.Reply{Status: http.StatusTooManyRequests, Body: `{"success":true,"data":[]}`})
	if _, err := client.GetIncomingTRC20Transfers(context.Background(), "T", "C", 0); err == nil {
		t.Fatal("list with 429 must fail")
	}
	node.SetSolidHead(trontest.Status(http.StatusServiceUnavailable))
	if _, err := client.GetSolidNowBlock(context.Background()); err == nil {
		t.Fatal("solid head with 503 must fail")
	}
}

func TestClientSolidLookups(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	client := tron.NewClient(node.URL, "")
	txID := trontest.TxID("b")

	if _, found, err := client.GetSolidTransactionInfo(context.Background(), txID); err != nil || found {
		t.Fatalf("empty object: found=%v err=%v", found, err)
	}
	node.SetTxInfo(txID, trontest.JSON(trontest.SuccessInfoJSON(trontest.TxID("other"))))
	if _, _, err := client.GetSolidTransactionInfo(context.Background(), txID); err == nil {
		t.Fatal("mismatched id must fail")
	}
	node.SetTxInfo(txID, trontest.JSON(`not json`))
	if _, _, err := client.GetSolidTransactionInfo(context.Background(), txID); err == nil {
		t.Fatal("non-JSON must fail")
	}
	if _, _, err := client.GetSolidTransactionInfo(context.Background(), "../wallet"); err == nil {
		t.Fatal("invalid txID must fail without request")
	}

	node.SetTx(txID, trontest.JSON(trontest.TxJSON(txID, "000003e9")))
	tx, found, err := client.GetSolidTransaction(context.Background(), txID)
	if err != nil || !found {
		t.Fatalf("GetSolidTransaction: found=%v err=%v", found, err)
	}
	if memo, err := tx.Memo(); err != nil || memo != "000003e9" {
		t.Fatalf("memo = %q, %v", memo, err)
	}
}

func TestClientFollowsAllListPages(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	client := tron.NewClient(node.URL, "")
	node.SetTransferPages(
		[]tron.TRC20Transfer{{TransactionID: "1", BlockTimestamp: 10}, {TransactionID: "2", BlockTimestamp: 11}},
		[]tron.TRC20Transfer{{TransactionID: "3", BlockTimestamp: 12}},
		[]tron.TRC20Transfer{{TransactionID: "4", BlockTimestamp: 13}},
	)
	got, err := client.GetIncomingTRC20Transfers(context.Background(), "T", "C", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || node.CallCount(trontest.PathList) != 3 {
		t.Fatalf("got %d items in %d requests", len(got), node.CallCount(trontest.PathList))
	}

	node.SetListReply(&trontest.Reply{Body: `{"success":true,"data":[],"meta":{"fingerprint":"same"}}`})
	if _, err := client.GetIncomingTRC20Transfers(context.Background(), "T", "C", 0); err == nil {
		t.Fatal("repeated fingerprint must fail")
	}
}
