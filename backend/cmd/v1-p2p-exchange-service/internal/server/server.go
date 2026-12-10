package server

import (
	"context"
	"fmt"
	"net/http"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/swagger"
	"p2p-exchange/internal/response"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"
	"go.uber.org/fx"
)

type Params struct {
	fx.In

	Config                *config.Config
	LoginHandler          *handlers.LoginHandler
	RegisterHandler       *handlers.RegisterHandler
	ProfileHandler        *handlers.ProfileHandler
	PaymentMethodHandler  *handlers.PaymentMethodHandler
	WalletHandler         *handlers.WalletHandler
	ExchangeRateHandler   *handlers.ExchangeRateHandler
	FiatDepositHandler    *handlers.FiatDepositHandler
	FiatWithdrawHandler   *handlers.FiatWithdrawHandler
	CryptoDepositHandler  *handlers.CryptoDepositHandler
	CryptoWithdrawHandler *handlers.CryptoWithdrawHandler
	ListingHandler        *handlers.ListingHandler
	OrderHandler          *handlers.OrderHandler
	OrderPaymentHandler   *handlers.OrderPaymentHandler
	PaymentPageHandler    *handlers.PaymentPageHandler
	ECPayWebhookHandler   *handlers.ECPayWebhookHandler
	HealthzHandler        *handlers.HealthzHandler
	BackendHandler        *handlers.BackendHandler
	BackendAccountHandler *handlers.BackendAccountHandler
	BackendAuthz          *middleware.BackendAuthz
	BackendMerchant       *handlers.BackendMerchantHandler
	BackendKYC            *handlers.BackendKYCHandler
	BackendPaymentAnomaly *handlers.BackendPaymentAnomalyHandler
	BackendOrder          *handlers.BackendOrderHandler
	BackendCryptoWithdraw *handlers.BackendCryptoWithdrawHandler
	BackendDeposit        *handlers.BackendDepositHandler
	BackendLedger         *handlers.BackendLedgerHandler
	BackendAuditLog       *handlers.BackendAuditLogHandler
	KYCHandler            *handlers.KYCHandler
	MerchantHandler       *handlers.MerchantHandler
	MerchantBusiness      *handlers.MerchantBusinessHandler
	MerchantAuthz         *middleware.MerchantAuthz
	MerchantWS            *handlers.MerchantWSHandler
	MerchantSettings      config.MerchantSettings
	WSHandler             *handlers.WSHandler
	LC                    fx.Lifecycle
}

// newRestServer 建立 go-zero server。送審實名資料（POST /app/kyc）由 kycSubmit 處理、綠界通知（POST /webhook/ecpay/*）
// 由 ecpayWebhooks 處理、付款頁（/pay/ecpay/*）由 paymentPage 處理，三者都不經 go-zero 的路由中介層
// （見 kyc_submit_route.go、ecpay_webhook_route.go、payment_page_route.go）；其餘路由照常註冊到 go-zero router。
func newRestServer(c rest.RestConf, kycSubmit http.Handler, ecpayWebhooks map[string]http.Handler, paymentPage http.Handler) *rest.Server {
	return rest.MustNewServer(c,
		rest.WithRouter(newPaymentPageRouter(
			newECPayWebhookRouter(newKYCSubmitRouter(router.NewRouter(), kycSubmit), ecpayWebhooks), paymentPage)),
		// 換掉預設 router 後重新套用 go-zero 預設的 404 處理（含請求日誌）。
		rest.WithNotFoundHandler(nil),
		rest.WithCors("*"),
		rest.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
			httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
		}),
	)
}

func NewServer(p Params) *rest.Server {
	server := newRestServer(p.Config.RestConf,
		newKYCSubmitHandler(p.Config.App.AccessSecret, kycSubmitTimeout, p.KYCHandler.Submit),
		newECPayWebhookRoutes(p.ECPayWebhookHandler,
			ecpayWebhookMaxBytes(p.Config.RestConf.Middlewares.MaxBytes, p.Config.RestConf.MaxBytes), ecpayWebhookTimeout),
		newPaymentPageRoute(p.PaymentPageHandler, paymentPageTimeout))

	// public routes
	server.AddRoute(rest.Route{
		Method:  http.MethodGet,
		Path:    "/api/v1/version",
		Handler: handlers.VersionHandler,
	})
	// k8s liveness/readiness probe：檢查 DB（必要）與 Redis/NATS（選用，未設定時不計入）。
	server.AddRoute(rest.Route{
		Method:  http.MethodGet,
		Path:    "/healthz",
		Handler: p.HealthzHandler.Handle,
	})
	server.AddRoute(rest.Route{
		Method:  http.MethodPost,
		Path:    "/app/auth/login",
		Handler: p.LoginHandler.Handle,
	})
	// 註冊為 public route（尚未有帳號，不可能帶 App JWT），與 /app/auth/login 同一類。
	server.AddRoute(rest.Route{
		Method:  http.MethodPost,
		Path:    "/app/auth/register",
		Handler: p.RegisterHandler.Handle,
	})
	// 綠界通知（/webhook/ecpay/notify、/webhook/ecpay/order-notify、/webhook/ecpay/order-payment-info）：
	// 由 ECPay 伺服器直接呼叫，不可能帶我方 JWT，呼叫方身分由 CheckMacValue 簽章驗證；
	// 已在 newRestServer 的 ecpayWebhookRouter 註冊，不再註冊到 go-zero router。
	// 付款頁（GET /pay/ecpay/<token>）：由 App 以瀏覽器開啟，不帶 JWT，以一次性連結代碼識別付款嘗試；
	// 已在 newRestServer 的 paymentPageRouter 註冊。

	// app private routes (JWT: App.AccessSecret)
	server.AddRoutes(
		[]rest.Route{
			{
				Method:  http.MethodPut,
				Path:    "/app/profile/push-token",
				Handler: p.ProfileHandler.UpdatePushToken,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/payment-methods",
				Handler: p.PaymentMethodHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/payment-methods",
				Handler: p.PaymentMethodHandler.List,
			},
			{
				Method:  http.MethodDelete,
				Path:    "/app/payment-methods/:id",
				Handler: p.PaymentMethodHandler.Delete,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets",
				Handler: p.WalletHandler.List,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/:currency/ledgers",
				Handler: p.WalletHandler.ListLedgers,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/exchange-rate",
				Handler: p.ExchangeRateHandler.Get,
			},
			// 送審（POST /app/kyc）不在此群組，見 newRestServer。
			{
				Method:  http.MethodGet,
				Path:    "/app/kyc",
				Handler: p.KYCHandler.Get,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/wallets/fiat/deposit",
				Handler: p.FiatDepositHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/fiat/deposits",
				Handler: p.FiatDepositHandler.List,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/wallets/fiat/withdraw",
				Handler: p.FiatWithdrawHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/crypto/deposit-info",
				Handler: p.CryptoDepositHandler.GetInfo,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/crypto/deposits",
				Handler: p.CryptoDepositHandler.List,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/crypto/withdraw-info",
				Handler: p.CryptoWithdrawHandler.Info,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/wallets/crypto/withdraw",
				Handler: p.CryptoWithdrawHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/wallets/crypto/withdrawals",
				Handler: p.CryptoWithdrawHandler.List,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/listings",
				Handler: p.ListingHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/listings",
				Handler: p.ListingHandler.List,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/listings/mine",
				Handler: p.ListingHandler.ListMine,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/listings/:id",
				Handler: p.ListingHandler.Get,
			},
			{
				Method:  http.MethodPut,
				Path:    "/app/listings/:id/cancel",
				Handler: p.ListingHandler.Cancel,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/orders",
				Handler: p.OrderHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/orders",
				Handler: p.OrderHandler.List,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/orders/:id",
				Handler: p.OrderHandler.Get,
			},
			{
				Method:  http.MethodPut,
				Path:    "/app/orders/:id/pay",
				Handler: p.OrderHandler.Pay,
			},
			{
				Method:  http.MethodPut,
				Path:    "/app/orders/:id/confirm",
				Handler: p.OrderHandler.Confirm,
			},
			{
				Method:  http.MethodPut,
				Path:    "/app/orders/:id/cancel",
				Handler: p.OrderHandler.Cancel,
			},
			{
				Method:  http.MethodPost,
				Path:    "/app/orders/:id/payment",
				Handler: p.OrderPaymentHandler.Create,
			},
			{
				Method:  http.MethodGet,
				Path:    "/app/orders/:id/payment",
				Handler: p.OrderPaymentHandler.Get,
			},
		},
		rest.WithJwt(p.Config.App.AccessSecret),
	)

	// backend public routes
	server.AddRoute(rest.Route{
		Method:  http.MethodPost,
		Path:    "/backend/auth/login",
		Handler: p.BackendHandler.Login,
	})

	// backend admin routes (JWT: Backend.AccessSecret)
	// 每條路由都必須宣告權限，由 BackendAuthz 以 DB 現況授權；未宣告者一律 403。
	server.AddRoutes(
		wrapBackendRoutes(backendRoutes(p.BackendHandler, p.BackendAccountHandler, p.BackendMerchant, p.BackendKYC, p.BackendPaymentAnomaly, p.BackendOrder, p.BackendCryptoWithdraw, p.BackendDeposit, p.BackendLedger, p.BackendAuditLog), p.BackendAuthz),
		rest.WithJwt(p.Config.Backend.AccessSecret),
	)

	// merchant routes (Merchant.AccessSecret，由 MerchantAuthz 自行驗證，不使用 rest.WithJwt)
	// 商家設定停用時全部回 503，不以空或不合法的密鑰建立任何 JWT 驗證。
	server.AddRoutes(wrapMerchantRoutes(merchantRoutes(p.MerchantHandler, p.MerchantBusiness, p.MerchantWS), p.MerchantSettings, p.MerchantAuthz))

	// WebSocket routes
	server.AddRoute(rest.Route{
		Method:  http.MethodGet,
		Path:    "/ws/app",
		Handler: p.WSHandler.AppWS,
	})
	server.AddRoute(rest.Route{
		Method:  http.MethodGet,
		Path:    "/ws/backend",
		Handler: p.WSHandler.BackendWS,
	})
	// 商家後台：以 POST /merchant/ws-ticket 取得的一次性票券連線（不帶商家 token）；商家設定停用時回 503。
	server.AddRoute(rest.Route{
		Method:  http.MethodGet,
		Path:    "/ws/merchant",
		Handler: p.MerchantWS.Connect,
	})

	if p.Config.RestConf.Mode != "prod" {
		swagger.RegisterRoutes(server)
		fmt.Printf("Swagger UI: http://localhost:%d/swagger\n", p.Config.RestConf.Port)
	}

	p.LC.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			go server.StartWithOpts(extendNetworkTimeouts)
			return nil
		},
		OnStop: func(_ context.Context) error {
			server.Stop()
			return nil
		},
	})

	return server
}
