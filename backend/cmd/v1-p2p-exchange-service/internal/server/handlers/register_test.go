package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/auth"
	apierrors "p2p-exchange/internal/errors"
)

// stubAuthService 只實作 Register 與 Login；其餘方法沿用內嵌的 nil 介面，
// 走到未預期路徑會直接 panic，不會靜默通過。
type stubAuthService struct {
	auth_service.AuthService

	calls    int
	gotInput auth_service.RegisterInput
	gotLogin auth_service.LoginInput
	out      *auth_service.LoginOutput
	err      error
}

func (s *stubAuthService) Register(_ context.Context, in auth_service.RegisterInput) (*auth_service.LoginOutput, error) {
	s.calls++
	s.gotInput = in
	if s.err != nil {
		return nil, s.err
	}
	return s.out, nil
}

func (s *stubAuthService) Login(_ context.Context, in auth_service.LoginInput) (*auth_service.LoginOutput, error) {
	s.calls++
	s.gotLogin = in
	if s.err != nil {
		return nil, s.err
	}
	return s.out, nil
}

const validRegisterBody = `{"phone":"0912345678","password":"abc12345","agreedTerms":true}`

func doRegister(t *testing.T, svc *stubAuthService, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewRegisterHandler(svc)
	req := httptest.NewRequest(http.MethodPost, "/app/auth/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Handle(rec, req)
	return rec
}

// TestRegisterHandlerMapsErrorCodes 註冊錯誤必須依語意分流，不可全部包成同一個狀態碼。
func TestRegisterHandlerMapsErrorCodes(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
	}{
		{name: "號碼格式錯誤", err: auth_service.ErrInvalidPhone, wantCode: http.StatusBadRequest},
		{name: "密碼不符規則", err: auth_service.ErrPasswordPolicy, wantCode: http.StatusBadRequest},
		{name: "未同意條款", err: auth_service.ErrTermsNotAgreed, wantCode: http.StatusBadRequest},
		{name: "號碼已註冊", err: auth_service.ErrPhoneRegistered, wantCode: http.StatusConflict},
		{name: "內部錯誤", err: apierrors.ErrInternal, wantCode: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRegister(t, &stubAuthService{err: tt.err}, validRegisterBody)
			if rec.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d: %s", tt.wantCode, rec.Code, rec.Body.String())
			}
			var body struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
				Data    any    `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("回應非合法 JSON：%v", err)
			}
			if body.Code != tt.wantCode {
				t.Fatalf("body code 應為 %d，實際為 %d", tt.wantCode, body.Code)
			}
			if body.Data != nil {
				t.Fatalf("錯誤回應不應帶 data：%v", body.Data)
			}
		})
	}
}

// TestRegisterHandlerNeverEchoesPassword 任何回應內容都不得夾帶送出的密碼。
func TestRegisterHandlerNeverEchoesPassword(t *testing.T) {
	const password = "sup3r-secret-pw"
	svc := &stubAuthService{err: auth_service.ErrPhoneRegistered}
	rec := doRegister(t, svc, `{"phone":"0912345678","password":"`+password+`","agreedTerms":true}`)

	if strings.Contains(rec.Body.String(), password) {
		t.Fatalf("回應夾帶了密碼：%s", rec.Body.String())
	}
	if svc.gotInput.Password != password {
		t.Fatalf("handler 應原封不動把密碼交給 service，實際為 %q", svc.gotInput.Password)
	}
}

// TestRegisterHandlerReturnsLoginShapedResponse 註冊成功回傳與登入相同格式的回應。
func TestRegisterHandlerReturnsLoginShapedResponse(t *testing.T) {
	svc := &stubAuthService{out: &auth_service.LoginOutput{
		AccessToken: "token-abc",
		ExpireIn:    3600,
		UserID:      4242,
		Username:    "0912345678",
	}}
	rec := doRegister(t, svc, `{"phone":"+886 912-345-678","password":"abc12345","agreedTerms":true,"username":"alice"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			AccessToken string `json:"access_token"`
			ExpireIn    int64  `json:"expireIn"`
			User        struct {
				ID      int64  `json:"id"`
				Account string `json:"account"`
				Name    string `json:"name"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應非合法 JSON：%v", err)
	}
	if body.Code != 0 {
		t.Fatalf("expected code 0, got %d", body.Code)
	}
	if body.Data.AccessToken != "token-abc" || body.Data.ExpireIn != 3600 {
		t.Fatalf("unexpected data: %+v", body.Data)
	}
	if body.Data.User.ID != 4242 || body.Data.User.Account != "0912345678" || body.Data.User.Name != "0912345678" {
		t.Fatalf("unexpected user: %+v", body.Data.User)
	}
	// 正規化由 service 負責，handler 原封不動轉交；客戶端送的 username 不會被採用。
	want := auth_service.RegisterInput{Phone: "+886 912-345-678", Password: "abc12345", AgreedTerms: true}
	if svc.gotInput != want {
		t.Fatalf("handler 轉交內容錯誤：%+v", svc.gotInput)
	}
}

// TestRegisterHandlerRejectsLegacyBody 舊版 {username, password} 格式缺少 phone 與 agreedTerms，直接回 400、不呼叫 service。
func TestRegisterHandlerRejectsLegacyBody(t *testing.T) {
	for _, body := range []string{
		`{"username":"alice","password":"abc12345"}`,
		`{"phone":"0912345678","password":"abc12345"}`,
		`{"password":"abc12345","agreedTerms":true}`,
	} {
		svc := &stubAuthService{}
		rec := doRegister(t, svc, body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d: %s", body, rec.Code, rec.Body.String())
		}
		if svc.calls != 0 {
			t.Fatalf("%s: 格式不符仍呼叫了 service", body)
		}
	}
}

// TestLoginHandlerMapsErrorCodes 登入錯誤依語意分流（401 / 429 / 500），並把連線來源 IP 交給 service 節流。
func TestLoginHandlerMapsErrorCodes(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
	}{
		{name: "帳密錯誤", err: auth_service.ErrInvalidCredentials, wantCode: http.StatusUnauthorized},
		{name: "失敗次數過多", err: auth_service.ErrTooManyAttempts, wantCode: http.StatusTooManyRequests},
		{name: "內部錯誤", err: apierrors.ErrInternal, wantCode: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubAuthService{err: tt.err}
			req := httptest.NewRequest(http.MethodPost, "/app/auth/login", strings.NewReader(`{"username":"0912345678","password":"abc12345"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Forwarded-For", "203.0.113.50")
			req.RemoteAddr = "198.51.100.7:43210"
			rec := httptest.NewRecorder()
			NewLoginHandler(svc).Handle(rec, req)

			if rec.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d: %s", tt.wantCode, rec.Code, rec.Body.String())
			}
			if svc.gotLogin.IP != "198.51.100.7" {
				t.Fatalf("節流 IP 應取連線來源位址，實際 %q", svc.gotLogin.IP)
			}
			if svc.gotLogin.Username != "0912345678" || svc.gotLogin.Password != "abc12345" {
				t.Fatalf("handler 轉交內容錯誤：%+v", svc.gotLogin)
			}
		})
	}
}
