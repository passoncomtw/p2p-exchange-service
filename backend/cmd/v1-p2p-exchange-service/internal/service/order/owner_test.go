package order_service

import (
	"context"
	"reflect"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const testStrangerID int64 = 3003

// seedPendingOrder 種入建單後的待放行訂單（有放行期限）：sell 掛單的額度仍在賣方鎖定內；
// buy 掛單由吃單的賣方鎖定 cryptoAmount。兩者的掛單剩餘量皆已扣減。
func seedPendingOrder(d *testDeps) {
	seedOrder(d, "matched")
	setReleaseDeadline(d)
	if d.store.state.listing.Type == entity.ListingTypeBuy {
		d.store.setWallet(testSellerID, testListingSize-testCryptoValue, testCryptoValue)
	}
	d.store.state.listing.RemainingAmount = toDecimal(testListingSize - testCryptoValue)
}

// TestConfirmOnlyByListingOwner 只有掛單擁有者可放行：吃單者與第三人回 403 且狀態、錢包、掛單皆不變；
// 擁有者放行後資金由賣方鎖定轉給買方，狀態紀錄的操作人依擁有者實際身分記為 seller（sell 掛單）或 buyer（buy 掛單）。
func TestConfirmOnlyByListingOwner(t *testing.T) {
	wantOperator := map[string]string{"sell": "seller", "buy": "buyer"}
	for _, listingType := range []string{"sell", "buy"} {
		t.Run(listingType, func(t *testing.T) {
			d := newDepsFor(listingType)
			seedPendingOrder(d)
			before := d.store.state.clone()

			for _, uid := range []int64{takerOf(listingType), testStrangerID, 0} {
				err := d.svc.Confirm(context.Background(), uid, testOrderID)
				if code := errCode(t, err); code != 403 {
					t.Fatalf("uid %d: expected 403, got %d (%v)", uid, code, err)
				}
			}
			if !reflect.DeepEqual(d.store.state, before) || len(d.store.calls) != 0 {
				t.Fatalf("rejected confirm must not touch anything, calls=%v", d.store.calls)
			}

			if err := d.svc.Confirm(context.Background(), ownerOf(listingType), testOrderID); err != nil {
				t.Fatalf("owner confirm: %v", err)
			}
			if got := d.store.state.orders[testOrderID].Status; got != "completed" {
				t.Fatalf("status = %q", got)
			}
			assertWallet(t, d, testBuyerID, testCryptoValue, 0)
			logs := d.store.state.logs
			if len(logs) != 1 || logs[0].OperatorType != wantOperator[listingType] || *logs[0].OperatorID != ownerOf(listingType) {
				t.Fatalf("status log = %+v, want operator %s", logs, wantOperator[listingType])
			}
		})
	}
}

// TestConfirmRejectsLegacyPaidBuyOrder buy 掛單的 paid 舊資料（原本由賣方使用者放行）一律不可放行：
// 擁有者回 400、吃單者回 403，狀態與錢包皆不變。sell 掛單的 paid 舊資料仍可由擁有者放行。
func TestConfirmRejectsLegacyPaidBuyOrder(t *testing.T) {
	d := newBuyDeps()
	seedPendingOrder(d)
	o := d.store.state.orders[testOrderID]
	o.Status = "paid"
	d.store.state.orders[testOrderID] = o
	before := d.store.state.clone()

	if err := d.svc.Confirm(context.Background(), testBuyerID, testOrderID); errCode(t, err) != 400 || err != errNotAwaitingRelease {
		t.Fatalf("owner confirm of paid buy order: %v", err)
	}
	if err := d.svc.Confirm(context.Background(), testSellerID, testOrderID); errCode(t, err) != 403 {
		t.Fatalf("taker confirm of paid buy order: %v", err)
	}
	if !reflect.DeepEqual(d.store.state, before) || len(d.store.calls) != 0 {
		t.Fatalf("state must be unchanged, calls=%v", d.store.calls)
	}

	sell := newSellDeps()
	seedPendingOrder(sell)
	so := sell.store.state.orders[testOrderID]
	so.Status = "paid"
	sell.store.state.orders[testOrderID] = so
	if err := sell.svc.Confirm(context.Background(), testSellerID, testOrderID); err != nil {
		t.Fatalf("owner confirm of paid sell order: %v", err)
	}
}

// TestCancelECPayOrderByOwnerRejected 綠界付款管道的訂單：掛單擁有者取消回既有的 400，狀態與錢包不變；
// 吃單者（buy 掛單為賣方使用者）可取消，鎖定額度退回原處。manual 管道雙方皆可取消。
func TestCancelECPayOrderByOwnerRejected(t *testing.T) {
	for _, listingType := range []string{"sell", "buy"} {
		t.Run(listingType+"/ecpay", func(t *testing.T) {
			d := newDepsFor(listingType)
			seedPendingOrder(d)
			o := d.store.state.orders[testOrderID]
			o.PaymentChannel = entity.PaymentChannelECPay
			d.store.state.orders[testOrderID] = o
			before := d.store.state.clone()

			if err := d.cancel(ownerOf(listingType)); err != errECPayOrderSellerCancel {
				t.Fatalf("owner cancel: %v", err)
			}
			if !reflect.DeepEqual(d.store.state, before) {
				t.Fatal("rejected cancel must not change state")
			}
			if err := d.cancel(takerOf(listingType)); err != nil {
				t.Fatalf("taker cancel: %v", err)
			}
			assertWallet(t, d, testSellerID, sellerAvailableAfterCancel(listingType), sellerFrozenAfterCancel(listingType))
			assertRemaining(t, d, testListingSize)
		})
		t.Run(listingType+"/manual", func(t *testing.T) {
			d := newDepsFor(listingType)
			seedPendingOrder(d)
			if err := d.cancel(ownerOf(listingType)); err != nil {
				t.Fatalf("owner cancel: %v", err)
			}
			wantOperator := map[string]string{"sell": "seller", "buy": "buyer"}[listingType]
			if logs := d.store.state.logs; len(logs) != 1 || logs[0].OperatorType != wantOperator {
				t.Fatalf("status log = %+v", logs)
			}
			assertWallet(t, d, testSellerID, sellerAvailableAfterCancel(listingType), sellerFrozenAfterCancel(listingType))
		})
	}
}

// sell 掛單的訂單取消後額度回到掛單（賣方鎖定不變）；buy 掛單的訂單取消後吃單者鎖定解回可用。
func sellerAvailableAfterCancel(listingType string) float64 {
	if listingType == "buy" {
		return testListingSize
	}
	return 0
}

func sellerFrozenAfterCancel(listingType string) float64 {
	if listingType == "buy" {
		return 0
	}
	return testListingSize
}

// TestCancelByStrangerForbidden 非買賣雙方取消回 403。
func TestCancelByStrangerForbidden(t *testing.T) {
	d := newBuyDeps()
	seedPendingOrder(d)
	err := d.svc.Cancel(context.Background(), testStrangerID, app_interface.CancelOrderRequest{ID: testOrderID, Reason: "x"})
	if errCode(t, err) != 403 {
		t.Fatalf("expected 403, got %v", err)
	}
}
