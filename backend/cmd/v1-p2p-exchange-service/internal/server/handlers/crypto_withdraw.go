package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

type CryptoWithdrawHandler struct {
	svc cryptowithdraw_service.CryptoWithdrawService
	kyc kyc_service.KYCService
}

func NewCryptoWithdrawHandler(svc cryptowithdraw_service.CryptoWithdrawService, kyc kyc_service.KYCService) *CryptoWithdrawHandler {
	return &CryptoWithdrawHandler{svc: svc, kyc: kyc}
}

// Info 建立提幣前顯示的費用資訊。
//
//	@Summary		USDT 提幣費用資訊
//	@Description	回傳目前的平台手續費、鏈上網路費與單筆最低數量；預估到帳 = 輸入數量 - 手續費 - 網路費。
//	@Description	送出時以 expectedFee、expectedNetworkFee 帶入此處的費用，已變更時回 409。
//	@Tags			app-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.CryptoWithdrawInfoResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/crypto/withdraw-info [get]
func (h *CryptoWithdrawHandler) Info(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetWithdrawInfo(r.Context())
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Create 建立 USDT 提幣。
//
//	@Summary		建立 USDT 提幣
//	@Description	amount 為自可用額度鎖定的總額（含平台手續費與網路費），最多 6 位小數、最低 10 USDT，且須大於手續費加網路費；
//	@Description	鏈上送出 amount - 手續費 - 網路費；駁回、出金失敗或逾時全額退回。
//	@Description	建立時在同一交易內鎖定 amount 並建立提幣；可用額度不足時兩者皆不成立。
//	@Description	amount 不超過自動通過門檻時直接進入出金（processing），否則待後台審核（reviewing）；同一使用者待審核上限 3 筆。
//	@Description	expectedFee 有帶且與目前手續費不同時回 409；expectedNetworkFee 必填，未帶、空白或無效回 400，與目前網路費不同時回 409。
//	@Tags			app-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.CryptoWithdrawRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.CryptoWithdrawalItem}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、驗證失敗、可用額度不足或待審核已達上限"
//	@Failure		403	{object}	response.ErrorBody	"未通過實名認證（body code 40303）"
//	@Failure		409	{object}	response.ErrorBody	"手續費或網路費已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/crypto/withdraw [post]
func (h *CryptoWithdrawHandler) Create(w http.ResponseWriter, r *http.Request) {
	// 未通過實名不可提幣（403，body code 40303）；商家下發走商家路由，不經此 handler。
	if !requireKYC(w, r, h.kyc) {
		return
	}
	var req app_interface.CryptoWithdrawRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	// 提幣歸屬人一律取自 JWT context，不接受 request body 指定。
	uid := ctxUID(r)
	resp, err := h.svc.RequestWithdraw(r.Context(), uid, req.ToAddress, req.Amount, req.ExpectedFee, req.ExpectedNetworkFee)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// List 查詢 USDT 提幣紀錄。
//
//	@Summary		查詢 USDT 提幣紀錄
//	@Description	依建立時間新到舊分頁；狀態為 reviewing（審核中）、processing（出金處理中）、completed（已完成）、rejected（已駁回，含原因）、failed（出金失敗）。
//	@Tags			app-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	app_interface.AppListCryptoWithdrawalsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.AppListCryptoWithdrawalsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/crypto/withdrawals [get]
func (h *CryptoWithdrawHandler) List(w http.ResponseWriter, r *http.Request) {
	var req app_interface.AppListCryptoWithdrawalsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	resp, err := h.svc.ListWithdrawals(r.Context(), uid, req.Limit, req.Offset)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}
