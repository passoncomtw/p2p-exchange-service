package server

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	perm "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
)

// backendRoute 需要 Backend JWT 的後台路由與其權限要求。
// 權限對照 frontend/service-console/src/screens/AdminListScreen/roles.js：
// 查詢需 view 以上、寫入需 full；手動入金與強制下架掛單為獨立權限（只給超級管理員）。
type backendRoute struct {
	Method      string
	Path        string
	Requirement perm.Requirement
	Handler     http.HandlerFunc
}

// backendRoutes 列出全部受保護的後台路由（/backend/auth/login 為公開路由，不在此列）。
func backendRoutes(b *handlers.BackendHandler, a *handlers.BackendAccountHandler, m *handlers.BackendMerchantHandler, k *handlers.BackendKYCHandler, pa *handlers.BackendPaymentAnomalyHandler, o *handlers.BackendOrderHandler, cw *handlers.BackendCryptoWithdrawHandler, dp *handlers.BackendDepositHandler, lg *handlers.BackendLedgerHandler, al *handlers.BackendAuditLogHandler, fc *handlers.BackendFundCollectionHandler) []backendRoute {
	return []backendRoute{
		{http.MethodGet, "/backend/dashboard", perm.Require(perm.ModuleDashboard, perm.LevelView), b.Dashboard},
		{http.MethodGet, "/backend/listings", perm.Require(perm.ModuleListings, perm.LevelView), b.ListListings},
		{http.MethodPost, "/backend/listings/:id/force-cancel", perm.Require(perm.ModuleListingForceCancel, perm.LevelFull), b.ForceCancelListing},
		// 訂單查詢與催辦依 orders 權限；強制取消為獨立權限，只給超級管理員。
		{http.MethodGet, "/backend/orders", perm.Require(perm.ModuleOrders, perm.LevelView), o.List},
		{http.MethodGet, "/backend/orders/:id", perm.Require(perm.ModuleOrders, perm.LevelView), o.Get},
		{http.MethodPost, "/backend/orders/:id/remind", perm.Require(perm.ModuleOrders, perm.LevelFull), o.Remind},
		{http.MethodPost, "/backend/orders/:id/force-cancel", perm.Require(perm.ModuleOrderForceCancel, perm.LevelFull), o.ForceCancel},
		// 付款異常：查詢權限同訂單查詢；標記已處理需 orders full，信用卡充值的異常由 service 另要求 wallet full。
		{http.MethodGet, "/backend/payment-anomalies", perm.Require(perm.ModuleOrders, perm.LevelView), pa.List},
		{http.MethodPost, "/backend/payment-anomalies/:id/resolve", perm.Require(perm.ModuleOrders, perm.LevelFull), pa.Resolve},
		{http.MethodGet, "/backend/members", perm.Require(perm.ModuleMembers, perm.LevelView), b.ListMembers},
		{http.MethodPost, "/backend/members/:id/deposit", perm.Require(perm.ModuleManualDeposit, perm.LevelFull), b.Deposit},
		{http.MethodPost, "/backend/members/:id/suspend", perm.Require(perm.ModuleMembers, perm.LevelFull), b.SuspendMemberOrdering},
		{http.MethodPost, "/backend/members/:id/resume", perm.Require(perm.ModuleMembers, perm.LevelFull), b.ResumeMemberOrdering},
		{http.MethodGet, "/backend/platform/wallet-info", perm.Require(perm.ModuleWallet, perm.LevelView), b.PlatformWalletInfo},
		{http.MethodGet, "/backend/fiat-withdrawals", perm.Require(perm.ModuleWallet, perm.LevelView), b.ListFiatWithdrawals},
		{http.MethodPut, "/backend/fiat-withdrawals/:id/review", perm.Require(perm.ModuleWallet, perm.LevelFull), b.ReviewFiatWithdrawal},
		// 下發（USDT 提幣）：查詢需 wallet view，通過與駁回需 wallet full（超級管理員、財務）。
		{http.MethodGet, "/backend/crypto-withdrawals", perm.Require(perm.ModuleWallet, perm.LevelView), cw.List},
		{http.MethodPost, "/backend/crypto-withdrawals/:id/approve", perm.Require(perm.ModuleWallet, perm.LevelFull), cw.Approve},
		{http.MethodPost, "/backend/crypto-withdrawals/:id/reject", perm.Require(perm.ModuleWallet, perm.LevelFull), cw.Reject},
		// 充值列表（唯讀）：需 wallet view（超級管理員、財務），客服無權限。
		{http.MethodGet, "/backend/crypto-deposits", perm.Require(perm.ModuleWallet, perm.LevelView), dp.ListCrypto},
		{http.MethodGet, "/backend/fiat-deposits", perm.Require(perm.ModuleWallet, perm.LevelView), dp.ListFiat},
		{http.MethodDelete, "/backend/fiat-deposits/:id", perm.Require(perm.ModuleWallet, perm.LevelFull), dp.CancelFiat},
		// 營運帳務流水（唯讀）：需 wallet view（超級管理員、財務），客服無權限。
		{http.MethodGet, "/backend/ledgers", perm.Require(perm.ModuleWallet, perm.LevelView), lg.List},
		// 稽核紀錄（唯讀）：只給超級管理員（audit view），客服與財務無權限。
		{http.MethodGet, "/backend/audit-logs", perm.Require(perm.ModuleAudit, perm.LevelView), al.List},
		{http.MethodGet, "/backend/settings", perm.Require(perm.ModuleSettings, perm.LevelView), b.GetSystemSettings},
		{http.MethodPut, "/backend/settings", perm.Require(perm.ModuleSettings, perm.LevelFull), b.UpdateSystemSettings},
		{http.MethodGet, "/backend/me", perm.RequireSelf(), a.Me},
		{http.MethodPut, "/backend/me/password", perm.RequireSelf(), a.ChangePassword},
		{http.MethodGet, "/backend/admins", perm.Require(perm.ModuleAdmins, perm.LevelView), a.ListAdmins},
		{http.MethodPost, "/backend/admins", perm.Require(perm.ModuleAdmins, perm.LevelFull), a.CreateAdmin},
		{http.MethodPut, "/backend/admins/:id", perm.Require(perm.ModuleAdmins, perm.LevelFull), a.UpdateAdmin},
		{http.MethodPost, "/backend/admins/:id/reset-password", perm.Require(perm.ModuleAdmins, perm.LevelFull), a.ResetAdminPassword},
		{http.MethodGet, "/backend/merchants", perm.Require(perm.ModuleMerchants, perm.LevelView), m.ListMerchants},
		{http.MethodPost, "/backend/merchants", perm.Require(perm.ModuleMerchants, perm.LevelFull), m.CreateMerchant},
		{http.MethodGet, "/backend/merchants/:id", perm.Require(perm.ModuleMerchants, perm.LevelView), m.GetMerchant},
		{http.MethodPost, "/backend/merchants/:id/suspend", perm.Require(perm.ModuleMerchants, perm.LevelFull), m.SuspendMerchant},
		{http.MethodPost, "/backend/merchants/:id/resume", perm.Require(perm.ModuleMerchants, perm.LevelFull), m.ResumeMerchant},
		{http.MethodPost, "/backend/merchants/:id/reset-password", perm.Require(perm.ModuleMerchants, perm.LevelFull), m.ResetMerchantPassword},
		{http.MethodPost, "/backend/merchants/:id/reset-totp", perm.Require(perm.ModuleMerchants, perm.LevelFull), m.ResetMerchantTOTP},
		// 實名審核：查看個資（詳情、照片）與審核皆需 full（super、cs），財務無權限。
		{http.MethodGet, "/backend/kyc", perm.Require(perm.ModuleKYC, perm.LevelView), k.ListKYC},
		{http.MethodGet, "/backend/kyc/:id", perm.Require(perm.ModuleKYC, perm.LevelFull), k.GetKYC},
		{http.MethodGet, "/backend/kyc/:id/photos/:side", perm.Require(perm.ModuleKYC, perm.LevelFull), k.GetKYCPhoto},
		{http.MethodPost, "/backend/kyc/:id/approve", perm.Require(perm.ModuleKYC, perm.LevelFull), k.ApproveKYC},
		{http.MethodPost, "/backend/kyc/:id/reject", perm.Require(perm.ModuleKYC, perm.LevelFull), k.RejectKYC},
		// 資金歸集（issue #70）：僅超級管理員。
		{http.MethodPost, "/backend/fund-collection/trigger", perm.Require(perm.ModuleFundCollection, perm.LevelFull), fc.Trigger},
		{http.MethodGet, "/backend/fund-collection", perm.Require(perm.ModuleFundCollection, perm.LevelFull), fc.List},
		{http.MethodGet, "/backend/fund-collection/:id", perm.Require(perm.ModuleFundCollection, perm.LevelFull), fc.Get},
	}
}

// wrapBackendRoutes 為每條路由套上授權中介層，轉成 go-zero 路由。
func wrapBackendRoutes(routes []backendRoute, authz *middleware.BackendAuthz) []rest.Route {
	out := make([]rest.Route, 0, len(routes))
	for _, r := range routes {
		out = append(out, rest.Route{
			Method:  r.Method,
			Path:    r.Path,
			Handler: authz.Require(r.Requirement, r.Handler),
		})
	}
	return out
}
