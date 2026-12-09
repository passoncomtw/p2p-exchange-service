package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	backendledger_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_ledger"
	"p2p-exchange/internal/response"
)

// BackendLedgerHandler 營運後台的帳務流水（唯讀；超級管理員與財務，客服無權限）。
type BackendLedgerHandler struct {
	svc backendledger_service.LedgerAdminService
}

func NewBackendLedgerHandler(svc backendledger_service.LedgerAdminService) *BackendLedgerHandler {
	return &BackendLedgerHandler{svc: svc}
}

// List 營運帳務流水。
//
//	@Summary		營運帳務流水
//	@Description	全部使用者與商家錢包的可用與鎖定餘額變動，依時間新到舊分頁（limit 預設 20、上限 100），回傳 total。
//	@Description	type 為流水類型精確篩選（含信用卡充值的 fiat_dep_lock 建立鎖定、fiat_dep_credit 入帳、fiat_dep_release 移除鎖定）；
//	@Description	ref 為關聯單號前綴搜尋（輸入完整單號即精確），至多 30 字元。
//	@Description	counts 為各流水類型的筆數（含沒有資料的類型為 0），只受 ref 搜尋影響、不受 type 篩選影響，供畫面顯示各類筆數。
//	@Description	每筆含 ref 與 refKind（fiat_deposit、crypto_deposit、withdrawal、order、listing、none、unknown），
//	@Description	信用卡充值的三種流水 ref 皆為該充值訂單的 merchantTradeNo，與 GET /backend/fiat-deposits 的 merchantTradeNo 相同。
//	@Description	amount 與 balanceAfter 針對 balanceKind 指定的餘額（available 可用、locked 鎖定）。權限同後台錢包模組 view（超級管理員、財務）。
//	@Tags			backend-ledger
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.ListLedgersRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.ListLedgersResponse}
//	@Failure		400	{object}	response.ErrorBody	"類型或單號搜尋條件不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/ledgers [get]
func (h *BackendLedgerHandler) List(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req backend_interface.ListLedgersRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), req)
	writeResult(w, r, resp, err)
}
