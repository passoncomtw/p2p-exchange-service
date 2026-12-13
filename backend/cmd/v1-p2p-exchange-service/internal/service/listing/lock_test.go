package listing_service

import (
	"context"
	"errors"
	"testing"

	apierrors "p2p-exchange/internal/errors"
)

// TestWalletLockFailureStopsBeforeTransaction 錢包鎖取得失敗（被他人持有）時，建立與下架賣出掛單回 500，不進入交易。
func TestWalletLockFailureStopsBeforeTransaction(t *testing.T) {
	lockErr := apierrors.New(429, "resource is being processed, please retry")

	t.Run("create", func(t *testing.T) {
		d := newCreateDeps()
		d.wallet.lockErr = lockErr

		_, err := d.create(validCreateInput())
		if !errors.Is(err, apierrors.ErrInternal) {
			t.Fatalf("got %v, want ErrInternal", err)
		}
		if *d.txCount != 0 {
			t.Fatalf("transaction started %d times, want 0", *d.txCount)
		}
	})

	t.Run("cancel sell", func(t *testing.T) {
		d := newCreateDeps()
		d.wallet.lockErr = lockErr
		st, _ := newCancelDeps("sell")
		svc := New(createTxConn{txCount: d.txCount}, &cancelListingRepo{store: st}, d.wallet, nil, nil, nil)

		err := svc.Cancel(context.Background(), testUID, testCancelListingID, nil)
		if !errors.Is(err, apierrors.ErrInternal) {
			t.Fatalf("got %v, want ErrInternal", err)
		}
		if *d.txCount != 0 {
			t.Fatalf("transaction started %d times, want 0", *d.txCount)
		}
	})
}
