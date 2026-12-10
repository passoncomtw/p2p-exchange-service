package walletrepo

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"p2p-exchange/internal/infra/rdb"
)

// TestIntegrationAcquireLocks 錢包鎖的 key 名稱、TTL、互斥與解鎖。
func TestIntegrationAcquireLocks(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set; skipping wallet lock integration test")
	}
	client := rdb.NewFromConfig(rdb.Config{Addr: addr})
	defer client.Close()
	inspector := redis.NewClient(&redis.Options{Addr: addr})
	defer inspector.Close()

	ctx := context.Background()
	repo := New(nil, client)
	// 每次執行使用不同的 uid，避免與前次執行殘留的鎖互相影響。
	uid := time.Now().UnixNano()
	key := fmt.Sprintf("lock:wallet:%d:USDT", uid)

	unlock, err := repo.AcquireLocks(ctx, []int64{uid}, "USDT")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	ttl, err := inspector.PTTL(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 5*time.Second || ttl > 10*time.Second {
		t.Fatalf("ttl of %s = %v, want (5s, 10s]", key, ttl)
	}
	if _, err := repo.AcquireLocks(ctx, []int64{uid}, "USDT"); err == nil {
		t.Fatal("acquiring a held lock must fail")
	}

	unlock()
	n, err := inspector.Exists(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%s still exists after unlock", key)
	}
}
