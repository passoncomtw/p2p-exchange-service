package handlers

import (
	"net"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	backend_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_admin"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddashboard_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_dashboard"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
	"p2p-exchange/internal/response"
)

type BackendHandler struct {
	authSvc    backend_auth_service.BackendAuthService
	adminSvc   backend_admin_service.BackendAdminService
	settingSvc systemsetting_service.SystemSettingService
	kycSvc     kyc_service.KYCService
	orderSvc   backend_order_service.BackendOrderService
	dashSvc    backenddashboard_service.DashboardService
}

func NewBackendHandler(authSvc backend_auth_service.BackendAuthService, adminSvc backend_admin_service.BackendAdminService, settingSvc systemsetting_service.SystemSettingService, kycSvc kyc_service.KYCService, orderSvc backend_order_service.BackendOrderService, dashSvc backenddashboard_service.DashboardService) *BackendHandler {
	return &BackendHandler{authSvc: authSvc, adminSvc: adminSvc, settingSvc: settingSvc, kycSvc: kycSvc, orderSvc: orderSvc, dashSvc: dashSvc}
}

// Login 後台管理員登入。
//
//	@Summary		後台管理員登入
//	@Description	預設帳號 admin001。停用帳號無法登入；同一帳號與來源 IP 連續失敗 5 次鎖定 15 分鐘。
//	@Description	mustChangePassword 為 true 時須先呼叫 PUT /backend/me/password，其餘後台 API 回 403（code 40301）。
//	@Tags			backend-auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	backend_interface.LoginRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.LoginResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"帳號或密碼錯誤、帳號已停用"
//	@Failure		429	{object}	response.ErrorBody	"登入失敗次數過多"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/auth/login [post]
func (h *BackendHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.LoginRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	out, err := h.authSvc.Login(r.Context(), backend_auth_service.LoginInput{
		Username:     req.Username,
		Password:     req.Password,
		IP:           remoteIP(r),
		ForwardedFor: r.Header.Get("X-Forwarded-For"),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(backend_interface.LoginResponse{
		Token:              out.Token,
		ExpiresIn:          out.ExpiresIn,
		MustChangePassword: out.MustChangePassword,
	}))
}

// Dashboard 後台 Dashboard。
//
//	@Summary		後台 Dashboard
//	@Description	回傳目前登入的管理員帳號與角色（取自 DB）、審核中的實名申請數 pendingKycCount（不含商家專屬帳號），
//	@Description	放行逾時（待放行且超過放行期限）的訂單數 overdueReleaseCount，以及營運指標：
//	@Description	todayTradeAmount／todayTradeCount（台北時間今日完成的訂單，以 completed_at 判斷，金額為 fiat_amount 加總，新台幣）、
//	@Description	activeOrderCount（matched、paid、releasing）、pendingAnomalyCount（待處理的付款異常，status = pending）、
//	@Description	pendingWithdrawalCount（待審核下發 pending_review）。所有角色皆為 view 權限，指標只有筆數與金額彙總。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.DashboardResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/dashboard [get]
func (h *BackendHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	admin, ok := middleware.AdminFromContext(r.Context())
	if !ok {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
		return
	}
	pendingKYC, err := h.kycSvc.CountPending(r.Context())
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	overdueRelease, err := h.orderSvc.CountReleaseOverdue(r.Context())
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	metrics, err := h.dashSvc.Metrics(r.Context())
	if err != nil {
		writeResult(w, r, nil, err)
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(backend_interface.DashboardResponse{
		Username:                   admin.User.Username,
		Role:                       admin.User.Role,
		PendingKYCCount:            pendingKYC,
		OverdueReleaseCount:        overdueRelease,
		TodayTradeAmount:           metrics.TodayTradeAmount,
		TodayTradeCount:            metrics.TodayTradeCount,
		ActiveOrderCount:           metrics.ActiveOrderCount,
		PendingAnomalyCount:        metrics.PendingAnomalyCount,
		PendingWithdrawalCount:     metrics.PendingWithdrawalCount,
		PendingFiatWithdrawalCount: metrics.PendingFiatWithdrawalCount,
	}))
}

// ListListings 後台查詢掛單列表。
//
//	@Summary		後台查詢掛單列表
//	@Description	依 type、status 篩選並分頁（total 為總筆數）；每筆附擁有者名稱（商家為商戶名稱）、
//	@Description	擁有者的商家 ID（非商家為 0）與進行中訂單（matched、paid）保留的數量。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListListingsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListListingsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/listings [get]
func (h *BackendHandler) ListListings(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendListListingsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.adminSvc.ListListings(r.Context(), req)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// ForceCancelListing 後台強制下架掛單。
//
//	@Summary		後台強制下架掛單
//	@Description	僅超級管理員（獨立權限）。active / paused 掛單轉為 cancelled，剩餘可購數量的鎖定轉回擁有者可用，
//	@Description	進行中訂單保留的數量待訂單結束；同一交易寫入操作紀錄（操作人取自 Backend JWT）。
//	@Tags			backend-admin
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或掛單已結束"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/listings/{id}/force-cancel [post]
func (h *BackendHandler) ForceCancelListing(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.ForceCancelListingRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.adminSvc.ForceCancelListing(r.Context(), admin.User.ID, req.ID)
	writeResult(w, r, nil, err)
}

// ListMembers 後台查詢會員列表。
//
//	@Summary		後台查詢會員列表
//	@Description	每筆附手機號碼 phone（中間四碼遮蔽，例如 091****678；沒有手機號碼為 null）、完成訂單數 completedOrderCount、
//	@Description	台北時間今日取消次數 cancelledTodayCount（與下單每日取消上限同一口徑）。帳號名即手機號碼時 username 同樣遮蔽；關鍵字搜尋仍可輸入完整號碼。
//	@Tags			backend-members
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListMembersRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListMembersResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/members [get]
func (h *BackendHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendListMembersRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.adminSvc.ListMembers(r.Context(), req.Keyword, req.Limit, req.Offset)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Deposit 後台手動為會員入金。
//
//	@Summary		後台手動為會員入金
//	@Description	操作人一律取自 Backend JWT，不接受 body 指定。
//	@Tags			backend-members
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"會員 ID"	Example(1)
//	@Param			request	body	backend_interface.BackendDepositRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendDepositResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"會員不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/members/{id}/deposit [post]
func (h *BackendHandler) Deposit(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendDepositRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	// 操作人一律取自 Backend JWT context，不從 request body 讀取，
	// 否則稽核記錄可被呼叫端偽造成任意管理員。
	adminUID := ctxUID(r)
	resp, err := h.adminSvc.DepositToMember(r.Context(), adminUID, req.ID, req.Currency, req.Amount)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// SuspendMemberOrdering 後台暫停會員下單。
//
//	@Summary		後台暫停會員下單
//	@Description	暫停後該會員不可吃單或建立掛單（付款、放行、取消、出入金不受影響），下單時回 403 並顯示 reason；
//	@Description	他人吃該會員的掛單時回 400，不透露原因。reason 去除前後空白後須為 1-100 字。操作人一律取自 Backend JWT。
//	@Tags			backend-members
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"會員 ID"	Example(1)
//	@Param			request	body	backend_interface.SuspendMemberOrderingRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或原因不合規定"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"會員不存在"
//	@Failure		409	{object}	response.ErrorBody	"會員已是暫停下單狀態"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/members/{id}/suspend [post]
func (h *BackendHandler) SuspendMemberOrdering(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.SuspendMemberOrderingRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.adminSvc.SuspendMemberOrdering(r.Context(), admin.User.ID, req.ID, req.Reason)
	writeResult(w, r, nil, err)
}

// ResumeMemberOrdering 後台恢復會員下單。
//
//	@Summary		後台恢復會員下單
//	@Description	操作人一律取自 Backend JWT。
//	@Tags			backend-members
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"會員 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"會員不存在"
//	@Failure		409	{object}	response.ErrorBody	"會員未暫停下單"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/members/{id}/resume [post]
func (h *BackendHandler) ResumeMemberOrdering(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.MemberIDRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	err := h.adminSvc.ResumeMemberOrdering(r.Context(), admin.User.ID, req.ID)
	writeResult(w, r, nil, err)
}

// PlatformWalletInfo 查詢平台熱錢包鏈上餘額與虛擬餘額。
//
//	@Summary		查詢平台熱錢包鏈上餘額與虛擬餘額
//	@Tags			backend-platform-wallet
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.PlatformWalletInfoResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/platform/wallet-info [get]
func (h *BackendHandler) PlatformWalletInfo(w http.ResponseWriter, r *http.Request) {
	resp, err := h.adminSvc.GetPlatformWalletInfo(r.Context())
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// ListFiatWithdrawals 後台查詢法幣提領申請列表。
//
//	@Summary		後台查詢法幣提領申請列表
//	@Description	status 預設 pending；傳 all 回全部狀態。
//	@Tags			backend-fiat-withdrawals
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	backend_interface.BackendListFiatWithdrawalsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=backend_interface.BackendListFiatWithdrawalsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fiat-withdrawals [get]
func (h *BackendHandler) ListFiatWithdrawals(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendListFiatWithdrawalsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.adminSvc.ListFiatWithdrawals(r.Context(), req.Status, req.Limit, req.Offset)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// ReviewFiatWithdrawal 後台審核法幣提領申請（核可/駁回）。
//
//	@Summary		後台審核法幣提領申請（核可/駁回）
//	@Description	reject 時必須填寫 reason；審核人一律取自 Backend JWT。
//	@Tags			backend-fiat-withdrawals
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"提領申請 ID"	Example(1)
//	@Param			request	body	backend_interface.BackendReviewFiatWithdrawalRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		404	{object}	response.ErrorBody	"申請不存在"
//	@Failure		409	{object}	response.ErrorBody	"此申請已審核完畢"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/fiat-withdrawals/{id}/review [put]
func (h *BackendHandler) ReviewFiatWithdrawal(w http.ResponseWriter, r *http.Request) {
	var req backend_interface.BackendReviewFiatWithdrawalRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	// 審核人一律取自 Backend JWT context，不從 request body 讀取，
	// 否則稽核記錄（fiat_withdrawals.reviewed_by）可被呼叫端偽造成任意管理員。
	reviewerID := ctxUID(r)
	if err := h.adminSvc.ReviewFiatWithdrawal(r.Context(), reviewerID, req.ID, req.Action, req.Reason); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(nil))
}

// GetSystemSettings 後台查詢系統設定。
//
//	@Summary		後台查詢系統設定
//	@Description	僅超級管理員可查詢。法幣金額為 TWD，提幣手續費與自動通過門檻為 USDT。
//	@Tags			backend-settings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=backend_interface.SystemSettingsResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/settings [get]
func (h *BackendHandler) GetSystemSettings(w http.ResponseWriter, r *http.Request) {
	resp, err := h.settingSvc.Get(r.Context())
	writeResult(w, r, resp, err)
}

// UpdateSystemSettings 後台修改系統設定。
//
//	@Summary		後台修改系統設定
//	@Description	僅超級管理員可修改。整份取代，所有欄位皆必填；任一欄位超出範圍回 400 且不寫入。
//	@Description	新設定只套用於之後建立的訂單，既有訂單的付款期限不變。操作人一律取自 Backend JWT，並與修改前後的值一起寫入變更紀錄。
//	@Tags			backend-settings
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	backend_interface.UpdateSystemSettingsRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=backend_interface.SystemSettingsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、缺少欄位或超出範圍"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		403	{object}	response.ErrorBody	"無權限或須先修改密碼（code 40301）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/backend/settings [put]
func (h *BackendHandler) UpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	admin, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var req backend_interface.UpdateSystemSettingsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.settingSvc.Update(r.Context(), admin.User.ID, req)
	writeResult(w, r, resp, err)
}

// remoteIP 取連線來源位址（不採信 X-Forwarded-For，該標頭可由用戶端任意填寫）。
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
