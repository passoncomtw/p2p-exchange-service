package handlers

import (
	"net/http"
	"strconv"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	backenddeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_deposit"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	"p2p-exchange/internal/response"
)

// BackendDepositHandler 營運後台的充值查詢與管理（超級管理員與財務，客服無權限）。
type BackendDepositHandler struct {
	svc      backenddeposit_service.DepositAdminService
	fiatSvc  fiatdeposit_service.FiatDepositService
}

func NewBackendDepositHandler(svc backenddeposit_service.DepositAdminService, fiatSvc fiatdeposit_service.FiatDepositService) *BackendDepositHandler {
	return &BackendDepositHandler{svc: svc, fiatSvc: fiatSvc}
}

// ListCrypto 鏈上充值列表。
//
//	@Summary		鏈上充值列表
//	@Description	依狀態（pending、confirmed、failed、all，預設 all）篩選，依建立時間倒序分頁（limit 預設 20、上限 100），回傳 total。
//	@Description	含使用者帳號、充值訂單號、專屬充值地址、金額、鏈上交易 hash、狀態與時間。權限同後台錢包模組（超級管理員、財務）。
//	@Tags			backend-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListCryptoDepositsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListCryptoDepositsResponse}
//	@Failure		400	{object}	response.ErrorBody	"狀態篩選不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/crypto-deposits [get]
func (h *BackendDepositHandler) ListCrypto(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListCryptoDepositsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.ListCrypto(r.Context(), req)
	writeResult(w, r, resp, err)
}

// ListFiat 信用卡充值列表。
//
//	@Summary		信用卡充值列表
//	@Description	依對外狀態篩選：waiting_payment 待付款（未逾期且尚未收到付款失敗通知）、awaiting_result 等待結果（已收到失敗通知、有 callback_missing 異常或已逾期未結案）、
//	@Description	credited 已入帳、incomplete 未完成（付款失敗或逾期結案）、all 全部（預設）。依建立時間倒序分頁（limit 預設 20、上限 100），回傳 total。
//	@Description	含使用者帳號、訂單號、新台幣金額、實付金額、訂單匯率、鎖定與取得 USDT、綠界交易編號、狀態與時間。權限同後台錢包模組（超級管理員、財務）。
//	@Tags			backend-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListFiatDepositsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListFiatDepositsResponse}
//	@Failure		400	{object}	response.ErrorBody	"狀態篩選不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fiat-deposits [get]
func (h *BackendDepositHandler) ListFiat(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListFiatDepositsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.ListFiat(r.Context(), req)
	writeResult(w, r, resp, err)
}

// CancelFiat 後台強制取消指定的信用卡充值訂單（僅限 pending 且付款頁尚未開啟過）。
//
//	@Summary		後台強制取消信用卡充值訂單
//	@Tags			backend-deposit
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"充值訂單 ID"
//	@Success		200	{object}	response.Body
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"付款頁已開啟或訂單已非待付款狀態"
//	@Router			/backend/fiat-deposits/{id} [delete]
func (h *BackendDepositHandler) CancelFiat(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, "無效的 id"))
		return
	}
	writeResult(w, r, nil, h.fiatSvc.AdminCancelDeposit(r.Context(), id))
}
