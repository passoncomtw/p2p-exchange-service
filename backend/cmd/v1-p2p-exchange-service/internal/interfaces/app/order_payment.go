package app_interface

// CreateOrderPaymentRequest 建立訂單綠界付款請求。
type CreateOrderPaymentRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Method string `json:"method" enums:"atm,credit" example:"atm"` // atm：ATM 虛擬帳號；credit：信用卡
}

// OrderPaymentFormResponse 綠界付款表單：前端以 POST form 將 formParams 送往 paymentUrl，
// 或以瀏覽器開啟 pageUrl（付款頁會自動以相同表單導向綠界）。
type OrderPaymentFormResponse struct {
	MerchantTradeNo string            `json:"merchantTradeNo" example:"O3K9ZQ2M7X1B8C4D6E0F"`
	Method          string            `json:"method" enums:"atm,credit" example:"atm"`
	Status          string            `json:"status" enums:"pending" example:"pending"`
	Amount          int64             `json:"amount" example:"3000"` // 新台幣整數元
	PaymentURL      string            `json:"paymentUrl" example:"https://payment-stage.ecpay.com.tw/Cashier/AioCheckOut/V5"`
	FormParams      map[string]string `json:"formParams" example:"MerchantID:2000132,TotalAmount:3000"` // 已含 CheckMacValue
	// PageURL 付款頁一次性連結：5 分鐘內有效，開啟一次即失效；每次建立付款都會產生新連結。
	PageURL string `json:"pageUrl" example:"https://api.example.com/pay/ecpay/3q2-7wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`
}

// OrderPaymentResponse 訂單目前（最新一筆）綠界付款嘗試。ATM 取號完成後才有 bankCode、virtualAccount、expireAt。
type OrderPaymentResponse struct {
	MerchantTradeNo string  `json:"merchantTradeNo" example:"O3K9ZQ2M7X1B8C4D6E0F"`
	Method          string  `json:"method" enums:"atm,credit" example:"atm"`
	Status          string  `json:"status" enums:"pending,paid,void" example:"pending"`
	Amount          int64   `json:"amount" example:"3000"`
	BankCode        *string `json:"bankCode,omitempty" example:"812"`
	VirtualAccount  *string `json:"virtualAccount,omitempty" example:"9103522175887271"`
	ExpireAt        *string `json:"expireAt,omitempty" example:"2026-12-10T15:59:59Z"` // UTC RFC3339
	PaidAt          *string `json:"paidAt,omitempty" example:"2026-12-09T03:00:00Z"`
	CreatedAt       string  `json:"createdAt" example:"2026-12-09T02:55:00Z"`
}
