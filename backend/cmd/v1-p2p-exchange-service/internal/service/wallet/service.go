package wallet_service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
)

const (
	defaultLedgerLimit = 20
	maxLedgerLimit     = 100
	// maxLedgerRefLength wallet_ledgers.ref_order_no 的欄位長度上限。
	maxLedgerRefLength = 30
)

var (
	errLedgerCategoryInvalid = apierrors.New(400, "category 須為 deposit、lock、release、receive 或 withdraw")
	errLedgerRefTooLong      = apierrors.New(400, "ref 長度不可超過 30 字元")
)

// WalletService 提供 App 端錢包唯讀查詢（餘額與帳本流水）。
type WalletService interface {
	// ListWallets 回傳使用者所有幣別的錢包餘額。
	ListWallets(ctx context.Context, uid int64) (*app_interface.ListWalletsResponse, error)
	// ListAppWallets 同 ListWallets，USDT 錢包另附鎖定明細（一次查詢取得），其他幣別明細為 "0"。
	ListAppWallets(ctx context.Context, uid int64) (*app_interface.AppListWalletsResponse, error)
	// ListLedgers 分頁回傳使用者指定幣別的帳本流水（App 用，訂單流水附掛單擁有者商家名稱）；該幣別錢包不存在時回傳 404。
	ListLedgers(ctx context.Context, uid int64, currency string, limit, offset int64) (*app_interface.AppListWalletLedgersResponse, error)
	// ListLedgersFiltered 同 ListLedgers，另可依分類（walletrepo.LedgerCategories）與關聯單號前綴篩選，空字串為不篩選；
	// limit 預設 20、上限 100；分類不合法或單號超過 30 字元回 400。
	ListLedgersFiltered(ctx context.Context, uid int64, currency, category, refPrefix string, limit, offset int64) (*app_interface.ListWalletLedgersResponse, error)
}

type walletService struct {
	walletRepo walletrepo.WalletRepository
}

func New(walletRepo walletrepo.WalletRepository) WalletService {
	return &walletService{walletRepo: walletRepo}
}

func (s *walletService) ListWallets(ctx context.Context, uid int64) (*app_interface.ListWalletsResponse, error) {
	wallets, err := s.walletRepo.FindByUserID(ctx, uid)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	list := make([]app_interface.WalletItem, 0, len(wallets))
	for _, w := range wallets {
		list = append(list, app_interface.WalletItem{
			Currency:         w.Currency,
			AvailableBalance: w.AvailableBalance,
			FrozenBalance:    w.FrozenBalance,
		})
	}
	return &app_interface.ListWalletsResponse{List: list}, nil
}

// lockBreakdownCurrency 有鎖定明細的幣別；zeroLocked 為其他幣別的明細值。
const (
	lockBreakdownCurrency = "USDT"
	zeroLocked            = "0"
)

func (s *walletService) ListAppWallets(ctx context.Context, uid int64) (*app_interface.AppListWalletsResponse, error) {
	wallets, err := s.ListWallets(ctx, uid)
	if err != nil {
		return nil, err
	}
	list := make([]app_interface.AppWalletItem, 0, len(wallets.List))
	for _, w := range wallets.List {
		item := app_interface.AppWalletItem{WalletItem: w, WithdrawLocked: zeroLocked, OrderLocked: zeroLocked, DepositLocked: zeroLocked}
		if w.Currency == lockBreakdownCurrency {
			b, err := s.walletRepo.FindUSDTLockBreakdown(ctx, uid)
			if err != nil {
				return nil, apierrors.ErrInternal
			}
			item.WithdrawLocked, item.OrderLocked, item.DepositLocked = b.WithdrawLocked, b.OrderLocked, b.DepositLocked
		}
		list = append(list, item)
	}
	return &app_interface.AppListWalletsResponse{List: list}, nil
}

// orderLedgerTypes 屬於訂單的流水類型；其關聯單號為訂單編號時才查商家名稱（掛單造成的 freeze、unfreeze 關聯單號為 L 開頭，查不到訂單）。
var orderLedgerTypes = []string{"freeze", "unfreeze", "transfer_in", "transfer_out"}

func (s *walletService) ListLedgers(ctx context.Context, uid int64, currency string, limit, offset int64) (*app_interface.AppListWalletLedgersResponse, error) {
	ledgers, err := s.listLedgers(ctx, uid, currency, walletrepo.LedgerFilter{}, limit, offset)
	if err != nil {
		return nil, err
	}
	var orderNos []string
	for _, l := range ledgers.List {
		if l.RefOrderNo != nil && slices.Contains(orderLedgerTypes, l.Type) && !slices.Contains(orderNos, *l.RefOrderNo) {
			orderNos = append(orderNos, *l.RefOrderNo)
		}
	}
	names, err := s.walletRepo.OrderOwnerMerchantNames(ctx, orderNos)
	if err != nil {
		return nil, apierrors.ErrInternal
	}
	list := make([]app_interface.AppWalletLedgerItem, 0, len(ledgers.List))
	for _, l := range ledgers.List {
		item := app_interface.AppWalletLedgerItem{WalletLedgerItem: l}
		if l.RefOrderNo != nil && slices.Contains(orderLedgerTypes, l.Type) {
			item.MerchantName = names[*l.RefOrderNo]
		}
		list = append(list, item)
	}
	return &app_interface.AppListWalletLedgersResponse{List: list, Total: ledgers.Total}, nil
}

func (s *walletService) ListLedgersFiltered(ctx context.Context, uid int64, currency, category, refPrefix string, limit, offset int64) (*app_interface.ListWalletLedgersResponse, error) {
	if category != "" && !slices.Contains(walletrepo.LedgerCategories, category) {
		return nil, errLedgerCategoryInvalid
	}
	refPrefix = strings.TrimSpace(refPrefix)
	if len(refPrefix) > maxLedgerRefLength {
		return nil, errLedgerRefTooLong
	}
	return s.listLedgers(ctx, uid, currency, walletrepo.LedgerFilter{Category: category, RefPrefix: refPrefix}, limit, offset)
}

// listLedgers App 與商戶流水列表共用：limit 收斂為 1-100（<= 0 用預設 20），offset 負數視為 0。
func (s *walletService) listLedgers(ctx context.Context, uid int64, currency string, filter walletrepo.LedgerFilter, limit, offset int64) (*app_interface.ListWalletLedgersResponse, error) {
	if limit <= 0 {
		limit = defaultLedgerLimit
	}
	if limit > maxLedgerLimit {
		limit = maxLedgerLimit
	}
	if offset < 0 {
		offset = 0
	}
	// 先以 uid + currency 定位錢包，後續帳本查詢一律以查出的 wallet.ID 為準，
	// 避免用呼叫端傳入的 walletID 直接查詢而讀到他人帳本。
	wallet, err := s.walletRepo.FindOne(ctx, uid, currency)
	if err != nil {
		if err == sqlx.ErrNotFound {
			return nil, apierrors.ErrNotFound
		}
		return nil, apierrors.ErrInternal
	}

	ledgers, total, err := s.walletRepo.ListLedgersFiltered(ctx, wallet.ID, filter, int(limit), int(offset))
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	list := make([]app_interface.WalletLedgerItem, 0, len(ledgers))
	for _, l := range ledgers {
		list = append(list, app_interface.WalletLedgerItem{
			Type:         l.Type,
			Amount:       l.Amount,
			BalanceAfter: l.BalanceAfter,
			RefOrderNo:   l.RefOrderNo,
			CreatedAt:    l.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &app_interface.ListWalletLedgersResponse{List: list, Total: total}, nil
}
