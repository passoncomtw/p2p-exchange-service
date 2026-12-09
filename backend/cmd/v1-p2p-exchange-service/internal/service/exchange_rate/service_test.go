package exchangerate_service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	"p2p-exchange/pkg/exchangerate"
)

type stubProvider struct {
	source exchangerate.Source
	rate   string
	err    error
	panics bool
	calls  int
}

func (p *stubProvider) Source() exchangerate.Source { return p.source }

func (p *stubProvider) Fetch(context.Context) (exchangerate.Quote, error) {
	p.calls++
	if p.panics {
		panic("boom")
	}
	if p.err != nil {
		return exchangerate.Quote{}, p.err
	}
	r := decimal.RequireFromString(p.rate)
	return exchangerate.Quote{Rate: r, RawRate: r}, nil
}

// recordingRepo 記錄 Append 的紀錄；未預期的方法走到即 panic。
type recordingRepo struct {
	exchangeraterepo.ExchangeRateRepository
	mu   sync.Mutex
	recs []entity.ExchangeRateSync
}

func (r *recordingRepo) Append(_ context.Context, rec *entity.ExchangeRateSync) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recs = append(r.recs, *rec)
	return nil
}

func (r *recordingRepo) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.recs)
}

func TestSyncAllRecordsEverySourceIndependently(t *testing.T) {
	cases := map[string]*stubProvider{
		"error": {source: exchangerate.SourceBinanceCurrency, err: &exchangerate.FetchError{Kind: exchangerate.KindTimeout}},
		"panic": {source: exchangerate.SourceBinanceCurrency, panics: true},
	}
	for name, failing := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &recordingRepo{}
			ok := &stubProvider{source: exchangerate.SourceBinanceFiatPrice, rate: "32.5"}
			NewWithProviders(nil, repo, []exchangerate.Provider{failing, ok}).SyncAll(context.Background())

			if len(repo.recs) != 2 {
				t.Fatalf("expected one record per source, got %+v", repo.recs)
			}
			failed, succeeded := repo.recs[0], repo.recs[1]
			if failed.Source != string(exchangerate.SourceBinanceCurrency) || failed.Success || failed.Rate.Valid || failed.RawRate.Valid ||
				!failed.ErrorMessage.Valid || failed.ErrorMessage.String == "" {
				t.Fatalf("failure record %+v", failed)
			}
			if succeeded.Source != string(exchangerate.SourceBinanceFiatPrice) || !succeeded.Success || succeeded.ErrorMessage.Valid ||
				succeeded.Rate.Decimal.String() != "32.5" || succeeded.RawRate.Decimal.String() != "32.5" {
				t.Fatalf("success record %+v", succeeded)
			}
		})
	}
}

func TestSyncAllSkipsWritesAfterCancel(t *testing.T) {
	repo := &recordingRepo{}
	p := &stubProvider{source: exchangerate.SourceBinanceFiatPrice, err: context.Canceled}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	NewWithProviders(nil, repo, []exchangerate.Provider{p}).SyncAll(ctx)
	if repo.count() != 0 || p.calls != 0 {
		t.Fatalf("cancelled sync must not fetch or write (calls=%d records=%d)", p.calls, repo.count())
	}
}

func TestSummarizeTruncatesAndClassifies(t *testing.T) {
	long := &exchangerate.FetchError{Kind: exchangerate.KindNetwork, Detail: strings.Repeat("網", 300)}
	if got := summarize(long); utf8.RuneCountInString(got) != errorSummaryMaxRunes || !strings.HasPrefix(got, "network: ") {
		t.Fatalf("summary must be truncated to %d runes, got %d", errorSummaryMaxRunes, utf8.RuneCountInString(got))
	}
	if got := summarize(context.Canceled); got != "canceled" {
		t.Fatalf("got %q", got)
	}
	if got := summarize(errors.New("")); got != "unknown" {
		t.Fatalf("got %q", got)
	}
}

// countingService 記錄 SyncAll 次數；panics 為 true 時直接 panic，用來確認 runner 不會因此結束。
type countingService struct {
	ExchangeRateService
	mu     sync.Mutex
	calls  int
	panics bool
}

func (s *countingService) SyncAll(context.Context) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	if s.panics {
		panic("sync exploded")
	}
}

func (s *countingService) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestRunnerSyncsImmediatelyRecoversAndStops(t *testing.T) {
	svc := &countingService{panics: true}
	r := &SyncRunner{svc: svc, interval: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()

	deadline := time.After(2 * time.Second)
	for svc.count() < 3 {
		select {
		case <-deadline:
			t.Fatalf("runner must keep syncing after a panic, calls=%d", svc.count())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runner must stop after ctx is cancelled")
	}
	if NewSyncRunner(svc).interval != time.Hour {
		t.Fatalf("production interval must be one hour")
	}
}
