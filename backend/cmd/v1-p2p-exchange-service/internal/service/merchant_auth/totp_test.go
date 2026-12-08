package merchant_auth_service

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
	"time"
)

// rfcKey RFC 4226 / RFC 6238 附錄的 SHA1 測試金鑰（ASCII "12345678901234567890"）。
var rfcKey = []byte("12345678901234567890")

// TestHOTPRFC4226Vectors RFC 4226 附錄 D 的 6 位數 HOTP 向量。
func TestHOTPRFC4226Vectors(t *testing.T) {
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	for counter, code := range want {
		if got := hotp(rfcKey, uint64(counter), 6); got != code {
			t.Errorf("counter %d: got %s, want %s", counter, got, code)
		}
	}
}

// TestTOTPRFC6238Vectors RFC 6238 附錄 B 的 SHA1 向量（8 位數），並驗證 6 位數輸出為其末 6 碼。
func TestTOTPRFC6238Vectors(t *testing.T) {
	vectors := []struct {
		unix int64
		code string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	}
	for _, v := range vectors {
		step := totpStep(time.Unix(v.unix, 0))
		if got := hotp(rfcKey, uint64(step), 8); got != v.code {
			t.Errorf("t=%d: got %s, want %s", v.unix, got, v.code)
		}
		if got := totpCode(rfcKey, step); got != v.code[2:] {
			t.Errorf("t=%d 6 digits: got %s, want %s", v.unix, got, v.code[2:])
		}
	}
}

// TestVerifyTOTPWindow 接受前後各一步，超出即拒絕。
func TestVerifyTOTPWindow(t *testing.T) {
	now := time.Unix(1111111111, 0)
	current := totpStep(now)
	for _, offset := range []int64{-1, 0, 1} {
		step, ok := verifyTOTP(rfcKey, totpCode(rfcKey, current+offset), now, -1)
		if !ok || step != current+offset {
			t.Errorf("offset %d: ok=%v step=%d", offset, ok, step)
		}
	}
	for _, offset := range []int64{-3, -2, 2, 3} {
		if _, ok := verifyTOTP(rfcKey, totpCode(rfcKey, current+offset), now, -1); ok {
			t.Errorf("offset %d accepted", offset)
		}
	}
}

// TestVerifyTOTPRejectsReplay 已接受過的時間步（含更早的步）不可再用。
func TestVerifyTOTPRejectsReplay(t *testing.T) {
	now := time.Unix(1234567890, 0)
	code := totpCode(rfcKey, totpStep(now))

	step, ok := verifyTOTP(rfcKey, code, now, -1)
	if !ok {
		t.Fatal("first use rejected")
	}
	if _, ok := verifyTOTP(rfcKey, code, now, step); ok {
		t.Fatal("same code accepted twice")
	}
	if _, ok := verifyTOTP(rfcKey, totpCode(rfcKey, step-1), now, step); ok {
		t.Fatal("older step accepted after a newer one")
	}
	if _, ok := verifyTOTP(rfcKey, totpCode(rfcKey, step+1), now, step); !ok {
		t.Fatal("next step should be accepted")
	}
}

// TestVerifyTOTPRejectsMalformed 非 6 位數字一律拒絕。
func TestVerifyTOTPRejectsMalformed(t *testing.T) {
	now := time.Unix(59, 0)
	for _, code := range []string{"", "28708", "2870822", "abcdef", "28708a", "94287082", " 287082"} {
		if _, ok := verifyTOTP(rfcKey, code, now, -1); ok {
			t.Errorf("code %q accepted", code)
		}
	}
}

// TestOtpauthURI URI 帶齊驗證器需要的參數，秘密為無補位的 base32。
func TestOtpauthURI(t *testing.T) {
	uri := otpauthURI(rfcKey, "owner@example.com")
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" {
		t.Fatalf("unexpected uri %s", uri)
	}
	q := u.Query()
	if q.Get("secret") != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || q.Get("digits") != "6" ||
		q.Get("period") != "30" || q.Get("algorithm") != "SHA1" || q.Get("issuer") != totpIssuer {
		t.Fatalf("unexpected query %v", q)
	}
	if !strings.HasSuffix(u.Path, ":owner@example.com") {
		t.Fatalf("unexpected label %q", u.Path)
	}
}

// TestNewTOTPSecret 秘密長度 20 bytes 且每次不同。
func TestNewTOTPSecret(t *testing.T) {
	a, err := newTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newTOTPSecret()
	if len(a) != 20 || bytes.Equal(a, b) {
		t.Fatalf("unexpected secrets %x %x", a, b)
	}
}
