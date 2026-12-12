package rdb

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

func (c *Client) Get(ctx context.Context, key string) (string, bool, error) {
	val, err := c.rdb.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}
		return "", false, err
	}
	return val, true, nil
}

// GetDel 以單一指令原子取出並刪除 key（Redis 6.2 以上）；key 不存在時 found 為 false。
func (c *Client) GetDel(ctx context.Context, key string) (string, bool, error) {
	val, err := c.rdb.GetDel(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}
		return "", false, err
	}
	return val, true, nil
}

func (c *Client) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return c.rdb.Set(ctx, key, val, ttl).Err()
}

func (c *Client) Del(ctx context.Context, keys ...string) error {
	return c.rdb.Del(ctx, keys...).Err()
}

// GetOrSet 先查快取，未命中時執行 fn 並回寫。fn 失敗時不寫快取，直接回傳錯誤。
func (c *Client) GetOrSet(ctx context.Context, key string, ttl time.Duration, fn func() (string, error)) (string, error) {
	val, found, err := c.Get(ctx, key)
	if err != nil {
		return "", err
	}
	if found {
		return val, nil
	}
	val, err = fn()
	if err != nil {
		return "", err
	}
	_ = c.Set(ctx, key, val, ttl)
	return val, nil
}

// IncrWithTTL 將 key 的計數加一並重設存活時間，回傳加一後的值。
func (c *Client) IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	pipe := c.rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

// IncrFixedWindow 固定時間窗計數：key 不存在時建立並設定存活時間 window，之後只加一、不延長存活時間，回傳加一後的值。
// 以 MULTI/EXEC 依序執行 SET NX PX 與 INCR，不依賴 Redis 7 的 EXPIRE NX。
func (c *Client) IncrFixedWindow(ctx context.Context, key string, window time.Duration) (int64, error) {
	pipe := c.rdb.TxPipeline()
	pipe.SetNX(ctx, key, 0, window)
	incr := pipe.Incr(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}
