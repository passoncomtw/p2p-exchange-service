package server

import (
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	pkgws "p2p-exchange/pkg/ws"

	"github.com/zeromicro/go-zero/rest"
	"go.uber.org/fx"
)

var Module = fx.Module("server",
	fx.Provide(pkgws.NewHub),
	fx.Provide(handlers.NewLoginHandler),
	fx.Provide(handlers.NewRegisterHandler),
	fx.Provide(handlers.NewProfileHandler),
	fx.Provide(handlers.NewPaymentMethodHandler),
	fx.Provide(handlers.NewWalletHandler),
	fx.Provide(handlers.NewExchangeRateHandler),
	fx.Provide(handlers.NewSystemSettingHandler),
	fx.Provide(handlers.NewFiatDepositHandler),
	fx.Provide(handlers.NewCryptoDepositHandler),
	fx.Provide(handlers.NewCryptoWithdrawHandler),
	fx.Provide(handlers.NewECPayWebhookHandler),
	fx.Provide(handlers.NewHealthzHandler),
	fx.Provide(handlers.NewListingHandler),
	fx.Provide(handlers.NewOrderHandler),
	fx.Provide(handlers.NewOrderPaymentHandler),
	fx.Provide(handlers.NewPaymentPageHandler),
	fx.Provide(handlers.NewBackendPaymentAnomalyHandler),
	fx.Provide(handlers.NewBackendOrderHandler),
	fx.Provide(handlers.NewBackendHandler),
	fx.Provide(handlers.NewBackendAccountHandler),
	fx.Provide(middleware.NewBackendAuthz),
	fx.Provide(handlers.NewBackendMerchantHandler),
	fx.Provide(handlers.NewBackendKYCHandler),
	fx.Provide(handlers.NewBackendCryptoWithdrawHandler),
	fx.Provide(handlers.NewBackendDepositHandler),
	fx.Provide(handlers.NewBackendLedgerHandler),
	fx.Provide(handlers.NewBackendAuditLogHandler),
	fx.Provide(handlers.NewBackendFundCollectionHandler),
	fx.Provide(handlers.NewKYCHandler),
	fx.Provide(handlers.NewMerchantHandler),
	fx.Provide(handlers.NewMerchantBusinessHandler),
	fx.Provide(middleware.NewMerchantAuthz),
	fx.Provide(handlers.NewWSHandler),
	fx.Provide(handlers.NewMerchantWSHandler),
	fx.Provide(NewServer),
	fx.Invoke(func(*rest.Server) {}),
)
