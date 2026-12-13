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

// Create 建立充值訂單（信用卡或 ATM 虛擬帳號）。
//
//	@Summary		建立充值訂單（新台幣換 USDT，信用卡或 ATM）
//	@Description	以使用中匯率（GET /app/exchange-rate 的來源）固定匯率，鎖定預計取得的 USDT（金額 ÷ 匯率，18 位小數無條件捨去）；
//	@Description	鎖定數量不可用於掛單、訂單或提幣。金額為新台幣整數元字串，範圍取自系統設定（預設 100 ~ 50000，信用卡與 ATM 共用）。
//	@Description	method 空值或 credit 為信用卡，atm 為 ATM 虛擬帳號（繳費期限 1 天），其他值回 400。
//	@Description	回應的 paymentUrl 為一次性付款頁（5 分鐘內有效、只能開啟一次），以瀏覽器開啟後導向綠界付款（信用卡付款或 ATM 取號）。
//	@Description	訂單 30 分鐘內未付款（ATM 為未取號）即逾期並移除鎖定；ATM 取號後付款期限延長至繳費期限之後，取號結果見 GET /app/wallets/fiat/deposits/{id}。
//	@Description	付款成功後依綠界確認的實付金額換算入帳（不超過鎖定數量）。每人同時只能有一筆待付款訂單。
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.FiatDepositRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.FiatDepositResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、付款方式不正確、金額非整數或超出範圍"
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
	resp, err := h.svc.CreateDeposit(r.Context(), uid, req.Amount, req.Method)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// List 查詢充值訂單。
//
//	@Summary		查詢充值訂單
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

// Get 查詢單筆充值訂單。
//
//	@Summary		查詢單筆充值訂單
//	@Description	只回呼叫者本人的充值訂單；不存在與不屬於本人一律回相同的 404。
//	@Description	ATM 訂單取號後回傳銀行代碼、虛擬帳號與繳費期限（bankCode、virtualAccount、paymentExpireAt），未取號與信用卡訂單為 null。
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"充值訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=app_interface.FiatDepositItem}
//	@Failure		400	{object}	response.ErrorBody	"id 格式錯誤"
//	@Failure		404	{object}	response.ErrorBody	"充值訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/fiat/deposits/{id} [get]
func (h *FiatDepositHandler) Get(w http.ResponseWriter, r *http.Request) {
	var req app_interface.GetFiatDepositRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "充值訂單 ID 格式錯誤"))
		return
	}
	// 查詢對象一律限定為 JWT 中的使用者本人。
	resp, err := h.svc.GetDeposit(r.Context(), ctxUID(r), req.ID)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// RefreshPaymentURL 重取充值付款頁連結。
//
//	@Summary		重取充值付款頁連結
//	@Description	只限本人、待付款、未逾付款期限且付款頁從未開啟過的充值訂單：產生新的一次性付款頁連結（5 分鐘內有效、只能開啟一次）。
//	@Description	綠界對同一交易號只接受一次付款表單，付款頁開啟過後一律回 409，需等訂單逾期後重新建立。實名檢查同建立充值。
//	@Description	每位使用者 10 分鐘內最多 5 次（自第一次起算），超過回 429。不改變訂單與錢包；同一訂單可能同時有多個有效連結，但只有第一個被開啟者會送出表單。
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"充值訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=app_interface.FiatDepositPaymentURLResponse}
//	@Failure		400	{object}	response.ErrorBody	"id 格式錯誤"
//	@Failure		403	{object}	response.ErrorBody	"未通過實名認證（body code 40303）"
//	@Failure		404	{object}	response.ErrorBody	"充值訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"付款頁已開啟過、訂單已逾期或已結案"
//	@Failure		429	{object}	response.ErrorBody	"重取次數過多"
//	@Failure		503	{object}	response.ErrorBody	"ECPay 未啟用或付款頁暫時無法使用"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/fiat/deposits/{id}/payment-url [post]
func (h *FiatDepositHandler) RefreshPaymentURL(w http.ResponseWriter, r *http.Request) {
	// 實名檢查與建立充值相同（403，body code 40303）。
	if !requireKYC(w, r, h.kyc) {
		return
	}
	var req app_interface.RefreshFiatDepositPaymentURLRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "充值訂單 ID 格式錯誤"))
		return
	}
	// 對象一律限定為 JWT 中的使用者本人。
	resp, err := h.svc.RefreshPaymentURL(r.Context(), ctxUID(r), req.ID)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// CancelDeposit 取消待付款的充值訂單。
//
//	@Summary		取消充值訂單
//	@Description	只限本人、待付款且付款頁從未開啟過的充值訂單：取消並釋放鎖定的 USDT。
//	@Tags			app-fiat-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"充值訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"id 格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入"
//	@Failure		404	{object}	response.ErrorBody	"充值訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"付款頁已開啟或訂單已非待付款狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/wallets/fiat/deposits/{id} [delete]
func (h *FiatDepositHandler) CancelDeposit(w http.ResponseWriter, r *http.Request) {
	var req app_interface.GetFiatDepositRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "充值訂單 ID 格式錯誤"))
		return
	}
	if err := h.svc.CancelDeposit(r.Context(), ctxUID(r), req.ID); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(nil))
}
