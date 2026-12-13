package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	fiatwithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_withdraw"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
)

type FiatWithdrawHandler struct {
	svc fiatwithdraw_service.FiatWithdrawService
	kyc kyc_service.KYCService
}

func NewFiatWithdrawHandler(svc fiatwithdraw_service.FiatWithdrawService, kyc kyc_service.KYCService) *FiatWithdrawHandler {
	return &FiatWithdrawHandler{svc: svc, kyc: kyc}
}

// Create 建立 TWD 提領申請。
//
// 未掛載：v1.0.0 只有 USDT 錢包，正式路由不註冊 POST /app/wallets/fiat/withdraw（見 server/app_routes.go）。
// 保留此 handler 供既有的實名限制整合測試使用。
func (h *FiatWithdrawHandler) Create(w http.ResponseWriter, r *http.Request) {
	// 未通過實名不可提領（403，body code 40303）。
	if !requireKYC(w, r, h.kyc) {
		return
	}
	var req app_interface.FiatWithdrawRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	// 提領歸屬人一律取自 JWT context，不接受 request body 指定。
	uid := ctxUID(r)
	resp, err := h.svc.RequestWithdraw(r.Context(), uid, req.Amount, req.BankCode, req.BankAccount, req.AccountName)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}
