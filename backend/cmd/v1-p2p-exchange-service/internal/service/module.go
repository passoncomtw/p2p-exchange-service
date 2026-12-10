package service

import (
	auditlog_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/audit_log"
	authservice "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/auth"
	backend_account_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_account"
	backend_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_admin"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	backenddashboard_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_dashboard"
	backenddeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_deposit"
	backendledger_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_ledger"
	backend_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_order"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	ecpaywebhook_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook"
	exchangerate_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/exchange_rate"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	fiatwithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_withdraw"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_admin_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_admin"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	merchant_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_order"
	merchant_trade_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_trade"
	notification_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/notification"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
	paymentanomaly_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_anomaly"
	payment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_method"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
	wallet_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/wallet"
	"p2p-exchange/pkg/schedule"

	"go.uber.org/fx"
)

var Module = fx.Module("service",
	fx.Provide(authservice.New),
	fx.Provide(backend_auth_service.New),
	fx.Provide(backend_admin_service.New),
	fx.Provide(backend_order_service.New),
	fx.Provide(backenddeposit_service.New),
	fx.Provide(backenddashboard_service.New),
	fx.Provide(backendledger_service.New),
	fx.Provide(auditlog_service.New),
	fx.Provide(backend_account_service.New),
	fx.Provide(merchant_auth_service.New),
	fx.Provide(merchant_auth_service.NewWSTicketService),
	fx.Provide(merchant_admin_service.New),
	fx.Provide(merchant_trade_service.New),
	fx.Provide(merchant_order_service.New),
	fx.Provide(payment_service.New),
	fx.Provide(listing_service.New),
	fx.Provide(order_service.New),
	fx.Provide(orderpayment_service.New),
	fx.Provide(paymentanomaly_service.New),
	fx.Provide(wallet_service.New),
	fx.Provide(systemsetting_service.New),
	fx.Provide(exchangerate_service.New),
	fx.Provide(fiatdeposit_service.New),
	fx.Provide(fiatdeposit_service.NewSettler),
	fx.Provide(fiatwithdraw_service.New),
	fx.Provide(cryptodeposit_service.New),
	fx.Provide(cryptodeposit_service.NewDepositAddressAllocator),
	fx.Provide(cryptowithdraw_service.New),
	fx.Provide(cryptowithdraw_service.NewReviewService),
	fx.Provide(ecpaywebhook_service.New),
	fx.Provide(kyc_service.New),
	// 定時任務：注冊進 schedule_runner group，由 Scheduler 統一啟停
	fx.Provide(fx.Annotate(
		order_service.NewOrderTimeoutRunner,
		fx.As(new(schedule.Runner)),
		fx.ResultTags(`group:"schedule_runner"`),
	)),
	fx.Provide(fx.Annotate(
		cryptodeposit_service.NewTronScannerRunner,
		fx.As(new(schedule.Runner)),
		fx.ResultTags(`group:"schedule_runner"`),
	)),
	fx.Provide(fx.Annotate(
		cryptowithdraw_service.NewTronWithdrawRunner,
		fx.As(new(schedule.Runner)),
		fx.ResultTags(`group:"schedule_runner"`),
	)),
	fx.Provide(fx.Annotate(
		fiatdeposit_service.NewExpiryRunner,
		fx.As(new(schedule.Runner)),
		fx.ResultTags(`group:"schedule_runner"`),
	)),
	fx.Provide(fx.Annotate(
		exchangerate_service.NewSyncRunner,
		fx.As(new(schedule.Runner)),
		fx.ResultTags(`group:"schedule_runner"`),
	)),
	// 充值地址 xpub 啟動檢查：已設定 xpub 但與既有地址不一致或查表失敗時啟動失敗
	fx.Invoke(cryptodeposit_service.RunDepositAddressStartupCheck),
	// NATS Consumer：fx.Invoke 在啟動時訂閱 subject
	fx.Invoke(order_service.RegisterExpiredOrderConsumer),
	fx.Invoke(notification_service.RegisterWsEventConsumer),
	fx.Invoke(notification_service.RegisterPushNotificationConsumer),
)
