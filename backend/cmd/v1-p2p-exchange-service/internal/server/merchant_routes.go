package server

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
)

// merchantRoute 商家端路由。Public 為不需商家 token 的路由；AllowPending 為待啟用商家也可呼叫的路由。
type merchantRoute struct {
	Method       string
	Path         string
	Public       bool
	AllowPending bool
	Handler      http.HandlerFunc
}

// merchantRoutes 列出全部 /merchant/* 路由。登入與首次設定允許待啟用商家呼叫；業務路由與即時通知票券只開放正常（active）商家。
// 刻意不開放：訂單詳情、付款、吃單、取消訂單、公開掛單、法幣出入金。
// WebSocket 連線（GET /ws/merchant）以票券驗證，不在此表，見 server.go。
func merchantRoutes(h *handlers.MerchantHandler, b *handlers.MerchantBusinessHandler, ws *handlers.MerchantWSHandler) []merchantRoute {
	return []merchantRoute{
		{Method: http.MethodPost, Path: "/merchant/auth/login", Public: true, Handler: h.Login},
		{Method: http.MethodGet, Path: "/merchant/me", AllowPending: true, Handler: h.Me},
		{Method: http.MethodPut, Path: "/merchant/me/password", AllowPending: true, Handler: h.ChangePassword},
		{Method: http.MethodPost, Path: "/merchant/me/totp", AllowPending: true, Handler: h.SetupTOTP},
		{Method: http.MethodPost, Path: "/merchant/me/totp/confirm", AllowPending: true, Handler: h.ConfirmTOTP},

		{Method: http.MethodGet, Path: "/merchant/wallets", Handler: b.ListWallets},
		{Method: http.MethodGet, Path: "/merchant/wallets/USDT/ledgers", Handler: b.ListLedgers},
		{Method: http.MethodGet, Path: "/merchant/wallets/crypto/deposit-info", Handler: b.GetDepositInfo},
		{Method: http.MethodGet, Path: "/merchant/wallets/crypto/deposits", Handler: b.ListDeposits},
		{Method: http.MethodGet, Path: "/merchant/wallets/crypto/withdrawals", Handler: b.ListWithdrawals},
		{Method: http.MethodGet, Path: "/merchant/wallets/crypto/withdraw-info", Handler: b.GetWithdrawInfo},
		{Method: http.MethodPost, Path: "/merchant/wallets/crypto/withdraw", Handler: b.Withdraw},
		{Method: http.MethodGet, Path: "/merchant/payment-methods", Handler: b.ListPaymentMethods},
		{Method: http.MethodPost, Path: "/merchant/payment-methods", Handler: b.CreatePaymentMethod},
		{Method: http.MethodPut, Path: "/merchant/payment-methods/:id", Handler: b.ChangePaymentMethod},
		{Method: http.MethodGet, Path: "/merchant/listings", Handler: b.ListListings},
		{Method: http.MethodPost, Path: "/merchant/listings", Handler: b.CreateListing},
		{Method: http.MethodPut, Path: "/merchant/listings/:id", Handler: b.UpdateListing},
		{Method: http.MethodPut, Path: "/merchant/listings/:id/pause", Handler: b.PauseListing},
		{Method: http.MethodPut, Path: "/merchant/listings/:id/resume", Handler: b.ResumeListing},
		{Method: http.MethodPut, Path: "/merchant/listings/:id/cancel", Handler: b.CancelListing},
		{Method: http.MethodGet, Path: "/merchant/orders", Handler: b.ListOrders},
		{Method: http.MethodGet, Path: "/merchant/orders/summary", Handler: b.GetOrderSummary},
		{Method: http.MethodGet, Path: "/merchant/orders/:id", Handler: b.GetOrder},
		{Method: http.MethodGet, Path: "/merchant/orders/:id/logs", Handler: b.ListOrderLogs},
		{Method: http.MethodPut, Path: "/merchant/orders/:id/confirm", Handler: b.ConfirmOrder},
		{Method: http.MethodPost, Path: "/merchant/ws-ticket", Handler: ws.Ticket},
	}
}

// wrapMerchantRoutes 轉成 go-zero 路由。商家設定停用時每條路由（含登入）都只回 503，不建立任何 JWT 驗證；
// 啟用時非公開路由由 MerchantAuthz 自行驗證商家 token（不使用 rest.WithJwt）。
func wrapMerchantRoutes(routes []merchantRoute, settings config.MerchantSettings, authz *middleware.MerchantAuthz) []rest.Route {
	out := make([]rest.Route, 0, len(routes))
	for _, r := range routes {
		var h http.HandlerFunc
		switch {
		case !settings.Enabled:
			h = middleware.WriteMerchantUnavailable
		case r.Public:
			h = r.Handler
		default:
			h = authz.Require(r.AllowPending, r.Handler)
		}
		out = append(out, rest.Route{Method: r.Method, Path: r.Path, Handler: h})
	}
	return out
}
