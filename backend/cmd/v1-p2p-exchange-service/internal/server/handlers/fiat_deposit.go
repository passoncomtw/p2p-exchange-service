package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

type FiatDepositHandler struct {
	svc fiatdeposit_service.FiatDepositService
	kyc kyc_service.KYCService
}

func NewFiatDepositHandler(svc fiatdeposit_service.FiatDepositService, kyc kyc_service.KYCService) *FiatDepositHandler {
	return &FiatDepositHandler{svc: svc, kyc: kyc}
}

// Create 建立信用卡充值訂單。
//
//	@Summary		建立信用卡充值訂單（新台幣換 USDT）
//	@Description	以使用中匯率（GET /app/exchange-rate 的來源）固定匯率，鎖定預計取得的 USDT（金額 ÷ 匯率，18 位小數無條件捨去）；
//	@Description	鎖定數量不可用於掛單、訂單或提幣。金額為新台幣整數元字串，範圍取自系統設定（預設 100 ~ 50000）。
//	@Description	回應的 paymentUrl 為一次性付款頁（5 分鐘內有效、只能開啟一次），以瀏覽器開啟後導向綠界信用卡付款。
//	@Description	訂單 30 分鐘內未付款即逾期並移除鎖定；付款成功後依綠界確認的實付金額換算入帳（不超過鎖定數量）。每人同時只能有一筆待付款訂單。
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.FiatDepositRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.FiatDepositResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、金額非整數或超出範圍"
//	@Failure		403	{object}	response.ErrorBody	"未通過實名認證（body code 40303）"
//	@Failure		409	{object}	response.ErrorBody	"已有待付款的充值訂單"
//	@Failure		503	{object}	response.ErrorBody	"ECPay 未啟用、匯率不可用或付款頁暫時無法使用"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/fiat/deposit [post]
func (h *FiatDepositHandler) Create(w http.ResponseWriter, r *http.Request) {
	// 未通過實名不可建立充值單（403，body code 40303）。
	if !requireKYC(w, r, h.kyc) {
		return
	}
	var req app_interface.FiatDepositRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	// 入金歸屬人一律取自 JWT context，不接受 request body 指定。
	uid := ctxUID(r)
	resp, err := h.svc.CreateDeposit(r.Context(), uid, req.Amount)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// List 查詢信用卡充值訂單。
//
//	@Summary		查詢信用卡充值訂單
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	app_interface.AppListFiatDepositsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.AppListFiatDepositsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/fiat/deposits [get]
func (h *FiatDepositHandler) List(w http.ResponseWriter, r *http.Request) {
	var req app_interface.AppListFiatDepositsRequest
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
