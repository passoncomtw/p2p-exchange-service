package tron

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// TronBase58ToBytes decodes a Tron Base58Check address to 21 bytes (0x41 + 20-byte raw address).
// Validates the 4-byte SHA256d checksum.
func TronBase58ToBytes(addr string) ([]byte, error) {
	if len(addr) == 0 {
		return nil, errors.New("empty address")
	}

	// Build lookup table
	var lookup [128]int
	for i := range lookup {
		lookup[i] = -1
	}
	for i, c := range base58Alphabet {
		lookup[c] = i
	}

	result := new(big.Int)
	base := big.NewInt(58)
	for _, c := range addr {
		if int(c) >= 128 || lookup[c] == -1 {
			return nil, fmt.Errorf("invalid base58 character: %c", c)
		}
		result.Mul(result, base)
		result.Add(result, big.NewInt(int64(lookup[c])))
	}

	// Convert to 25-byte slice: 1 version byte + 20 data bytes + 4 checksum bytes
	decoded := result.Bytes()
	if len(decoded) > 25 {
		return nil, errors.New("address too long")
	}
	if len(decoded) < 25 {
		padded := make([]byte, 25)
		copy(padded[25-len(decoded):], decoded)
		decoded = padded
	}

	payload := decoded[:21]
	checksum := decoded[21:25]

	h1 := sha256.Sum256(payload)
	h2 := sha256.Sum256(h1[:])
	if h2[0] != checksum[0] || h2[1] != checksum[1] || h2[2] != checksum[2] || h2[3] != checksum[3] {
		return nil, errors.New("invalid checksum")
	}
	if payload[0] != 0x41 {
		return nil, fmt.Errorf("unexpected version byte: 0x%02x", payload[0])
	}

	return payload, nil // 21 bytes: 0x41 + 20-byte address
}

// tronAddressPrefix Tron 主網與測試鏈地址共用的版本位元組。
const tronAddressPrefix = 0x41

// BytesToTronBase58 把 21 位元組地址（0x41 + 20 位元組）編碼為 Base58Check 字串。
func BytesToTronBase58(addr []byte) (string, error) {
	if len(addr) != 21 || addr[0] != tronAddressPrefix {
		return "", fmt.Errorf("address must be 21 bytes with 0x41 prefix, got %d bytes", len(addr))
	}
	h1 := sha256.Sum256(addr)
	h2 := sha256.Sum256(h1[:])
	full := append(append([]byte{}, addr...), h2[:4]...)

	n := new(big.Int).SetBytes(full)
	base := big.NewInt(58)
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, base, mod)
		out = append(out, base58Alphabet[mod.Int64()])
	}
	for _, b := range full {
		if b != 0 {
			break
		}
		out = append(out, base58Alphabet[0])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

// ParseAddress 解析 Base58（T 開頭）或十六進位（41 開頭、21 位元組）格式的地址，回傳 21 位元組。
func ParseAddress(s string) ([]byte, error) {
	if strings.HasPrefix(s, "T") {
		return TronBase58ToBytes(s)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid hex address: %w", err)
	}
	if len(b) != 21 || b[0] != tronAddressPrefix {
		return nil, fmt.Errorf("hex address must be 21 bytes with 0x41 prefix")
	}
	return b, nil
}

// evmHexToTronHex 把合約事件 API 回傳的 EVM hex 地址（0x 前綴，40 hex char）
// 轉為 Tron hex 格式（41 前綴，42 hex char），以便 ParseAddress 解析。
// 格式不符時原樣回傳。
func evmHexToTronHex(s string) string {
	s = strings.TrimPrefix(s, "0x")
	if len(s) != 40 {
		return s
	}
	return "41" + s
}

// evmAddress 把鏈上事件或 ABI 中的地址（20 位元組，或帶 0x41 前綴的 21 位元組）統一為 20 位元組。
func evmAddress(b []byte) ([]byte, bool) {
	switch {
	case len(b) == 20:
		return b, true
	case len(b) == 21 && b[0] == tronAddressPrefix:
		return b[1:], true
	default:
		return nil, false
	}
}
