package postgresql

import "testing"

func TestPoolSharedPerDSN(t *testing.T) {
	a := pool("postgres://u@localhost:1/a")
	b := pool("postgres://u@localhost:1/a")
	c := pool("postgres://u@localhost:1/c")
	if a != b {
		t.Fatal("same DSN should share one pool")
	}
	if a == c {
		t.Fatal("different DSN should not share a pool")
	}
	if got := a.Stats().MaxOpenConnections; got != maxOpenConns {
		t.Fatalf("max open conns = %d, want %d", got, maxOpenConns)
	}
}
