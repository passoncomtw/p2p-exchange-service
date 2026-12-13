package tron_test

import (
	"context"
	"encoding/hex"
	"math/big"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

type trxFixture struct {
	owner, to, other []byte
	amount           int64
	now              time.Time
}

func newTRXFixture() trxFixture {
	owner, _ := trontest.Address(0x01)
	to, _ := trontest.Address(0x02)
	other, _ := trontest.Address(0x03)
	return trxFixture{owner: owner, to: to, other: other, amount: 1_500_000, now: time.Now()}
}

func (f trxFixture) spec() trontest.TRXTransferSpec {
	return trontest.TRXTransferSpec{
		Owner: f.owner, To: f.to, Amount: f.amount,
		Expiration: f.now.Add(time.Minute).UnixMilli(), Timestamp: f.now.UnixMilli(),
	}
}

func (f trxFixture) expect() tron.TRXTransferExpectation {
	return tron.TRXTransferExpectation{
		Owner: f.owner, To: f.to, AmountSun: f.amount, Now: f.now, MaxExpirationAhead: 10 * time.Minute,
	}
}

func TestVerifyUnsignedTRXTransferAcceptsLegitTx(t *testing.T) {
	f := newTRXFixture()
	s := f.spec()
	tx := trontest.TRXTransactionJSON(s, s)
	v, err := tron.VerifyUnsignedTRXTransfer(unsigned(t, tx), f.expect())
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v.TxID != tx["txID"] || v.RawDataHex != tx["raw_data_hex"] || v.Expiration.UnixMilli() != s.Expiration {
		t.Fatalf("verified = %+v", v)
	}
}

func TestVerifyUnsignedTRXTransferRejects(t *testing.T) {
	f := newTRXFixture()
	tests := []struct {
		name  string
		build func() map[string]any
	}{
		{"txID 不等於 sha256(raw_data_hex)", func() map[string]any {
			tx := trontest.TRXTransactionJSON(f.spec(), f.spec())
			tx["txID"] = trontest.TxID("other")
			return tx
		}},
		{"raw_data_hex 收款方被竄改（JSON 正確、txID 相符）", func() map[string]any {
			h := f.spec()
			h.To = f.other
			return trontest.TRXTransactionJSON(f.spec(), h)
		}},
		{"raw_data_hex 金額被竄改（JSON 正確、txID 相符）", func() map[string]any {
			h := f.spec()
			h.Amount = f.amount * 100
			return trontest.TRXTransactionJSON(f.spec(), h)
		}},
		{"JSON 金額與 raw_data_hex 不一致", func() map[string]any {
			j := f.spec()
			j.Amount = 1
			return trontest.TRXTransactionJSON(j, f.spec())
		}},
		{"轉出方不符", func() map[string]any {
			s := f.spec()
			s.Owner = f.other
			return trontest.TRXTransactionJSON(s, s)
		}},
		{"帶 fee_limit", func() map[string]any {
			s := f.spec()
			s.FeeLimit = 1
			return trontest.TRXTransactionJSON(s, s)
		}},
		{"expiration 已過", func() map[string]any {
			s := f.spec()
			s.Expiration = f.now.Add(-time.Second).UnixMilli()
			return trontest.TRXTransactionJSON(s, s)
		}},
		{"expiration 過遠", func() map[string]any {
			s := f.spec()
			s.Expiration = f.now.Add(11 * time.Minute).UnixMilli()
			return trontest.TRXTransactionJSON(s, s)
		}},
		{"合約不是 TransferContract", func() map[string]any {
			s := trontest.TriggerSpec{Owner: f.owner, Contract: f.other, To: f.to, Amount: big.NewInt(f.amount),
				Expiration: f.now.Add(time.Minute).UnixMilli(), Timestamp: f.now.UnixMilli()}
			return trontest.TransactionJSON(s, s)
		}},
		{"JSON 多出未知欄位", func() map[string]any {
			tx := trontest.TRXTransactionJSON(f.spec(), f.spec())
			tx["raw_data"].(map[string]any)["data"] = "00"
			return tx
		}},
		{"raw_data_hex 兩個合約", func() map[string]any {
			tx := trontest.TRXTransactionJSON(f.spec(), f.spec())
			raw, _ := hex.DecodeString(tx["raw_data_hex"].(string))
			return rehash(tx, appendSecondContract(t, raw))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tron.VerifyUnsignedTRXTransfer(unsigned(t, tt.build()), f.expect()); err == nil {
				t.Fatal("expected verification failure")
			}
		})
	}

	t.Run("期望金額為 0", func(t *testing.T) {
		s := f.spec()
		s.Amount = 0
		want := f.expect()
		want.AmountSun = 0
		if _, err := tron.VerifyUnsignedTRXTransfer(unsigned(t, trontest.TRXTransactionJSON(s, s)), want); err == nil {
			t.Fatal("expected verification failure")
		}
	})
}

func TestTRXUnitConversion(t *testing.T) {
	if got := tron.TRXFromSun(1_500_000); !got.Equal(decimal.RequireFromString("1.5")) {
		t.Fatalf("TRXFromSun = %s", got)
	}
	sun, err := tron.TRXToSun(decimal.RequireFromString("2.000001"))
	if err != nil || sun != 2_000_001 {
		t.Fatalf("TRXToSun = %d, %v", sun, err)
	}
	if _, err := tron.TRXToSun(decimal.RequireFromString("0.0000001")); err == nil {
		t.Fatal("expected error for more than 6 decimals")
	}
	if _, err := tron.TRXToSun(decimal.RequireFromString("1e20")); err == nil {
		t.Fatal("expected error for out of range amount")
	}
}

func TestClientTRXBalanceAndCreateTransfer(t *testing.T) {
	node := trontest.NewNode()
	defer node.Close()
	client := tron.NewClient(node.URL, "")
	owner, ownerB58 := trontest.Address(0x01)
	_, toB58 := trontest.Address(0x02)
	_, emptyB58 := trontest.Address(0x09)
	node.SetAccount(owner, trontest.JSON(trontest.AccountJSON(7_000_000)))
	ctx := context.Background()

	bal, err := client.GetTRXBalance(ctx, ownerB58)
	if err != nil || bal != 7_000_000 {
		t.Fatalf("GetTRXBalance = %d, %v", bal, err)
	}
	if bal, err := client.GetTRXBalance(ctx, emptyB58); err != nil || bal != 0 {
		t.Fatalf("GetTRXBalance(unactivated) = %d, %v", bal, err)
	}

	tx, err := client.CreateTRXTransfer(ctx, ownerB58, toB58, 1_000_000)
	if err != nil {
		t.Fatalf("CreateTRXTransfer: %v", err)
	}
	f := newTRXFixture()
	want := f.expect()
	want.AmountSun = 1_000_000
	if _, err := tron.VerifyUnsignedTRXTransfer(tx, want); err != nil {
		t.Fatalf("verify node tx: %v", err)
	}

	node.SetCreateTx(func(trontest.TRXTransferRequest) trontest.Reply {
		return trontest.JSON(`{"Error":"class org.tron.core.exception.ContractValidateException : balance is not sufficient"}`)
	})
	if _, err := client.CreateTRXTransfer(ctx, ownerB58, toB58, 1_000_000); err == nil {
		t.Fatal("expected node rejection error")
	}
	if _, err := client.CreateTRXTransfer(ctx, ownerB58, toB58, 0); err == nil {
		t.Fatal("expected error for non-positive amount")
	}
}
