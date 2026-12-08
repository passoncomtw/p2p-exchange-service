package backend_auth_service

import (
	"crypto/rand"
	"math/big"
	"net/http"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	apierrors "p2p-exchange/internal/errors"
)

const (
	// MinPasswordLength 密碼最少字元數。
	MinPasswordLength = 8
	// MaxPasswordBytes bcrypt 只使用前 72 bytes，超過即拒絕，避免使用者以為長密碼全部有效。
	MaxPasswordBytes = 72

	temporaryPasswordLength = 16
	// temporaryPasswordAlphabet 排除易混淆字元（0/O、1/l/I）。
	temporaryPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

	// seedPasswordHash 為 migrations/002_seeds.sql 的預設管理員密碼雜湊，
	// 用於拒絕使用者把新密碼設回預設值，程式碼中不出現預設密碼明文。
	seedPasswordHash = "$2a$10$.Zx8F47CI7bDYThzHy4NeuOUz.WLLZ/lFoxkpNRe7uVxJht5cSJM6"
)

var (
	ErrPasswordTooShort  = apierrors.New(http.StatusBadRequest, "新密碼至少 8 個字元")
	ErrPasswordTooLong   = apierrors.New(http.StatusBadRequest, "新密碼不可超過 72 bytes")
	ErrPasswordUnchanged = apierrors.New(http.StatusBadRequest, "新密碼不可與目前密碼相同")
	ErrPasswordIsDefault = apierrors.New(http.StatusBadRequest, "新密碼不可使用系統預設密碼")
)

// ValidateNewPassword 檢查新密碼是否符合政策：8 字元以上、不超過 72 bytes、
// 不得與目前密碼（currentHash）或系統預設密碼相同。currentHash 為空時略過「與目前相同」檢查。
func ValidateNewPassword(newPassword, currentHash string) error {
	if utf8.RuneCountInString(newPassword) < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if len(newPassword) > MaxPasswordBytes {
		return ErrPasswordTooLong
	}
	if currentHash != "" && bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(newPassword)) == nil {
		return ErrPasswordUnchanged
	}
	if bcrypt.CompareHashAndPassword([]byte(seedPasswordHash), []byte(newPassword)) == nil {
		return ErrPasswordIsDefault
	}
	return nil
}

// HashPassword 以 bcrypt DefaultCost 雜湊密碼。
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// GenerateTemporaryPassword 以 crypto/rand 產生臨時密碼。
// 臨時密碼只在建立或重設的回應中出現一次，呼叫端不可寫入 log。
func GenerateTemporaryPassword() (string, error) {
	alphabetSize := big.NewInt(int64(len(temporaryPasswordAlphabet)))
	buf := make([]byte, temporaryPasswordLength)
	for i := range buf {
		n, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			return "", err
		}
		buf[i] = temporaryPasswordAlphabet[n.Int64()]
	}
	return string(buf), nil
}
