// Package orderallocation 釋放一筆訂單佔用的掛單剩餘量與凍結額度，
// 供訂單取消、逾時、放行時退回未放行數量與後台 refund 共用（獨立成小型 package，避免 order 與 backend_admin 互相依賴）；
// 並提供依實付金額計算放行數量的純函式。
package orderallocation

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/money"
)

// ReleasableAmountFor 依實付金額計算放行數量：
//
//   - paidAmount 為 NULL（manual 訂單，或本功能之前已付款的訂單）：放行 cryptoAmount。
//   - 否則為 min(cryptoAmount, money.FiatToCrypto(paidAmount, price))，換算無條件捨去；
//     實付金額或單價不為正時為 0。
//
// 回傳 0 代表沒有可放行的數量，呼叫端不得據此轉換訂單狀態。
func ReleasableAmountFor(cryptoAmount, price decimal.Decimal, paidAmount decimal.NullDecimal) decimal.Decimal {
	if !paidAmount.Valid {
		return cryptoAmount
	}
	converted, err := money.FiatToCrypto(paidAmount.Decimal, price)
	if err != nil {
		return decimal.Zero
	}
	return decimal.Min(cryptoAmount, converted)
}

// ReleasableAmount 為訂單目前的實付金額對應的放行數量（見 ReleasableAmountFor）。
func ReleasableAmount(o *entity.Order) decimal.Decimal {
	return ReleasableAmountFor(o.CryptoAmount, o.Price, o.PaidAmount)
}

// SettledReleasedAmount 已完成訂單實際放行的數量：released_amount 為 NULL 時視為 cryptoAmount。
// 非 completed 的訂單回傳 nil。
func SettledReleasedAmount(o *entity.Order) *decimal.Decimal {
	if o.Status != "completed" {
		return nil
	}
	if o.ReleasedAmount.Valid {
		v := o.ReleasedAmount.Decimal
		return &v
	}
	v := o.CryptoAmount
	return &v
}

// ReleaseInTx 依 p2p-order「吃單的凍結規則」釋放 order 佔用的全部額度（cryptoAmount），即 ReturnInTx(order.CryptoAmount)。
//
// 呼叫合約同 ReturnInTx。
func ReleaseInTx(
	ctx context.Context,
	session sqlx.Session,
	listingRepo listingrepo.ListingRepository,
	walletRepo walletrepo.WalletRepository,
	order *entity.Order,
) error {
	return ReturnInTx(ctx, session, listingRepo, walletRepo, order, order.CryptoAmount)
}

// ReturnInTx 把 order 佔用額度中的 amount 退回，依掛單類型與狀態分支：
//
//   - buy 掛單：吃單者（訂單賣方）解凍 amount，並還原掛單 remainingAmount。
//   - sell 掛單且掛單為 active/paused：只還原 remainingAmount，額度留在掛單的凍結內。
//   - sell 掛單且掛單已 cancelled/completed：掛單結束時只解凍了當時的 remainingAmount，
//     這筆訂單的額度仍凍結在賣方錢包，因此只解凍賣方，不還原已結束掛單的剩餘量。
//
// amount 為 0 時不做任何事；為負或大於 cryptoAmount 時回錯誤。
// 解凍流水的 ref_order_no 為訂單編號，可追溯到這筆訂單；鎖定額度不足時 UnfreezeInTx 回錯誤，整筆交易回滾。
//
// 呼叫合約：
//  1. 必須在呼叫端的交易 session 內呼叫，與訂單狀態轉換同一筆交易提交或回滾。
//  2. 只能在訂單的條件式狀態轉換（WHERE status = 預期狀態）影響 1 列之後呼叫；
//     那個條件式 UPDATE 是防止同一筆訂單被重複釋放的唯一守衛。
//  3. 鎖序固定為「訂單列 → 掛單列（FOR UPDATE）→ 錢包列」。
func ReturnInTx(
	ctx context.Context,
	session sqlx.Session,
	listingRepo listingrepo.ListingRepository,
	walletRepo walletrepo.WalletRepository,
	order *entity.Order,
	amount decimal.Decimal,
) error {
	if amount.IsZero() {
		return nil
	}
	if amount.IsNegative() || amount.GreaterThan(order.CryptoAmount) {
		return fmt.Errorf("order %d return amount %s out of range", order.ID, amount)
	}

	listing, err := listingRepo.FindByIDForUpdateInTx(ctx, session, order.ListingID)
	if err != nil {
		return err
	}
	if listing.Type != order.ListingType {
		return fmt.Errorf("order %d listing type %q does not match listing %d type %q", order.ID, order.ListingType, listing.ID, listing.Type)
	}

	switch listing.Type {
	case "buy":
		if err := walletRepo.UnfreezeInTx(ctx, session, order.SellerID, order.CryptoCurrency, amount, order.OrderNo); err != nil {
			return err
		}
		return listingRepo.RestoreAmountInTx(ctx, session, listing.ID, amount)

	case "sell":
		switch listing.Status {
		case "active", "paused":
			return listingRepo.RestoreAmountInTx(ctx, session, listing.ID, amount)
		case "cancelled", "completed":
			return walletRepo.UnfreezeInTx(ctx, session, order.SellerID, order.CryptoCurrency, amount, order.OrderNo)
		default:
			return fmt.Errorf("listing %d has unknown status %q", listing.ID, listing.Status)
		}

	default:
		return fmt.Errorf("listing %d has unknown type %q", listing.ID, listing.Type)
	}
}
