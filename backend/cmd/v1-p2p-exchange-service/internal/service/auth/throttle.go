package auth_service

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
	// loginMaxFailures 同一識別碼 + 來源 IP 連續失敗達此次數即鎖定。
	loginMaxFailures = 5
	// loginLockDuration 鎖定時間；每次失敗都會重設計數的存活時間。
	loginLockDuration = 15 * time.Minute

	loginFailureKeyPrefix = "app:login:fail:"
)

// LoginThrottle App 登入失敗節流（與後台登入相同的規則，key 前綴不同）。
// identifier 為正規化後的識別碼：符合手機格式時為 09 開頭號碼，否則為原始帳號名。
// Redis 不可用時一律放行並記錄錯誤，避免 Redis 故障導致所有使用者無法登入。
type LoginThrottle interface {
	Locked(ctx context.Context, identifier, ip string) bool
	RecordFailure(ctx context.Context, identifier, ip string)
	Reset(ctx context.Context, identifier, ip string)
}

type redisLoginThrottle struct {
	rdb *rdb.Client
}

// NewLoginThrottle 建立以 Redis 計數的登入節流；rdbClient 為 nil 時所有檢查皆放行。
func NewLoginThrottle(rdbClient *rdb.Client) LoginThrottle {
	return &redisLoginThrottle{rdb: rdbClient}
}

func (t *redisLoginThrottle) Locked(ctx context.Context, identifier, ip string) bool {
	if t.rdb == nil {
		logx.WithContext(ctx).Error("[app-login] throttle skipped: redis not configured")
		return false
	}
	val, found, err := t.rdb.Get(ctx, loginFailureKey(identifier, ip))
	if err != nil {
		logx.WithContext(ctx).Errorf("[app-login] throttle check skipped: %v", err)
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

func (t *redisLoginThrottle) RecordFailure(ctx context.Context, identifier, ip string) {
	if t.rdb == nil {
		return
	}
	if _, err := t.rdb.IncrWithTTL(ctx, loginFailureKey(identifier, ip), loginLockDuration); err != nil {
		logx.WithContext(ctx).Errorf("[app-login] throttle record skipped: %v", err)
	}
}

func (t *redisLoginThrottle) Reset(ctx context.Context, identifier, ip string) {
	if t.rdb == nil {
		return
	}
	if err := t.rdb.Del(ctx, loginFailureKey(identifier, ip)); err != nil {
		logx.WithContext(ctx).Errorf("[app-login] throttle reset skipped: %v", err)
	}
}

// loginFailureKey 以雜湊固定 key 長度，避免任意長度的輸入直接成為 Redis key，也不在 Redis 留下明碼手機號碼。
func loginFailureKey(identifier, ip string) string {
	sum := sha256.Sum256([]byte(identifier + "\x00" + ip))
	return loginFailureKeyPrefix + hex.EncodeToString(sum[:])
}
