// Package backendledger_service 提供營運後台的帳務流水查詢（唯讀）：錢包可用與鎖定餘額的每一筆變動。
package backendledger_service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/mask"
)

const (
	listDefaultLimit = 20
	listMaxLimit     = 100
	// maxRefLength wallet_ledgers.ref_order_no 的欄位長度上限。
	maxRefLength = 30

	balanceAvailable = "available"
	balanceLocked    = "locked"

	refKindFiatDeposit   = "fiat_deposit"
	refKindCryptoDeposit = "crypto_deposit"
	refKindWithdrawal    = "withdrawal"
	refKindOrder         = "order"
	refKindListing       = "listing"
	refKindNone          = "none"
	refKindUnknown       = "unknown"
)

// balanceKindByType 每種流水類型的 amount 與 balance_after 針對哪個餘額（對照 wallet repository 寫入帳本的方式）：
// 扣自鎖定額度或增加鎖定額度的類型為 locked；其餘（含 freeze、unfreeze 對可用額度的變動）為 available。
var balanceKindByType = map[string]string{
	"deposit":            balanceAvailable,
	"freeze":             balanceAvailable,
	"unfreeze":           balanceAvailable,
	"transfer_in":        balanceAvailable,
	"crypto_deposit":     balanceAvailable,
	"fiat_deposit":       balanceAvailable,
	"fiat_dep_credit":    balanceAvailable,
	"transfer_out":       balanceLocked,
	"withdraw":           balanceLocked,
	"fee_deduct":         balanceLocked,
	"network_fee_deduct": balanceLocked,
	"crypto_withdraw":    balanceLocked,
	"fiat_withdraw":      balanceLocked,
	"fiat_dep_lock":      balanceLocked,
	"fiat_dep_release":   balanceLocked,
}

// listingRefPattern 掛單鎖定流水的 ref："L" 加掛單 ID。
var listingRefPattern = regexp.MustCompile(`^L[0-9]+$`)

// ErrTypeInvalid 流水類型不在 wallet_ledgers.type 的合法值內。
var ErrTypeInvalid = apierrors.New(400, "type 不是合法的流水類型")

// ErrRefTooLong 關聯單號搜尋字串超過欄位長度。
var ErrRefTooLong = apierrors.New(400, "ref 長度不可超過 30 字元")

// LedgerAdminService 營運帳務流水，僅查詢、不異動任何資料。
type LedgerAdminService interface {
	// List 依類型與關聯單號前綴篩選，時間新到舊分頁（limit 預設 20、上限 100），並回傳總筆數。
	List(ctx context.Context, req backend_interface.ListLedgersRequest) (*backend_interface.ListLedgersResponse, error)
}

type ledgerAdminService struct {
	wallets walletrepo.WalletRepository
}

func New(wallets walletrepo.WalletRepository) LedgerAdminService {
	return &ledgerAdminService{wallets: wallets}
}

func (s *ledgerAdminService) List(ctx context.Context, req backend_interface.ListLedgersRequest) (*backend_interface.ListLedgersResponse, error) {
	if req.Type != "" {
		if _, ok := balanceKindByType[req.Type]; !ok {
			return nil, ErrTypeInvalid
		}
	}
	ref := strings.TrimSpace(req.Ref)
	if len(ref) > maxRefLength {
		return nil, ErrRefTooLong
	}
	limit, offset := normalizePage(req.Limit, req.Offset)
	filter := walletrepo.AdminLedgerFilter{Type: req.Type, RefPrefix: ref}

	rows, err := s.wallets.ListLedgersForAdmin(ctx, filter, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-ledger] list type=%q ref=%q: %v", req.Type, ref, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.wallets.CountLedgersForAdmin(ctx, filter)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-ledger] count type=%q ref=%q: %v", req.Type, ref, err)
		return nil, apierrors.ErrInternal
	}

	typeCounts, err := s.wallets.CountLedgersByTypeForAdmin(ctx, ref)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-ledger] count by type ref=%q: %v", ref, err)
		return nil, apierrors.ErrInternal
	}
	counts := make(map[string]int64, len(balanceKindByType))
	for ledgerType := range balanceKindByType {
		counts[ledgerType] = typeCounts[ledgerType]
	}

	items := make([]backend_interface.LedgerItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toItem(r))
	}
	return &backend_interface.ListLedgersResponse{List: items, Total: total, Counts: counts}, nil
}

func normalizePage(limit, offset int64) (int64, int64) {
	if limit <= 0 {
		limit = listDefaultLimit
	}
	if limit > listMaxLimit {
		limit = listMaxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func toItem(r *entity.WalletLedgerAdminRow) backend_interface.LedgerItem {
	return backend_interface.LedgerItem{
		ID:           r.ID,
		UserID:       r.UserID,
		OwnerName:    mask.NameOrPhone(r.OwnerName, r.OwnerPhone),
		Currency:     r.Currency,
		Type:         r.Type,
		Amount:       normalizeDecimal(r.Amount),
		BalanceAfter: normalizeDecimal(r.BalanceAfter),
		BalanceKind:  balanceKindByType[r.Type],
		Ref:          r.RefOrderNo,
		RefKind:      refKindOf(r.Type, r.RefOrderNo),
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// refKindOf 由流水類型與單號格式判斷單號種類：信用卡充值三種流水的 ref 是 merchant_trade_no（"P" 加 15 位數字，
// 與交易訂單的 "P2P" 前綴不同，因此類型優先於格式）；提幣、鏈上充值、交易訂單、掛單依類型或前綴判斷。
func refKindOf(ledgerType string, ref *string) string {
	if ref == nil || *ref == "" {
		return refKindNone
	}
	switch ledgerType {
	case "fiat_dep_lock", "fiat_dep_credit", "fiat_dep_release":
		return refKindFiatDeposit
	case "crypto_deposit":
		return refKindCryptoDeposit
	case "crypto_withdraw", "fee_deduct", "network_fee_deduct":
		return refKindWithdrawal
	}
	switch {
	case strings.HasPrefix(*ref, "CW"):
		return refKindWithdrawal
	case strings.HasPrefix(*ref, "CD"):
		return refKindCryptoDeposit
	case strings.HasPrefix(*ref, "P2P"):
		return refKindOrder
	case listingRefPattern.MatchString(*ref):
		return refKindListing
	}
	return refKindUnknown
}

// normalizeDecimal 去除小數尾端的 0；無法解析時原樣回傳。
func normalizeDecimal(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return d.String()
}
