package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	auditlog_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/audit_log"
	"p2p-exchange/internal/response"
)

// BackendAuditLogHandler 後台稽核紀錄唯讀查詢（只給超級管理員）。
type BackendAuditLogHandler struct {
	svc auditlog_service.AuditLogService
}

func NewBackendAuditLogHandler(svc auditlog_service.AuditLogService) *BackendAuditLogHandler {
	return &BackendAuditLogHandler{svc: svc}
}

// List 後台分頁查詢稽核紀錄。
//
//	@Summary		後台查詢稽核紀錄
//	@Description	唯讀，只給超級管理員。依 source 查詢一張稽核紀錄表，建立時間新到舊（同時間再依 ID 新到舊）；total 為該來源的總筆數。
//	@Description	source 不在列舉內、limit 不在 1-100、offset 不在 0-10000 時回 400。list 的項目依 source 而定：
//	@Description	order_status_logs：id、orderId、fromStatus、toStatus、operatorType、operatorId、operatorName、remark、createdAt；
//	@Description	operatorId 在買方、賣方時為 App 使用者 ID，operatorName 只有 operatorType 為 admin 時才有值。
//	@Description	backend_login_logs：id、adminId、username、success、reason、ip、forwardedFor、userAgent、createdAt；
//	@Description	對應不到帳號（adminId 為 null）時 username 只回傳輸入的前 2 個字元加上 ***；forwardedFor 由用戶端送出，未經驗證。
//	@Description	listing_operation_logs：id、listingId、action、statusBefore、statusAfter、operatorId、operatorName、createdAt；
//	@Description	merchant_operation_logs：id、merchantId、action、statusBefore、statusAfter、operatorId、operatorName、createdAt；
//	@Description	user_kyc_access_logs：id、userId、resource、operatorId、operatorName、createdAt；
//	@Description	user_kyc_review_logs 與 user_order_suspension_logs：id、userId、action、reason、operatorId、operatorName、createdAt。
//	@Description	userId 為 App 使用者 ID，不回傳使用者名稱或手機號碼。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListAuditLogsRequest	true	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListAuditLogsResponse}
//	@Failure		400	{object}	response.ErrorBody	"來源或分頁參數不正確"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/audit-logs [get]
func (h *BackendAuditLogHandler) List(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.BackendListAuditLogsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.List(r.Context(), admin.User.ID, req)
	writeResult(w, r, resp, err)
}
