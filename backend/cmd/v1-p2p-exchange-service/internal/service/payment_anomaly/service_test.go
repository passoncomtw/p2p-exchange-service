package paymentanomaly_service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	perm "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	apierrors "p2p-exchange/internal/errors"
)

// fakeRepo 以記憶體模擬條件式 UPDATE（只有 pending 可改為 resolved）。
type fakeRepo struct {
	paymentanomalyrepo.PaymentAnomalyRepository
	rows       map[int64]*entity.PaymentAnomaly
	resolveErr error
	lastFilter paymentanomalyrepo.ListFilter
	resolved   int
}

func (f *fakeRepo) FindByID(_ context.Context, id int64) (*entity.PaymentAnomaly, error) {
	row, ok := f.rows[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *row
	return &copied, nil
}

func (f *fakeRepo) Resolve(_ context.Context, id, operatorID int64, note string, at time.Time) error {
	if f.resolveErr != nil {
		return f.resolveErr
	}
	row, ok := f.rows[id]
	if !ok || row.Status != entity.PaymentAnomalyStatusPending {
		return sqlx.ErrNotFound
	}
	row.Status = entity.PaymentAnomalyStatusResolved
	row.ResolvedBy, row.ResolvedAt, row.ResolveNote = &operatorID, &at, &note
	f.resolved++
	return nil
}

func (f *fakeRepo) List(_ context.Context, filter paymentanomalyrepo.ListFilter, _, _ int64) ([]*entity.PaymentAnomalyRow, error) {
	f.lastFilter = filter
	return nil, nil
}

func (f *fakeRepo) Count(_ context.Context, _ paymentanomalyrepo.ListFilter) (int64, error) {
	return 0, nil
}

const (
	orderAnomalyID  int64 = 1
	topUpAnomalyID  int64 = 2
	resolvedAnomaly int64 = 3
	operatorID      int64 = 9
)

func newFakeRepo() *fakeRepo {
	orderID := int64(12)
	return &fakeRepo{rows: map[int64]*entity.PaymentAnomaly{
		orderAnomalyID:  {ID: orderAnomalyID, OrderID: &orderID, Type: entity.PaymentAnomalyLatePayment, Status: entity.PaymentAnomalyStatusPending},
		topUpAnomalyID:  {ID: topUpAnomalyID, Type: entity.PaymentAnomalyCallbackMissing, Status: entity.PaymentAnomalyStatusPending},
		resolvedAnomaly: {ID: resolvedAnomaly, OrderID: &orderID, Type: entity.PaymentAnomalyAmountMismatch, Status: entity.PaymentAnomalyStatusResolved},
	}}
}

func requireAppError(t *testing.T, label string, err error, want *apierrors.AppError) {
	t.Helper()
	var got *apierrors.AppError
	if !errors.As(err, &got) || got.Code != want.Code || got.Message != want.Message {
		t.Fatalf("%s: err = %v, want %d %s", label, err, want.Code, want.Message)
	}
}

func TestResolveNoteLength(t *testing.T) {
	cases := []struct {
		label string
		note  string
		ok    bool
	}{
		{"empty", "", false},
		{"only spaces", " \t\n　", false},
		{"one rune", "好", true},
		{"200 runes after trim", "  " + strings.Repeat("處", 200) + "  ", true},
		{"201 runes is rejected, not truncated", strings.Repeat("處", 201), false},
	}
	for _, c := range cases {
		repo := newFakeRepo()
		err := New(repo, nil).Resolve(context.Background(), operatorID, perm.RoleSuper, orderAnomalyID, c.note)
		if c.ok {
			if err != nil {
				t.Fatalf("%s: %v", c.label, err)
			}
			if got := *repo.rows[orderAnomalyID].ResolveNote; got != strings.TrimSpace(c.note) {
				t.Fatalf("%s: stored note = %q", c.label, got)
			}
			continue
		}
		requireAppError(t, c.label, err, ErrResolveNoteInvalid)
		if repo.resolved != 0 {
			t.Fatalf("%s: invalid note must not update", c.label)
		}
	}
}

func TestResolvePermissionByAnomalySource(t *testing.T) {
	cases := []struct {
		role perm.Role
		id   int64
		ok   bool
	}{
		{perm.RoleSuper, orderAnomalyID, true},
		{perm.RoleSuper, topUpAnomalyID, true},
		{perm.RoleCS, orderAnomalyID, true},
		{perm.RoleCS, topUpAnomalyID, false},
		{perm.RoleFinance, orderAnomalyID, false},
		{perm.RoleFinance, topUpAnomalyID, false},
		{perm.Role("unknown"), orderAnomalyID, false},
	}
	for _, c := range cases {
		repo := newFakeRepo()
		err := New(repo, nil).Resolve(context.Background(), operatorID, c.role, c.id, "已確認")
		if c.ok {
			if err != nil {
				t.Fatalf("%s on %d: %v", c.role, c.id, err)
			}
			if repo.rows[c.id].Status != entity.PaymentAnomalyStatusResolved || *repo.rows[c.id].ResolvedBy != operatorID {
				t.Fatalf("%s on %d: row = %+v", c.role, c.id, repo.rows[c.id])
			}
			continue
		}
		requireAppError(t, string(c.role), err, apierrors.ErrForbidden)
		if repo.resolved != 0 {
			t.Fatalf("%s on %d: forbidden resolve must not update", c.role, c.id)
		}
	}
}

func TestResolveNotFoundAndConflict(t *testing.T) {
	repo := newFakeRepo()
	svc := New(repo, nil)
	ctx := context.Background()

	requireAppError(t, "missing", svc.Resolve(ctx, operatorID, perm.RoleSuper, 404, "已確認"), apierrors.ErrNotFound)
	requireAppError(t, "already resolved", svc.Resolve(ctx, operatorID, perm.RoleSuper, resolvedAnomaly, "已確認"), ErrNotPending)

	if err := svc.Resolve(ctx, operatorID, perm.RoleCS, orderAnomalyID, "第一次"); err != nil {
		t.Fatal(err)
	}
	requireAppError(t, "second resolve", svc.Resolve(ctx, operatorID, perm.RoleCS, orderAnomalyID, "第二次"), ErrNotPending)
	if got := *repo.rows[orderAnomalyID].ResolveNote; got != "第一次" {
		t.Fatalf("note overwritten: %q", got)
	}

	requireAppError(t, "no operator", svc.Resolve(ctx, 0, perm.RoleSuper, orderAnomalyID, "x"), apierrors.ErrUnauthorized)

	repo.resolveErr = errors.New("db down")
	requireAppError(t, "db error", svc.Resolve(ctx, operatorID, perm.RoleSuper, topUpAnomalyID, "x"), apierrors.ErrInternal)
}

func TestListFilterValidation(t *testing.T) {
	ctx := context.Background()
	for _, req := range []backend_interface.BackendListPaymentAnomaliesRequest{
		{Status: "open"}, {Status: "PENDING"}, {Status: "all"}, {Type: "refund"}, {Type: "late_payment' OR 1=1 --"},
	} {
		repo := newFakeRepo()
		_, err := New(repo, nil).List(ctx, req)
		var appErr *apierrors.AppError
		if !errors.As(err, &appErr) || appErr.Code != 400 {
			t.Fatalf("%+v: err = %v, want 400", req, err)
		}
	}

	repo := newFakeRepo()
	if _, err := New(repo, nil).List(ctx, backend_interface.BackendListPaymentAnomaliesRequest{Status: "resolved", Type: "callback_missing"}); err != nil {
		t.Fatal(err)
	}
	if repo.lastFilter != (paymentanomalyrepo.ListFilter{Status: "resolved", Type: "callback_missing"}) {
		t.Fatalf("filter = %+v", repo.lastFilter)
	}
	if _, err := New(repo, nil).List(ctx, backend_interface.BackendListPaymentAnomaliesRequest{}); err != nil {
		t.Fatal(err)
	}
	if repo.lastFilter != (paymentanomalyrepo.ListFilter{}) {
		t.Fatalf("empty filter = %+v", repo.lastFilter)
	}
}
