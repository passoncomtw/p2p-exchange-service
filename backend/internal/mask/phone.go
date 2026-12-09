// Package mask 提供個資顯示用的遮蔽函式。
package mask

// phoneMaskStart、phoneMaskEnd 為台灣手機號碼（10 碼）遮蔽的區間 [3, 7)：保留前 3 碼與後 3 碼，遮蔽中間 4 碼。
const (
	phoneMaskStart = 3
	phoneMaskEnd   = 7
)

// Phone 遮蔽手機號碼的中間四碼，例如 0912345678 -> 091****678。
// 長度不足以遮蔽的字串（含空字串）原樣回傳，呼叫端只應傳入正規化後的號碼。
func Phone(phone string) string {
	runes := []rune(phone)
	if len(runes) < phoneMaskEnd {
		return phone
	}
	for i := phoneMaskStart; i < phoneMaskEnd; i++ {
		runes[i] = '*'
	}
	return string(runes)
}

// NameOrPhone 回傳顯示用名稱：名稱與手機號碼相同（手機號碼註冊的帳號以號碼作為帳號名）時遮蔽，否則原樣回傳。
func NameOrPhone(name string, phone *string) string {
	if phone != nil && name == *phone {
		return Phone(name)
	}
	return name
}
