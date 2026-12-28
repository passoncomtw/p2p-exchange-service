// Package systemsetting_service 提供後台系統設定的查詢與修改，以及 App 唯讀查詢的交易限制子集。
//
// 設定存於 system_settings 單列；修改為整份取代，與變更紀錄（操作人、修改前後的值）在同一交易內寫入。
// 下單交易直接以 repository 在交易內讀取設定，不經過本服務。
// 回應另附匯率同步狀態（唯讀）；rateSource 只能是 pkg/exchangerate 定義的來源。
package systemsetting_service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/exchangerate"
)

// 設定值範圍；與 migrations/011_system_settings.sql 的 CHECK 約束一致。
const (
	minMinutes        = 5
	maxMinutes        = 60
	minCountLimit     = 1
	maxCountLimit     = 100
	maxAmountDecimals = 4
)

var (
	minFiatLimit = decimal.NewFromInt(1)
	maxFiatLimit = decimal.NewFromInt(100_000_000)
)

type SystemSettingService interface {
	// Get 回傳目前的系統設定。
	Get(ctx context.Context) (*backend_interface.SystemSettingsResponse, error)
	// GetPublic 回傳 App 可唯讀查詢的交易限制子集；不含提幣門檻、匯率來源與修改人，也不查詢匯率狀態。
	GetPublic(ctx context.Context) (*app_interface.SystemSettingsResponse, error)
	// Update 以整份新值取代系統設定並寫入變更紀錄，回傳更新後的設定。
	// operatorID 為操作人（後台帳號 ID），必須由 handler 從授權中介層取得；絕不可來自 request body。
	// 任一欄位超出範圍回 400，不寫入任何資料。
	Update(ctx context.Context, operatorID int64, req backend_interface.UpdateSystemSettingsRequest) (*backend_interface.SystemSettingsResponse, error)
}

type systemSettingService struct {
	db    sqlx.SqlConn
	repo  systemsettingrepo.SystemSettingRepository
	rates exchangerate_service.ExchangeRateService
}

func New(db sqlx.SqlConn, repo systemsettingrepo.SystemSettingRepository, rates exchangerate_service.ExchangeRateService) SystemSettingService {
	return &systemSettingService{db: db, repo: repo, rates: rates}
}

func (s *systemSettingService) Get(ctx context.Context) (*backend_interface.SystemSettingsResponse, error) {
	settings, err := s.repo.Get(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[system-settings] get failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	status, err := s.rates.Status(ctx, s.db)
	if err != nil {
		logx.WithContext(ctx).Errorf("[system-settings] read exchange rate status failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	return toResponse(settings, status), nil
}

func (s *systemSettingService) GetPublic(ctx context.Context) (*app_interface.SystemSettingsResponse, error) {
	settings, err := s.repo.Get(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[system-settings] get public failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	return &app_interface.SystemSettingsResponse{
		PaymentTimeLimitMinutes: settings.PaymentTimeLimitMinutes,
		ReleaseTimeoutMinutes:   settings.ReleaseTimeoutMinutes,
		OrderMinFiat:            settings.OrderMinFiat.String(),
		OrderMaxFiat:            settings.OrderMaxFiat.String(),
		MaxActiveOrders:         settings.MaxActiveOrders,
		MaxDailyCancellations:   settings.MaxDailyCancellations,
		CardDepositMinFiat:      settings.CardDepositMinFiat.String(),
		CardDepositMaxFiat:      settings.CardDepositMaxFiat.String(),
	}, nil
}

func (s *systemSettingService) Update(ctx context.Context, operatorID int64, req backend_interface.UpdateSystemSettingsRequest) (*backend_interface.SystemSettingsResponse, error) {
	if operatorID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	next := fromRequest(req)
	if err := Validate(next); err != nil {
		return nil, err
	}

	var updated *entity.SystemSettings
	var status *backend_interface.ExchangeRateStatus
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		before, err := s.repo.GetForUpdateInTx(ctx, session)
		if err != nil {
			return err
		}
		keepCollectionSettings(next, before)
		if err := s.repo.UpdateInTx(ctx, session, next, operatorID); err != nil {
			return err
		}
		updated, err = s.repo.GetInTx(ctx, session)
		if err != nil {
			return err
		}
		if err := s.repo.AppendChangeInTx(ctx, session, operatorID, before, updated); err != nil {
			return err
		}
		// 在同一交易內讀取，可用性依剛修改的來源判斷。
		status, err = s.rates.Status(ctx, session)
		return err
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("[system-settings] update by operator=%d failed: %v", operatorID, err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[system-settings] updated by operator=%d rateSource=%s", operatorID, updated.RateSource)
	return toResponse(updated, status), nil
}

// Validate 檢查整份設定的範圍；回傳的錯誤為 400，訊息指出第一個不合規定的欄位。
func Validate(s *entity.SystemSettings) error {
	if err := requireIntRange("paymentTimeLimitMinutes", s.PaymentTimeLimitMinutes, minMinutes, maxMinutes); err != nil {
		return err
	}
	if err := requireIntRange("releaseTimeoutMinutes", s.ReleaseTimeoutMinutes, minMinutes, maxMinutes); err != nil {
		return err
	}
	if err := requireFiatRange("orderMinFiat", "orderMaxFiat", s.OrderMinFiat, s.OrderMaxFiat); err != nil {
		return err
	}
	if err := requireIntRange("maxActiveOrders", s.MaxActiveOrders, minCountLimit, maxCountLimit); err != nil {
		return err
	}
	if err := requireIntRange("maxDailyCancellations", s.MaxDailyCancellations, minCountLimit, maxCountLimit); err != nil {
		return err
	}
	if err := requireNonNegativeAmount("withdrawFee", s.WithdrawFee); err != nil {
		return err
	}
	if err := requireNonNegativeAmount("withdrawNetworkFee", s.WithdrawNetworkFee); err != nil {
		return err
	}
	if err := requireWithdrawFeesBelowMinimum(s.WithdrawFee, s.WithdrawNetworkFee); err != nil {
		return err
	}
	if err := requireNonNegativeAmount("withdrawAutoApproveThreshold", s.WithdrawAutoApproveThreshold); err != nil {
		return err
	}
	if err := requireFiatRange("cardDepositMinFiat", "cardDepositMaxFiat", s.CardDepositMinFiat, s.CardDepositMaxFiat); err != nil {
		return err
	}
	if !exchangerate.IsValidSource(s.RateSource) {
		return invalidField("rateSource", fmt.Sprintf("須為 %s 或 %s", exchangerate.SourceBinanceCurrency, exchangerate.SourceBinanceFiatPrice))
	}
	return nil
}

func requireIntRange(field string, v, lo, hi int64) error {
	if v < lo || v > hi {
		return invalidField(field, fmt.Sprintf("須為 %d 至 %d 的整數", lo, hi))
	}
	return nil
}

// requireFiatRange 下限 >= 1、上限 >= 下限且 <= 100000000，兩者小數最多 4 位。
func requireFiatRange(minField, maxField string, lo, hi decimal.Decimal) error {
	if err := requireAmountScale(minField, lo); err != nil {
		return err
	}
	if err := requireAmountScale(maxField, hi); err != nil {
		return err
	}
	if lo.LessThan(minFiatLimit) || lo.GreaterThan(maxFiatLimit) {
		return invalidField(minField, fmt.Sprintf("須介於 %s 至 %s", minFiatLimit, maxFiatLimit))
	}
	if hi.LessThan(lo) || hi.GreaterThan(maxFiatLimit) {
		return invalidField(maxField, fmt.Sprintf("須不小於下限且不大於 %s", maxFiatLimit))
	}
	return nil
}

// requireNonNegativeAmount >= 0 且 <= 100000000（避免超出欄位可儲存的範圍），小數最多 4 位。
func requireNonNegativeAmount(field string, v decimal.Decimal) error {
	if err := requireAmountScale(field, v); err != nil {
		return err
	}
	if v.IsNegative() || v.GreaterThan(maxFiatLimit) {
		return invalidField(field, fmt.Sprintf("須介於 0 至 %s", maxFiatLimit))
	}
	return nil
}

// requireWithdrawFeesBelowMinimum 平台手續費加網路費須小於最低提幣數量，否則任何數量都無法提幣（到帳不為正）。
func requireWithdrawFeesBelowMinimum(fee, networkFee decimal.Decimal) error {
	minimum := cryptowithdraw_service.MinWithdrawAmount()
	if !fee.Add(networkFee).LessThan(minimum) {
		return invalidField("withdrawNetworkFee", fmt.Sprintf("與 withdrawFee 合計須小於最低提幣數量 %s", minimum))
	}
	return nil
}

func requireAmountScale(field string, v decimal.Decimal) error {
	if !v.Equal(v.Truncate(maxAmountDecimals)) {
		return invalidField(field, fmt.Sprintf("小數最多 %d 位", maxAmountDecimals))
	}
	return nil
}

func invalidField(field, rule string) *apierrors.AppError {
	return apierrors.New(http.StatusBadRequest, field+" "+rule)
}

func fromRequest(req backend_interface.UpdateSystemSettingsRequest) *entity.SystemSettings {
	return &entity.SystemSettings{
		PaymentTimeLimitMinutes:      req.PaymentTimeLimitMinutes,
		ReleaseTimeoutMinutes:        req.ReleaseTimeoutMinutes,
		OrderMinFiat:                 req.OrderMinFiat.Decimal,
		OrderMaxFiat:                 req.OrderMaxFiat.Decimal,
		MaxActiveOrders:              req.MaxActiveOrders,
		MaxDailyCancellations:        req.MaxDailyCancellations,
		WithdrawFee:                  req.WithdrawFee.Decimal,
		WithdrawNetworkFee:           req.WithdrawNetworkFee.Decimal,
		WithdrawAutoApproveThreshold: req.WithdrawAutoApproveThreshold.Decimal,
		CardDepositMinFiat:           req.CardDepositMinFiat.Decimal,
		CardDepositMaxFiat:           req.CardDepositMaxFiat.Decimal,
		RateSource:                   req.RateSource,
	}
}

// keepCollectionSettings 沿用目前的資金歸集設定：後台設定頁不含這些欄位，而更新是整份取代，
// 不補回會以零值寫入並違反資料庫 CHECK 約束。
func keepCollectionSettings(next, current *entity.SystemSettings) {
	next.CollectionMinUsdt = current.CollectionMinUsdt
	next.CollectionGasRefillTrx = current.CollectionGasRefillTrx
	next.CollectionMaxRetries = current.CollectionMaxRetries
}

func toResponse(s *entity.SystemSettings, status *backend_interface.ExchangeRateStatus) *backend_interface.SystemSettingsResponse {
	return &backend_interface.SystemSettingsResponse{
		PaymentTimeLimitMinutes:      s.PaymentTimeLimitMinutes,
		ReleaseTimeoutMinutes:        s.ReleaseTimeoutMinutes,
		OrderMinFiat:                 money.Amount{Decimal: s.OrderMinFiat},
		OrderMaxFiat:                 money.Amount{Decimal: s.OrderMaxFiat},
		MaxActiveOrders:              s.MaxActiveOrders,
		MaxDailyCancellations:        s.MaxDailyCancellations,
		WithdrawFee:                  money.Amount{Decimal: s.WithdrawFee},
		WithdrawNetworkFee:           money.Amount{Decimal: s.WithdrawNetworkFee},
		WithdrawAutoApproveThreshold: money.Amount{Decimal: s.WithdrawAutoApproveThreshold},
		CardDepositMinFiat:           money.Amount{Decimal: s.CardDepositMinFiat},
		CardDepositMaxFiat:           money.Amount{Decimal: s.CardDepositMaxFiat},
		RateSource:                   s.RateSource,
		UpdatedBy:                    s.UpdatedBy,
		UpdatedAt:                    s.UpdatedAt.UTC().Format(time.RFC3339),
		ExchangeRateStatus:           *status,
	}
}
