package exchangerate_service

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

// SyncInterval 同步間隔。
const SyncInterval = time.Hour

// SyncRunner 啟動時同步一次，之後每 SyncInterval 同步一次。
// Scheduler 以獨立 goroutine 執行 Run，首次同步不阻塞服務啟動；ctx 取消後結束。
type SyncRunner struct {
	svc      ExchangeRateService
	interval time.Duration
}

func NewSyncRunner(svc ExchangeRateService) *SyncRunner {
	return &SyncRunner{svc: svc, interval: SyncInterval}
}

func (r *SyncRunner) Name() string { return "exchange-rate-sync" }

func (r *SyncRunner) Run(ctx context.Context) {
	r.syncSafely(ctx)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.syncSafely(ctx)
		}
	}
}

// syncSafely 任何 panic 只結束本次同步，runner 繼續執行（goroutine 內未處理的 panic 會終止整個服務）。
func (r *SyncRunner) syncSafely(ctx context.Context) {
	defer func() {
		if rec := recover(); rec != nil {
			logx.WithContext(ctx).Errorf("[exchange-rate] sync panic: %v", rec)
		}
	}()
	r.svc.SyncAll(ctx)
}
