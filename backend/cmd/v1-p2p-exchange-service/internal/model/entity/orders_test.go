package entity

import (
	"testing"
	"time"
)

const (
	testSeller int64 = 11
	testBuyer  int64 = 22
)

// TestOrderOwnerAndTaker 掛單擁有者與吃單者依 listing_type 決定：sell 掛單擁有者為賣方、buy 掛單擁有者為買方；
// 未知類型兩者皆為 0（一律不授權）。
func TestOrderOwnerAndTaker(t *testing.T) {
	cases := []struct {
		listingType      string
		wantOwner, taker int64
	}{
		{ListingTypeSell, testSeller, testBuyer},
		{ListingTypeBuy, testBuyer, testSeller},
		{"", 0, 0},
		{"swap", 0, 0},
	}
	for _, tc := range cases {
		o := Order{ListingType: tc.listingType, SellerID: testSeller, BuyerID: testBuyer}
		if got := o.OwnerID(); got != tc.wantOwner {
			t.Errorf("%q OwnerID = %d, want %d", tc.listingType, got, tc.wantOwner)
		}
		if got := o.TakerID(); got != tc.taker {
			t.Errorf("%q TakerID = %d, want %d", tc.listingType, got, tc.taker)
		}
	}
}

// TestOrderAwaitingRelease 待放行：有放行期限的 matched（兩種掛單），或 sell 掛單的 paid 舊資料；
// 放行期限為 NULL 的 matched 舊資料與 buy 掛單的 paid 舊資料不可放行。
func TestOrderAwaitingRelease(t *testing.T) {
	deadline := time.Now().Add(time.Minute)
	cases := []struct {
		listingType, status string
		deadline            *time.Time
		want                bool
	}{
		{ListingTypeSell, "matched", &deadline, true},
		{ListingTypeBuy, "matched", &deadline, true},
		{ListingTypeSell, "matched", nil, false},
		{ListingTypeBuy, "matched", nil, false},
		{ListingTypeSell, "paid", &deadline, true},
		{ListingTypeBuy, "paid", &deadline, false},
		{ListingTypeBuy, "paid", nil, false},
		{"", "paid", &deadline, false},
		{ListingTypeSell, "completed", &deadline, false},
		{ListingTypeBuy, "cancelled", &deadline, false},
	}
	for _, tc := range cases {
		o := Order{ListingType: tc.listingType, Status: tc.status, ReleaseDeadline: tc.deadline}
		if got := o.AwaitingRelease(); got != tc.want {
			t.Errorf("%s/%s deadline=%v: AwaitingRelease = %v, want %v", tc.listingType, tc.status, tc.deadline != nil, got, tc.want)
		}
	}
}
