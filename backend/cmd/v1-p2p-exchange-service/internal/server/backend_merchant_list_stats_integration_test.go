package server

// 營運商家列表 activeListings、lockedAmount 的 PostgreSQL 整合測試（拋棄式資料庫）；TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"testing"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
)

// countingMerchantRepo 記錄統計查詢次數的商家 repository。
type countingMerchantRepo struct {
	merchantrepo.MerchantRepository
	listStatsCalls int
	statsCalls     int
}

func (r *countingMerchantRepo) FindListStats(ctx context.Context, ids []int64, currency string) (map[int64]entity.MerchantListStats, error) {
	r.listStatsCalls++
	return r.MerchantRepository.FindListStats(ctx, ids, currency)
}

func (r *countingMerchantRepo) FindStats(ctx context.Context, id int64, currency string) (*entity.MerchantStats, error) {
	r.statsCalls++
	return r.MerchantRepository.FindStats(ctx, id, currency)
}

// TestBackendMerchantListStats 列表每筆的 activeListings、lockedAmount 與詳情 stats 一致，且整頁只查一次統計。
func TestBackendMerchantListStats(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()

	busy := h.newActiveMerchant(t, "1000")
	h.createListing(t, busy, "100")
	h.createListing(t, busy, "200")
	h.createBuyListing(t, busy, "50")
	taker := h.fundedAppUser(t, "1")
	h.mustTake(t, taker, h.createListing(t, busy, "100"), "300")
	idle := h.newActiveMerchant(t, "10")
	_ = h.newActiveMerchant(t, "0")

	repo := &countingMerchantRepo{MerchantRepository: h.merchants}
	wallets := h.wallets
	admin := merchant_admin_service.New(h.settings, repo, listingrepo.New(h.conn), wallets,
		cryptodeposit_service.New(&config.Config{}, cryptodepositrepo.New(h.conn), nil, nil),
		cryptowithdraw_service.New(h.conn, wallets, cryptowithdrawrepo.New(h.conn), systemsettingrepo.New(h.conn), nil))

	list, err := admin.List(ctx, backend_interface.ListMerchantsRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if repo.listStatsCalls != 1 || repo.statsCalls != 0 {
		t.Fatalf("stats queries: list=%d per-merchant=%d, want 1 and 0", repo.listStatsCalls, repo.statsCalls)
	}
	if len(list.List) < 3 {
		t.Fatalf("merchants = %d, want >= 3", len(list.List))
	}
	seen := map[int64]backend_interface.MerchantListItem{}
	for _, item := range list.List {
		detail, err := admin.Get(ctx, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if item.ActiveListings != detail.Stats.ActiveListings || item.LockedAmount != detail.Stats.LockedAmount {
			t.Fatalf("merchant %d list (%d, %s) != detail (%d, %s)", item.ID,
				item.ActiveListings, item.LockedAmount, detail.Stats.ActiveListings, detail.Stats.LockedAmount)
		}
		seen[item.ID] = item
	}
	if got := seen[busy.id]; got.ActiveListings != 4 {
		t.Fatalf("busy merchant activeListings = %d, want 4", got.ActiveListings)
	}
	requireDecimal(t, "busy merchant lockedAmount", seen[busy.id].LockedAmount, "400")
	requireDecimal(t, "idle merchant lockedAmount", seen[idle.id].LockedAmount, "0")
	if seen[idle.id].ActiveListings != 0 {
		t.Fatalf("idle merchant activeListings = %d", seen[idle.id].ActiveListings)
	}
}
