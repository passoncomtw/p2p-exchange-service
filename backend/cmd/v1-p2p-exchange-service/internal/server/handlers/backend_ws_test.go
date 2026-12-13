package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	pkgws "p2p-exchange/pkg/ws"
)

// stubWSAuth 依 token 回傳預設結果；RecheckWebSocket 回傳 recheckErr。
type stubWSAuth struct {
	backend_auth_service.BackendAuthService
	results    map[string]error
	recheckErr error
}

func (s *stubWSAuth) AuthorizeWebSocket(_ context.Context, token string) (backend_auth_service.Session, error) {
	if err, ok := s.results[token]; ok && err != nil {
		return backend_auth_service.Session{}, err
	}
	return backend_auth_service.Session{UID: 1, Platform: "backend"}, nil
}

func (s *stubWSAuth) RecheckWebSocket(context.Context, backend_auth_service.Session) error {
	return s.recheckErr
}

// TestBackendWSRejectsBeforeUpgrade 驗證失敗時不升級連線，並以對應狀態碼拒絕。
func TestBackendWSRejectsBeforeUpgrade(t *testing.T) {
	auth := &stubWSAuth{results: map[string]error{
		"revoked": backend_auth_service.ErrSessionInvalid,
		"pending": backend_auth_service.ErrPasswordChangeRequired,
		"":        backend_auth_service.ErrSessionInvalid,
	}}
	h := NewWSHandler(nil, pkgws.NewHub(), auth)
	for token, want := range map[string]int{"revoked": http.StatusUnauthorized, "pending": http.StatusForbidden, "": http.StatusUnauthorized} {
		req := httptest.NewRequest(http.MethodGet, "/ws/backend?token="+token, nil)
		rec := httptest.NewRecorder()
		h.BackendWS(rec, req)
		if rec.Code != want {
			t.Errorf("token %q: got %d, want %d", token, rec.Code, want)
		}
	}
}

func TestBackendWSRevalidator(t *testing.T) {
	auth := &stubWSAuth{}
	check := backendWSRevalidator(auth, backend_auth_service.Session{UID: 1})
	if !check() {
		t.Fatal("valid session must keep the connection")
	}
	auth.recheckErr = backend_auth_service.ErrSessionInvalid
	if check() {
		t.Fatal("revoked session must close the connection")
	}
}
