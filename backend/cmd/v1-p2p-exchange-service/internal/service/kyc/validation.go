package kyc_service

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg" // 註冊 JPEG 解碼器供 image.DecodeConfig 判型
	_ "image/png"  // 註冊 PNG 解碼器供 image.DecodeConfig 判型
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// nameMaxLength 姓名去除前後空白後的字數上限。
	nameMaxLength = 50
	// MaxPhotoBytes 單張照片解碼後的位元組上限（2 MiB）。
	MaxPhotoBytes = 2 << 20

	mimeJPEG = "image/jpeg"
	mimePNG  = "image/png"
)

// imageFormatByMIME 內容判型結果與 image.DecodeConfig 回傳的格式名稱必須一致。
var imageFormatByMIME = map[string]string{mimeJPEG: "jpeg", mimePNG: "png"}

// normalizeName 去除前後空白；須為 1 至 50 字、不含控制字元。
func normalizeName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) {
		return "", false
	}
	if n := utf8.RuneCountInString(name); n == 0 || n > nameMaxLength {
		return "", false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return name, true
}

// idLetterValues 身分證字號首字母對應的兩位數代碼（內政部規則）。
var idLetterValues = map[byte]int{
	'A': 10, 'B': 11, 'C': 12, 'D': 13, 'E': 14, 'F': 15, 'G': 16, 'H': 17, 'I': 34, 'J': 18,
	'K': 19, 'L': 20, 'M': 21, 'N': 22, 'O': 35, 'P': 23, 'Q': 24, 'R': 25, 'S': 26, 'T': 27,
	'U': 28, 'V': 29, 'W': 32, 'X': 30, 'Y': 31, 'Z': 33,
}

// normalizeIDNumber 去除前後空白並轉大寫；須為中華民國國民身分證字號格式（1 英文字母 + 1 或 2 + 8 位數字）且檢查碼正確。
func normalizeIDNumber(id string) (string, bool) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if len(id) != 10 {
		return "", false
	}
	letter, ok := idLetterValues[id[0]]
	if !ok || (id[1] != '1' && id[1] != '2') {
		return "", false
	}
	sum := letter/10 + (letter%10)*9
	for i := 1; i < 10; i++ {
		c := id[i]
		if c < '0' || c > '9' {
			return "", false
		}
		weight := 9 - i // 第 2 至 9 碼權重 8..1
		if i == 9 {
			weight = 1 // 檢查碼
		}
		sum += int(c-'0') * weight
	}
	if sum%10 != 0 {
		return "", false
	}
	return id, true
}

// maskIDNumber 只保留首字母與末 3 碼，例如 A******789；輸入須為已驗證的身分證字號。
func maskIDNumber(id string) string {
	if len(id) != 10 {
		return ""
	}
	return id[:1] + strings.Repeat("*", 6) + id[7:]
}

// decodePhoto 解碼標準 base64 照片，回傳內容與 MIME 類型。
// 解碼後不得超過 MaxPhotoBytes，且以內容判型與 image.DecodeConfig 皆須為 JPEG 或 PNG。
func decodePhoto(encoded string) ([]byte, string, error) {
	if encoded == "" {
		return nil, "", ErrPhotoInvalid
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(MaxPhotoBytes) {
		return nil, "", ErrPhotoTooLarge
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", ErrPhotoInvalid
	}
	if len(data) > MaxPhotoBytes {
		return nil, "", ErrPhotoTooLarge
	}
	mime := http.DetectContentType(data)
	wantFormat, ok := imageFormatByMIME[mime]
	if !ok {
		return nil, "", ErrPhotoInvalid
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != wantFormat || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", ErrPhotoInvalid
	}
	return data, mime, nil
}
