package handlers

import (
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	"p2p-exchange/internal/response"
)

// CodeMerchantTOTPRequired 商家登入時密碼正確但未帶二次驗證碼，回 HTTP 401 並以此作為 body 的 code。
const CodeMerchantTOTPRequired = 40111

// MerchantHandler 商家登入與首次設定（改密碼、綁定二次驗證）。
// 商家身分一律取自商家授權中介層放入的目前商家。
type MerchantHandler struct {
	authSvc merchant_auth_service.MerchantAuthService
}

func NewMerchantHandler(authSvc merchant_auth_service.MerchantAuthService) *MerchantHandler {
	return &MerchantHandler{authSvc: authSvc}
}

// Login 商家登入。
//
//	@Summary		商家登入
//	@Description	以登入 Email 與密碼登入；已綁定二次驗證的帳號另需 6 位數驗證碼（未帶時回 401，code 40111）。
//	@Description	待啟用帳號取得的 token 只能完成首次設定。帳號連續失敗 5 次鎖定 15 分鐘。商家設定未啟用時回 503。
//	@Tags			merchant-auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	merchant_interface.LoginRequest	true	"登入資訊"
//	@Success		200	{object}	response.Body{data=merchant_interface.TokenResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"Email、密碼或驗證碼錯誤、帳號已停權，或須輸入驗證碼（code 40111）"
//	@Failure		429	{object}	response.ErrorBody	"失敗次數過多"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/auth/login [post]
func (h *MerchantHandler) Login(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	if !h.authSvc.Enabled() {
		middleware.WriteMerchantUnavailable(w, r)
		return
	}
	var req merchant_interface.LoginRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "請求格式錯誤"))
		return
	}
	out, err := h.authSvc.Login(r.Context(), merchant_auth_service.LoginInput{
		Email:    req.Email,
		Password: req.Password,
		Code:     req.Code,
	})
	if errors.Is(err, merchant_auth_service.ErrTOTPRequired) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(CodeMerchantTOTPRequired, err.Error()))
		return
	}
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	writeResult(w, r, toTokenResponse(out), nil)
}

// MerchantMe 目前登入的商家。
//
//	@Summary		目前登入的商家
//	@Description	待啟用的商家也可呼叫，用來判斷首次設定進度。
//	@Tags			merchant-me
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=merchant_interface.MeResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/me [get]
func (h *MerchantHandler) Me(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	m := current.Merchant
	writeResult(w, r, merchant_interface.MeResponse{
		ID:                 m.ID,
		Name:               m.Name,
		LoginEmail:         m.LoginEmail,
		Status:             m.Status,
		MustChangePassword: m.MustChangePassword,
		TOTPBound:          m.TOTPConfirmed,
	}, nil)
}

// ChangePassword 商家修改密碼。
//
//	@Summary		商家修改密碼
//	@Description	驗證目前密碼；新密碼 8 字元以上、不超過 72 bytes，不得與目前密碼相同。
//	@Description	已綁定二次驗證的待啟用帳號改完即轉為正常。成功後舊 token 立即失效，請改用回應中的新 token。
//	@Tags			merchant-me
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	merchant_interface.ChangePasswordRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=merchant_interface.TokenResponse}
//	@Failure		400	{object}	response.ErrorBody	"目前密碼錯誤或新密碼不符合規則"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/me/password [put]
func (h *MerchantHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ChangePasswordRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "請求格式錯誤"))
		return
	}
	out, err := h.authSvc.ChangePassword(r.Context(), merchant_auth_service.ChangePasswordInput{
		Session:         current.Session,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	})
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	writeResult(w, r, toTokenResponse(out), nil)
}

// SetupTOTP 產生二次驗證金鑰。
//
//	@Summary		產生二次驗證金鑰
//	@Description	須先修改密碼。產生新的二次驗證秘密與 otpauth URI，只在此回應出現一次；尚未確認前再次呼叫會換成新的秘密。
//	@Tags			merchant-me
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=merchant_interface.TOTPSetupResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		409	{object}	response.ErrorBody	"須先修改密碼，或已完成綁定"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/me/totp [post]
func (h *MerchantHandler) SetupTOTP(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	setup, err := h.authSvc.SetupTOTP(r.Context(), current.Session)
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	writeResult(w, r, merchant_interface.TOTPSetupResponse{Secret: setup.Secret, OtpauthURI: setup.OtpauthURI}, nil)
}

// ConfirmTOTP 確認二次驗證綁定。
//
//	@Summary		確認二次驗證綁定
//	@Description	以驗證器 App 顯示的 6 位數驗證碼確認；成功後帳號轉為正常，舊 token 立即失效，請改用回應中的新 token。
//	@Description	連續失敗 5 次鎖定 15 分鐘。
//	@Tags			merchant-me
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	merchant_interface.ConfirmTOTPRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=merchant_interface.TokenResponse}
//	@Failure		400	{object}	response.ErrorBody	"驗證碼錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		409	{object}	response.ErrorBody	"須先修改密碼、尚未產生金鑰，或已完成綁定"
//	@Failure		429	{object}	response.ErrorBody	"失敗次數過多"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/me/totp/confirm [post]
func (h *MerchantHandler) ConfirmTOTP(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ConfirmTOTPRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "請求格式錯誤"))
		return
	}
	out, err := h.authSvc.ConfirmTOTP(r.Context(), current.Session, req.Code)
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	writeResult(w, r, toTokenResponse(out), nil)
}

// requireMerchant 取出商家授權中介層放入的目前商家；缺少時回 401（路由未掛授權中介層時不會誤放行）。
func requireMerchant(w http.ResponseWriter, r *http.Request) (middleware.CurrentMerchant, bool) {
	current, ok := middleware.MerchantFromContext(r.Context())
	if !ok {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	}
	return current, ok
}

func toTokenResponse(out *merchant_auth_service.TokenOutput) merchant_interface.TokenResponse {
	return merchant_interface.TokenResponse{
		Token:              out.Token,
		ExpiresIn:          out.ExpiresIn,
		Status:             out.Status,
		MustChangePassword: out.MustChangePassword,
		TOTPBound:          out.TOTPBound,
	}
}
