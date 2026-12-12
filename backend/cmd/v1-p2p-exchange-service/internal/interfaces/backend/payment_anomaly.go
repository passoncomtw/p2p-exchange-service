package backend_interface

// BackendListPaymentAnomaliesRequest 後台付款異常列表查詢條件。Status、Type 為空時不篩選，其他值回 400。
type BackendListPaymentAnomaliesRequest struct {
	Status string `form:"status,optional" example:"pending" enums:"pending,resolved"`                                                    // pending 待處理、resolved 已處理；空白為全部
	Type   string `form:"type,optional" example:"late_payment" enums:"late_payment,amount_mismatch,wrong_payment_type,callback_missing"` // 空白為全部類型
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// PaymentAnomalyItem 一筆需人工處理的付款紀錄。
type PaymentAnomalyItem struct {
	ID              int64  `json:"id" example:"1"`
	OrderID         *int64 `json:"orderId,omitempty" example:"12"` // 充值訂單時不回傳
	MerchantTradeNo string `json:"merchantTradeNo" example:"O3K9ZQ2M7X1B8C4D6E0F"`
	GatewayTradeNo  string `json:"gatewayTradeNo" example:"2612091000000001"`
	Type            string `json:"type" enums:"late_payment,amount_mismatch,wrong_payment_type,callback_missing" example:"late_payment"` // late_payment：逾期或非有效付款；amount_mismatch：金額不符；wrong_payment_type：充值付款方式與訂單選擇的付款方式不符；callback_missing：充值逾期後綠界為已付款但未收到通知
	Amount          int64  `json:"amount" example:"3000"`                                                                                // 綠界確認的付款金額（新台幣整數元）
	// Status pending 待處理 / resolved 已處理（只記錄處理結果，不會改回待處理）。
	Status         string  `json:"status" example:"pending" enums:"pending,resolved"`
	ResolvedByName *string `json:"resolvedByName" example:"客服王小明"`            // 處理人；待處理時為 null
	ResolvedAt     *string `json:"resolvedAt" example:"2026-12-09T04:00:00Z"` // 處理時間；待處理時為 null
	ResolveNote    *string `json:"resolveNote" example:"已與買方確認，另行處理退款"`       // 處理說明；待處理時為 null
	CreatedAt      string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// BackendListPaymentAnomaliesResponse 後台付款異常列表。Total 為符合篩選條件的總筆數。
type BackendListPaymentAnomaliesResponse struct {
	List  []PaymentAnomalyItem `json:"list"`
	Total int64                `json:"total" example:"1"`
}

// ResolvePaymentAnomalyRequest 將付款異常標記為已處理。Note 去除前後空白後須為 1-200 字，超過不截斷而是回 400；
// 處理人一律取自授權中介層。
type ResolvePaymentAnomalyRequest struct {
	ID   int64  `path:"id" swaggerignore:"true"`
	Note string `json:"note" example:"已與買方確認，另行處理退款"`
}
