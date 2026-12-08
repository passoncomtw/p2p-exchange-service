package handlers

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

// MaxKYCSubmitBytes 送審請求（含兩張 base64 照片）的位元組上限；壓縮傳輸時傳輸量與解壓後內容都不得超過。
const MaxKYCSubmitBytes = 6 << 20

var (
	errKYCBodyTooLarge = errors.New("kyc submit body too large")
	errKYCBodyEncoding = errors.New("kyc submit body encoding not supported")
	errKYCBodyInvalid  = errors.New("kyc submit body invalid")
)

// KYCHandler App 實名認證：狀態查詢與送審。
type KYCHandler struct {
	svc kyc_service.KYCService
}

func NewKYCHandler(svc kyc_service.KYCService) *KYCHandler {
	return &KYCHandler{svc: svc}
}

// Get 查詢本人的實名狀態。
//
//	@Summary		查詢本人的實名狀態
//	@Description	status：none（未送出）、pending（審核中）、approved（已通過）、rejected（已駁回，rejectReason 為原因，可重新送出）。
//	@Description	商家專屬帳號一律為 approved。實名功能未開放時仍可查詢，maskedIdNumber 為空字串。
//	@Tags			app-kyc
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.KYCStatusResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/kyc [get]
func (h *KYCHandler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetStatus(r.Context(), ctxUID(r))
	writeNoStore(w)
	writeAppResult(w, r, resp, err)
}

// Submit 送審實名資料。
//
//	@Summary		送審實名資料
//	@Description	只有未送出（none）與已駁回（rejected）可送出，送出後為 pending；審核中或已通過回 409。
//	@Description	Demo 只可使用測試資料，不要上傳真實證件。照片為標準 base64，每張解碼後不超過 2 MiB 且須為 JPEG 或 PNG；
//	@Description	整個請求不超過 6 MiB（可用 gzip 傳輸，解壓後同樣不超過 6 MiB），超過回 413。
//	@Description	本路由不經一般請求日誌，任何錯誤都不會記錄請求內容。實名功能未開放時回 503（不讀取請求內容）。
//	@Tags			app-kyc
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.SubmitKYCRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.KYCStatusResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		409	{object}	response.ErrorBody	"審核中或已通過"
//	@Failure		413	{object}	response.ErrorBody	"請求內容過大"
//	@Failure		415	{object}	response.ErrorBody	"不支援的 Content-Encoding"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"實名認證功能暫不開放或逾時"
//	@Router			/app/kyc [post]
func (h *KYCHandler) Submit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := ctxUID(r)
	// 先判斷金鑰與目前狀態，不符時不讀取請求內容。
	if err := h.svc.PrecheckSubmit(ctx, uid); err != nil {
		writeAppError(w, r, err)
		return
	}
	req, err := decodeKYCSubmitBody(w, r)
	if err != nil {
		switch {
		case errors.Is(err, errKYCBodyTooLarge):
			httpx.WriteJsonCtx(ctx, w, http.StatusRequestEntityTooLarge, response.Fail(http.StatusRequestEntityTooLarge, "請求內容過大"))
		case errors.Is(err, errKYCBodyEncoding):
			httpx.WriteJsonCtx(ctx, w, http.StatusUnsupportedMediaType, response.Fail(http.StatusUnsupportedMediaType, "不支援的 Content-Encoding"))
		default:
			httpx.WriteJsonCtx(ctx, w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "請求格式錯誤"))
		}
		return
	}
	resp, err := h.svc.Submit(ctx, uid, req)
	writeNoStore(w)
	writeAppResult(w, r, resp, err)
}

// decodeKYCSubmitBody 自行解析送審內容（不經 httpx.Parse）：以 http.MaxBytesReader 限制傳輸量，
// gzip 傳輸時再限制解壓後的內容；只接受單一 JSON 物件且不允許未知欄位。錯誤不含任何請求內容。
func decodeKYCSubmitBody(w http.ResponseWriter, r *http.Request) (app_interface.SubmitKYCRequest, error) {
	var req app_interface.SubmitKYCRequest
	if r.ContentLength > MaxKYCSubmitBytes {
		return req, errKYCBodyTooLarge
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, MaxKYCSubmitBytes)
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))) {
	case "", "identity":
	case "gzip":
		gz, err := gzip.NewReader(body)
		if err != nil {
			return req, classifyBodyError(err)
		}
		defer gz.Close()
		body = http.MaxBytesReader(w, gz, MaxKYCSubmitBytes)
	default:
		return req, errKYCBodyEncoding
	}

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return app_interface.SubmitKYCRequest{}, classifyBodyError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return app_interface.SubmitKYCRequest{}, classifyBodyError(err)
	}
	return req, nil
}

func classifyBodyError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return errKYCBodyTooLarge
	}
	return errKYCBodyInvalid
}

// writeAppError 寫出服務層錯誤；未通過實名回 HTTP 403 並以 40303 作為 body 的 code。
func writeAppError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, kyc_service.ErrVerificationRequired) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusForbidden,
			response.Fail(kyc_service.CodeVerificationRequired, kyc_service.ErrVerificationRequired.Message))
		return
	}
	code := appErrCode(err)
	httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
}

// writeAppResult 成功回 200 與資料，失敗以 writeAppError 寫出。
func writeAppResult(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		writeAppError(w, r, err)
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(data))
}

// requireKYC 受限功能的實名檢查；未通過時寫出錯誤並回傳 false。
func requireKYC(w http.ResponseWriter, r *http.Request, svc kyc_service.KYCService) bool {
	if err := svc.RequireVerified(r.Context(), ctxUID(r)); err != nil {
		writeAppError(w, r, err)
		return false
	}
	return true
}
