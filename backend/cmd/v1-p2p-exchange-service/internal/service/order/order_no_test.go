package order_service

import (
	"regexp"
	"testing"
	"time"
)

func TestNewOrderNo(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	pattern := regexp.MustCompile(`^P2P20261209\d{12}$`)
	seen := make(map[string]bool)
	for i := 0; i < 10_000; i++ {
		no := newOrderNo(now)
		if !pattern.MatchString(no) {
			t.Fatalf("unexpected order no %q", no)
		}
		if seen[no] {
			t.Fatalf("duplicated order no %q", no)
		}
		seen[no] = true
	}
}
