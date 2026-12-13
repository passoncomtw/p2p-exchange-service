package repository

import (
	auditlogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/audit_log"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	dashboardrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/dashboard"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	exchangeraterepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	fiatwithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_withdraw"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderpaymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_payment"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	fundcollectionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fund_collection"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"

	"go.uber.org/fx"
)

var Module = fx.Module("repository",
	fx.Provide(userrepo.New),
	fx.Provide(backenduserrepo.New),
	fx.Provide(merchantrepo.New),
	fx.Provide(paymentrepo.New),
	fx.Provide(listingrepo.New),
	fx.Provide(walletrepo.New),
	fx.Provide(orderrepo.New),
	fx.Provide(escrowrepo.New),
	fx.Provide(orderstatuslogrepo.New),
	fx.Provide(ordersuspensionrepo.New),
	fx.Provide(systemsettingrepo.New),
	fx.Provide(exchangeraterepo.New),
	fx.Provide(fiatdepositrepo.New),
	fx.Provide(fiatwithdrawrepo.New),
	fx.Provide(cryptodepositrepo.New),
	fx.Provide(cryptodepositaddressrepo.New),
	fx.Provide(cryptowithdrawrepo.New),
	fx.Provide(kycrepo.New),
	fx.Provide(orderpaymentrepo.New),
	fx.Provide(paymentanomalyrepo.New),
	fx.Provide(dashboardrepo.New),
	fx.Provide(auditlogrepo.New),
	fx.Provide(fundcollectionrepo.New),
)
