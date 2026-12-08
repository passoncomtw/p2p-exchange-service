package backend_auth_service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"p2p-exchange/internal/infra/rdb"
)

const (
	// loginMaxFailures 同一帳號 + 來源 IP 連續失敗達此次數即鎖定。
	loginMaxFailures = 5
	// loginLockDuration 鎖定時間；每次失敗都會重設計數的存活時間。
	loginLockDuration = 15 * time.Minute

	loginFailureKeyPrefix = "backend:login:fail:"
)

// LoginThrottle 後台登入失敗節流。
// Redis 不可用時一律放行並記錄錯誤，避免 Redis 故障導致所有管理員無法登入。
type LoginThrottle interface {
	Locked(ctx context.Context, username, ip string) bool
	RecordFailure(ctx context.Context, username, ip string)
	Reset(ctx context.Context, username, ip string)
}

type redisLoginThrottle struct {
	rdb *rdb.Client
}

// NewLoginThrottle 建立以 Redis 計數的登入節流；rdbClient 為 nil 時所有檢查皆放行。
func NewLoginThrottle(rdbClient *rdb.Client) LoginThrottle {
	return &redisLoginThrottle{rdb: rdbClient}
}

func (t *redisLoginThrottle) Locked(ctx context.Context, username, ip string) bool {
	if t.rdb == nil {
		logx.WithContext(ctx).Error("[backend-login] throttle skipped: redis not configured")
		return false
	}
	val, found, err := t.rdb.Get(ctx, loginFailureKey(username, ip))
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] throttle check skipped: %v", err)
		return false
	}
	if !found {
		return false
	}
	count, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return false
	}
	return count >= loginMaxFailures
}

func (t *redisLoginThrottle) RecordFailure(ctx context.Context, username, ip string) {
	if t.rdb == nil {
		return
	}
	if _, err := t.rdb.IncrWithTTL(ctx, loginFailureKey(username, ip), loginLockDuration); err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] throttle record skipped: %v", err)
	}
}

func (t *redisLoginThrottle) Reset(ctx context.Context, username, ip string) {
	if t.rdb == nil {
		return
	}
	if err := t.rdb.Del(ctx, loginFailureKey(username, ip)); err != nil {
		logx.WithContext(ctx).Errorf("[backend-login] throttle reset skipped: %v", err)
	}
}

// loginFailureKey 以雜湊固定 key 長度，避免任意長度的帳號輸入直接成為 Redis key。
func loginFailureKey(username, ip string) string {
	sum := sha256.Sum256([]byte(username + "\x00" + ip))
	return loginFailureKeyPrefix + hex.EncodeToString(sum[:])
}
