// cmd/collector — 資金歸集程序（獨立部署）
// 此程序是系統中唯一持有 TRON_DEPOSIT_XPRV 的元件；不得與 API 服務共用程序空間。
//
// 執行方式：
//
//	DATABASE_URL=... TRON_GRID_URL=... TRON_DEPOSIT_XPRV=... \
//	TRON_HOT_WALLET_ADDRESS=... TRON_GAS_WALLET_ADDRESS=... TRON_GAS_WALLET_PRIVATE_KEY=... \
//	./collector
//
// 以下情況退出：
//   - 設定驗證失敗
//   - DB 或 TronGrid 連線失敗
//   - 收到 SIGINT / SIGTERM
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	c, err := newCollector(ctx, cfg)
	if err != nil {
		slog.Error("init collector", "err", err)
		os.Exit(1)
	}
	defer c.close()

	slog.Info("collector started", "scheduleUTC", cfg.ScheduleHourUTC, "pollInterval", cfg.PollIntervalSeconds)

	pollTicker := time.NewTicker(time.Duration(cfg.PollIntervalSeconds) * time.Second)
	defer pollTicker.Stop()

	// 每日排程計算下次執行時間。
	nextScheduled := nextScheduledTime(cfg.ScheduleHourUTC)
	slog.Info("next scheduled collection", "at", nextScheduled.Format(time.RFC3339))

	for {
		select {
		case <-ctx.Done():
			slog.Info("collector stopping")
			return

		case now := <-time.After(time.Until(nextScheduled)):
			nextScheduled = nextScheduledTime(cfg.ScheduleHourUTC)
			slog.Info("running scheduled collection", "at", now.Format(time.RFC3339))
			if err := c.runScheduled(ctx); err != nil {
				slog.Error("scheduled collection failed", "err", err)
			}
			slog.Info("next scheduled collection", "at", nextScheduled.Format(time.RFC3339))

		case <-pollTicker.C:
			// 輪詢手動觸發的請求。
			if err := c.processPendingManualRequests(ctx); err != nil {
				slog.Error("process manual requests", "err", err)
			}
		}
	}
}

// nextScheduledTime 計算下一次排程執行的 UTC 時間。
func nextScheduledTime(hourUTC int) time.Time {
	now := time.Now().UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), hourUTC, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// processPendingManualRequests 查找後台手動觸發的 pending 請求並執行。
func (c *collector) processPendingManualRequests(ctx context.Context) error {
	rows, err := c.db.Query(ctx,
		`SELECT id FROM fund_collection_requests
		 WHERE trigger_type='manual' AND status='pending'
		 ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`,
	)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		slog.Info("processing manual request", "requestID", id)
		if err := c.runManual(ctx, id); err != nil {
			slog.Error("manual request failed", "requestID", id, "err", err)
		}
	}
	return nil
}
