package server

// 營運 KYC 列表 maskedName 的 PostgreSQL 整合測試（拋棄式資料庫）；TEST_DATABASE_DSN 未設定時略過。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// kycListMaskedNames GET /backend/kyc 回傳的 userId -> maskedName，以及原始回應。
func (h *kycHarness) kycListMaskedNames(t *testing.T) (map[int64]string, string) {
	t.Helper()
	res := h.expect(t, "list", http.StatusOK, http.MethodGet, "/backend/kyc?limit=100", h.tokens["cs"], "")
	var data struct {
		List []map[string]any `json:"list"`
	}
	if err := json.Unmarshal(res.data, &data); err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	for _, item := range data.List {
		masked, ok := item["maskedName"].(string)
		if !ok {
			t.Fatalf("maskedName = %#v, want a string: %s", item["maskedName"], res.raw)
		}
		names[int64(item["userId"].(float64))] = masked
	}
	return names, res.raw
}

// insertUndecryptableKYC 寫入一筆姓名密文無法解密的待審資料。
func (h *kycHarness) insertUndecryptableKYC(t *testing.T, userID int64) {
	t.Helper()
	if _, err := h.db.Exec(context.Background(), `INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc,
		front_photo_enc, front_photo_mime, back_photo_enc, back_photo_mime) VALUES ($1, 'pending', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png')`, userID); err != nil {
		t.Fatal(err)
	}
}

// TestKYCListMaskedName 列表回遮罩姓名、回應全文不含完整姓名、單筆解密失敗回空字串且列表仍 200；列表不寫查看紀錄，詳情不多出 maskedName。
func TestKYCListMaskedName(t *testing.T) {
	h := newKYCHarness(t, true)
	front, back := kycPNG(t), kycJPEG(t)
	cases := []struct {
		name, idNumber, want string
	}{
		{"王小明", "A123456789", "王*明"},
		{"李明", "B123456780", "李*"},
		{"歐陽小明", "C123456781", "歐**明"},
	}
	users := make([]kycUser, len(cases))
	for i, c := range cases {
		users[i] = h.newUser(t)
		h.expect(t, "submit "+c.name, http.StatusOK, http.MethodPost, "/app/kyc", users[i].token, submitBody(c.name, c.idNumber, front, back))
	}
	broken := h.newUser(t)
	h.insertUndecryptableKYC(t, broken.id)

	names, raw := h.kycListMaskedNames(t)
	for i, c := range cases {
		if names[users[i].id] != c.want {
			t.Fatalf("maskedName of %d = %q, want %q", users[i].id, names[users[i].id], c.want)
		}
		if strings.Contains(raw, c.name) {
			t.Fatalf("list response contains the full name %q: %s", c.name, raw)
		}
	}
	if masked, ok := names[broken.id]; !ok || masked != "" {
		t.Fatalf("undecryptable maskedName = %q (present %v), want empty", masked, ok)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM user_kyc_access_logs`); n != 0 {
		t.Fatalf("list wrote %d access logs, want 0", n)
	}

	detail := h.expect(t, "detail", http.StatusOK, http.MethodGet, fmt.Sprintf("/backend/kyc/%d", users[0].id), h.tokens["super"], "")
	if strings.Contains(detail.raw, `"maskedName"`) {
		t.Fatalf("detail has list-only field maskedName: %s", detail.raw)
	}
}

// TestKYCListMaskedNameKeyUnset 金鑰未設定時列表仍回 200，maskedName 為空字串。
func TestKYCListMaskedNameKeyUnset(t *testing.T) {
	h := newKYCHarness(t, false)
	pending := h.newUser(t)
	h.insertUndecryptableKYC(t, pending.id)
	names, _ := h.kycListMaskedNames(t)
	if masked, ok := names[pending.id]; !ok || masked != "" {
		t.Fatalf("maskedName = %q (present %v), want empty", masked, ok)
	}
}
