package money

import (
	"errors"

	"github.com/shopspring/decimal"
)

// ErrNotPositive 換算的法幣金額與單價都必須大於零。
var ErrNotPositive = errors.New("amount and price must be positive")

// Precision 是幣種的畫面顯示位數與鏈上位數。
type Precision struct {
	Display int32
	Chain   int32
}

// CurrencyPrecisions 本版只開放 USDT；新增幣種時在此登記。
var CurrencyPrecisions = map[string]Precision{
	"USDT": {Display: 2, Chain: 6},
}

// FiatToCrypto 以單價將法幣金額換算為加密貨幣數量，無條件捨去到 Scale 位，
// 結果乘回單價不會大於 fiat。下單、放行、充值入帳一律使用此函式。
func FiatToCrypto(fiat, price decimal.Decimal) (decimal.Decimal, error) {
	if !fiat.IsPositive() || !price.IsPositive() {
		return decimal.Decimal{}, ErrNotPositive
	}
	quotient, _ := fiat.QuoRem(price, Scale)
	return quotient, nil
}
