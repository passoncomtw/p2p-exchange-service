package auditlog_service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/logx/logtest"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	auditlogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/audit_log"
	apierrors "p2p-exchange/internal/errors"
)

// fakeRepo 每個來源各回傳一筆欄位全部有值的資料，並記錄收到的分頁參數。
type fakeRepo struct {
	calls         int
	limit, offset int64
	orderStatus   []auditlogrepo.OrderStatusRow
}

var created = time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func (f *fakeRepo) record(limit, offset int64) {
	f.calls++
	f.limit, f.offset = limit, offset
}

func (f *fakeRepo) Count(_ context.Context, _ auditlogrepo.Source) (int64, error) { return 1, nil }

func (f *fakeRepo) ListOrderStatus(_ context.Context, limit, offset int64) ([]auditlogrepo.OrderStatusRow, error) {
	f.record(limit, offset)
	if f.orderStatus != nil {
		return f.orderStatus, nil
	}
	return []auditlogrepo.OrderStatusRow{{ID: 1, OrderID: 2, FromStatus: ptr("matched"), ToStatus: "cancelled", OperatorType: "admin",
		OperatorID: ptr(int64(3)), Remark: ptr("r"), CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

func (f *fakeRepo) ListBackendLogin(_ context.Context, limit, offset int64) ([]auditlogrepo.BackendLoginRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.BackendLoginRow{{ID: 1, BackendUserID: ptr(int64(3)), Username: "admin001", Success: false, Reason: "bad_password",
		IP: "203.0.113.10", ForwardedFor: "198.51.100.7", UserAgent: "ua", CreatedAt: created}}, nil
}

func (f *fakeRepo) ListListingOperation(_ context.Context, limit, offset int64) ([]auditlogrepo.OperationRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.OperationRow{{ID: 1, TargetID: 5, Action: "force_cancel", StatusBefore: "active", StatusAfter: "cancelled",
		OperatorID: 3, CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

func (f *fakeRepo) ListMerchantOperation(_ context.Context, limit, offset int64) ([]auditlogrepo.OperationRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.OperationRow{{ID: 1, TargetID: 6, Action: "suspend", StatusBefore: "active", StatusAfter: "suspended",
		OperatorID: 3, CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

func (f *fakeRepo) ListKYCAccess(_ context.Context, limit, offset int64) ([]auditlogrepo.KYCAccessRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.KYCAccessRow{{ID: 1, UserID: 12, Resource: "detail", OperatorID: 3, CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

func (f *fakeRepo) ListKYCReview(_ context.Context, limit, offset int64) ([]auditlogrepo.UserActionRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.UserActionRow{{ID: 1, UserID: 12, Action: "reject", Reason: "模糊", OperatorID: 3, CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

func (f *fakeRepo) ListOrderSuspension(_ context.Context, limit, offset int64) ([]auditlogrepo.UserActionRow, error) {
	f.record(limit, offset)
	return []auditlogrepo.UserActionRow{{ID: 1, UserID: 12, Action: "suspend", Reason: "異常", OperatorID: 3, CreatedAt: created, OperatorName: ptr("管理員")}}, nil
}

// whitelistKeys 各來源允許輸出的欄位。
var whitelistKeys = map[auditlogrepo.Source][]string{
	auditlogrepo.SourceOrderStatus:       {"id", "orderId", "fromStatus", "toStatus", "operatorType", "operatorId", "operatorName", "remark", "createdAt"},
	auditlogrepo.SourceBackendLogin:      {"id", "adminId", "username", "success", "reason", "ip", "forwardedFor", "userAgent", "createdAt"},
	auditlogrepo.SourceListingOperation:  {"id", "listingId", "action", "statusBefore", "statusAfter", "operatorId", "operatorName", "createdAt"},
	auditlogrepo.SourceMerchantOperation: {"id", "merchantId", "action", "statusBefore", "statusAfter", "operatorId", "operatorName", "createdAt"},
	auditlogrepo.SourceKYCAccess:         {"id", "userId", "resource", "operatorId", "operatorName", "createdAt"},
	auditlogrepo.SourceKYCReview:         {"id", "userId", "action", "reason", "operatorId", "operatorName", "createdAt"},
	auditlogrepo.SourceOrderSuspension:   {"id", "userId", "action", "reason", "operatorId", "operatorName", "createdAt"},
}

func request(source string, limit, offset int64) backend_interface.BackendListAuditLogsRequest {
	return backend_interface.BackendListAuditLogsRequest{Source: source, Limit: limit, Offset: offset}
}

func requireCode(t *testing.T, err error, want int) {
	t.Helper()
	var appErr *apierrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != want {
		t.Fatalf("err = %v, want code %d", err, want)
	}
}

func TestListRejectsUnknownSource(t *testing.T) {
	logtest.Discard(t)
	repo := &fakeRepo{}
	svc := New(repo)
	for _, source := range []string{"", "users", "order_status_logs;DROP TABLE orders", "ORDER_STATUS_LOGS", " order_status_logs"} {
		_, err := svc.List(context.Background(), 1, request(source, 20, 0))
		requireCode(t, err, 400)
	}
	if repo.calls != 0 {
		t.Fatalf("repository called %d times for invalid sources", repo.calls)
	}
}

func TestListPagingBounds(t *testing.T) {
	logtest.Discard(t)
	cases := []struct {
		limit, offset int64
		ok            bool
	}{
		{1, 0, true}, {100, 10000, true}, {20, 40, true},
		{0, 0, false}, {-1, 0, false}, {101, 0, false},
		{20, -1, false}, {20, 10001, false},
	}
	for _, c := range cases {
		repo := &fakeRepo{}
		_, err := New(repo).List(context.Background(), 1, request(string(auditlogrepo.SourceKYCAccess), c.limit, c.offset))
		if c.ok {
			if err != nil {
				t.Fatalf("limit=%d offset=%d: %v", c.limit, c.offset, err)
			}
			if repo.limit != c.limit || repo.offset != c.offset {
				t.Fatalf("repository got limit=%d offset=%d", repo.limit, repo.offset)
			}
			continue
		}
		requireCode(t, err, 400)
		if repo.calls != 0 {
			t.Fatalf("limit=%d offset=%d: repository called", c.limit, c.offset)
		}
	}
}

func itemKeys(t *testing.T, list any) [][]string {
	t.Helper()
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	out := make([][]string, 0, len(items))
	for _, item := range items {
		keys := make([]string, 0, len(item))
		for k := range item {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out = append(out, keys)
	}
	return out
}

func TestEachSourceReturnsOnlyWhitelistedKeys(t *testing.T) {
	logtest.Discard(t)
	if len(whitelistKeys) != len(auditlogrepo.Sources) {
		t.Fatalf("whitelist covers %d sources, want %d", len(whitelistKeys), len(auditlogrepo.Sources))
	}
	for _, source := range auditlogrepo.Sources {
		resp, err := New(&fakeRepo{}).List(context.Background(), 1, request(string(source), 20, 0))
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if resp.Source != string(source) || resp.Total != 1 {
			t.Fatalf("%s: source=%s total=%d", source, resp.Source, resp.Total)
		}
		want := append([]string(nil), whitelistKeys[source]...)
		sort.Strings(want)
		keys := itemKeys(t, resp.List)
		if len(keys) != 1 || strings.Join(keys[0], ",") != strings.Join(want, ",") {
			t.Fatalf("%s keys = %v, want %v", source, keys, want)
		}
	}
}

func TestOrderStatusOperatorNameOnlyForAdmin(t *testing.T) {
	logtest.Discard(t)
	repo := &fakeRepo{orderStatus: []auditlogrepo.OrderStatusRow{
		{ID: 1, OperatorType: "buyer", OperatorID: ptr(int64(3)), OperatorName: ptr("不應出現"), CreatedAt: created},
		{ID: 2, OperatorType: "admin", OperatorID: ptr(int64(3)), OperatorName: ptr("管理員"), CreatedAt: created},
	}}
	resp, err := New(repo).List(context.Background(), 1, request(string(auditlogrepo.SourceOrderStatus), 20, 0))
	if err != nil {
		t.Fatal(err)
	}
	items := resp.List.([]backend_interface.AuditOrderStatusLog)
	if items[0].OperatorName != nil {
		t.Fatalf("buyer row operatorName = %q, want nil", *items[0].OperatorName)
	}
	if items[1].OperatorName == nil || *items[1].OperatorName != "管理員" {
		t.Fatalf("admin row operatorName = %v", items[1].OperatorName)
	}
}

func TestListLogsViewer(t *testing.T) {
	logs := logtest.NewCollector(t)
	if _, err := New(&fakeRepo{}).List(context.Background(), 42, request(string(auditlogrepo.SourceBackendLogin), 30, 60)); err != nil {
		t.Fatal(err)
	}
	want := "admin=42 source=backend_login_logs limit=30 offset=60"
	if !strings.Contains(logs.String(), want) {
		t.Fatalf("log %q does not contain %q", logs.String(), want)
	}
}
