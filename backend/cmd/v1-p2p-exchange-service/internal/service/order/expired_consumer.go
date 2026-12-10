package order_service

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/orderallocation"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/pkg/mq"
)

const expiredOrderLockTTL = 30 * time.Second

type ExpiredOrderConsumerDeps struct {
	fx.In

	DB            sqlx.SqlConn
	RDB           *rdb.Client
	Subscriber    mq.Subscriber
	OrderRepo     orderrepo.OrderRepository
	ListingRepo   listingrepo.ListingRepository
	WalletRepo    walletrepo.WalletRepository
	StatusLogRepo orderstatuslogrepo.OrderStatusLogRepository
	Publisher     mq.Publisher `optional:"true"`
}

// RegisterExpiredOrderConsumer 訂閱 order.timeout.check，批次取消超時訂單。
func RegisterExpiredOrderConsumer(deps ExpiredOrderConsumerDeps) {
	if err := deps.Subscriber.Subscribe("order.timeout.check", func(ctx context.Context, _ []byte) error {
		return ProcessExpiredOrders(ctx, deps)
	}); err != nil {
		logx.Errorf("expired-order: subscribe error: %v", err)
	}
}

// ProcessExpiredOrders 是 order.timeout.check 的處理函式：查出付款逾時的 matched 訂單並逐筆轉為 timeout。
// 不使用 deps.Subscriber；匯出供整合測試直接觸發逾時流程。
func ProcessExpiredOrders(ctx context.Context, deps ExpiredOrderConsumerDeps) error {
	orders, err := deps.OrderRepo.FindExpired(ctx)
	if err != nil {
		return fmt.Errorf("find expired orders: %w", err)
	}
	for _, o := range orders {
		timedOut, err := cancelExpiredOrder(ctx, deps, o)
		if err != nil {
			logx.Errorf("expired-order: cancel order %d error: %v", o.ID, err)
			continue
		}
		if timedOut {
			PublishOrderStatusChanged(deps.Publisher, o, "timeout")
		}
	}
	return nil
}

// cancelExpiredOrder 把逾時的 matched 訂單轉為 timeout，資產處理與使用者取消相同（orderallocation.ReleaseInTx）。
// 回傳本次是否實際完成狀態轉換；已被付款、取消或其他程序處理時回傳 false。
func cancelExpiredOrder(ctx context.Context, deps ExpiredOrderConsumerDeps, order *entity.Order) (bool, error) {
	if deps.RDB != nil {
		lockKey := fmt.Sprintf("processing:order:%d", order.ID)
		unlock, err := deps.RDB.AcquireLock(ctx, lockKey, expiredOrderLockTTL)
		if err != nil {
			return false, nil
		}
		defer unlock()
	}

	timedOut := false
	err := deps.DB.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		result, err := session.ExecCtx(ctx,
			`UPDATE orders SET status = 'timeout', cancelled_at = NOW(), updated_at = NOW()
			 WHERE id = $1 AND status = 'matched'`,
			order.ID,
		)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}

		if err := orderallocation.ReleaseInTx(ctx, session, deps.ListingRepo, deps.WalletRepo, order); err != nil {
			return fmt.Errorf("release order allocation: %w", err)
		}

		fromStatus := "matched"
		if err := deps.StatusLogRepo.AppendInTx(ctx, session, &orderstatuslogrepo.OrderStatusLog{
			OrderID:      order.ID,
			FromStatus:   &fromStatus,
			ToStatus:     "timeout",
			OperatorType: "system",
		}); err != nil {
			return err
		}
		timedOut = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return timedOut, nil
}
