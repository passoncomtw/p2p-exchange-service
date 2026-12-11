package server

// 營運帳務流水與掛單列表 ownerName 遮罩的 PostgreSQL 整合測試（拋棄式資料庫）；TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	backend_ledger_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_ledger"
	"p2p-exchange/internal/mask"
)

// TestOpsOwnerNameMasksPhone 手機號碼帳號在營運帳務流水與掛單列表的 ownerName 為遮罩號碼；商家名稱不受影響。
func TestOpsOwnerNameMasksPhone(t *testing.T) {
	h := newAppFieldsHarness(t)
	ctx := context.Background()

	m := h.newActiveMerchant(t, "1000")
	merchantName := h.merchantNameOf(t, m)
	h.createListing(t, m, "100")
	owner, phone := h.phoneUser(t, "1000")
	listingID, _ := h.legacySellListing(t, owner, h.fundedAppUser(t, "1"), "100", "300")
	masked := mask.Phone(phone)
	if masked == phone {
		t.Fatalf("phone %s is not maskable", phone)
	}

	ledgers, err := backend_ledger_service.New(h.wallets).List(ctx, backend_interface.ListLedgersRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	ledgerNames := map[int64]string{}
	for _, l := range ledgers.List {
		ledgerNames[l.UserID] = l.OwnerName
	}
	if ledgerNames[owner] != masked {
		t.Fatalf("ledger ownerName of phone account = %q, want %q", ledgerNames[owner], masked)
	}
	if ledgerNames[m.appUserID] != merchantName {
		t.Fatalf("ledger ownerName of merchant = %q, want %q", ledgerNames[m.appUserID], merchantName)
	}

	listings, err := h.backendAdmin.ListListings(ctx, backend_interface.BackendListListingsRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	foundMerchant := false
	for _, l := range listings.List {
		if l.ID == listingID && l.OwnerName != masked {
			t.Fatalf("listing ownerName of phone account = %q, want %q", l.OwnerName, masked)
		}
		if l.MerchantID == m.id {
			foundMerchant = true
			if l.OwnerName != merchantName {
				t.Fatalf("listing ownerName of merchant = %q, want %q", l.OwnerName, merchantName)
			}
		}
	}
	if !foundMerchant {
		t.Fatal("merchant listing missing")
	}

	for label, resp := range map[string]any{"ledgers": ledgers, "listings": listings} {
		raw, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), phone) {
			t.Fatalf("%s response contains the full phone number: %s", label, raw)
		}
	}
}
