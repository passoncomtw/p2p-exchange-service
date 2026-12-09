package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

type CryptoDepositHandler struct {
	svc cryptodeposit_service.CryptoDepositService
	kyc kyc_service.KYCService
}

func NewCryptoDepositHandler(svc cryptodeposit_service.CryptoDepositService, kyc kyc_service.KYCService) *CryptoDepositHandler {
	return &CryptoDepositHandler{svc: svc, kyc: kyc}
}

// GetInfo 取得 USDT 充值地址。
//
//	@Summary		取得 USDT 充值地址
//	@Description	專屬地址功能啟用時回傳該使用者的專屬充值地址（memo 為空字串、memoRequired 為 false，重複查詢回相同地址）；
//	@Description	未啟用時回傳平台收款地址與使用者專屬 memo（memoRequired 為 true，轉帳時必須帶入 memo）。
//	@Tags			app-crypto-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.GetCryptoDepositInfoResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		403	{object}	response.ErrorBody	"未通過實名認證（body code 40303）"
//	@Failure		503	{object}	response.ErrorBody	"USDT 充值功能尚未開放"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/crypto/deposit-info [get]
func (h *CryptoDepositHandler) GetInfo(w http.ResponseWriter, r *http.Request) {
	// 未通過實名不顯示充值地址（403，body code 40303）。
	if !requireKYC(w, r, h.kyc) {
		return
	}
	// 地址與 memo 皆綁定 JWT 中的 uid，不接受呼叫端指定，避免充值被導到他人帳戶。
	resp, err := h.svc.GetDepositInfo(r.Context(), ctxUID(r))
	writeAppResult(w, r, resp, err)
}

// List 查詢 USDT 充值紀錄。
//
//	@Summary		查詢 USDT 充值紀錄
//	@Tags			app-crypto-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	app_interface.AppListCryptoDepositsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.AppListCryptoDepositsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/crypto/deposits [get]
func (h *CryptoDepositHandler) List(w http.ResponseWriter, r *http.Request) {
	var req app_interface.AppListCryptoDepositsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	resp, err := h.svc.ListDeposits(r.Context(), uid, req.Limit, req.Offset)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}
