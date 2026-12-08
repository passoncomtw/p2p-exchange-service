package auth_service

import (
	"regexp"
	"strings"
	"unicode"
)

// taiwanMobileRe 去除空白與連字號後的台灣手機號碼：可帶 +886、886 或 0 前綴，本體為 9 開頭 9 碼。
var taiwanMobileRe = regexp.MustCompile(`^(?:\+?886|0)?(9\d{8})$`)

// NormalizePhone 把使用者輸入的台灣手機號碼正規化為 09 開頭 10 碼；不符格式時 ok 為 false。
// 例如 "0912 345 678"、"+886912345678"、"886-912-345-678"、"912345678" 皆得到 "0912345678"。
func NormalizePhone(input string) (phone string, ok bool) {
	compact := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, input)
	match := taiwanMobileRe.FindStringSubmatch(compact)
	if match == nil {
		return "", false
	}
	return "0" + match[1], true
}

// maskIdentifier 遮罩寫入 log 的登入識別碼（手機號碼或帳號名），只保留前 4 與後 3 個字元。
func maskIdentifier(s string) string {
	runes := []rune(s)
	if len(runes) <= 7 {
		return "***"
	}
	return string(runes[:4]) + "***" + string(runes[len(runes)-3:])
}
