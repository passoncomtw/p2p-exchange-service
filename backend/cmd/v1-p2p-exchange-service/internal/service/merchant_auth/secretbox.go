package merchant_auth_service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"strconv"
)

var errSecretDecrypt = errors.New("merchant totp secret: decrypt failed")

// totpAAD 加密時的附加資料綁定商家 ID，密文搬到其他商家列即無法解密。
func totpAAD(merchantID int64) []byte {
	return []byte("merchant-totp:" + strconv.FormatInt(merchantID, 10))
}

// encryptTOTPSecret 以 AES-256-GCM 加密，輸出為 nonce || 密文。
func encryptTOTPSecret(key, secret []byte, merchantID int64) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, secret, totpAAD(merchantID)), nil
}

// decryptTOTPSecret 解密 encryptTOTPSecret 的輸出；金鑰、商家 ID 不符或密文被竄改時回傳錯誤。
func decryptTOTPSecret(key, sealed []byte, merchantID int64) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize() {
		return nil, errSecretDecrypt
	}
	nonce, ciphertext := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, totpAAD(merchantID))
	if err != nil {
		return nil, errSecretDecrypt
	}
	return plain, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("merchant totp secret: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
