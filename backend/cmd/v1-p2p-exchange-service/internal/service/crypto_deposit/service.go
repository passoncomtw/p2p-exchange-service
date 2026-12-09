package cryptodeposit_service

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	apierrors "p2p-exchange/internal/errors"
)

const (
	// 預設分頁筆數與上限，與 legacy 一致（超出上限一律退回預設值）。
	defaultDepositPageSize = 20
	maxDepositPageSize     = 100
)

// CryptoDepositService 提供 App 端鏈上 USDT 充值資訊與記錄查詢。
type CryptoDepositService interface {
	// GetDepositInfo 回傳使用者的 USDT 充值資訊。
	// 地址配發（TRON_DEPOSIT_XPUB）與 Tron 掃描皆啟用時，回傳該使用者的專屬地址、memo 為空字串且 MemoRequired 為 false；
	// 回傳專屬地址前須通過實名（商家專屬帳號視為通過），未通過回 kyc_service.ErrVerificationRequired。
	// 地址配發未啟用時回傳平台熱錢包地址與該使用者專屬的 memo（MemoRequired 為 true）。
	// Tron 未設定（熱錢包地址/私鑰未注入）時回傳 503。
	GetDepositInfo(ctx context.Context, uid int64) (*app_interface.GetCryptoDepositInfoResponse, error)
	// ListDeposits 分頁回傳使用者的充值記錄。
	ListDeposits(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListCryptoDepositsResponse, error)
}

type cryptoDepositService struct {
	cfg       *config.Config
	repo      cryptodepositrepo.CryptoDepositRepository
	allocator *DepositAddressAllocator
	kyc       kyc_service.KYCService
}

func New(cfg *config.Config, repo cryptodepositrepo.CryptoDepositRepository, allocator *DepositAddressAllocator, kyc kyc_service.KYCService) CryptoDepositService {
	return &cryptoDepositService{cfg: cfg, repo: repo, allocator: allocator, kyc: kyc}
}

func (s *cryptoDepositService) GetDepositInfo(ctx context.Context, uid int64) (*app_interface.GetCryptoDepositInfoResponse, error) {
	conf := s.cfg.Tron
	if !conf.IsEnabled() {
		return nil, apierrors.New(503, "USDT 充值功能尚未開放")
	}

	info := &app_interface.GetCryptoDepositInfoResponse{
		Network:         conf.Network,
		Currency:        usdtCurrency,
		ContractAddress: conf.USDTContractAddress,
	}
	if s.allocator == nil || !s.allocator.Enabled() {
		info.Address = conf.HotWalletAddress
		info.Memo = depositMemo(uid)
		info.MemoRequired = true
		return info, nil
	}

	// 專屬地址一經配發即永久對應該使用者，實名檢查無法執行時一律不配發。
	if s.kyc == nil {
		logx.WithContext(ctx).Error("[crypto-deposit] KYC service is not configured; refusing to allocate deposit address")
		return nil, apierrors.ErrInternal
	}
	if err := s.kyc.RequireVerified(ctx, uid); err != nil {
		return nil, err
	}
	address, err := s.allocator.GetOrCreate(ctx, uid)
	if err != nil {
		logx.WithContext(ctx).Errorf("[crypto-deposit] deposit address for user %d: %v", uid, err)
		return nil, apierrors.ErrInternal
	}
	info.Address = address
	return info, nil
}

// depositMemo 產生使用者專屬的充值 memo：8 位小寫十六進位的 userID，
// 掃描 Job 以同一組格式反解回 userID（見 scanner_runner.go 的 parseMemoToUserID）。
func depositMemo(uid int64) string {
	return fmt.Sprintf("%08x", uid)
}

func (s *cryptoDepositService) ListDeposits(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListCryptoDepositsResponse, error) {
	if limit <= 0 || limit > maxDepositPageSize {
		limit = defaultDepositPageSize
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.repo.ListByUserID(ctx, uid, limit, offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	total, err := s.repo.CountByUserID(ctx, uid)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	items := make([]app_interface.CryptoDepositItem, 0, len(rows))
	for _, r := range rows {
		item := app_interface.CryptoDepositItem{
			ID:        r.ID,
			OrderNo:   r.OrderNo,
			Currency:  r.Currency,
			Amount:    r.Amount,
			TxHash:    r.TxHash,
			Status:    r.Status,
			CreatedAt: r.CreatedAt.Format(time.RFC3339),
		}
		if r.ConfirmedAt != nil {
			confirmedAt := r.ConfirmedAt.Format(time.RFC3339)
			item.ConfirmedAt = &confirmedAt
		}
		items = append(items, item)
	}

	return &app_interface.AppListCryptoDepositsResponse{List: items, Total: total}, nil
}
