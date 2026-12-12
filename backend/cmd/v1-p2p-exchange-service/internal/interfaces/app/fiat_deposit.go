package app_interface

// FiatDepositRequest 建立充值訂單的請求。只接受新台幣整數元字串；匯率與 USDT 數量由後端決定。
type FiatDepositRequest struct {
	Amount string `json:"amount" example:"1000"`                                             // 新台幣整數元字串，範圍取自系統設定（預設 100 ~ 50000，信用卡與 ATM 共用）
	Method string `json:"method,optional" example:"atm" enums:"credit,atm" default:"credit"` // 付款方式：空值或 credit 為信用卡，atm 為 ATM 虛擬帳號
}

// FiatDepositResponse 建立充值訂單的結果。PaymentURL 為一次性付款頁（5 分鐘內有效、只能開啟一次），
// 以瀏覽器開啟後自動以 POST 表單導向綠界付款頁（信用卡或 ATM 取號）。
type FiatDepositResponse struct {
	ID              int64  `json:"id" example:"1"`
	MerchantTradeNo string `json:"merchantTradeNo" example:"P178495360000000"`
	PaymentMethod   string `json:"paymentMethod" example:"credit" enums:"credit,atm"` // credit：信用卡；atm：ATM 虛擬帳號
	Status          string `json:"status" example:"pending"`
	Amount          string `json:"amount" example:"1000"`                        // 新台幣整數元
	ExchangeRate    string `json:"exchangeRate" example:"32.15"`                 // 建立時固定的匯率（1 USDT 可換多少 TWD）
	RateSource      string `json:"rateSource" example:"binance_fiat_price"`      // 匯率來源
	RateUpdatedAt   string `json:"rateUpdatedAt" example:"2026-12-09T03:00:00Z"` // 匯率同步時間
	ExpectedUSDT    string `json:"expectedUsdt" example:"31.104199066874027993"` // 預計取得（已鎖定）的 USDT，18 位小數無條件捨去
	ExpiresAt       string `json:"expiresAt" example:"2026-12-09T03:30:00Z"`     // 付款期限
	PaymentURL      string `json:"paymentUrl" example:"https://api.example.com/pay/ecpay/deposit/3q2-7wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`
}

// GetFiatDepositRequest 查詢單筆充值訂單（路徑參數 id）。
type GetFiatDepositRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

type AppListFiatDepositsRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// FiatDepositItem 單筆充值訂單（僅 App 使用，只回本人的訂單）。
// Status: pending（待付款）/ paid（已入帳）/ failed（未完成）/ expired（逾期未付款）。
// 改版前的舊訂單沒有匯率與 USDT 欄位（null），付款方式為 credit。
// BankCode、VirtualAccount、PaymentExpireAt 為 ATM 取號結果，信用卡訂單與尚未取號時為 null。
type FiatDepositItem struct {
	ID              int64   `json:"id" example:"1"`
	Currency        string  `json:"currency" example:"TWD"`
	Amount          string  `json:"amount" example:"1000"`
	MerchantTradeNo string  `json:"merchantTradeNo" example:"P178495360000000"`
	Status          string  `json:"status" example:"paid" enums:"pending,paid,failed,expired"`
	ExchangeRate    *string `json:"exchangeRate" example:"32.15"`
	LockedUSDT      *string `json:"lockedUsdt" example:"31.104199066874027993"`   // 建立時鎖定（預計取得）的 USDT
	CreditedUSDT    *string `json:"creditedUsdt" example:"31.104199066874027993"` // 入帳的 USDT；尚未入帳時為 null
	PaidAmount      *string `json:"paidAmount" example:"1000"`                    // 綠界確認的實付新台幣；尚未付款時為 null
	PaymentType     *string `json:"paymentType" example:"Credit_CreditCard"`      // 尚未付款時為 null
	ExpiresAt       *string `json:"expiresAt" example:"2026-12-09T03:30:00Z"`
	PaidAt          *string `json:"paidAt" example:"2026-11-21T04:30:00Z"` // 尚未入帳時為 null
	CreatedAt       string  `json:"createdAt" example:"2026-11-21T04:30:00Z"`
	PaymentMethod   string  `json:"paymentMethod" example:"atm" enums:"credit,atm"` // credit：信用卡；atm：ATM 虛擬帳號
	BankCode        *string `json:"bankCode" example:"812"`                         // ATM 銀行代碼
	VirtualAccount  *string `json:"virtualAccount" example:"9103522175887271"`      // ATM 虛擬帳號
	PaymentExpireAt *string `json:"paymentExpireAt" example:"2026-12-13T15:59:59Z"` // ATM 繳費期限
}

type AppListFiatDepositsResponse struct {
	List  []FiatDepositItem `json:"list"`
	Total int64             `json:"total" example:"1"`
}

// RefreshFiatDepositPaymentURLRequest 重取充值付款頁連結。
type RefreshFiatDepositPaymentURLRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// FiatDepositPaymentURLResponse 新的一次性付款頁連結（5 分鐘內有效、只能開啟一次）。
type FiatDepositPaymentURLResponse struct {
	ID         int64  `json:"id" example:"1"`
	PaymentURL string `json:"paymentUrl" example:"https://api.example.com/pay/ecpay/deposit/0123456789abcdefghijklmnopqrstuvwxyzABCDEFG"`
}
