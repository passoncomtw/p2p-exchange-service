// 稽核紀錄唯讀查詢（GET /backend/audit-logs）的整合測試：暫存資料庫、正式的路由表與授權中介層（TEST_DATABASE_DSN 未設定時略過）。
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	auditlogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/audit_log"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	auditlog_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/audit_log"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	"p2p-exchange/internal/response"
)

// auditLogKeys 各來源允許輸出的欄位（白名單）。
var auditLogKeys = map[string][]string{
	"order_status_logs":          {"id", "orderId", "fromStatus", "toStatus", "operatorType", "operatorId", "operatorName", "remark", "createdAt"},
	"backend_login_logs":         {"id", "adminId", "username", "success", "reason", "ip", "forwardedFor", "userAgent", "createdAt"},
	"listing_operation_logs":     {"id", "listingId", "action", "statusBefore", "statusAfter", "operatorId", "operatorName", "createdAt"},
	"merchant_operation_logs":    {"id", "merchantId", "action", "statusBefore", "statusAfter", "operatorId", "operatorName", "createdAt"},
	"user_kyc_access_logs":       {"id", "userId", "resource", "operatorId", "operatorName", "createdAt"},
	"user_kyc_review_logs":       {"id", "userId", "action", "reason", "operatorId", "operatorName", "createdAt"},
	"user_order_suspension_logs": {"id", "userId", "action", "reason", "operatorId", "operatorName", "createdAt"},
}

// 登入失敗時輸入的帳號可能是打錯的密碼；這兩個值不得出現在任何回應中。
const (
	mistypedPassword        = "MyS3cretPassw0rd"
	mistypedPasswordUnicode = "密碼是祕密123"
)

type auditListBody struct {
	Source string            `json:"source"`
	List   []json.RawMessage `json:"list"`
	Total  int64             `json:"total"`
}

// newAuditHarness 以 cwHarness 的暫存資料庫與管理員帳號，另組只含 /backend/audit-logs 的路由。
func newAuditHarness(t *testing.T) *cwHarness {
	t.Helper()
	base := newCWHarness(t)
	cfg := &config.Config{}
	cfg.Backend.AccessSecret = testBackendSecret
	authz := middleware.NewBackendAuthz(backend_auth_service.New(cfg, backenduserrepo.New(base.conn), nil))
	auditHandler := handlers.NewBackendAuditLogHandler(auditlog_service.New(auditlogrepo.New(base.conn)))
	backendJWT := handler.Authorize(testBackendSecret, handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	}))
	rt := router.NewRouter()
	for _, r := range wrapBackendRoutes(backendRoutes(nil, nil, nil, nil, nil, nil, nil, nil, nil, auditHandler, nil), authz) {
		if r.Path != "/backend/audit-logs" {
			continue
		}
		if err := rt.Handle(r.Method, r.Path, backendJWT(r.Handler)); err != nil {
			t.Fatal(err)
		}
	}
	h := *base
	h.handler = rt
	return &h
}

func (h *cwHarness) auditList(t *testing.T, query string) (auditListBody, string) {
	t.Helper()
	res := h.expect(t, "audit list "+query, http.StatusOK, http.MethodGet, "/backend/audit-logs"+query, h.tokens["super"], "")
	var body auditListBody
	if err := json.Unmarshal(res.data, &body); err != nil {
		t.Fatalf("audit list %s: %v (%s)", query, err, res.raw)
	}
	return body, res.raw
}

// auditSnapshot 七張稽核紀錄表的內容摘要；查詢前後必須相同（唯讀）。
func (h *cwHarness) auditSnapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for table := range auditLogKeys {
		var digest string
		if err := h.conn.QueryRowCtx(context.Background(), &digest,
			`SELECT COALESCE(md5(string_agg(t::text, '|' ORDER BY t.id)), '') FROM `+table+` t`); err != nil {
			t.Fatalf("snapshot %s: %v", table, err)
		}
		out[table] = digest
	}
	return out
}

// seedAuditLogs 每個來源至少一筆；訂單狀態紀錄含一筆 operator_id 恰為管理員 ID 的買方紀錄。
func (h *cwHarness) seedAuditLogs(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	super, cs := h.admins["super"], h.admins["cs"]
	f := h.newAnomalyFixture(t)
	var listingID int64
	if err := h.conn.QueryRowCtx(ctx, &listingID, `SELECT listing_id FROM orders WHERE id = $1`, f.orderID); err != nil {
		t.Fatal(err)
	}
	user := h.newPlainUser(t)
	merchantUser := h.newPlainUser(t)
	var merchantID int64
	if err := h.conn.QueryRowCtx(ctx, &merchantID, `INSERT INTO merchants (app_user_id, name, legal_entity, tax_id, contact_name, contact_phone,
		login_email, password_hash, created_by) VALUES ($1, '稽核商行', '測試有限公司', '00000000', '王', '0912345678', 'audit@example.com', 'x', $2)
		RETURNING id`, merchantUser, super); err != nil {
		t.Fatal(err)
	}

	h.exec(t, `INSERT INTO order_status_logs (order_id, from_status, to_status, operator_type, operator_id, remark, created_at)
		VALUES ($1, NULL, 'matched', 'buyer', $2, '<script>alert(1)</script>', NOW() - INTERVAL '2 minutes'),
		       ($1, 'matched', 'cancelled', 'admin', $2, '營運強制取消', NOW() - INTERVAL '1 minute'),
		       ($1, 'cancelled', 'cancelled', 'system', NULL, NULL, NOW() - INTERVAL '3 minutes')`, f.orderID, super)
	h.exec(t, `INSERT INTO backend_login_logs (backend_user_id, username, success, reason, ip, forwarded_for, user_agent, created_at)
		VALUES (NULL, $1, FALSE, 'unknown_user', '203.0.113.10', '198.51.100.7', 'ua-1', NOW() - INTERVAL '3 minutes'),
		       (NULL, $2, FALSE, 'throttled', '203.0.113.11', '', 'ua-2', NOW() - INTERVAL '2 minutes'),
		       ($3, 'typed-by-cs', FALSE, 'bad_password', '203.0.113.12', '', 'ua-3', NOW() - INTERVAL '1 minute')`,
		mistypedPassword, mistypedPasswordUnicode, cs)
	h.exec(t, `INSERT INTO listing_operation_logs (listing_id, action, status_before, status_after, operator_id)
		VALUES ($1, 'force_cancel', 'active', 'cancelled', $2)`, listingID, super)
	h.exec(t, `INSERT INTO merchant_operation_logs (merchant_id, action, status_before, status_after, operator_id)
		VALUES ($1, 'create', '', 'pending', $2)`, merchantID, super)
	h.exec(t, `INSERT INTO user_kyc_access_logs (user_id, resource, operator_id) VALUES ($1, 'detail', $2)`, user, cs)
	h.exec(t, `INSERT INTO user_kyc_review_logs (user_id, action, reason, operator_id) VALUES ($1, 'reject', '照片模糊', $2)`, user, cs)
	h.exec(t, `INSERT INTO user_order_suspension_logs (user_id, action, reason, operator_id) VALUES ($1, 'suspend', '疑似異常', $2)`, user, cs)
}

func TestAuditLogsRoute(t *testing.T) {
	h := newAuditHarness(t)
	h.seedAuditLogs(t)
	before := h.auditSnapshot(t)

	t.Run("客服與財務 403", func(t *testing.T) {
		for _, role := range []string{"cs", "finance"} {
			for source := range auditLogKeys {
				h.expect(t, role+" "+source, http.StatusForbidden, http.MethodGet, "/backend/audit-logs?source="+source, h.tokens[role], "")
			}
		}
	})

	t.Run("每個來源只回傳白名單欄位，且不含 App 使用者帳號或商家電話", func(t *testing.T) {
		for source, keys := range auditLogKeys {
			body, raw := h.auditList(t, "?source="+source)
			if body.Source != source || body.Total < 1 || len(body.List) < 1 {
				t.Fatalf("%s: source=%s total=%d len=%d", source, body.Source, body.Total, len(body.List))
			}
			for _, item := range body.List {
				requireKeys(t, source, item, keys...)
			}
			for _, secret := range []string{"dep44_u", "0912345678", "password_hash"} {
				if strings.Contains(raw, secret) {
					t.Fatalf("%s response contains %q: %s", source, secret, raw)
				}
			}
		}
	})

	t.Run("對應不到帳號的登入紀錄不回傳原始輸入", func(t *testing.T) {
		body, raw := h.auditList(t, "?source=backend_login_logs")
		for _, secret := range []string{mistypedPassword, mistypedPasswordUnicode, "S3cret", "是祕密", "typed-by-cs"} {
			if strings.Contains(raw, secret) {
				t.Fatalf("response contains raw login input %q: %s", secret, raw)
			}
		}
		type loginRow struct {
			AdminID      *int64 `json:"adminId"`
			Username     string `json:"username"`
			Reason       string `json:"reason"`
			ForwardedFor string `json:"forwardedFor"`
		}
		var rows []loginRow
		for _, item := range body.List {
			var row loginRow
			if err := json.Unmarshal(item, &row); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, row)
		}
		if len(rows) != 3 {
			t.Fatalf("rows = %d, want 3", len(rows))
		}
		// 新到舊：cs 的錯誤密碼、throttled（中文輸入）、unknown_user。
		if rows[0].AdminID == nil || *rows[0].AdminID != h.admins["cs"] || rows[0].Username != "cw27_cs" {
			t.Fatalf("known user row = %+v", rows[0])
		}
		if rows[1].AdminID != nil || rows[1].Username != "密碼***" || rows[1].Reason != "throttled" {
			t.Fatalf("unicode row = %+v", rows[1])
		}
		if rows[2].AdminID != nil || rows[2].Username != "My***" || rows[2].ForwardedFor != "198.51.100.7" {
			t.Fatalf("unknown user row = %+v", rows[2])
		}
	})

	t.Run("買方的 operator_id 等於管理員 ID 時不帶出管理員名稱", func(t *testing.T) {
		body, _ := h.auditList(t, "?source=order_status_logs")
		type row struct {
			OperatorType string  `json:"operatorType"`
			OperatorID   *int64  `json:"operatorId"`
			OperatorName *string `json:"operatorName"`
			Remark       *string `json:"remark"`
		}
		var rows []row
		for _, item := range body.List {
			var r row
			if err := json.Unmarshal(item, &r); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, r)
		}
		if len(rows) != 3 || rows[0].OperatorType != "admin" || rows[1].OperatorType != "buyer" || rows[2].OperatorType != "system" {
			t.Fatalf("order = %+v, want admin, buyer, system (newest first)", rows)
		}
		if rows[0].OperatorName == nil || *rows[0].OperatorName != "審核super" {
			t.Fatalf("admin row operatorName = %v", rows[0].OperatorName)
		}
		if rows[1].OperatorID == nil || *rows[1].OperatorID != h.admins["super"] || rows[1].OperatorName != nil {
			t.Fatalf("buyer row = %+v, want operatorId=%d and no operatorName", rows[1], h.admins["super"])
		}
		if rows[1].Remark == nil || *rows[1].Remark != "<script>alert(1)</script>" {
			t.Fatalf("remark must be returned as stored plain text: %v", rows[1].Remark)
		}
		if rows[2].OperatorID != nil || rows[2].OperatorName != nil {
			t.Fatalf("system row = %+v", rows[2])
		}
	})

	t.Run("分頁依新到舊", func(t *testing.T) {
		first, _ := h.auditList(t, "?source=order_status_logs&limit=1&offset=0")
		second, _ := h.auditList(t, "?source=order_status_logs&limit=1&offset=1")
		if len(first.List) != 1 || len(second.List) != 1 || first.Total != 3 || second.Total != 3 {
			t.Fatalf("first=%+v second=%+v", first, second)
		}
		var a, b struct {
			OperatorType string `json:"operatorType"`
		}
		_ = json.Unmarshal(first.List[0], &a)
		_ = json.Unmarshal(second.List[0], &b)
		if a.OperatorType != "admin" || b.OperatorType != "buyer" {
			t.Fatalf("page order = %s, %s", a.OperatorType, b.OperatorType)
		}
		edge, _ := h.auditList(t, "?source=order_status_logs&limit=100&offset=10000")
		if len(edge.List) != 0 || edge.Total != 3 {
			t.Fatalf("edge page = %+v", edge)
		}
	})

	t.Run("來源不正確或分頁超出範圍回 400", func(t *testing.T) {
		for _, query := range []string{
			"",
			"?source=users",
			"?source=order_status_logs%3BDROP%20TABLE%20orders",
			"?source=order_status_logs&limit=0",
			"?source=order_status_logs&limit=101",
			"?source=order_status_logs&limit=-1",
			"?source=order_status_logs&offset=-1",
			"?source=order_status_logs&offset=10001",
			"?source=order_status_logs&limit=abc",
		} {
			h.expect(t, query, http.StatusBadRequest, http.MethodGet, "/backend/audit-logs"+query, h.tokens["super"], "")
		}
	})

	t.Run("查詢不寫入稽核紀錄表", func(t *testing.T) {
		after := h.auditSnapshot(t)
		for table, digest := range before {
			if after[table] != digest {
				t.Fatalf("%s changed after read-only queries", table)
			}
		}
	})
}
