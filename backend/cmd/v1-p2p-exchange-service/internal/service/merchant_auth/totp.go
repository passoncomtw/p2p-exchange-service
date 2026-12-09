package merchant_auth_service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

// 二次驗證採 RFC 6238 TOTP：HMAC-SHA1、6 位數、30 秒一步，驗證時接受前後各一步。
const (
	totpDigits     = 6
	totpPeriod     = 30
	totpSkewSteps  = 1
	totpSecretSize = 20
	totpIssuer     = "P2P Exchange"
)

var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret 以 crypto/rand 產生 160 位元的二次驗證秘密。
func newTOTPSecret() ([]byte, error) {
	secret := make([]byte, totpSecretSize)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	return secret, nil
}

// totpStep 回傳 t 所屬的時間步（Unix 秒數 / 30）。
func totpStep(t time.Time) int64 {
	return t.Unix() / totpPeriod
}

// hotp 依 RFC 4226 計算 HMAC-SHA1 一次性密碼，digits 為位數。
func hotp(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, binCode%mod)
}

// totpCode 回傳時間步 step 的 6 位數驗證碼。
func totpCode(key []byte, step int64) string {
	return hotp(key, uint64(step), totpDigits)
}

// verifyTOTP 驗證 code 是否為 now 前後各一步內的驗證碼，且時間步大於 lastStep（拒絕重複使用）。
// lastStep 小於 0 代表尚未接受過任何驗證碼。成功時回傳被接受的時間步。
func verifyTOTP(key []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	if !isDigits(code, totpDigits) {
		return 0, false
	}
	current := totpStep(now)
	var accepted int64
	matched := false
	// 逐一比對全部候選步，比對時間不因命中位置而不同。
	for step := current - totpSkewSteps; step <= current+totpSkewSteps; step++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, step)), []byte(code)) == 1 && step > lastStep {
			accepted = step
			matched = true
		}
	}
	return accepted, matched
}

// otpauthURI 產生驗證器 App 掃描用的 otpauth URI。
func otpauthURI(secret []byte, account string) string {
	label := url.PathEscape(totpIssuer + ":" + account)
	q := url.Values{}
	q.Set("secret", base32NoPadding.EncodeToString(secret))
	q.Set("issuer", totpIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func isDigits(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
