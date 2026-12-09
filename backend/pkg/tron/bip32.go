package tron

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"math/big"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"golang.org/x/crypto/sha3"
)

// 本檔只處理 BIP32 擴充公鑰（xpub）：解析、非硬化派生（CKDpub）與 TRON 地址計算。
// 不接受、不產生任何私鑰；所有錯誤訊息為固定字串，不含輸入內容。

const (
	// extendedKeyPayloadLen 擴充金鑰序列化後的位元組數（不含 checksum）。
	extendedKeyPayloadLen = 78
	// extendedKeyDecodedLen 擴充金鑰 Base58Check 解碼後的位元組數（含 4 位元組 checksum）。
	extendedKeyDecodedLen = extendedKeyPayloadLen + 4
	// HardenedKeyStart 硬化子索引的起點（2^31）；公鑰無法派生硬化子鍵。
	HardenedKeyStart = uint32(0x80000000)
	// accountKeyDepth 帳戶層（m/purpose'/coin_type'/account'）擴充公鑰的深度。
	accountKeyDepth = 3
)

var (
	// versionMainnetPublic BIP32 主網擴充公鑰版本（xpub）。
	versionMainnetPublic = [4]byte{0x04, 0x88, 0xB2, 0x1E}
	// privateKeyVersions BIP32 定義的擴充私鑰版本（主網 xprv、測試網 tprv）。
	privateKeyVersions = [][4]byte{
		{0x04, 0x88, 0xAD, 0xE4},
		{0x04, 0x35, 0x83, 0x94},
	}
)

var (
	ErrExtendedKeyEncoding   = errors.New("extended public key: invalid encoding")
	ErrExtendedKeyChecksum   = errors.New("extended public key: invalid checksum")
	ErrExtendedKeyPrivate    = errors.New("extended public key: private key material is not accepted")
	ErrExtendedKeyVersion    = errors.New("extended public key: unsupported version")
	ErrExtendedKeyHeader     = errors.New("extended public key: inconsistent depth, parent fingerprint or child number")
	ErrExtendedKeyPublicKey  = errors.New("extended public key: invalid public key")
	ErrExtendedKeyNotAccount = errors.New("extended public key: must be an account-level key (depth 3, hardened child number)")
	ErrHardenedDerivation    = errors.New("extended public key: hardened child cannot be derived from a public key")
	ErrDerivedKeyInvalid     = errors.New("extended public key: derived child key is invalid")
	ErrDerivationDepth       = errors.New("extended public key: maximum depth reached")
	ErrUnknownBranch         = errors.New("extended public key: branch must be external (0) or internal (1)")
)

// ExtendedPublicKey BIP32 擴充公鑰中派生所需的欄位。
type ExtendedPublicKey struct {
	depth       uint8
	childNumber uint32
	chainCode   [32]byte
	publicKey   *secp256k1.PublicKey
}

// ParseExtendedPublicKey 嚴格解析 Base58Check 編碼的 BIP32 主網擴充公鑰（xpub），不限制深度。
//
// 拒絕：前後空白或非 Base58 字元、解碼長度不是 82、重新編碼與輸入不同、checksum 錯誤、
// 私鑰版本或 key data 首位元組為 0x00（私鑰內容）、xpub 以外的版本、
// 深度 0 但父指紋或子索引非 0、公鑰不是合法的壓縮曲線點。
func ParseExtendedPublicKey(s string) (*ExtendedPublicKey, error) {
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

	if keyData[0] == 0x00 || isPrivateKeyVersion(version) {
		return nil, ErrExtendedKeyPrivate
	}
	if version != versionMainnetPublic {
		return nil, ErrExtendedKeyVersion
	}
	if depth == 0 && (!bytes.Equal(parentFingerprint, []byte{0, 0, 0, 0}) || childNumber != 0) {
		return nil, ErrExtendedKeyHeader
	}
	if keyData[0] != secp256k1.PubKeyFormatCompressedEven && keyData[0] != secp256k1.PubKeyFormatCompressedOdd {
		return nil, ErrExtendedKeyPublicKey
	}
	pub, err := secp256k1.ParsePubKey(keyData)
	if err != nil {
		return nil, ErrExtendedKeyPublicKey
	}

	key := &ExtendedPublicKey{depth: depth, childNumber: childNumber, publicKey: pub}
	copy(key.chainCode[:], payload[13:45])
	return key, nil
}

func isPrivateKeyVersion(version [4]byte) bool {
	for _, v := range privateKeyVersions {
		if version == v {
			return true
		}
	}
	return false
}

// Depth 擴充公鑰的深度。
func (k *ExtendedPublicKey) Depth() uint8 { return k.depth }

// ChildNumber 擴充公鑰的子索引（>= HardenedKeyStart 為硬化）。
func (k *ExtendedPublicKey) ChildNumber() uint32 { return k.childNumber }

// ChainCode 擴充公鑰的 chain code。
func (k *ExtendedPublicKey) ChainCode() [32]byte { return k.chainCode }

// CompressedPublicKey 33 位元組的壓縮公鑰。
func (k *ExtendedPublicKey) CompressedPublicKey() []byte { return k.publicKey.SerializeCompressed() }

// KeyFingerprint 識別擴充公鑰的指紋：hex(SHA-256(chain code || 壓縮公鑰))。
// 與 BIP32 的父指紋（hash160 前 4 位元組）不同；chain code 或公鑰任一不同即不同。
func (k *ExtendedPublicKey) KeyFingerprint() string {
	h := sha256.New()
	h.Write(k.chainCode[:])
	h.Write(k.publicKey.SerializeCompressed())
	return hex.EncodeToString(h.Sum(nil))
}

// Child 以 BIP32 CKDpub 派生非硬化子擴充公鑰。
// parse256(IL) >= n 或結果為無窮遠點時回傳 ErrDerivedKeyInvalid，呼叫端應改用下一個索引。
func (k *ExtendedPublicKey) Child(index uint32) (*ExtendedPublicKey, error) {
	if index >= HardenedKeyStart {
		return nil, ErrHardenedDerivation
	}
	if k.depth == math.MaxUint8 {
		return nil, ErrDerivationDepth
	}

	mac := hmac.New(sha512.New, k.chainCode[:])
	mac.Write(k.publicKey.SerializeCompressed())
	var indexBytes [4]byte
	binary.BigEndian.PutUint32(indexBytes[:], index)
	mac.Write(indexBytes[:])
	sum := mac.Sum(nil)

	var tweak secp256k1.ModNScalar
	if overflow := tweak.SetByteSlice(sum[:32]); overflow {
		return nil, ErrDerivedKeyInvalid
	}
	var tweakPoint, parentPoint, childPoint secp256k1.JacobianPoint
	secp256k1.ScalarBaseMultNonConst(&tweak, &tweakPoint)
	k.publicKey.AsJacobian(&parentPoint)
	secp256k1.AddNonConst(&tweakPoint, &parentPoint, &childPoint)
	if (childPoint.X.IsZero() && childPoint.Y.IsZero()) || childPoint.Z.IsZero() {
		return nil, ErrDerivedKeyInvalid
	}
	childPoint.ToAffine()

	child := &ExtendedPublicKey{
		depth:       k.depth + 1,
		childNumber: index,
		publicKey:   secp256k1.NewPublicKey(&childPoint.X, &childPoint.Y),
	}
	copy(child.chainCode[:], sum[32:])
	return child, nil
}

// TronAddress 擴充公鑰對應的 21 位元組 TRON 地址。
func (k *ExtendedPublicKey) TronAddress() []byte { return PublicKeyToTronAddress(k.publicKey) }

// PublicKeyToTronAddress 0x41 || Keccak256(X || Y)[12:]，X、Y 為未壓縮公鑰的 32 位元組座標。
func PublicKeyToTronAddress(pub *secp256k1.PublicKey) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(pub.SerializeUncompressed()[1:])
	digest := h.Sum(nil)
	return append([]byte{tronAddressPrefix}, digest[12:]...)
}

// AccountExtendedPublicKey 帳戶層擴充公鑰（深度 3、硬化子索引），預先派生外部（/0）與內部（/1）分支。
// 使用者充值地址為 xpub/0/i。
type AccountExtendedPublicKey struct {
	fingerprint string
	external    *ExtendedPublicKey
	internal    *ExtendedPublicKey
}

const (
	// ExternalBranch 外部（收款）分支：xpub/0/i。
	ExternalBranch = uint32(0)
	// InternalBranch 內部（找零）分支：xpub/1/i。
	InternalBranch = uint32(1)
)

// ParseAccountExtendedPublicKey 解析帳戶層擴充公鑰：除 ParseExtendedPublicKey 的檢查外，
// 深度須為 3、子索引須為硬化，且 /0 與 /1 分支須可派生。
func ParseAccountExtendedPublicKey(s string) (*AccountExtendedPublicKey, error) {
	key, err := ParseExtendedPublicKey(s)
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
	return &AccountExtendedPublicKey{fingerprint: key.KeyFingerprint(), external: external, internal: internal}, nil
}

// KeyFingerprint 帳戶層擴充公鑰的指紋（見 ExtendedPublicKey.KeyFingerprint）。
func (a *AccountExtendedPublicKey) KeyFingerprint() string { return a.fingerprint }

// Address 派生 xpub/branch/index 的 21 位元組 TRON 地址。
// branch 只接受 ExternalBranch 或 InternalBranch；派生無效時回傳 ErrDerivedKeyInvalid。
func (a *AccountExtendedPublicKey) Address(branch, index uint32) ([]byte, error) {
	var parent *ExtendedPublicKey
	switch branch {
	case ExternalBranch:
		parent = a.external
	case InternalBranch:
		parent = a.internal
	default:
		return nil, ErrUnknownBranch
	}
	child, err := parent.Child(index)
	if err != nil {
		return nil, err
	}
	return child.TronAddress(), nil
}

func doubleSHA256(b []byte) []byte {
	h1 := sha256.Sum256(b)
	h2 := sha256.Sum256(h1[:])
	return h2[:]
}

// decodeBase58Strict 解碼 Base58 字串並要求解碼後恰為 wantLen 位元組、前導 '1' 與前導零位元組一一對應、
// 重新編碼與輸入完全相同（拒絕空白與非字母表字元）。
func decodeBase58Strict(s string, wantLen int) ([]byte, bool) {
	if s == "" {
		return nil, false
	}
	n := new(big.Int)
	radix := big.NewInt(58)
	leadingZeros := 0
	countingLeading := true
	for i := 0; i < len(s); i++ {
		idx := bytes.IndexByte([]byte(base58Alphabet), s[i])
		if idx < 0 {
			return nil, false
		}
		if countingLeading && idx == 0 {
			leadingZeros++
		} else {
			countingLeading = false
		}
		n.Mul(n, radix)
		n.Add(n, big.NewInt(int64(idx)))
	}
	body := n.Bytes()
	if leadingZeros+len(body) != wantLen {
		return nil, false
	}
	decoded := make([]byte, wantLen)
	copy(decoded[leadingZeros:], body)
	if encodeBase58(decoded) != s {
		return nil, false
	}
	return decoded, true
}

// encodeBase58 Base58 編碼（每個前導零位元組編為 '1'）。
func encodeBase58(b []byte) string {
	n := new(big.Int).SetBytes(b)
	radix := big.NewInt(58)
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, radix, mod)
		out = append(out, base58Alphabet[mod.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, base58Alphabet[0])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
