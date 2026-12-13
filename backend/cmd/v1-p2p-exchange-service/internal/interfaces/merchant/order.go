package merchant_interface

import app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"

// OrderListItem 商家訂單列表的一筆：共用訂單欄位加上最近一次營運催辦時間。
type OrderListItem struct {
	app_interface.OrderItem
	// RemindedAt 最近一次營運催辦放行的時間（UTC RFC3339）；未催辦為 null。
	RemindedAt *string `json:"remindedAt" swaggertype:"string" extensions:"x-nullable" example:"2026-12-09T02:30:00Z"`
}

// ListOrdersResponse 商家訂單列表。
type ListOrdersResponse struct {
	List []OrderListItem `json:"list"`
}

// OrderStatusCounts 本商家各狀態的訂單筆數；沒有訂單的狀態為 0。
type OrderStatusCounts struct {
	Matched   int64 `json:"matched" example:"1"`
	Paid      int64 `json:"paid" example:"2"` // 含放行逾時
	Releasing int64 `json:"releasing" example:"0"`
	Completed int64 `json:"completed" example:"12"`
	Cancelled int64 `json:"cancelled" example:"1"`
	Timeout   int64 `json:"timeout" example:"0"`
}

// ListingOrderAmounts 一張掛單由訂單加總的數量（USDT，十進位字串）。
type ListingOrderAmounts struct {
	ListingID int64 `json:"listingId" example:"7"`
	// SoldAmount 已完成訂單的放行數量加總。
	SoldAmount string `json:"soldAmount" example:"120.5"`
	// ReservedAmount 進行中（matched、paid、releasing）訂單的數量加總。
	ReservedAmount string `json:"reservedAmount" example:"10"`
}

// OrderSummaryResponse 本商家全部訂單的彙總；listings 只列出有訂單的掛單。
type OrderSummaryResponse struct {
	StatusCounts OrderStatusCounts     `json:"statusCounts"`
	Listings     []ListingOrderAmounts `json:"listings"`
}

// ReceivingAccount 訂單成立時使用的收款帳戶（可能已被更換而停用）。
type ReceivingAccount struct {
	BankName      string `json:"bankName" example:"台灣銀行"`
	AccountName   string `json:"accountName" example:"王小明"`
	AccountNumber string `json:"accountNumber" example:"123456789012"`
}

// OrderDetailResponse 商家訂單詳情：訂單欄位、最近一次營運催辦時間、綠界付款方式、綠界交易編號與收款帳戶。
// 不含 ATM 虛擬帳號、銀行代碼與付款連結。
type OrderDetailResponse struct {
	OrderListItem
	// ReceivingAccount 買方轉帳的收款帳戶（訂單成立時的帳戶，更換後仍顯示原帳戶）；只有 manual 訂單有值，其餘為 null。
	ReceivingAccount *ReceivingAccount `json:"receivingAccount" extensions:"x-nullable"`
	// PaymentMethod 綠界付款方式：已確認付款的付款嘗試，沒有時為最新的付款嘗試；manual 訂單或尚未選擇付款方式為 null。
	PaymentMethod *string `json:"paymentMethod" enums:"atm,credit" swaggertype:"string" extensions:"x-nullable" example:"atm"`
	// GatewayTradeNo 綠界交易編號，只有已確認付款的訂單有值，其餘為 null。
	GatewayTradeNo *string `json:"gatewayTradeNo" swaggertype:"string" extensions:"x-nullable" example:"2612091000000001"`
}

// OrderLogItem 訂單處理紀錄（狀態轉換）。
type OrderLogItem struct {
	FromStatus   *string `json:"fromStatus" swaggertype:"string" extensions:"x-nullable" example:"paid"` // 建立訂單的第一筆為 null
	ToStatus     string  `json:"toStatus" example:"completed"`
	OperatorType string  `json:"operatorType" enums:"buyer,seller,admin,system" example:"seller"`
	Remark       *string `json:"remark" swaggertype:"string" extensions:"x-nullable" example:"ecpay"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T02:00:00Z"` // UTC RFC3339
}

// OrderLogsResponse 訂單處理紀錄，依時間舊到新。
type OrderLogsResponse struct {
	List []OrderLogItem `json:"list"`
}
