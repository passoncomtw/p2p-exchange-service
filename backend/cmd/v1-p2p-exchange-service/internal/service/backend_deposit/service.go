// Package backenddeposit_service 提供營運後台的充值查詢（唯讀）：鏈上充值與信用卡充值。
package backenddeposit_service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	apierrors "p2p-exchange/internal/errors"
)

const (
	listDefaultLimit = 20
	listMaxLimit     = 100
	statusAll        = "all"
)

var (
	// ErrCryptoStatusInvalid 鏈上充值的狀態篩選不正確。
	ErrCryptoStatusInvalid = apierrors.New(400, "status 須為 pending、confirmed、failed 或 all")
	// ErrFiatStatusInvalid 信用卡充值的狀態篩選不正確。
	ErrFiatStatusInvalid = apierrors.New(400, "status 須為 waiting_payment、awaiting_result、credited、incomplete、cancelled 或 all")
)

// DepositAdminService 後台充值列表，僅查詢、不異動任何資料。
type DepositAdminService interface {
	// ListCrypto 依狀態分頁查詢鏈上充值，含使用者帳號與專屬充值地址。
	ListCrypto(ctx context.Context, req backend_interface.ListCryptoDepositsRequest) (*backend_interface.ListCryptoDepositsResponse, error)
	// ListFiat 依對外狀態分頁查詢信用卡充值，含匯率、鎖定與入帳 USDT、實付金額與綠界交易編號。
	ListFiat(ctx context.Context, req backend_interface.ListFiatDepositsRequest) (*backend_interface.ListFiatDepositsResponse, error)
}

type depositAdminService struct {
	crypto cryptodepositrepo.CryptoDepositRepository
	fiat   fiatdepositrepo.FiatDepositRepository
}

func New(crypto cryptodepositrepo.CryptoDepositRepository, fiat fiatdepositrepo.FiatDepositRepository) DepositAdminService {
	return &depositAdminService{crypto: crypto, fiat: fiat}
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

func (s *depositAdminService) ListCrypto(ctx context.Context, req backend_interface.ListCryptoDepositsRequest) (*backend_interface.ListCryptoDepositsResponse, error) {
	status := req.Status
	switch status {
	case "", statusAll:
		status = ""
	case "pending", "confirmed", "failed":
	default:
		return nil, ErrCryptoStatusInvalid
	}
	limit, offset := normalizePage(req.Limit, req.Offset)

	rows, err := s.crypto.ListForAdmin(ctx, status, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[deposit-admin] list crypto status=%q: %v", status, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.crypto.CountForAdmin(ctx, status)
	if err != nil {
		logx.WithContext(ctx).Errorf("[deposit-admin] count crypto status=%q: %v", status, err)
		return nil, apierrors.ErrInternal
	}

	items := make([]backend_interface.CryptoDepositItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toCryptoItem(r))
	}
	return &backend_interface.ListCryptoDepositsResponse{List: items, Total: total}, nil
}

func (s *depositAdminService) ListFiat(ctx context.Context, req backend_interface.ListFiatDepositsRequest) (*backend_interface.ListFiatDepositsResponse, error) {
	status := req.Status
	switch {
	case status == "" || status == statusAll:
		status = ""
	case !fiatdepositrepo.IsValidAdminStatus(status):
		return nil, ErrFiatStatusInvalid
	}
	limit, offset := normalizePage(req.Limit, req.Offset)

	rows, err := s.fiat.ListForAdmin(ctx, status, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[deposit-admin] list fiat status=%q: %v", status, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.fiat.CountForAdmin(ctx, status)
	if err != nil {
		logx.WithContext(ctx).Errorf("[deposit-admin] count fiat status=%q: %v", status, err)
		return nil, apierrors.ErrInternal
	}

	items := make([]backend_interface.FiatDepositItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toFiatItem(r))
	}
	return &backend_interface.ListFiatDepositsResponse{List: items, Total: total}, nil
}

func toCryptoItem(r *entity.CryptoDepositAdminRow) backend_interface.CryptoDepositItem {
	item := backend_interface.CryptoDepositItem{
		ID:        r.ID,
		OrderNo:   r.OrderNo,
		UserID:    r.UserID,
		Username:  r.Username,
		Currency:  r.Currency,
		Amount:    normalizeDecimal(r.Amount),
		TxHash:    r.TxHash,
		Status:    r.Status,
		CreatedAt: formatTime(r.CreatedAt),
	}
	if r.DepositAddress != "" {
		address := r.DepositAddress
		item.DepositAddress = &address
	}
	item.ConfirmedAt = formatTimePtr(r.ConfirmedAt)
	return item
}

func toFiatItem(r *entity.FiatDepositAdminRow) backend_interface.FiatDepositItem {
	return backend_interface.FiatDepositItem{
		ID:              r.ID,
		MerchantTradeNo: r.MerchantTradeNo,
		UserID:          r.UserID,
		Username:        r.Username,
		Amount:          normalizeDecimal(r.Amount),
		PaidAmount:      nullDecimalString(r.PaidAmount),
		ExchangeRate:    nullDecimalString(r.ExchangeRate),
		LockedUSDT:      nullDecimalString(r.LockedUSDT),
		CreditedUSDT:    nullDecimalString(r.CreditedUSDT),
		EcpayOrderNo:    r.EcpayOrderNo,
		Status:          r.DisplayStatus,
		CreatedAt:       formatTime(r.CreatedAt),
		ExpiresAt:       formatTimePtr(r.ExpiresAt),
		PaidAt:          formatTimePtr(r.PaidAt),
	}
}

// normalizeDecimal 去除小數尾端的 0；無法解析時原樣回傳。
func normalizeDecimal(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return d.String()
}

func nullDecimalString(d decimal.NullDecimal) *string {
	if !d.Valid {
		return nil
	}
	s := d.Decimal.String()
	return &s
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}
