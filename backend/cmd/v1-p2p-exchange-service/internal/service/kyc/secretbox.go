package kyc_service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"strconv"
)

// 加密欄位名稱：寫入附加資料（AAD），密文搬到其他欄位即無法解密。
const (
	fieldName       = "name"
	fieldIDNumber   = "id_number"
	fieldFrontPhoto = "front_photo"
	fieldBackPhoto  = "back_photo"
)

var errDecrypt = errors.New("kyc: decrypt failed")

// fieldAAD 附加資料綁定使用者 ID 與欄位名稱，密文搬到其他使用者或其他欄位即無法解密。
func fieldAAD(userID int64, field string) []byte {
	return []byte("user-kyc:v1:" + strconv.FormatInt(userID, 10) + ":" + field)
}

// sealField 以 AES-256-GCM 加密，輸出為 nonce || 密文（每次使用新的隨機 nonce）。
func sealField(key, plain []byte, userID int64, field string) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, fieldAAD(userID, field)), nil
}

// openField 解密 sealField 的輸出；金鑰、使用者、欄位不符或密文被竄改時回傳錯誤（不含任何內容）。
func openField(key, sealed []byte, userID int64, field string) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize() {
		return nil, errDecrypt
	}
	nonce, ciphertext := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, fieldAAD(userID, field))
	if err != nil {
		return nil, errDecrypt
	}
	return plain, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("kyc: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
