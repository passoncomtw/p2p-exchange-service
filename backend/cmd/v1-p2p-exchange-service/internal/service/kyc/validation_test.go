package kyc_service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func testImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	return img
}

func encodedPNG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage()); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func encodedJPEG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, testImage(), nil); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestNormalizeIDNumber(t *testing.T) {
	valid := map[string]string{
		"A123456789":   "A123456789",
		" a123456789 ": "A123456789",
		"B234567894":   "B234567894",
	}
	for in, want := range valid {
		got, ok := normalizeIDNumber(in)
		if !ok || got != want {
			t.Errorf("normalizeIDNumber(%q) = %q, %v; want %q, true", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "A12345678", "A1234567890", "A123456788", "A323456789", "1123456789", "A12345678X", "Ａ123456789"} {
		if _, ok := normalizeIDNumber(in); ok {
			t.Errorf("normalizeIDNumber(%q) accepted", in)
		}
	}
}

func TestMaskIDNumber(t *testing.T) {
	if got := maskIDNumber("A123456789"); got != "A******789" {
		t.Fatalf("mask = %q", got)
	}
	if got := maskIDNumber("short"); got != "" {
		t.Fatalf("mask of invalid input = %q, want empty", got)
	}
}

func TestNormalizeName(t *testing.T) {
	if got, ok := normalizeName("  王小明 "); !ok || got != "王小明" {
		t.Fatalf("normalizeName = %q, %v", got, ok)
	}
	for _, in := range []string{"", "   ", strings.Repeat("名", 51), "王\n小明", "王\x00明", string([]byte{0xff, 0xfe})} {
		if _, ok := normalizeName(in); ok {
			t.Errorf("normalizeName(%q) accepted", in)
		}
	}
	if _, ok := normalizeName(strings.Repeat("名", 50)); !ok {
		t.Error("50 字姓名應通過")
	}
}

func TestDecodePhotoAcceptsJPEGAndPNG(t *testing.T) {
	for name, tc := range map[string]struct {
		encoded string
		mime    string
	}{
		"png":  {encodedPNG(t), "image/png"},
		"jpeg": {encodedJPEG(t), "image/jpeg"},
	} {
		data, mime, err := decodePhoto(tc.encoded)
		if err != nil || mime != tc.mime || len(data) == 0 {
			t.Errorf("%s: decodePhoto = %d bytes, %q, %v", name, len(data), mime, err)
		}
	}
}

func TestDecodePhotoRejectsOtherContent(t *testing.T) {
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, testImage(), nil); err != nil {
		t.Fatal(err)
	}
	pngBytes, _ := base64.StdEncoding.DecodeString(encodedPNG(t))
	truncatedPNG := pngBytes[:20] // 檔頭正確但無法解析尺寸

	cases := map[string]string{
		"empty":         "",
		"not base64":    "@@@@",
		"url base64":    strings.NewReplacer("+", "-", "/", "_").Replace(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xfb, 0xff}, 30))),
		"gif":           base64.StdEncoding.EncodeToString(gifBuf.Bytes()),
		"html":          base64.StdEncoding.EncodeToString([]byte("<html><script>alert(1)</script></html>")),
		"pdf":           base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%")),
		"truncated png": base64.StdEncoding.EncodeToString(truncatedPNG),
	}
	for name, encoded := range cases {
		if _, _, err := decodePhoto(encoded); !errors.Is(err, ErrPhotoInvalid) {
			t.Errorf("%s: err = %v, want ErrPhotoInvalid", name, err)
		}
	}
}

func TestDecodePhotoRejectsOversize(t *testing.T) {
	pngBytes, _ := base64.StdEncoding.DecodeString(encodedPNG(t))
	// 合法 PNG 後補資料，使解碼後恰好超過上限 1 byte
	padded := append(append([]byte{}, pngBytes...), make([]byte, MaxPhotoBytes+1-len(pngBytes))...)
	if _, _, err := decodePhoto(base64.StdEncoding.EncodeToString(padded)); !errors.Is(err, ErrPhotoTooLarge) {
		t.Fatalf("oversize err = %v, want ErrPhotoTooLarge", err)
	}
	exact := padded[:MaxPhotoBytes]
	if _, _, err := decodePhoto(base64.StdEncoding.EncodeToString(exact)); err != nil {
		t.Fatalf("恰好 2MB 應通過: %v", err)
	}
}
