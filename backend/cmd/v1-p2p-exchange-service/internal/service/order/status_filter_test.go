package order_service

import (
	"slices"
	"testing"
)

// TestParseStatusFilter 空值不篩選；逗號分隔的每一項去除空白後須在白名單內，任一不符回 400。
func TestParseStatusFilter(t *testing.T) {
	valid := map[string][]string{
		"":                     nil,
		"matched":              {"matched"},
		"matched,paid":         {"matched", "paid"},
		" completed , timeout": {"completed", "timeout"},
		"matched,paid,releasing,completed,cancelled,timeout": {"matched", "paid", "releasing", "completed", "cancelled", "timeout"},
	}
	for raw, want := range valid {
		got, err := ParseStatusFilter(raw)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("ParseStatusFilter(%q) = %v, %v; want %v", raw, got, err, want)
		}
	}
	for _, raw := range []string{"refunded", "matched,refunded", "matched,", ",", "MATCHED", "matched' OR '1'='1", "matched;paid"} {
		if _, err := ParseStatusFilter(raw); errCode(t, err) != 400 {
			t.Errorf("ParseStatusFilter(%q) error = %v, want 400", raw, err)
		}
	}
}
