package backend_interface

// BackendListPaymentAnomaliesRequest 後台付款異常列表查詢條件。
type BackendListPaymentAnomaliesRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// PaymentAnomalyItem 一筆需人工處理的付款紀錄。
type PaymentAnomalyItem struct {
	ID              int64  `json:"id" example:"1"`
	OrderID         *int64 `json:"orderId,omitempty" example:"12"` // 充值訂單時不回傳
	MerchantTradeNo string `json:"merchantTradeNo" example:"O3K9ZQ2M7X1B8C4D6E0F"`
	GatewayTradeNo  string `json:"gatewayTradeNo" example:"2612091000000001"`
	Type            string `json:"type" enums:"late_payment,amount_mismatch,wrong_payment_type,callback_missing" example:"late_payment"` // late_payment：逾期或非有效付款；amount_mismatch：金額不符；wrong_payment_type：充值付款方式不是信用卡；callback_missing：充值逾期後綠界為已付款但未收到通知
	Amount          int64  `json:"amount" example:"3000"`                                                                                // 綠界確認的付款金額（新台幣整數元）
	CreatedAt       string `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// BackendListPaymentAnomaliesResponse 後台付款異常列表。
type BackendListPaymentAnomaliesResponse struct {
	List  []PaymentAnomalyItem `json:"list"`
	Total int64                `json:"total" example:"1"`
}
