package tron_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"

	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// 本檔的擴充金鑰皆取自 BIP32 規格公布的測試向量（見 trontest/bip32.go）。

func mustParseXPub(t *testing.T, s string) *tron.ExtendedPublicKey {
	t.Helper()
	k, err := tron.ParseExtendedPublicKey(s)
	if err != nil {
		t.Fatalf("parse official xpub: %v", err)
	}
	return k
}

// assertSameKey 比對派生結果與官方公布的擴充公鑰（深度、子索引、chain code、公鑰）。
func assertSameKey(t *testing.T, got *tron.ExtendedPublicKey, wantXPub string) {
	t.Helper()
	want := mustParseXPub(t, wantXPub)
	if got.Depth() != want.Depth() || got.ChildNumber() != want.ChildNumber() {
		t.Fatalf("depth/child = %d/%d, want %d/%d", got.Depth(), got.ChildNumber(), want.Depth(), want.ChildNumber())
	}
	if got.ChainCode() != want.ChainCode() {
		t.Fatalf("chain code mismatch")
	}
	if !bytes.Equal(got.CompressedPublicKey(), want.CompressedPublicKey()) {
		t.Fatalf("public key = %x, want %x", got.CompressedPublicKey(), want.CompressedPublicKey())
	}
}

// TestBIP32Vector2PublicDerivation Test Vector 2：m 的 xpub 以 CKDpub 派生 m/0，等於官方公布的 m/0 xpub。
func TestBIP32Vector2PublicDerivation(t *testing.T) {
	child, err := mustParseXPub(t, trontest.BIP32V2MasterXPub).Child(0)
	if err != nil {
		t.Fatal(err)
	}
	assertSameKey(t, child, trontest.BIP32V2Child0XPub)
}

// TestBIP32Vector1PublicDerivation Test Vector 1：m/0H/1/2H 的 xpub 派生 /2/1000000000，等於官方公布值。
func TestBIP32Vector1PublicDerivation(t *testing.T) {
	account := mustParseXPub(t, trontest.BIP32V1AccountXPub)
	depth4, err := account.Child(2)
	if err != nil {
		t.Fatal(err)
	}
	assertSameKey(t, depth4, trontest.BIP32V1Depth4XPub)
	depth5, err := depth4.Child(1000000000)
	if err != nil {
		t.Fatal(err)
	}
	assertSameKey(t, depth5, trontest.BIP32V1Depth5XPub)

	if _, err := account.Child(tron.HardenedKeyStart); !errors.Is(err, tron.ErrHardenedDerivation) {
		t.Fatalf("hardened derivation err = %v, want ErrHardenedDerivation", err)
	}
}

func addressFromPrivateKeyHex(t *testing.T, privHex string) []byte {
	t.Helper()
	b, err := hex.DecodeString(privHex)
	if err != nil {
		t.Fatal(err)
	}
	return tron.PublicKeyToTronAddress(secp256k1.PrivKeyFromBytes(b).PubKey())
}

// TestBIP32PrivatePathMatchesPublicPath 同一向量以私鑰路徑（CKDpriv）派生的子私鑰所得地址，
// 與以 xpub 公鑰路徑（CKDpub）派生的地址一致。
func TestBIP32PrivatePathMatchesPublicPath(t *testing.T) {
	// 先確認測試用 CKDpriv 本身正確：m 的 xprv 派生 /0 等於官方公布的 m/0 xprv。
	gotChild0, err := trontest.DerivePrivateKeyHex(trontest.BIP32V2MasterXPrv, 0)
	if err != nil {
		t.Fatal(err)
	}
	wantChild0, err := trontest.DerivePrivateKeyHex(trontest.BIP32V2Child0XPrv)
	if err != nil {
		t.Fatal(err)
	}
	if gotChild0 != wantChild0 {
		t.Fatalf("CKDpriv m/0 mismatch with official vector")
	}

	master := mustParseXPub(t, trontest.BIP32V2MasterXPub)
	external, err := master.Child(0)
	if err != nil {
		t.Fatal(err)
	}
	account, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []uint32{0, 1, 2, 5, 999, 1000000} {
		// Test Vector 2：xpub(m)/0/i。
		priv, err := trontest.DerivePrivateKeyHex(trontest.BIP32V2MasterXPrv, 0, i)
		if err != nil {
			t.Fatal(err)
		}
		pubChild, err := external.Child(i)
		if err != nil {
			t.Fatal(err)
		}
		if want, got := addressFromPrivateKeyHex(t, priv), pubChild.TronAddress(); !bytes.Equal(got, want) {
			t.Fatalf("vector2 /0/%d address %x, want %x", i, got, want)
		}

		// Test Vector 1 帳戶層：xpub(m/0H/1/2H)/0/i 與 /1/i。
		for _, branch := range []uint32{tron.ExternalBranch, tron.InternalBranch} {
			priv, err := trontest.DerivePrivateKeyHex(trontest.BIP32V1AccountXPrv, branch, i)
			if err != nil {
				t.Fatal(err)
			}
			got, err := account.Address(branch, i)
			if err != nil {
				t.Fatal(err)
			}
			if want := addressFromPrivateKeyHex(t, priv); !bytes.Equal(got, want) {
				t.Fatalf("vector1 /%d/%d address %x, want %x", branch, i, got, want)
			}
		}
	}
}

// TestTronAddressOfPrivateKeyOne 私鑰 1 的 TRON 地址等於公開已知值（對應 EVM 0x7E5F4552091A69125d5DfCb7b8C2659029395Bdf）。
func TestTronAddressOfPrivateKeyOne(t *testing.T) {
	got := addressFromPrivateKeyHex(t, strings.Repeat("0", 63)+"1")
	if hex.EncodeToString(got) != "417e5f4552091a69125d5dfcb7b8c2659029395bdf" {
		t.Fatalf("address = %x", got)
	}
	if _, err := tron.BytesToTronBase58(got); err != nil {
		t.Fatal(err)
	}
}

// TestAccountKeyFingerprintBindsChainCode 公鑰相同、chain code 不同時，指紋與派生地址皆不同。
func TestAccountKeyFingerprintBindsChainCode(t *testing.T) {
	original, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	cc := mustParseXPub(t, trontest.BIP32V1AccountXPub).ChainCode()
	cc[0] ^= 0x01
	variantStr, err := trontest.ReplaceExtendedKeyFields(trontest.BIP32V1AccountXPub, nil, nil, nil, cc[:])
	if err != nil {
		t.Fatal(err)
	}
	variant, err := tron.ParseAccountExtendedPublicKey(variantStr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustParseXPub(t, variantStr).CompressedPublicKey(), mustParseXPub(t, trontest.BIP32V1AccountXPub).CompressedPublicKey()) {
		t.Fatal("variant must keep the same public key")
	}
	if original.KeyFingerprint() == variant.KeyFingerprint() {
		t.Fatal("fingerprint must differ when chain code differs")
	}
	if len(original.KeyFingerprint()) != 64 {
		t.Fatalf("fingerprint length = %d, want 64 hex chars", len(original.KeyFingerprint()))
	}
	a, _ := original.Address(tron.ExternalBranch, 0)
	b, _ := variant.Address(tron.ExternalBranch, 0)
	if bytes.Equal(a, b) {
		t.Fatal("address must differ when chain code differs")
	}
}

// assertNoFragment 錯誤訊息不得包含輸入的任何 8 字元片段。
func assertNoFragment(t *testing.T, msg, input string) {
	t.Helper()
	for i := 0; i+8 <= len(input); i++ {
		if strings.Contains(msg, input[i:i+8]) {
			t.Fatalf("error message leaks input fragment %q", input[i:i+8])
		}
	}
}

// TestParseExtendedPublicKeyRejectsVector5 BIP32 Test Vector 5 的無效金鑰全部拒絕，且原因分類正確。
func TestParseExtendedPublicKeyRejectsVector5(t *testing.T) {
	want := []error{
		tron.ErrExtendedKeyPrivate,   // xpub 版本但 key data 為私鑰
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyPublicKey, // 公鑰前綴 04
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyPublicKey, // 公鑰前綴 01
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyHeader,    // 深度 0 但父指紋非 0
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyHeader,    // 深度 0 但子索引非 0
		tron.ErrExtendedKeyPrivate,   // 未知版本，key data 首位元組 0x00（私鑰內容優先判定）
		tron.ErrExtendedKeyVersion,   // 未知版本
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyPrivate,   // xprv 版本
		tron.ErrExtendedKeyPublicKey, // 非曲線點
		tron.ErrExtendedKeyChecksum,  // checksum 錯誤
	}
	if len(want) != len(trontest.BIP32V5InvalidKeys) {
		t.Fatalf("vector count = %d, want %d", len(trontest.BIP32V5InvalidKeys), len(want))
	}
	for i, v := range trontest.BIP32V5InvalidKeys {
		_, err := tron.ParseExtendedPublicKey(v.Key)
		if !errors.Is(err, want[i]) {
			t.Fatalf("vector5[%d] (%s): err = %v, want %v", i, v.Reason, err, want[i])
		}
		assertNoFragment(t, err.Error(), v.Key)
		if _, err := tron.ParseAccountExtendedPublicKey(v.Key); err == nil {
			t.Fatalf("vector5[%d] accepted as account key", i)
		}
	}
}

// TestParseAccountExtendedPublicKeyRejects 帳戶層解析拒絕 xprv、tpub、ypub、深度不是 3、非硬化帳戶索引、
// 前後空白、非標準 Base58 與錯誤 checksum；錯誤訊息不含輸入片段。
func TestParseAccountExtendedPublicKeyRejects(t *testing.T) {
	derive := func(version []byte) string {
		s, err := trontest.ReplaceExtendedKeyFields(trontest.BIP32V1AccountXPub, version, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	tpub := derive([]byte{0x04, 0x35, 0x87, 0xCF})
	ypub := derive([]byte{0x04, 0x9D, 0x7C, 0xB2})
	if !strings.HasPrefix(tpub, "tpub") || !strings.HasPrefix(ypub, "ypub") {
		t.Fatalf("constructed prefixes %q %q", tpub[:4], ypub[:4])
	}
	badChecksum := trontest.BIP32V1AccountXPub[:len(trontest.BIP32V1AccountXPub)-1] + "6"

	cases := []struct {
		name  string
		input string
		want  error
	}{
		{"xprv", trontest.BIP32V1AccountXPrv, tron.ErrExtendedKeyPrivate},
		{"tpub", tpub, tron.ErrExtendedKeyVersion},
		{"ypub", ypub, tron.ErrExtendedKeyVersion},
		{"depth 0", trontest.BIP32V2MasterXPub, tron.ErrExtendedKeyNotAccount},
		{"depth 2", trontest.BIP32V1Depth2XPub, tron.ErrExtendedKeyNotAccount},
		{"depth 4", trontest.BIP32V1Depth4XPub, tron.ErrExtendedKeyNotAccount},
		{"non-hardened account index", trontest.BIP32V2NonHardenedDepth3XPub, tron.ErrExtendedKeyNotAccount},
		{"leading space", " " + trontest.BIP32V1AccountXPub, tron.ErrExtendedKeyEncoding},
		{"trailing newline", trontest.BIP32V1AccountXPub + "\n", tron.ErrExtendedKeyEncoding},
		{"extra leading 1", "1" + trontest.BIP32V1AccountXPub, tron.ErrExtendedKeyEncoding},
		{"truncated", trontest.BIP32V1AccountXPub[:len(trontest.BIP32V1AccountXPub)-2], tron.ErrExtendedKeyEncoding},
		{"invalid character", strings.Replace(trontest.BIP32V1AccountXPub, "D", "0", 1), tron.ErrExtendedKeyEncoding},
		{"bad checksum", badChecksum, tron.ErrExtendedKeyChecksum},
		{"empty", "", tron.ErrExtendedKeyEncoding},
	}
	for _, c := range cases {
		_, err := tron.ParseAccountExtendedPublicKey(c.input)
		if !errors.Is(err, c.want) {
			t.Fatalf("%s: err = %v, want %v", c.name, err, c.want)
		}
		assertNoFragment(t, err.Error(), c.input)
	}

	if _, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub); err != nil {
		t.Fatalf("official account xpub rejected: %v", err)
	}
}
