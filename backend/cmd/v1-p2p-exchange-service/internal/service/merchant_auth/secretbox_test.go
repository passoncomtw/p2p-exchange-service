package merchant_auth_service

import (
	"bytes"
	"testing"
)

func testKey(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, 32)
}

// TestTOTPSecretRoundTrip 同一金鑰與商家 ID 可解回原秘密，密文不含明文且每次不同。
func TestTOTPSecretRoundTrip(t *testing.T) {
	secret := []byte("12345678901234567890")
	sealed, err := encryptTOTPSecret(testKey(1), secret, 42)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) {
		t.Fatal("ciphertext contains the plaintext secret")
	}
	again, _ := encryptTOTPSecret(testKey(1), secret, 42)
	if bytes.Equal(sealed, again) {
		t.Fatal("nonce reused: identical ciphertexts")
	}
	plain, err := decryptTOTPSecret(testKey(1), sealed, 42)
	if err != nil || !bytes.Equal(plain, secret) {
		t.Fatalf("round trip failed: %v", err)
	}
}

// TestTOTPSecretBoundToMerchantAndKey 密文搬到其他商家、換金鑰或被竄改都無法解密。
func TestTOTPSecretBoundToMerchantAndKey(t *testing.T) {
	sealed, err := encryptTOTPSecret(testKey(1), []byte("12345678901234567890"), 42)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decryptTOTPSecret(testKey(1), sealed, 43); err == nil {
		t.Fatal("decrypted with another merchant id")
	}
	if _, err := decryptTOTPSecret(testKey(2), sealed, 42); err == nil {
		t.Fatal("decrypted with another key")
	}
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := decryptTOTPSecret(testKey(1), tampered, 42); err == nil {
		t.Fatal("decrypted tampered ciphertext")
	}
	if _, err := decryptTOTPSecret(testKey(1), sealed[:5], 42); err == nil {
		t.Fatal("decrypted truncated ciphertext")
	}
	if _, err := encryptTOTPSecret([]byte("short"), []byte("x"), 42); err == nil {
		t.Fatal("encrypted with a short key")
	}
}
