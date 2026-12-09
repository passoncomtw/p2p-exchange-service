package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/rest/pathvar"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	"p2p-exchange/internal/response"
)

// stubMerchantAuth 依設定回傳固定結果；其餘方法走到即 panic。
type stubMerchantAuth struct {
	merchant_auth_service.MerchantAuthService

	enabled  bool
	loginErr error
	calls    int
}

func (s *stubMerchantAuth) Enabled() bool { return s.enabled }

func (s *stubMerchantAuth) Login(_ context.Context, _ merchant_auth_service.LoginInput) (*merchant_auth_service.TokenOutput, error) {
	s.calls++
	if s.loginErr != nil {
		return nil, s.loginErr
	}
	return &merchant_auth_service.TokenOutput{Token: "t", ExpiresIn: 60, Status: "pending", MustChangePassword: true}, nil
}

func postMerchantLogin(h *MerchantHandler) (*httptest.ResponseRecorder, response.Body) {
	req := httptest.NewRequest(http.MethodPost, "/merchant/auth/login",
		strings.NewReader(`{"email":"owner@example.com","password":"secret-password"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	var body response.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

// TestMerchantLoginResponses 登入回應禁止快取；須輸入驗證碼時回 401 並帶固定 code；設定停用時回 503 且不呼叫 service。
func TestMerchantLoginResponses(t *testing.T) {
	ok := &stubMerchantAuth{enabled: true}
	rec, body := postMerchantLogin(NewMerchantHandler(ok))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("success: got %d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if data, _ := body.Data.(map[string]any); data["token"] != "t" || data["status"] != "pending" {
		t.Fatalf("unexpected body %+v", body)
	}

	totp := &stubMerchantAuth{enabled: true, loginErr: merchant_auth_service.ErrTOTPRequired}
	rec, body = postMerchantLogin(NewMerchantHandler(totp))
	if rec.Code != http.StatusUnauthorized || body.Code != CodeMerchantTOTPRequired {
		t.Fatalf("totp required: got %d code=%d", rec.Code, body.Code)
	}

	disabled := &stubMerchantAuth{}
	rec, _ = postMerchantLogin(NewMerchantHandler(disabled))
	if rec.Code != http.StatusServiceUnavailable || disabled.calls != 0 {
		t.Fatalf("disabled: got %d calls=%d", rec.Code, disabled.calls)
	}
}

// TestMerchantMeRequiresAuthzContext 未經商家授權中介層（context 沒有目前商家）時回 401。
func TestMerchantMeRequiresAuthzContext(t *testing.T) {
	h := NewMerchantHandler(&stubMerchantAuth{enabled: true})
	rec := httptest.NewRecorder()
	h.Me(rec, httptest.NewRequest(http.MethodGet, "/merchant/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/merchant/me", nil)
	req = req.WithContext(middleware.WithMerchant(req.Context(), middleware.CurrentMerchant{
		Merchant:  &entity.Merchant{ID: 3, AppUserID: 30, Name: "n", LoginEmail: "e@example.com", Status: "pending", TOTPSecretEnc: []byte("enc")},
		AppUserID: 30,
	}))
	rec = httptest.NewRecorder()
	h.Me(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "enc") || strings.Contains(strings.ToLower(rec.Body.String()), "secret") {
		t.Fatalf("me: got %d %s", rec.Code, rec.Body.String())
	}
}

// stubMerchantAdmin 記錄操作人；其餘方法走到即 panic。
type stubMerchantAdmin struct {
	merchant_admin_service.MerchantAdminService

	gotActor int64
}

func (s *stubMerchantAdmin) Create(_ context.Context, actorID int64, _ backend_interface.CreateMerchantRequest) (*backend_interface.MerchantTemporaryPasswordResponse, error) {
	s.gotActor = actorID
	return &backend_interface.MerchantTemporaryPasswordResponse{ID: 1, TemporaryPassword: "tmp"}, nil
}

func (s *stubMerchantAdmin) ResetPassword(_ context.Context, actorID, _ int64) (*backend_interface.MerchantTemporaryPasswordResponse, error) {
	s.gotActor = actorID
	return &backend_interface.MerchantTemporaryPasswordResponse{ID: 1, TemporaryPassword: "tmp"}, nil
}

// TestBackendMerchantPasswordResponsesNoStore 含臨時密碼的回應禁止快取，操作人取自授權中介層。
func TestBackendMerchantPasswordResponsesNoStore(t *testing.T) {
	svc := &stubMerchantAdmin{}
	h := NewBackendMerchantHandler(svc)
	admin := middleware.CurrentAdmin{User: &entity.BackendUser{ID: 9, Role: "super"}}

	req := httptest.NewRequest(http.MethodPost, "/backend/merchants", strings.NewReader(
		`{"name":"n","legalEntity":"l","taxId":"00000000","contactName":"c","contactPhone":"0912345678","loginEmail":"e@example.com","createdBy":999}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(middleware.WithAdmin(req.Context(), admin))
	rec := httptest.NewRecorder()
	h.CreateMerchant(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || svc.gotActor != 9 {
		t.Fatalf("create: got %d cache=%q actor=%d", rec.Code, rec.Header().Get("Cache-Control"), svc.gotActor)
	}

	svc.gotActor = 0
	req = httptest.NewRequest(http.MethodPost, "/backend/merchants/1/reset-password", nil)
	req = pathvar.WithVars(req, map[string]string{"id": "1"})
	req = req.WithContext(middleware.WithAdmin(req.Context(), admin))
	rec = httptest.NewRecorder()
	h.ResetMerchantPassword(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || svc.gotActor != 9 {
		t.Fatalf("reset: got %d cache=%q actor=%d body=%s", rec.Code, rec.Header().Get("Cache-Control"), svc.gotActor, rec.Body.String())
	}
}
