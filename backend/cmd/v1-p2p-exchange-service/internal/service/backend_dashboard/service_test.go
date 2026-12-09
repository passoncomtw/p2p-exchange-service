package backenddashboard_service

import (
	"testing"
	"time"
)

func TestTaipeiDayRange(t *testing.T) {
	cases := []struct {
		name     string
		now      time.Time
		wantFrom string
		wantTo   string
	}{
		{"UTC 16:00 已是台北隔日", time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC), "2026-12-10T00:00:00+08:00", "2026-12-11T00:00:00+08:00"},
		{"UTC 15:59:59 仍是台北當日", time.Date(2026, 12, 9, 15, 59, 59, 0, time.UTC), "2026-12-09T00:00:00+08:00", "2026-12-10T00:00:00+08:00"},
		{"UTC 00:00", time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), "2026-12-09T00:00:00+08:00", "2026-12-10T00:00:00+08:00"},
		{"跨月", time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC), "2027-01-01T00:00:00+08:00", "2027-01-02T00:00:00+08:00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from, to := taipeiDayRange(tc.now)
			if got := from.Format(time.RFC3339); got != tc.wantFrom {
				t.Fatalf("from = %s, want %s", got, tc.wantFrom)
			}
			if got := to.Format(time.RFC3339); got != tc.wantTo {
				t.Fatalf("to = %s, want %s", got, tc.wantTo)
			}
		})
	}
}
