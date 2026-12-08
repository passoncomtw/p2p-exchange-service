package handlers

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
)

// stubKYCService 記錄送審呼叫；其餘方法走到即 panic。
type stubKYCService struct {
	kyc_service.KYCService

	precheckErr error
	verifyErr   error
	submitted   []app_interface.SubmitKYCRequest
}

func (s *stubKYCService) PrecheckSubmit(context.Context, int64) error { return s.precheckErr }

func (s *stubKYCService) Submit(_ context.Context, _ int64, req app_interface.SubmitKYCRequest) (*app_interface.KYCStatusResponse, error) {
	s.submitted = append(s.submitted, req)
	return &app_interface.KYCStatusResponse{Status: "pending"}, nil
}

func (s *stubKYCService) RequireVerified(context.Context, int64) error { return s.verifyErr }

// countingReader 記錄 handler 從請求讀了多少位元組。
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

const smallSubmitBody = `{"name":"王小明","idNumber":"A123456789","frontPhoto":"AA==","backPhoto":"AA=="}`

func postKYC(h *KYCHandler, body io.Reader, contentLength int64, encoding string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/app/kyc", body)
	req.ContentLength = contentLength
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	req = req.WithContext(context.WithValue(req.Context(), "uid", json.Number("11")))
	rec := httptest.NewRecorder()
	h.Submit(rec, req)
	return rec
}

func bodyCode(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	var body struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %q", rec.Body.String())
	}
	return body.Code
}

func TestKYCSubmitPrecheckFailsBeforeReadingBody(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"key unset": {kyc_service.ErrUnavailable, http.StatusServiceUnavailable},
		"pending":   {kyc_service.ErrAlreadyPending, http.StatusConflict},
		"approved":  {kyc_service.ErrAlreadyApproved, http.StatusConflict},
	} {
		svc := &stubKYCService{precheckErr: tc.err}
		body := &countingReader{r: strings.NewReader(smallSubmitBody)}
		rec := postKYC(NewKYCHandler(svc), body, int64(len(smallSubmitBody)), "")
		if rec.Code != tc.want || body.n != 0 || len(svc.submitted) != 0 {
			t.Errorf("%s: status=%d read=%d submitted=%d", name, rec.Code, body.n, len(svc.submitted))
		}
	}
}

func TestKYCSubmitDecodesValidBody(t *testing.T) {
	svc := &stubKYCService{}
	rec := postKYC(NewKYCHandler(svc), strings.NewReader(smallSubmitBody), int64(len(smallSubmitBody)), "")
	if rec.Code != http.StatusOK || len(svc.submitted) != 1 || svc.submitted[0].IDNumber != "A123456789" {
		t.Fatalf("status=%d submitted=%+v body=%s", rec.Code, svc.submitted, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte(smallSubmitBody))
	zw.Close()
	rec = postKYC(NewKYCHandler(svc), bytes.NewReader(gz.Bytes()), int64(gz.Len()), "gzip")
	if rec.Code != http.StatusOK || len(svc.submitted) != 2 {
		t.Fatalf("gzip: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// oversizedJSON 產生超過上限的單一合法 JSON 物件（只有 name 欄位超長）。
func oversizedJSON() []byte {
	return []byte(`{"name":"` + strings.Repeat("a", MaxKYCSubmitBytes) + `","idNumber":"A123456789","frontPhoto":"","backPhoto":""}`)
}

func TestKYCSubmitRejectsOversizedBody(t *testing.T) {
	big := oversizedJSON()

	var bomb bytes.Buffer
	zw := gzip.NewWriter(&bomb)
	zw.Write(big)
	zw.Close()

	cases := map[string]struct {
		body          io.Reader
		contentLength int64
		encoding      string
	}{
		"declared length":    {bytes.NewReader(big), int64(len(big)), ""},
		"chunked":            {bytes.NewReader(big), -1, ""},
		"understated length": {bytes.NewReader(big), 100, ""},
		"gzip expands":       {bytes.NewReader(bomb.Bytes()), int64(bomb.Len()), "gzip"},
		"gzip chunked":       {bytes.NewReader(bomb.Bytes()), -1, "gzip"},
	}
	for name, tc := range cases {
		svc := &stubKYCService{}
		rec := postKYC(NewKYCHandler(svc), tc.body, tc.contentLength, tc.encoding)
		if name == "understated length" {
			// Content-Length 小於實際內容時 net/http 只交出宣告的長度，JSON 不完整回 400。
			if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("%s: status=%d", name, rec.Code)
			}
		} else if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s: status=%d body=%s", name, rec.Code, rec.Body.String())
		}
		if len(svc.submitted) != 0 {
			t.Errorf("%s: 不應送審", name)
		}
		if strings.Contains(rec.Body.String(), "aaaa") {
			t.Errorf("%s: 回應含請求內容", name)
		}
	}
}

func TestKYCSubmitRejectsMalformedBody(t *testing.T) {
	cases := map[string]struct {
		body     string
		encoding string
		want     int
	}{
		"unknown field": {`{"name":"x","extra":1}`, "", http.StatusBadRequest},
		"trailing data": {smallSubmitBody + `{}`, "", http.StatusBadRequest},
		"not json":      {`name=A123456789`, "", http.StatusBadRequest},
		"array":         {`[` + smallSubmitBody + `]`, "", http.StatusBadRequest},
		"bad gzip":      {smallSubmitBody, "gzip", http.StatusBadRequest},
		"deflate":       {smallSubmitBody, "deflate", http.StatusUnsupportedMediaType},
		"br":            {smallSubmitBody, "br", http.StatusUnsupportedMediaType},
	}
	for name, tc := range cases {
		svc := &stubKYCService{}
		rec := postKYC(NewKYCHandler(svc), strings.NewReader(tc.body), int64(len(tc.body)), tc.encoding)
		if rec.Code != tc.want || len(svc.submitted) != 0 {
			t.Errorf("%s: status=%d submitted=%d", name, rec.Code, len(svc.submitted))
		}
		if strings.Contains(rec.Body.String(), "A123456789") {
			t.Errorf("%s: 回應含請求內容: %s", name, rec.Body.String())
		}
	}
}

func TestWriteAppErrorVerificationRequired(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/app/wallets/crypto/deposit-info", nil)
	rec := httptest.NewRecorder()
	if requireKYC(rec, req, &stubKYCService{verifyErr: kyc_service.ErrVerificationRequired}) {
		t.Fatal("未通過實名應被擋下")
	}
	if rec.Code != http.StatusForbidden || bodyCode(t, rec) != kyc_service.CodeVerificationRequired {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !requireKYC(httptest.NewRecorder(), req, &stubKYCService{}) {
		t.Fatal("已通過應放行")
	}
}
