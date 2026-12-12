package app_interface

import "p2p-exchange/internal/money"

type CreateOrderRequest struct {
	ListingID  int64        `json:"listingId" example:"1"`
	FiatAmount money.Amount `json:"fiatAmount" swaggertype:"string" example:"3000"` // 新台幣元，必須為正整數，須落在掛單與系統的單筆上下限內；可得 USDT 依單價換算並無條件捨去
}

type GetOrderRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

type ListOrdersRequest struct {
	Role   string `form:"role,optional" enums:"buyer,seller" example:"buyer"`
	Status string `form:"status,optional" example:"matched,paid"` // 逗號分隔的多個狀態（matched、paid、releasing、completed、cancelled、timeout），回傳聯集；空值不篩選，含其他值回 400
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

type UpdateOrderPathRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

type CancelOrderRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Reason string `json:"reason" example:"買方無法付款"` // 僅 matched 狀態可取消
}
