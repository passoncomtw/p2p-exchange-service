package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	"p2p-exchange/internal/response"
)

// BackendCryptoWithdrawHandler 營運後台的下發列表與 USDT 提幣審核（超級管理員與財務；客服無權限）。
// 審核人一律取自授權中介層放入的目前管理員，不接受 request body 指定。
type BackendCryptoWithdrawHandler struct {
	svc cryptowithdraw_service.CryptoWithdrawReviewService
}

func NewBackendCryptoWithdrawHandler(svc cryptowithdraw_service.CryptoWithdrawReviewService) *BackendCryptoWithdrawHandler {
	return &BackendCryptoWithdrawHandler{svc: svc}
}

// List 下發列表。
//
//	@Summary		下發（USDT 提幣）列表
//	@Description	依分頁籤查詢：pending_review 待審核、auto 自動通過紀錄、processed 已人工通過或駁回、all 全部（預設）。
//	@Description	依建立時間倒序分頁（limit 預設 20、上限 100），回傳 total。
//	@Tags			backend-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListCryptoWithdrawalsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListCryptoWithdrawalsResponse}
//	@Failure		400	{object}	response.ErrorBody	"分頁籤不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/crypto-withdrawals [get]
func (h *BackendCryptoWithdrawHandler) List(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListCryptoWithdrawalsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}

// Approve 通過提幣。
//
//	@Summary		通過提幣
//	@Description	只有待審核（pending_review）可通過；通過後由出金程序送出鏈上交易，額度於鏈上確認成功時扣除。
//	@Description	審核人與時間取自目前登入的管理員。並發或重複審核只有一筆生效，其餘回 409。
//	@Tags			backend-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"提幣 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"提幣不存在"
//	@Failure		409	{object}	response.ErrorBody	"不是待審核狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/crypto-withdrawals/{id}/approve [post]
func (h *BackendCryptoWithdrawHandler) Approve(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.CryptoWithdrawalIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	writeResult(w, r, nil, h.svc.Approve(r.Context(), admin.User.ID, req.ID))
}

// Reject 駁回提幣。
//
//	@Summary		駁回提幣
//	@Description	只有待審核（pending_review）可駁回；鎖定的全額退回可用額度，不收手續費。原因去除前後空白後須為 1-100 字，會顯示給使用者。
//	@Description	審核人與時間取自目前登入的管理員。並發或重複審核只有一筆生效，其餘回 409。
//	@Tags			backend-crypto-withdraw
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int												true	"提幣 ID"	Example(1)
//	@Param			request	body	backend_interface.RejectCryptoWithdrawalRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"原因不合規定"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"提幣不存在"
//	@Failure		409	{object}	response.ErrorBody	"不是待審核狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/crypto-withdrawals/{id}/reject [post]
func (h *BackendCryptoWithdrawHandler) Reject(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.RejectCryptoWithdrawalRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	writeResult(w, r, nil, h.svc.Reject(r.Context(), admin.User.ID, req.ID, req.Reason))
}
