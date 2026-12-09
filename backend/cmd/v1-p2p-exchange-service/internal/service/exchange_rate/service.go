// Package exchangerate_service 同步並提供 USDT／新台幣匯率（issue #36）。
//
// 每次同步向每個來源各取一次並各寫一筆紀錄（成功或失敗），單一來源失敗不影響其他來源。
// 使用中的來源存於 system_settings.rate_source；可用性只看該來源最近一筆成功紀錄是否在 180 分鐘內
// （以資料庫時間判斷），不退回其他來源或較舊的紀錄。加價為 0。
package exchangerate_service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/exchangerate"
)

const (
	// MaxAgeMinutes 使用中來源最近一次成功同步超過此分鐘數即視為不可用。
	MaxAgeMinutes = 180
	// errorSummaryMaxRunes 與 exchange_rate_syncs.error_message VARCHAR(200) 一致。
	errorSummaryMaxRunes = 200
)

// ErrRateUnavailable 使用中來源沒有期限內的成功匯率。
var ErrRateUnavailable = apierrors.New(http.StatusServiceUnavailable, "exchange rate unavailable")

// CurrentRate 使用中來源期限內最近一筆成功紀錄；套用匯率的功能應一併保存 RecordID。
type CurrentRate struct {
	RecordID  int64
	Source    exchangerate.Source
	Rate      decimal.Decimal
	FetchedAt time.Time
}

type ExchangeRateService interface {
	// SyncAll 依序向每個來源取得一次匯率，各寫入一筆紀錄。單一來源失敗或 panic 只記為該來源失敗；
	// ctx 已取消時不寫入。
	SyncAll(ctx context.Context)
	// Current 回傳使用中來源期限內最近一筆成功紀錄；沒有時回傳 ErrRateUnavailable（不退回其他來源）。
	Current(ctx context.Context) (*CurrentRate, error)
	// AppRate App 顯示用：可用時回傳匯率、來源與同步時間；不可用時 available=false 且不回傳匯率。
	AppRate(ctx context.Context) (*app_interface.ExchangeRateResponse, error)
	// Status 後台系統設定顯示的同步狀態；q 可為一般連線或交易 session（在交易內讀取剛修改的來源）。
	Status(ctx context.Context, q sqlx.Session) (*backend_interface.ExchangeRateStatus, error)
}

type exchangeRateService struct {
	db        sqlx.SqlConn
	repo      exchangeraterepo.ExchangeRateRepository
	providers []exchangerate.Provider
}

// New 以兩個幣安來源建立服務。
func New(db sqlx.SqlConn, repo exchangeraterepo.ExchangeRateRepository) ExchangeRateService {
	return NewWithProviders(db, repo, exchangerate.NewBinanceProviders())
}

// NewWithProviders 指定來源（測試以假 server 的來源取代幣安）。
func NewWithProviders(db sqlx.SqlConn, repo exchangeraterepo.ExchangeRateRepository, providers []exchangerate.Provider) ExchangeRateService {
	return &exchangeRateService{db: db, repo: repo, providers: providers}
}

func (s *exchangeRateService) SyncAll(ctx context.Context) {
	for _, p := range s.providers {
		if ctx.Err() != nil {
			return
		}
		s.syncOne(ctx, p)
	}
}

func (s *exchangeRateService) syncOne(ctx context.Context, p exchangerate.Provider) {
	source := p.Source()
	quote, err := fetchSafely(ctx, p)
	if ctx.Err() != nil {
		return
	}
	rec := &entity.ExchangeRateSync{Source: string(source), Success: err == nil}
	if err == nil {
		rec.Rate = decimal.NewNullDecimal(quote.Rate)
		rec.RawRate = decimal.NewNullDecimal(quote.RawRate)
	} else {
		rec.ErrorMessage = sql.NullString{String: summarize(err), Valid: true}
	}
	if appendErr := s.repo.Append(ctx, rec); appendErr != nil {
		logx.WithContext(ctx).Errorf("[exchange-rate] %s save failed: %v", source, appendErr)
		return
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[exchange-rate] %s sync failed: %s", source, rec.ErrorMessage.String)
		return
	}
	logx.WithContext(ctx).Infof("[exchange-rate] %s synced rate=%s", source, quote.Rate)
}

// fetchSafely 把來源的 panic 轉為該來源的失敗，不影響其他來源。
func fetchSafely(ctx context.Context, p exchangerate.Provider) (quote exchangerate.Quote, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal: provider panic")
			logx.WithContext(ctx).Errorf("[exchange-rate] %s provider panic: %v", p.Source(), r)
		}
	}()
	return p.Fetch(ctx)
}

// summarize 分類後的摘要，截斷至 errorSummaryMaxRunes 字；不含回應內容。
func summarize(err error) string {
	var msg string
	var fe *exchangerate.FetchError
	switch {
	case errors.As(err, &fe):
		msg = fe.Error()
	case errors.Is(err, context.Canceled):
		msg = "canceled"
	default:
		msg = err.Error()
	}
	if msg == "" {
		msg = "unknown"
	}
	if utf8.RuneCountInString(msg) > errorSummaryMaxRunes {
		msg = string([]rune(msg)[:errorSummaryMaxRunes])
	}
	return msg
}

func (s *exchangeRateService) Current(ctx context.Context) (*CurrentRate, error) {
	active, err := s.repo.ActiveRate(ctx, s.db, MaxAgeMinutes)
	if err != nil {
		logx.WithContext(ctx).Errorf("[exchange-rate] read active rate failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	if !active.RecordID.Valid || !active.Rate.Valid || active.FetchedAt == nil {
		return nil, ErrRateUnavailable
	}
	return &CurrentRate{
		RecordID:  active.RecordID.Int64,
		Source:    exchangerate.Source(active.Source),
		Rate:      active.Rate.Decimal,
		FetchedAt: *active.FetchedAt,
	}, nil
}

func (s *exchangeRateService) AppRate(ctx context.Context) (*app_interface.ExchangeRateResponse, error) {
	active, err := s.repo.ActiveRate(ctx, s.db, MaxAgeMinutes)
	if err != nil {
		logx.WithContext(ctx).Errorf("[exchange-rate] read active rate failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	resp := &app_interface.ExchangeRateResponse{Source: active.Source}
	if active.RecordID.Valid && active.Rate.Valid && active.FetchedAt != nil {
		resp.Available = true
		resp.Rate = ptr(active.Rate.Decimal.String())
		resp.UpdatedAt = ptr(formatTime(*active.FetchedAt))
	}
	return resp, nil
}

func (s *exchangeRateService) Status(ctx context.Context, q sqlx.Session) (*backend_interface.ExchangeRateStatus, error) {
	active, err := s.repo.ActiveRate(ctx, q, MaxAgeMinutes)
	if err != nil {
		return nil, err
	}
	attempts, err := s.repo.LatestAttempts(ctx, q)
	if err != nil {
		return nil, err
	}
	successes, err := s.repo.LatestSuccesses(ctx, q)
	if err != nil {
		return nil, err
	}
	lastAttempt := bySource(attempts)
	lastSuccess := bySource(successes)

	status := &backend_interface.ExchangeRateStatus{
		RateAvailable: active.RecordID.Valid,
		ExchangeRates: make([]backend_interface.ExchangeRateSourceStatus, 0, len(exchangerate.Sources)),
	}
	for _, src := range exchangerate.Sources {
		item := backend_interface.ExchangeRateSourceStatus{Source: string(src)}
		if a, ok := lastAttempt[string(src)]; ok {
			item.LastSyncAt = ptr(formatTime(a.FetchedAt))
			item.LastSyncSuccess = ptr(a.Success)
			if a.ErrorMessage.Valid {
				item.LastError = ptr(a.ErrorMessage.String)
			}
		}
		if ok, found := lastSuccess[string(src)]; found {
			item.LastSuccessAt = ptr(formatTime(ok.FetchedAt))
			item.LastSuccessRate = ptr(ok.Rate.Decimal.String())
			item.LastSuccessRaw = ptr(ok.RawRate.Decimal.String())
		}
		status.ExchangeRates = append(status.ExchangeRates, item)
	}
	return status, nil
}

func bySource(rows []entity.ExchangeRateSync) map[string]entity.ExchangeRateSync {
	m := make(map[string]entity.ExchangeRateSync, len(rows))
	for _, r := range rows {
		m[r.Source] = r
	}
	return m
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func ptr[T any](v T) *T { return &v }
