package systemsetting_service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
)

func amt(s string) money.Amount {
	return money.Amount{Decimal: decimal.RequireFromString(s)}
}

// validRequest 執行合約的建議值。
func validRequest() backend_interface.UpdateSystemSettingsRequest {
	return backend_interface.UpdateSystemSettingsRequest{
		PaymentTimeLimitMinutes:      15,
		ReleaseTimeoutMinutes:        15,
		OrderMinFiat:                 amt("500"),
		OrderMaxFiat:                 amt("500000"),
		MaxActiveOrders:              1,
		MaxDailyCancellations:        3,
		WithdrawFee:                  amt("1"),
		WithdrawNetworkFee:           amt("0.5"),
		WithdrawAutoApproveThreshold: amt("100"),
		CardDepositMinFiat:           amt("100"),
		CardDepositMaxFiat:           amt("50000"),
		RateSource:                   "binance_fiat_price",
	}
}

func TestValidateAcceptsBoundaries(t *testing.T) {
	cases := map[string]func(*backend_interface.UpdateSystemSettingsRequest){
		"suggested values": func(*backend_interface.UpdateSystemSettingsRequest) {},
		"payment 5":        func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 5 },
		"payment 60":       func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 60 },
		"release 5 and 60": func(r *backend_interface.UpdateSystemSettingsRequest) { r.ReleaseTimeoutMinutes = 60 },
		"order min 1 equals max": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.OrderMinFiat, r.OrderMaxFiat = amt("1"), amt("1")
		},
		"order max 100000000":  func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMaxFiat = amt("100000000") },
		"order min 4 decimals": func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMinFiat = amt("500.1234") },
		"trailing zeros":       func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMinFiat = amt("500.000000") },
		"counts 1 and 100": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.MaxActiveOrders, r.MaxDailyCancellations = 100, 1
		},
		"zero fee and threshold": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawFee, r.WithdrawNetworkFee, r.WithdrawAutoApproveThreshold = amt("0"), amt("0"), amt("0")
		},
		"fees sum just below minimum": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawFee, r.WithdrawNetworkFee = amt("9.4999"), amt("0.5")
		},
		"card min equals max": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.CardDepositMinFiat, r.CardDepositMaxFiat = amt("100"), amt("100")
		},
		"rate source currency": func(r *backend_interface.UpdateSystemSettingsRequest) { r.RateSource = "binance_currency" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			req := validRequest()
			mutate(&req)
			if err := Validate(fromRequest(req)); err != nil {
				t.Fatalf("expected valid, got %v", err)
			}
		})
	}
}

func TestValidateRejectsOutOfRange(t *testing.T) {
	cases := map[string]func(*backend_interface.UpdateSystemSettingsRequest){
		"payment 4":          func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 4 },
		"payment 61":         func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 61 },
		"payment 0":          func(r *backend_interface.UpdateSystemSettingsRequest) { r.PaymentTimeLimitMinutes = 0 },
		"release 4":          func(r *backend_interface.UpdateSystemSettingsRequest) { r.ReleaseTimeoutMinutes = 4 },
		"release 61":         func(r *backend_interface.UpdateSystemSettingsRequest) { r.ReleaseTimeoutMinutes = 61 },
		"order min 0.9999":   func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMinFiat = amt("0.9999") },
		"order min negative": func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMinFiat = amt("-1") },
		"order max below min": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.OrderMinFiat, r.OrderMaxFiat = amt("500"), amt("499.9999")
		},
		"order max over cap":   func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMaxFiat = amt("100000000.0001") },
		"order min 5 decimals": func(r *backend_interface.UpdateSystemSettingsRequest) { r.OrderMinFiat = amt("500.00001") },
		"active 0":             func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxActiveOrders = 0 },
		"active 101":           func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxActiveOrders = 101 },
		"cancellations 0":      func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxDailyCancellations = 0 },
		"cancellations 101":    func(r *backend_interface.UpdateSystemSettingsRequest) { r.MaxDailyCancellations = 101 },
		"fee negative":         func(r *backend_interface.UpdateSystemSettingsRequest) { r.WithdrawFee = amt("-0.0001") },
		"fee 5 decimals":       func(r *backend_interface.UpdateSystemSettingsRequest) { r.WithdrawFee = amt("1.00001") },
		"network fee negative": func(r *backend_interface.UpdateSystemSettingsRequest) { r.WithdrawNetworkFee = amt("-0.0001") },
		"network fee 5 decimals": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawNetworkFee = amt("0.50001")
		},
		"fees sum equals minimum": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawFee, r.WithdrawNetworkFee = amt("9.5"), amt("0.5")
		},
		"network fee alone equals minimum": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawFee, r.WithdrawNetworkFee = amt("0"), amt("10")
		},
		"threshold negative": func(r *backend_interface.UpdateSystemSettingsRequest) { r.WithdrawAutoApproveThreshold = amt("-1") },
		"threshold over cap": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.WithdrawAutoApproveThreshold = amt("100000001")
		},
		"card min 0":          func(r *backend_interface.UpdateSystemSettingsRequest) { r.CardDepositMinFiat = amt("0") },
		"card max below min":  func(r *backend_interface.UpdateSystemSettingsRequest) { r.CardDepositMaxFiat = amt("99") },
		"card max 5 decimals": func(r *backend_interface.UpdateSystemSettingsRequest) { r.CardDepositMaxFiat = amt("50000.00001") },
		"rate source empty":   func(r *backend_interface.UpdateSystemSettingsRequest) { r.RateSource = "" },
		"rate source url": func(r *backend_interface.UpdateSystemSettingsRequest) {
			r.RateSource = "https://evil.example/price"
		},
		"rate source case": func(r *backend_interface.UpdateSystemSettingsRequest) { r.RateSource = "BINANCE_FIAT_PRICE" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			req := validRequest()
			mutate(&req)
			err := Validate(fromRequest(req))
			var appErr *apierrors.AppError
			if !errors.As(err, &appErr) || appErr.Code != 400 {
				t.Fatalf("expected 400, got %v", err)
			}
		})
	}
}

// recordingRepo 記錄 Update 的寫入；未預期的方法走到即 panic。
type recordingRepo struct {
	systemsettingrepo.SystemSettingRepository
	current    entity.SystemSettings
	updates    int
	changes    int
	operatorID int64
}

func (r *recordingRepo) GetForUpdateInTx(context.Context, sqlx.Session) (*entity.SystemSettings, error) {
	s := r.current
	return &s, nil
}

func (r *recordingRepo) GetInTx(context.Context, sqlx.Session) (*entity.SystemSettings, error) {
	s := r.current
	return &s, nil
}

func (r *recordingRepo) UpdateInTx(_ context.Context, _ sqlx.Session, s *entity.SystemSettings, operatorID int64) error {
	r.updates++
	r.operatorID = operatorID
	r.current = *s
	r.current.UpdatedBy = &operatorID
	return nil
}

func (r *recordingRepo) AppendChangeInTx(_ context.Context, _ sqlx.Session, operatorID int64, _, _ *entity.SystemSettings) error {
	r.changes++
	if operatorID != r.operatorID {
		return errors.New("change log operator differs from update operator")
	}
	return nil
}

// stubRates 回傳固定的匯率狀態，記錄被呼叫的次數。
type stubRates struct {
	exchangerate_service.ExchangeRateService
	calls int
}

func (s *stubRates) Status(context.Context, sqlx.Session) (*backend_interface.ExchangeRateStatus, error) {
	s.calls++
	return &backend_interface.ExchangeRateStatus{RateAvailable: true}, nil
}

type txConn struct {
	sqlx.SqlConn
	txs int
}

func (c *txConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	c.txs++
	return fn(ctx, nil)
}

func TestUpdateRejectsInvalidBeforeTransaction(t *testing.T) {
	repo := &recordingRepo{}
	conn := &txConn{}
	svc := New(conn, repo, &stubRates{})
	req := validRequest()
	req.PaymentTimeLimitMinutes = 61

	_, err := svc.Update(context.Background(), 7, req)
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != 400 {
		t.Fatalf("expected 400, got %v", err)
	}
	if conn.txs != 0 || repo.updates != 0 || repo.changes != 0 {
		t.Fatalf("nothing must be written for invalid input (txs=%d updates=%d changes=%d)", conn.txs, repo.updates, repo.changes)
	}
}

func TestUpdateRequiresOperator(t *testing.T) {
	repo := &recordingRepo{}
	conn := &txConn{}
	_, err := New(conn, repo, &stubRates{}).Update(context.Background(), 0, validRequest())
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != 401 {
		t.Fatalf("expected 401, got %v", err)
	}
	if conn.txs != 0 {
		t.Fatalf("transaction must not start without an operator")
	}
}

func TestUpdateWritesSettingsAndChangeLogInOneTransaction(t *testing.T) {
	repo := &recordingRepo{}
	conn := &txConn{}
	rates := &stubRates{}
	req := validRequest()
	req.RateSource = "binance_currency"
	resp, err := New(conn, repo, rates).Update(context.Background(), 7, req)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if resp.RateSource != "binance_currency" || repo.current.RateSource != "binance_currency" || !resp.RateAvailable || rates.calls != 1 {
		t.Fatalf("rate source and status must be saved and returned: %+v (status calls=%d)", resp, rates.calls)
	}
	if conn.txs != 1 || repo.updates != 1 || repo.changes != 1 || repo.operatorID != 7 {
		t.Fatalf("txs=%d updates=%d changes=%d operator=%d", conn.txs, repo.updates, repo.changes, repo.operatorID)
	}
	if resp.PaymentTimeLimitMinutes != 15 || resp.UpdatedBy == nil || *resp.UpdatedBy != 7 {
		t.Fatalf("unexpected response %+v", resp)
	}
}

// 後台設定頁不含資金歸集欄位，更新其他設定時必須沿用原值，否則零值會違反資料庫 CHECK 約束。
func TestUpdateKeepsCollectionSettings(t *testing.T) {
	repo := &recordingRepo{current: entity.SystemSettings{
		CollectionMinUsdt:      amt("250").Decimal,
		CollectionGasRefillTrx: amt("12").Decimal,
		CollectionMaxRetries:   5,
	}}
	if _, err := New(&txConn{}, repo, &stubRates{}).Update(context.Background(), 7, validRequest()); err != nil {
		t.Fatalf("update: %v", err)
	}
	got := repo.current
	if got.CollectionMinUsdt.String() != "250" || got.CollectionGasRefillTrx.String() != "12" || got.CollectionMaxRetries != 5 {
		t.Fatalf("collection settings must be kept, got %+v", got)
	}
}
