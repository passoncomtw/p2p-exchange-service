package app_interface

import "github.com/shopspring/decimal"

type CreateOrderResponse struct {
	ID      int64  `json:"id" example:"1"`
	OrderNo string `json:"orderNo" example:"P2P20261121123456"`
}

type OrderItem struct {
	ID                int64           `json:"id" example:"1"`
	OrderNo           string          `json:"orderNo" example:"P2P20261121123456"`
	ListingID         int64           `json:"listingId" example:"1"`
	ListingType       string          `json:"listingType" enums:"buy,sell" example:"sell"` // buy / sell
	SellerID          int64           `json:"sellerId" example:"1"`
	BuyerID           int64           `json:"buyerId" example:"2"`
	CryptoCurrency    string          `json:"cryptoCurrency" example:"USDT"`
	FiatCurrency      string          `json:"fiatCurrency" example:"TWD"`
	CryptoAmount      decimal.Decimal `json:"cryptoAmount" example:"100"`
	Price             decimal.Decimal `json:"price" example:"32.5"`
	FiatAmount        decimal.Decimal `json:"fiatAmount" example:"3250"`
	PlatformFeeBase   decimal.Decimal `json:"platformFeeBase" example:"0"`
	PlatformFeeAmount decimal.Decimal `json:"platformFeeAmount" example:"0"`
	PaymentFeeBase    decimal.Decimal `json:"paymentFeeBase" example:"0"`
	PaymentFeeAmount  decimal.Decimal `json:"paymentFeeAmount" example:"0"`
	TotalFee          decimal.Decimal `json:"totalFee" example:"0"`
	TotalAmount       decimal.Decimal `json:"totalAmount" example:"3250"`
	PaymentMethodID   *int64          `json:"paymentMethodId" extensions:"x-nullable" example:"1"`                                 // 沒有收款帳戶的訂單為 null
	Status            string          `json:"status" enums:"matched,paid,releasing,completed,cancelled,timeout" example:"matched"` // matched / paid / releasing / completed / cancelled / timeout
	PaymentChannel    string          `json:"paymentChannel" enums:"manual,ecpay" example:"ecpay"`                                 // manual：買方標記已付款；ecpay：由綠界付款確認
	PaymentDeadline   string          `json:"paymentDeadline" example:"2026-11-21T04:45:00Z"`                                      // UTC RFC3339
	// PaidAmount 綠界確認的實付金額（新台幣元）；manual 訂單與尚未付款的訂單為 null。
	PaidAmount *decimal.Decimal `json:"paidAmount" swaggertype:"string" extensions:"x-nullable" example:"299"`
	// ReleasedAmount 已放行給買方的數量，只有 completed 訂單有值，其餘為 null。
	ReleasedAmount *decimal.Decimal `json:"releasedAmount" swaggertype:"string" extensions:"x-nullable" example:"9.966666666666666666"`
	// ReleasableAmount 預計放行數量（依實付金額換算、不超過 cryptoAmount；沒有實付金額時為 cryptoAmount），只有待放行訂單有值，其餘為 null。
	ReleasableAmount *decimal.Decimal `json:"releasableAmount" swaggertype:"string" extensions:"x-nullable" example:"9.966666666666666666"`
	PaidAt           *string          `json:"paidAt,omitempty" example:"2026-11-21T04:35:00Z"`
	ConfirmedAt      *string          `json:"confirmedAt,omitempty" example:"2026-11-21T04:40:00Z"`
	CompletedAt      *string          `json:"completedAt,omitempty" example:"2026-11-21T04:41:00Z"`
	CancelledAt      *string          `json:"cancelledAt,omitempty" example:"2026-11-21T04:36:00Z"`
	CancelReason     *string          `json:"cancelReason,omitempty" example:"買方無法付款"`
	// ReleaseDeadline 放行期限（UTC RFC3339）：建立訂單時寫入（下單時間 + 當下系統設定的放行逾時分鐘數）；部署前遺留且尚未付款的訂單為 null。
	ReleaseDeadline *string `json:"releaseDeadline" swaggertype:"string" extensions:"x-nullable" example:"2026-11-21T04:50:00Z"`
	// ReleaseOverdue matched 或 paid 訂單已超過放行期限時為 true（放行逾時不是訂單狀態，仍可放行）；其餘為 false。
	ReleaseOverdue bool   `json:"releaseOverdue" example:"false"`
	CreatedAt      string `json:"createdAt" example:"2026-11-21T04:30:00Z"`
}

// OrderPaymentMethodDetail 訂單成立時快照的收款帳戶資訊；paymentMethodId 為 null 時整個物件為 null。
type OrderPaymentMethodDetail struct {
	BankName      string `json:"bankName" example:"台灣銀行"`
	AccountName   string `json:"accountName" example:"王小明"`
	AccountNumber string `json:"accountNumber" example:"123456789012"`
}

// AppOrderItem App 訂單列表與詳情的單筆：共用的 OrderItem 加上 App 專用欄位（商戶與營運回應不含這些欄位）。
type AppOrderItem struct {
	OrderItem
	// MerchantName 掛單擁有者目前的商戶名稱；擁有者不是商家時為空字串。
	MerchantName string `json:"merchantName" example:"範例商行"`
	// PaymentMethod 收款帳戶資訊；paymentMethodId 為 null 或查不到時為 null。
	PaymentMethod *OrderPaymentMethodDetail `json:"paymentMethod" extensions:"x-nullable"`
}

type ListOrdersResponse struct {
	List []AppOrderItem `json:"list"`
	// CancelledToday 本人今日（台北時間）計入每日取消上限的次數：本人為吃單者且由本人取消或付款逾時的訂單；
	// 對方取消與客服強制取消不計。與下單時的每日取消上限檢查相同條件，不受 role、status 與分頁參數影響。
	CancelledToday int64 `json:"cancelledToday" example:"1"`
}
