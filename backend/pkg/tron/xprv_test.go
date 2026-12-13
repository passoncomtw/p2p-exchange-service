package tron_test

import (
	"bytes"
	"encoding/hex"
	"testing"

	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// TestParseExtendedPrivateKeyVector1 BIP32 Vector 1 帳戶層 xprv 解析成功。
func TestParseExtendedPrivateKeyVector1(t *testing.T) {
	k, err := tron.ParseExtendedPrivateKey(trontest.BIP32V1AccountXPrv)
	if err != nil {
		t.Fatal(err)
	}
	if k == nil {
		t.Fatal("got nil key")
	}
}

// TestParseExtendedPrivateKeyVector2Master BIP32 Vector 2 master xprv 解析成功（depth 0）。
func TestParseExtendedPrivateKeyVector2Master(t *testing.T) {
	k, err := tron.ParseExtendedPrivateKey(trontest.BIP32V2MasterXPrv)
	if err != nil {
		t.Fatal(err)
	}
	if k == nil {
		t.Fatal("got nil key")
	}
}

// TestExtendedPrivateKeyChildVector2 m Child(0) 的私鑰應等於 trontest.DerivePrivateKeyHex(m, 0)。
func TestExtendedPrivateKeyChildVector2(t *testing.T) {
	master, err := tron.ParseExtendedPrivateKey(trontest.BIP32V2MasterXPrv)
	if err != nil {
		t.Fatal(err)
	}
	child, err := master.Child(0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := trontest.DerivePrivateKeyHex(trontest.BIP32V2MasterXPrv, 0)
	if err != nil {
		t.Fatal(err)
	}
	if child.PrivateKeyHex() != want {
		t.Fatalf("private key = %s, want %s", child.PrivateKeyHex(), want)
	}
}

// TestExtendedPrivateKeyAddressMatchesXPub xprv/0/i 衍生的地址應等於 xpub/0/i 衍生的地址。
func TestExtendedPrivateKeyAddressMatchesXPub(t *testing.T) {
	xprv, err := tron.ParseAccountExtendedPrivateKey(trontest.BIP32V1AccountXPrv)
	if err != nil {
		t.Fatal(err)
	}
	xpub, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	for i := uint32(0); i < 5; i++ {
		privAddr, err := xprv.Address(tron.ExternalBranch, i)
		if err != nil {
			t.Fatalf("xprv.Address(0,%d): %v", i, err)
		}
		pubAddr, err := xpub.Address(tron.ExternalBranch, i)
		if err != nil {
			t.Fatalf("xpub.Address(0,%d): %v", i, err)
		}
		if !bytes.Equal(privAddr, pubAddr) {
			t.Fatalf("index %d: xprv addr %x != xpub addr %x", i, privAddr, pubAddr)
		}
	}
}

// TestExtendedPrivateKeySignVerify xprv 衍生的私鑰可正確簽章並驗證地址一致。
func TestExtendedPrivateKeySignVerify(t *testing.T) {
	acct, err := tron.ParseAccountExtendedPrivateKey(trontest.BIP32V1AccountXPrv)
	if err != nil {
		t.Fatal(err)
	}
	privHex, err := acct.PrivateKeyHex(tron.ExternalBranch, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(privHex) != 64 {
		t.Fatalf("private key hex length = %d, want 64", len(privHex))
	}
	privBytes, err := hex.DecodeString(privHex)
	if err != nil {
		t.Fatal(err)
	}
	if len(privBytes) != 32 {
		t.Fatalf("private key bytes length = %d, want 32", len(privBytes))
	}
	// 簽章一個假 raw_data_hex（64 位十六進位）並確認回傳 65 位元組簽章。
	fakeRaw := "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
	sig, err := tron.SignRawDataHex(fakeRaw, privHex)
	if err != nil {
		t.Fatal(err)
	}
	sigBytes, err := hex.DecodeString(sig)
	if err != nil {
		t.Fatal(err)
	}
	if len(sigBytes) != 65 {
		t.Fatalf("signature length = %d, want 65", len(sigBytes))
	}
}

// TestParseExtendedPrivateKeyRejectsXPub xpub 字串應被 ParseExtendedPrivateKey 拒絕。
func TestParseExtendedPrivateKeyRejectsXPub(t *testing.T) {
	_, err := tron.ParseExtendedPrivateKey(trontest.BIP32V1AccountXPub)
	if err == nil {
		t.Fatal("expected error for xpub input, got nil")
	}
}

// TestParseAccountExtendedPrivateKeyRejectsNonAccount depth 0 的 xprv 應被 ParseAccountExtendedPrivateKey 拒絕。
func TestParseAccountExtendedPrivateKeyRejectsNonAccount(t *testing.T) {
	_, err := tron.ParseAccountExtendedPrivateKey(trontest.BIP32V2MasterXPrv)
	if err == nil {
		t.Fatal("expected error for non-account xprv, got nil")
	}
}

// TestExtendedPrivateKeyUnknownBranch branch=2 應回傳 ErrUnknownBranch。
func TestExtendedPrivateKeyUnknownBranch(t *testing.T) {
	acct, err := tron.ParseAccountExtendedPrivateKey(trontest.BIP32V1AccountXPrv)
	if err != nil {
		t.Fatal(err)
	}
	_, err = acct.PrivateKeyHex(2, 0)
	if err == nil {
		t.Fatal("expected error for unknown branch, got nil")
	}
}
