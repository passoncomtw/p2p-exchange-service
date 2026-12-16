package server

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// appRoutes 列出需要 App JWT（App.AccessSecret）的 App 路由，由 NewServer 以 rest.WithJwt 註冊。
// 公開路由（登入、註冊）與送審實名資料（POST /app/kyc，見 newRestServer）不在此列。
// v1.0.0 只有 USDT 錢包，不開放新台幣提領申請（POST /app/wallets/fiat/withdraw）。
func appRoutes(p Params) []rest.Route {
	return []rest.Route{
		{Method: http.MethodPut, Path: "/app/profile/push-token", Handler: p.ProfileHandler.UpdatePushToken},
		{Method: http.MethodPost, Path: "/app/payment-methods", Handler: p.PaymentMethodHandler.Create},
		{Method: http.MethodGet, Path: "/app/payment-methods", Handler: p.PaymentMethodHandler.List},
		{Method: http.MethodDelete, Path: "/app/payment-methods/:id", Handler: p.PaymentMethodHandler.Delete},
		{Method: http.MethodGet, Path: "/app/wallets", Handler: p.WalletHandler.List},
		{Method: http.MethodGet, Path: "/app/wallets/:currency/ledgers", Handler: p.WalletHandler.ListLedgers},
		{Method: http.MethodGet, Path: "/app/exchange-rate", Handler: p.ExchangeRateHandler.Get},
		{Method: http.MethodGet, Path: "/app/system-settings", Handler: p.SystemSettingHandler.Get},
		{Method: http.MethodGet, Path: "/app/kyc", Handler: p.KYCHandler.Get},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/deposit", Handler: p.FiatDepositHandler.Create},
		{Method: http.MethodGet, Path: "/app/wallets/fiat/deposits", Handler: p.FiatDepositHandler.List},
		{Method: http.MethodGet, Path: "/app/wallets/fiat/deposits/:id", Handler: p.FiatDepositHandler.Get},
		{Method: http.MethodPost, Path: "/app/wallets/fiat/deposits/:id/payment-url", Handler: p.FiatDepositHandler.RefreshPaymentURL},
		{Method: http.MethodDelete, Path: "/app/wallets/fiat/deposits/:id", Handler: p.FiatDepositHandler.CancelDeposit},
		{Method: http.MethodGet, Path: "/app/wallets/crypto/deposit-info", Handler: p.CryptoDepositHandler.GetInfo},
		{Method: http.MethodGet, Path: "/app/wallets/crypto/deposits", Handler: p.CryptoDepositHandler.List},
		{Method: http.MethodGet, Path: "/app/wallets/crypto/withdraw-info", Handler: p.CryptoWithdrawHandler.Info},
		{Method: http.MethodPost, Path: "/app/wallets/crypto/withdraw", Handler: p.CryptoWithdrawHandler.Create},
		{Method: http.MethodGet, Path: "/app/wallets/crypto/withdrawals", Handler: p.CryptoWithdrawHandler.List},
		{Method: http.MethodPost, Path: "/app/listings", Handler: p.ListingHandler.Create},
		{Method: http.MethodGet, Path: "/app/listings", Handler: p.ListingHandler.List},
		{Method: http.MethodGet, Path: "/app/listings/mine", Handler: p.ListingHandler.ListMine},
		{Method: http.MethodGet, Path: "/app/listings/:id", Handler: p.ListingHandler.Get},
		{Method: http.MethodPut, Path: "/app/listings/:id/cancel", Handler: p.ListingHandler.Cancel},
		{Method: http.MethodPost, Path: "/app/orders", Handler: p.OrderHandler.Create},
		{Method: http.MethodGet, Path: "/app/orders", Handler: p.OrderHandler.List},
		{Method: http.MethodGet, Path: "/app/orders/:id", Handler: p.OrderHandler.Get},
		{Method: http.MethodPut, Path: "/app/orders/:id/confirm", Handler: p.OrderHandler.Confirm},
		{Method: http.MethodPut, Path: "/app/orders/:id/cancel", Handler: p.OrderHandler.Cancel},
		{Method: http.MethodPost, Path: "/app/orders/:id/payment", Handler: p.OrderPaymentHandler.Create},
		{Method: http.MethodGet, Path: "/app/orders/:id/payment", Handler: p.OrderPaymentHandler.Get},
	}
}
