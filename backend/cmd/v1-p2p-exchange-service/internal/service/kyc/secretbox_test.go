package kyc_service

import (
	"bytes"
	"testing"
)

func testKey(b byte) []byte {
	return bytes.Repeat([]byte{b}, 32)
}

func TestSealOpenRoundTrip(t *testing.T) {
	plain := []byte("A123456789")
	sealed, err := sealField(testKey(1), plain, 7, fieldIDNumber)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, plain) {
		t.Fatal("密文含明文")
	}
	again, _ := sealField(testKey(1), plain, 7, fieldIDNumber)
	if bytes.Equal(sealed, again) {
		t.Fatal("相同明文兩次加密結果相同（nonce 未隨機）")
	}
	got, err := openField(testKey(1), sealed, 7, fieldIDNumber)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("open = %q, %v", got, err)
	}
}

func TestOpenRejectsMismatchedBinding(t *testing.T) {
	sealed, err := sealField(testKey(1), []byte("王小明"), 7, fieldName)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte{}, sealed...)
	tampered[len(tampered)-1] ^= 1

	cases := map[string]func() ([]byte, error){
		"other user":  func() ([]byte, error) { return openField(testKey(1), sealed, 8, fieldName) },
		"other field": func() ([]byte, error) { return openField(testKey(1), sealed, 7, fieldIDNumber) },
		"other key":   func() ([]byte, error) { return openField(testKey(2), sealed, 7, fieldName) },
		"tampered":    func() ([]byte, error) { return openField(testKey(1), tampered, 7, fieldName) },
		"too short":   func() ([]byte, error) { return openField(testKey(1), sealed[:5], 7, fieldName) },
		"short key":   func() ([]byte, error) { return openField(testKey(1)[:16], sealed, 7, fieldName) },
	}
	for name, open := range cases {
		if plain, err := open(); err == nil {
			t.Errorf("%s: 應解密失敗，得到 %q", name, plain)
		}
	}
}
