package trontest

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// BIP32 規格（bip-0032.mediawiki）公布的測試向量，只供測試使用。

// Test Vector 1。
const (
	// BIP32V1AccountXPub m/0H/1/2H（深度 3、硬化子索引）。
	BIP32V1AccountXPub = "xpub6D4BDPcP2GT577Vvch3R8wDkScZWzQzMMUm3PWbmWvVJrZwQY4VUNgqFJPMM3No2dFDFGTsxxpG5uJh7n7epu4trkrX7x7DogT5Uv6fcLW5"
	// BIP32V1AccountXPrv m/0H/1/2H 的擴充私鑰。
	BIP32V1AccountXPrv = "xprv9z4pot5VBttmtdRTWfWQmoH1taj2axGVzFqSb8C9xaxKymcFzXBDptWmT7FwuEzG3ryjH4ktypQSAewRiNMjANTtpgP4mLTj34bhnZX7UiM"
	// BIP32V1Depth2XPub m/0H/1（深度 2）。
	BIP32V1Depth2XPub = "xpub6ASuArnXKPbfEwhqN6e3mwBcDTgzisQN1wXN9BJcM47sSikHjJf3UFHKkNAWbWMiGj7Wf5uMash7SyYq527Hqck2AxYysAA7xmALppuCkwQ"
	// BIP32V1Depth4XPub m/0H/1/2H/2（深度 4）。
	BIP32V1Depth4XPub = "xpub6FHa3pjLCk84BayeJxFW2SP4XRrFd1JYnxeLeU8EqN3vDfZmbqBqaGJAyiLjTAwm6ZLRQUMv1ZACTj37sR62cfN7fe5JnJ7dh8zL4fiyLHV"
	// BIP32V1Depth5XPub m/0H/1/2H/2/1000000000。
	BIP32V1Depth5XPub = "xpub6H1LXWLaKsWFhvm6RVpEL9P4KfRZSW7abD2ttkWP3SSQvnyA8FSVqNTEcYFgJS2UaFcxupHiYkro49S8yGasTvXEYBVPamhGW6cFJodrTHy"
)

// Test Vector 2。
const (
	// BIP32V2MasterXPub m。
	BIP32V2MasterXPub = "xpub661MyMwAqRbcFW31YEwpkMuc5THy2PSt5bDMsktWQcFF8syAmRUapSCGu8ED9W6oDMSgv6Zz8idoc4a6mr8BDzTJY47LJhkJ8UB7WEGuduB"
	// BIP32V2MasterXPrv m。
	BIP32V2MasterXPrv = "xprv9s21ZrQH143K31xYSDQpPDxsXRTUcvj2iNHm5NUtrGiGG5e2DtALGdso3pGz6ssrdK4PFmM8NSpSBHNqPqm55Qn3LqFtT2emdEXVYsCzC2U"
	// BIP32V2Child0XPub m/0。
	BIP32V2Child0XPub = "xpub69H7F5d8KSRgmmdJg2KhpAK8SR3DjMwAdkxj3ZuxV27CprR9LgpeyGmXUbC6wb7ERfvrnKZjXoUmmDznezpbZb7ap6r1D3tgFxHmwMkQTPH"
	// BIP32V2Child0XPrv m/0。
	BIP32V2Child0XPrv = "xprv9vHkqa6EV4sPZHYqZznhT2NPtPCjKuDKGY38FBWLvgaDx45zo9WQRUT3dKYnjwih2yJD9mkrocEZXo1ex8G81dwSM1fwqWpWkeS3v86pgKt"
	// BIP32V2NonHardenedDepth3XPub m/0/2147483647H/1（深度 3、非硬化子索引）。
	BIP32V2NonHardenedDepth3XPub = "xpub6DF8uhdarytz3FWdA8TvFSvvAh8dP3283MY7p2V4SeE2wyWmG5mg5EwVvmdMVCQcoNJxGoWaU9DCWh89LojfZ537wTfunKau47EL2dhHKon"
)

// BIP32InvalidKey Test Vector 5 的一筆無效擴充金鑰。
type BIP32InvalidKey struct {
	Key    string
	Reason string
}

// BIP32V5InvalidKeys Test Vector 5 全部的無效擴充金鑰。
var BIP32V5InvalidKeys = []BIP32InvalidKey{
	{"xpub661MyMwAqRbcEYS8w7XLSVeEsBXy79zSzH1J8vCdxAZningWLdN3zgtU6LBpB85b3D2yc8sfvZU521AAwdZafEz7mnzBBsz4wKY5fTtTQBm", "pubkey version / prvkey mismatch"},
	{"xprv9s21ZrQH143K24Mfq5zL5MhWK9hUhhGbd45hLXo2Pq2oqzMMo63oStZzFGTQQD3dC4H2D5GBj7vWvSQaaBv5cxi9gafk7NF3pnBju6dwKvH", "prvkey version / pubkey mismatch"},
	{"xpub661MyMwAqRbcEYS8w7XLSVeEsBXy79zSzH1J8vCdxAZningWLdN3zgtU6Txnt3siSujt9RCVYsx4qHZGc62TG4McvMGcAUjeuwZdduYEvFn", "invalid pubkey prefix 04"},
	{"xprv9s21ZrQH143K24Mfq5zL5MhWK9hUhhGbd45hLXo2Pq2oqzMMo63oStZzFGpWnsj83BHtEy5Zt8CcDr1UiRXuWCmTQLxEK9vbz5gPstX92JQ", "invalid prvkey prefix 04"},
	{"xpub661MyMwAqRbcEYS8w7XLSVeEsBXy79zSzH1J8vCdxAZningWLdN3zgtU6N8ZMMXctdiCjxTNq964yKkwrkBJJwpzZS4HS2fxvyYUA4q2Xe4", "invalid pubkey prefix 01"},
	{"xprv9s21ZrQH143K24Mfq5zL5MhWK9hUhhGbd45hLXo2Pq2oqzMMo63oStZzFAzHGBP2UuGCqWLTAPLcMtD9y5gkZ6Eq3Rjuahrv17fEQ3Qen6J", "invalid prvkey prefix 01"},
	{"xprv9s2SPatNQ9Vc6GTbVMFPFo7jsaZySyzk7L8n2uqKXJen3KUmvQNTuLh3fhZMBoG3G4ZW1N2kZuHEPY53qmbZzCHshoQnNf4GvELZfqTUrcv", "zero depth with non-zero parent fingerprint"},
	{"xpub661no6RGEX3uJkY4bNnPcw4URcQTrSibUZ4NqJEw5eBkv7ovTwgiT91XX27VbEXGENhYRCf7hyEbWrR3FewATdCEebj6znwMfQkhRYHRLpJ", "zero depth with non-zero parent fingerprint"},
	{"xprv9s21ZrQH4r4TsiLvyLXqM9P7k1K3EYhA1kkD6xuquB5i39AU8KF42acDyL3qsDbU9NmZn6MsGSUYZEsuoePmjzsB3eFKSUEh3Gu1N3cqVUN", "zero depth with non-zero index"},
	{"xpub661MyMwAuDcm6CRQ5N4qiHKrJ39Xe1R1NyfouMKTTWcguwVcfrZJaNvhpebzGerh7gucBvzEQWRugZDuDXjNDRmXzSZe4c7mnTK97pTvGS8", "zero depth with non-zero index"},
	{"DMwo58pR1QLEFihHiXPVykYB6fJmsTeHvyTp7hRThAtCX8CvYzgPcn8XnmdfHGMQzT7ayAmfo4z3gY5KfbrZWZ6St24UVf2Qgo6oujFktLHdHY4", "unknown extended key version"},
	{"DMwo58pR1QLEFihHiXPVykYB6fJmsTeHvyTp7hRThAtCX8CvYzgPcn8XnmdfHPmHJiEDXkTiJTVV9rHEBUem2mwVbbNfvT2MTcAqj3nesx8uBf9", "unknown extended key version"},
	{"xprv9s21ZrQH143K24Mfq5zL5MhWK9hUhhGbd45hLXo2Pq2oqzMMo63oStZzF93Y5wvzdUayhgkkFoicQZcP3y52uPPxFnfoLZB21Teqt1VvEHx", "private key 0 not in 1..n-1"},
	{"xprv9s21ZrQH143K24Mfq5zL5MhWK9hUhhGbd45hLXo2Pq2oqzMMo63oStZzFAzHGBP2UuGCqWLTAPLcMtD5SDKr24z3aiUvKr9bJpdrcLg1y3G", "private key n not in 1..n-1"},
	{"xpub661MyMwAqRbcEYS8w7XLSVeEsBXy79zSzH1J8vCdxAZningWLdN3zgtU6Q5JXayek4PRsn35jii4veMimro1xefsM58PgBMrvdYre8QyULY", "invalid pubkey (not a curve point)"},
	{"xprv9s21ZrQH143K3QTDL4LXw2F7HEK3wJUD2nW2nRk4stbPy6cq3jPPqjiChkVvvNKmPGJxWUtg6LnF5kejMRNNU3TGtRBeJgk33yuGBxrMPHL", "invalid checksum"},
}

const testBase58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// DecodeExtendedKey 以 Base58Check 解出 78 位元組的擴充金鑰序列化內容（只供測試建構與檢視向量）。
func DecodeExtendedKey(s string) ([]byte, error) {
	n := new(big.Int)
	leading := 0
	for i, c := range s {
		idx := strings.IndexRune(testBase58Alphabet, c)
		if idx < 0 {
			return nil, errors.New("trontest: invalid base58 character")
		}
		if idx == 0 && leading == i {
			leading++
		}
		n.Mul(n, big.NewInt(58))
		n.Add(n, big.NewInt(int64(idx)))
	}
	raw := append(make([]byte, leading), n.Bytes()...)
	if len(raw) != 82 {
		return nil, errors.New("trontest: extended key must decode to 82 bytes")
	}
	sum := doubleSHA256(raw[:78])
	if string(sum[:4]) != string(raw[78:]) {
		return nil, errors.New("trontest: invalid checksum")
	}
	return raw[:78], nil
}

// EncodeExtendedKey 以 Base58Check 編碼 78 位元組的擴充金鑰序列化內容（只供測試建構變形向量）。
func EncodeExtendedKey(payload []byte) string {
	sum := doubleSHA256(payload)
	full := append(append([]byte{}, payload...), sum[:4]...)
	n := new(big.Int).SetBytes(full)
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, big.NewInt(58), mod)
		out = append(out, testBase58Alphabet[mod.Int64()])
	}
	for _, b := range full {
		if b != 0 {
			break
		}
		out = append(out, testBase58Alphabet[0])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func doubleSHA256(b []byte) []byte {
	h1 := sha256.Sum256(b)
	h2 := sha256.Sum256(h1[:])
	return h2[:]
}

// DerivePrivateKeyHex 由 BIP32 測試向量的擴充私鑰沿非硬化路徑以 CKDpriv 派生子私鑰，回傳 32 位元組十六進位。
// 只供測試比對「私鑰路徑」與「公鑰路徑」派生結果一致，不得用於任何真實金鑰。
func DerivePrivateKeyHex(xprv string, path ...uint32) (string, error) {
	payload, err := DecodeExtendedKey(xprv)
	if err != nil {
		return "", err
	}
	if payload[45] != 0x00 {
		return "", errors.New("trontest: not an extended private key")
	}
	chainCode := append([]byte{}, payload[13:45]...)
	var key secp256k1.ModNScalar
	if overflow := key.SetByteSlice(payload[46:78]); overflow || key.IsZero() {
		return "", errors.New("trontest: invalid private key")
	}
	for _, index := range path {
		if index >= 0x80000000 {
			return "", errors.New("trontest: only non-hardened derivation is supported")
		}
		pub := secp256k1.NewPrivateKey(&key).PubKey().SerializeCompressed()
		mac := hmac.New(sha512.New, chainCode)
		mac.Write(pub)
		var idx [4]byte
		binary.BigEndian.PutUint32(idx[:], index)
		mac.Write(idx[:])
		sum := mac.Sum(nil)
		var tweak secp256k1.ModNScalar
		if overflow := tweak.SetByteSlice(sum[:32]); overflow {
			return "", errors.New("trontest: derived key invalid")
		}
		key.Add(&tweak)
		if key.IsZero() {
			return "", errors.New("trontest: derived key invalid")
		}
		chainCode = sum[32:]
	}
	b := key.Bytes()
	return hex.EncodeToString(b[:]), nil
}

// ReplaceExtendedKeyFields 以 base 的序列化內容為底，替換版本、深度、子索引或 chain code 後重新編碼（nil 表示不替換）。
func ReplaceExtendedKeyFields(base string, version []byte, depth *byte, childNumber *uint32, chainCode []byte) (string, error) {
	payload, err := DecodeExtendedKey(base)
	if err != nil {
		return "", err
	}
	if version != nil {
		copy(payload[0:4], version)
	}
	if depth != nil {
		payload[4] = *depth
	}
	if childNumber != nil {
		binary.BigEndian.PutUint32(payload[9:13], *childNumber)
	}
	if chainCode != nil {
		copy(payload[13:45], chainCode)
	}
	return EncodeExtendedKey(payload), nil
}
