package listing_service

import (
	"testing"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// TestCreateBuyListing 買幣掛單：不鎖定額度、不取錢包鎖、不查詢收款方式（payment_method_id 為 NULL），
// 其餘與賣幣掛單相同（商家守衛、系統上下限、暫停下單檢查都在交易內執行）。
func TestCreateBuyListing(t *testing.T) {
	d := newCreateDeps()
	d.payments.methods = []*entity.PaymentMethod{}
	in := validCreateInput()
	in.Type = entity.ListingTypeBuy

	resp, err := d.create(in)
	if err != nil {
		t.Fatalf("create buy listing: %v", err)
	}
	if resp == nil || resp.ID != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if d.wallet.freezeCalls != 0 || d.wallet.lockCalls != 0 || d.payments.calls != 0 {
		t.Fatalf("freeze=%d lock=%d payment=%d, want 0/0/0", d.wallet.freezeCalls, d.wallet.lockCalls, d.payments.calls)
	}
	if *d.txCount != 1 || d.suspensions.calls != 1 {
		t.Fatalf("tx=%d suspension checks=%d, want 1/1", *d.txCount, d.suspensions.calls)
	}
	l := d.listings.created
	if l.Type != entity.ListingTypeBuy || l.Status != entity.ListingStatusActive || l.PaymentMethodID != nil ||
		!l.TotalAmount.Equal(in.TotalAmount) || !l.RemainingAmount.Equal(in.TotalAmount) {
		t.Fatalf("created listing = %+v", l)
	}
}

// TestCreateBuyListingKeepsChecks 買幣掛單同樣受系統單筆上下限與暫停下單限制，被拒時不寫入（交易回滾）。
func TestCreateBuyListingKeepsChecks(t *testing.T) {
	t.Run("below platform minimum", func(t *testing.T) {
		d := newCreateDeps()
		in := validCreateInput()
		in.Type = entity.ListingTypeBuy
		in.Terms.MinOrderFiat = dec("1")
		if _, err := d.create(in); errCode(t, err) != 400 || d.listings.createCalls != 0 {
			t.Fatalf("err=%v create=%d", err, d.listings.createCalls)
		}
	})
	t.Run("suspended owner", func(t *testing.T) {
		d := newCreateDeps()
		d.suspensions.suspended = map[int64]string{testUID: "違規測試"}
		in := validCreateInput()
		in.Type = entity.ListingTypeBuy
		if _, err := d.create(in); errCode(t, err) != 403 || d.wallet.freezeCalls != 0 {
			t.Fatalf("err=%v freeze=%d", err, d.wallet.freezeCalls)
		}
	})
}

// TestCreateListingType type 空值與 sell 建立賣幣掛單（鎖定總量），其他值回 400 且不開交易。
func TestCreateListingType(t *testing.T) {
	for _, listingType := range []string{"", entity.ListingTypeSell} {
		d := newCreateDeps()
		in := validCreateInput()
		in.Type = listingType
		if _, err := d.create(in); err != nil {
			t.Fatalf("type %q: %v", listingType, err)
		}
		if d.listings.created.Type != entity.ListingTypeSell || d.wallet.freezeCalls != 1 {
			t.Fatalf("type %q: created %q freeze=%d", listingType, d.listings.created.Type, d.wallet.freezeCalls)
		}
	}
	for _, listingType := range []string{"BUY", "swap", " sell"} {
		d := newCreateDeps()
		in := validCreateInput()
		in.Type = listingType
		if _, err := d.create(in); errCode(t, err) != 400 || *d.txCount != 0 || d.wallet.lockCalls != 0 {
			t.Fatalf("type %q: err=%v tx=%d lock=%d", listingType, err, *d.txCount, d.wallet.lockCalls)
		}
	}
}
