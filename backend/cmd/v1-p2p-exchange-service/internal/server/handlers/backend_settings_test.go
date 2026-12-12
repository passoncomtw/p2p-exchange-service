package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
)

// stubSettingService 記錄 handler 傳給 service 的操作人與請求；其餘方法走到即 panic。
type stubSettingService struct {
	systemsetting_service.SystemSettingService

	calls       int
	gotOperator int64
	gotRequest  backend_interface.UpdateSystemSettingsRequest
}

func (s *stubSettingService) Update(_ context.Context, operatorID int64, req backend_interface.UpdateSystemSettingsRequest) (*backend_interface.SystemSettingsResponse, error) {
	s.calls++
	s.gotOperator = operatorID
	s.gotRequest = req
	return &backend_interface.SystemSettingsResponse{}, nil
}

const fullSettingsBody = `{"paymentTimeLimitMinutes":20,"releaseTimeoutMinutes":15,"orderMinFiat":"500","orderMaxFiat":"500000",
	"maxActiveOrders":1,"maxDailyCancellations":3,"withdrawFee":"1","withdrawNetworkFee":"0.5",
	"withdrawAutoApproveThreshold":"100","cardDepositMinFiat":"100","cardDepositMaxFiat":"50000","rateSource":"binance_fiat_price"`

func putSettings(h *BackendHandler, body string, admin *middleware.CurrentAdmin) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/backend/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if admin != nil {
		req = req.WithContext(middleware.WithAdmin(req.Context(), *admin))
	}
	rec := httptest.NewRecorder()
	h.UpdateSystemSettings(rec, req)
	return rec
}

// TestUpdateSystemSettingsOperatorFromAuthContextOnly 操作人只能來自授權中介層放入的目前管理員，
// body 帶入的操作人欄位一律忽略。
func TestUpdateSystemSettingsOperatorFromAuthContextOnly(t *testing.T) {
	svc := &stubSettingService{}
	h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
	admin := middleware.CurrentAdmin{User: &entity.BackendUser{ID: 7, Role: "super"}}

	rec := putSettings(h, fullSettingsBody+`,"updatedBy":999,"operatorId":999}`, &admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if svc.calls != 1 || svc.gotOperator != 7 {
		t.Fatalf("operator must come from the auth context (7), got calls=%d operator=%d", svc.calls, svc.gotOperator)
	}
	if svc.gotRequest.PaymentTimeLimitMinutes != 20 || svc.gotRequest.OrderMaxFiat.String() != "500000" {
		t.Fatalf("request not parsed: %+v", svc.gotRequest)
	}
}

// TestUpdateSystemSettingsRequiresEveryField 整份取代：任一欄位缺少回 400，不呼叫 service。
func TestUpdateSystemSettingsRequiresEveryField(t *testing.T) {
	fields := []string{
		`"paymentTimeLimitMinutes":20,`, `"releaseTimeoutMinutes":15,`, `"orderMinFiat":"500",`, `"orderMaxFiat":"500000",`,
		`"maxActiveOrders":1,`, `"maxDailyCancellations":3,`, `"withdrawFee":"1",`, `"withdrawNetworkFee":"0.5",`,
		`"withdrawAutoApproveThreshold":"100",`,
		`"cardDepositMinFiat":"100",`, `"cardDepositMaxFiat":"50000",`,
	}
	admin := middleware.CurrentAdmin{User: &entity.BackendUser{ID: 7, Role: "super"}}
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			svc := &stubSettingService{}
			h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
			body := strings.Replace(fullSettingsBody, field, "", 1) + `}`
			rec := putSettings(h, body, &admin)
			if rec.Code != http.StatusBadRequest || svc.calls != 0 {
				t.Fatalf("expected 400 without calling service, got %d calls=%d: %s", rec.Code, svc.calls, rec.Body.String())
			}
		})
	}
	t.Run("last field", func(t *testing.T) {
		svc := &stubSettingService{}
		h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
		body := strings.Replace(fullSettingsBody, `,"rateSource":"binance_fiat_price"`, "", 1) + `}`
		if rec := putSettings(h, body, &admin); rec.Code != http.StatusBadRequest || svc.calls != 0 {
			t.Fatalf("expected 400 without calling service, got %d calls=%d", rec.Code, svc.calls)
		}
	})
}

// TestUpdateSystemSettingsRejectsMalformedAmounts 金額必須是十進位字串。
func TestUpdateSystemSettingsRejectsMalformedAmounts(t *testing.T) {
	admin := middleware.CurrentAdmin{User: &entity.BackendUser{ID: 7, Role: "super"}}
	for _, bad := range []string{`"orderMinFiat":"1e3"`, `"orderMinFiat":"abc"`, `"orderMinFiat":null`} {
		svc := &stubSettingService{}
		h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
		body := strings.Replace(fullSettingsBody, `"orderMinFiat":"500"`, bad, 1) + `}`
		if rec := putSettings(h, body, &admin); rec.Code != http.StatusBadRequest || svc.calls != 0 {
			t.Fatalf("%s: expected 400 without calling service, got %d calls=%d", bad, rec.Code, svc.calls)
		}
	}
}

// TestUpdateSystemSettingsWithoutAdminIs401 沒有授權中介層放入的管理員時不呼叫 service。
func TestUpdateSystemSettingsWithoutAdminIs401(t *testing.T) {
	svc := &stubSettingService{}
	h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
	if rec := putSettings(h, fullSettingsBody+`}`, nil); rec.Code != http.StatusUnauthorized || svc.calls != 0 {
		t.Fatalf("expected 401 without calling service, got %d calls=%d", rec.Code, svc.calls)
	}
}

// TestUpdateSystemSettingsRejectsUnknownRateSource rateSource 只接受列舉值，其餘回 400 且不呼叫 service。
func TestUpdateSystemSettingsRejectsUnknownRateSource(t *testing.T) {
	admin := middleware.CurrentAdmin{User: &entity.BackendUser{ID: 7, Role: "super"}}
	for _, bad := range []string{
		`"rateSource":"https://evil.example/price"`, `"rateSource":""`, `"rateSource":"BINANCE_CURRENCY"`,
		`"rateSource":null`, `"rateSource":1`,
	} {
		svc := &stubSettingService{}
		h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
		body := strings.Replace(fullSettingsBody, `"rateSource":"binance_fiat_price"`, bad, 1) + `}`
		if rec := putSettings(h, body, &admin); rec.Code != http.StatusBadRequest || svc.calls != 0 {
			t.Fatalf("%s: expected 400 without calling service, got %d calls=%d", bad, rec.Code, svc.calls)
		}
	}
	svc := &stubSettingService{}
	h := NewBackendHandler(nil, nil, svc, nil, nil, nil)
	body := strings.Replace(fullSettingsBody, `"rateSource":"binance_fiat_price"`, `"rateSource":"binance_currency"`, 1) + `}`
	if rec := putSettings(h, body, &admin); rec.Code != http.StatusOK || svc.gotRequest.RateSource != "binance_currency" {
		t.Fatalf("expected binance_currency to be accepted, got %d %+v", rec.Code, svc.gotRequest)
	}
}
