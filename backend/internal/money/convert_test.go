package money

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestFiatToCrypto(t *testing.T) {
	tests := []struct{ name, fiat, price, want, display string }{
		{"除不盡 299/32.5", "299", "32.5", "9.2", "9.2"},
		{"除不盡 1000/32.45", "1000", "32.45", "30.816640986132511556", "30.81"},
		{"進位位數仍捨去", "2", "3", "0.666666666666666666", "0.66"},
		{"剛好整除", "325", "32.5", "10", "10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fiat, price := decimal.RequireFromString(tt.fiat), decimal.RequireFromString(tt.price)
			got, err := FiatToCrypto(fiat, price)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(decimal.RequireFromString(tt.want)) {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if got.Mul(price).GreaterThan(fiat) {
				t.Errorf("%s * %s 大於 %s", got, price, fiat)
			}
			if shown := got.Truncate(CurrencyPrecisions["USDT"].Display); !shown.Equal(decimal.RequireFromString(tt.display)) {
				t.Errorf("display %s, want %s", shown, tt.display)
			}
		})
	}
}

func TestFiatToCryptoRejectsNotPositive(t *testing.T) {
	for _, tt := range [][2]string{{"0", "32"}, {"-1", "32"}, {"100", "0"}, {"100", "-32"}} {
		if _, err := FiatToCrypto(decimal.RequireFromString(tt[0]), decimal.RequireFromString(tt[1])); err != ErrNotPositive {
			t.Errorf("%v: err = %v", tt, err)
		}
	}
}
