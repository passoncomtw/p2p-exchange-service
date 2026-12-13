package tron

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// 本檔處理 BIP32 擴充私鑰（xprv）：解析、CKDpriv 派生與私鑰取出。
// 僅供 cmd/collector 程序使用；API 服務只使用 xpub，不引入本檔的型別。

var (
	// versionMainnetPrivate BIP32 主網擴充私鑰版本（xprv）。
	versionMainnetPrivate = [4]byte{0x04, 0x88, 0xAD, 0xE4}
)

var (
	ErrExtendedKeyNotPrivate    = errors.New("extended private key: not a private key version")
	ErrExtendedKeyScalarInvalid = errors.New("extended private key: key scalar is zero or out of range")
)

// ExtendedPrivateKey BIP32 擴充私鑰。
type ExtendedPrivateKey struct {
	depth       uint8
	childNumber uint32
	chainCode   [32]byte
	key         [32]byte
}

// ParseExtendedPrivateKey 嚴格解析 Base58Check 編碼的 BIP32 主網擴充私鑰（xprv）。
// 拒絕：格式不合、checksum 錯誤、非 xprv 版本、depth=0 但父指紋或子索引非零、
// key data 首位元組不是 0x00、私鑰純量為零或超出 n。
func ParseExtendedPrivateKey(s string) (*ExtendedPrivateKey, error) {
	decoded, ok := decodeBase58Strict(s, extendedKeyDecodedLen)
	if !ok {
		return nil, ErrExtendedKeyEncoding
	}
	payload, checksum := decoded[:extendedKeyPayloadLen], decoded[extendedKeyPayloadLen:]
	if !bytes.Equal(doubleSHA256(payload)[:4], checksum) {
		return nil, ErrExtendedKeyChecksum
	}

	var version [4]byte
	copy(version[:], payload[0:4])
	depth := payload[4]
	parentFingerprint := payload[5:9]
	childNumber := binary.BigEndian.Uint32(payload[9:13])
	keyData := payload[45:78]

	if version != versionMainnetPrivate {
		return nil, ErrExtendedKeyNotPrivate
	}
	if depth == 0 && (!bytes.Equal(parentFingerprint, []byte{0, 0, 0, 0}) || childNumber != 0) {
		return nil, ErrExtendedKeyHeader
	}
	if keyData[0] != 0x00 {
		return nil, ErrExtendedKeyPrivate
	}
	var scalar secp256k1.ModNScalar
	var keyBytes [32]byte
	copy(keyBytes[:], keyData[1:33])
	if overflow := scalar.SetBytes(&keyBytes); overflow != 0 || scalar.IsZero() {
		return nil, ErrExtendedKeyScalarInvalid
	}

	k := &ExtendedPrivateKey{depth: depth, childNumber: childNumber}
	copy(k.chainCode[:], payload[13:45])
	copy(k.key[:], keyData[1:33])
	return k, nil
}

// Child CKDpriv 派生子擴充私鑰，支援硬化（index >= HardenedKeyStart）與非硬化。
// parse256(IL) >= n 或結果為零時回傳 ErrDerivedKeyInvalid，呼叫端應改用下一個索引。
func (k *ExtendedPrivateKey) Child(index uint32) (*ExtendedPrivateKey, error) {
	if k.depth == math.MaxUint8 {
		return nil, ErrDerivationDepth
	}

	mac := hmac.New(sha512.New, k.chainCode[:])
	if index >= HardenedKeyStart {
		mac.Write([]byte{0x00})
		mac.Write(k.key[:])
	} else {
		priv := secp256k1.PrivKeyFromBytes(k.key[:])
		mac.Write(priv.PubKey().SerializeCompressed())
	}
	var indexBytes [4]byte
	binary.BigEndian.PutUint32(indexBytes[:], index)
	mac.Write(indexBytes[:])
	sum := mac.Sum(nil)

	var il secp256k1.ModNScalar
	if overflow := il.SetByteSlice(sum[:32]); overflow {
		return nil, ErrDerivedKeyInvalid
	}
	var kpar secp256k1.ModNScalar
	kpar.SetBytes(&k.key)
	il.Add(&kpar)
	if il.IsZero() {
		return nil, ErrDerivedKeyInvalid
	}

	child := &ExtendedPrivateKey{
		depth:       k.depth + 1,
		childNumber: index,
		key:         il.Bytes(),
	}
	copy(child.chainCode[:], sum[32:])
	return child, nil
}

// PrivateKeyHex 回傳 32 位元組私鑰的十六進位字串。
func (k *ExtendedPrivateKey) PrivateKeyHex() string {
	return hex.EncodeToString(k.key[:])
}

// TronAddress 回傳對應私鑰公鑰的 21 位元組 TRON 地址。
func (k *ExtendedPrivateKey) TronAddress() []byte {
	priv := secp256k1.PrivKeyFromBytes(k.key[:])
	return PublicKeyToTronAddress(priv.PubKey())
}

// AccountExtendedPrivateKey 帳戶層擴充私鑰（深度 3、硬化子索引），預先派生 /0 與 /1 分支。
// 資金歸集程序以此取出每個充值地址的私鑰。
type AccountExtendedPrivateKey struct {
	external *ExtendedPrivateKey
	internal *ExtendedPrivateKey
}

// ParseAccountExtendedPrivateKey 解析帳戶層擴充私鑰：除 ParseExtendedPrivateKey 的驗證外，
// 深度須為 3、子索引須為硬化，且 /0 與 /1 分支須可派生。
func ParseAccountExtendedPrivateKey(s string) (*AccountExtendedPrivateKey, error) {
	key, err := ParseExtendedPrivateKey(s)
	if err != nil {
		return nil, err
	}
	if key.depth != accountKeyDepth || key.childNumber < HardenedKeyStart {
		return nil, ErrExtendedKeyNotAccount
	}
	external, err := key.Child(ExternalBranch)
	if err != nil {
		return nil, err
	}
	internal, err := key.Child(InternalBranch)
	if err != nil {
		return nil, err
	}
	return &AccountExtendedPrivateKey{external: external, internal: internal}, nil
}

// PrivateKeyHex 派生 xprv/branch/index 的私鑰十六進位字串。
func (a *AccountExtendedPrivateKey) PrivateKeyHex(branch, index uint32) (string, error) {
	parent, err := a.branchKey(branch)
	if err != nil {
		return "", err
	}
	child, err := parent.Child(index)
	if err != nil {
		return "", err
	}
	return child.PrivateKeyHex(), nil
}

// Address 派生 xprv/branch/index 的 21 位元組 TRON 地址。
// 結果與同一路徑的 AccountExtendedPublicKey.Address 一致。
func (a *AccountExtendedPrivateKey) Address(branch, index uint32) ([]byte, error) {
	parent, err := a.branchKey(branch)
	if err != nil {
		return nil, err
	}
	child, err := parent.Child(index)
	if err != nil {
		return nil, err
	}
	return child.TronAddress(), nil
}

func (a *AccountExtendedPrivateKey) branchKey(branch uint32) (*ExtendedPrivateKey, error) {
	switch branch {
	case ExternalBranch:
		return a.external, nil
	case InternalBranch:
		return a.internal, nil
	default:
		return nil, ErrUnknownBranch
	}
}
