package app_interface

// ListWalletLedgersRequest 錢包帳本流水查詢條件。
// currency 取自路徑參數，limit/offset 取自 query string。
type ListWalletLedgersRequest struct {
	Currency string `path:"currency" swaggerignore:"true"`
	Limit    int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset   int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// WalletItem 單一幣別錢包餘額。
// 餘額欄位為字串（NUMERIC 以 ::text 承接），避免 float 精度誤差。
type WalletItem struct {
	Currency         string `json:"currency" example:"USDT"`
	AvailableBalance string `json:"availableBalance" example:"1000.000000000000000000"` // 字串（NUMERIC(38,18)），避免浮點誤差
	FrozenBalance    string `json:"frozenBalance" example:"0.000000000000000000"`       // 字串（NUMERIC(38,18)），避免浮點誤差
}

type ListWalletsResponse struct {
	List []WalletItem `json:"list"`
}

// AppWalletItem App 錢包餘額：共用的 WalletItem 加上鎖定明細（商戶錢包回應不含這些欄位）。
// 只有 USDT 錢包有鎖定明細，其他幣別三欄皆為 "0"；USDT 的三欄合計等於 frozenBalance。
type AppWalletItem struct {
	WalletItem
	WithdrawLocked string `json:"withdrawLocked" example:"0"`    // 提幣鎖定：尚未完成、駁回或失敗的鏈上提幣申請總額
	OrderLocked    string `json:"orderLocked" example:"10"`      // 出售鎖定：本人為賣方的進行中訂單數量，加上本人上架中與暫停中 sell 掛單的剩餘量
	DepositLocked  string `json:"depositLocked" example:"31.25"` // 充值鎖定：待付款信用卡充值的鎖定 USDT
}

type AppListWalletsResponse struct {
	List []AppWalletItem `json:"list"`
}

// WalletLedgerItem 單筆錢包帳本流水。
// Amount 正數為增加、負數為減少；CreatedAt 為 UTC RFC3339。
type WalletLedgerItem struct {
	Type         string  `json:"type" example:"deposit" enums:"deposit,withdraw,freeze,unfreeze,transfer_in,transfer_out,fee_deduct,crypto_deposit,crypto_withdraw,fiat_deposit,fiat_withdraw,fiat_dep_lock,fiat_dep_credit,fiat_dep_release,network_fee_deduct"` // deposit / withdraw / freeze / unfreeze / transfer_in / transfer_out / fee_deduct / crypto_deposit / crypto_withdraw / fiat_deposit / fiat_withdraw / fiat_dep_lock（信用卡充值建立：鎖定增加）/ fiat_dep_credit（充值入帳：可用增加）/ fiat_dep_release（充值鎖定移除）/ network_fee_deduct（提幣完成：自鎖定扣除網路費）
	Amount       string  `json:"amount" example:"1000.000000000000000000"`                                                                                                                                                                                        // 字串；正數為增加、負數為減少
	BalanceAfter string  `json:"balanceAfter" example:"1000.000000000000000000"`
	RefOrderNo   *string `json:"refOrderNo" example:"P2P20261121123456"`   // 關聯訂單編號，無關聯時為 null
	CreatedAt    string  `json:"createdAt" example:"2026-11-21T04:30:00Z"` // UTC RFC3339
}

type ListWalletLedgersResponse struct {
	List  []WalletLedgerItem `json:"list"`
	Total int64              `json:"total" example:"1"`
}

// AppWalletLedgerItem App 錢包流水：共用的 WalletLedgerItem 加上交易對象商家名稱（商戶流水回應不含此欄位）。
type AppWalletLedgerItem struct {
	WalletLedgerItem
	MerchantName string `json:"merchantName" example:"範例商行"` // 訂單流水（freeze、unfreeze、transfer_in、transfer_out 且關聯單號為訂單）的掛單擁有者商家名稱；其他流水或擁有者非商家為空字串
}

type AppListWalletLedgersResponse struct {
	List  []AppWalletLedgerItem `json:"list"`
	Total int64                 `json:"total" example:"1"`
}
