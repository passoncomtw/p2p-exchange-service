package mask

import "strings"

// Name 遮蔽姓名：保留首字與末字，中間每個字以 * 取代；兩個字保留首字、末字以 * 取代；單字回 *；空字串回空字串。
// 以 rune 計算，中文與英文字母皆為一字。
func Name(name string) string {
	runes := []rune(name)
	switch len(runes) {
	case 0:
		return ""
	case 1:
		return "*"
	case 2:
		return string(runes[0]) + "*"
	default:
		return string(runes[0]) + strings.Repeat("*", len(runes)-2) + string(runes[len(runes)-1])
	}
}
