package backend_interface

// BackendListAuditLogsRequest 稽核紀錄分頁查詢。Source 不在列舉內、Limit 不在 1-100、Offset 不在 0-10000 時回 400。
type BackendListAuditLogsRequest struct {
	Source string `form:"source" example:"order_status_logs" enums:"order_status_logs,backend_login_logs,listing_operation_logs,merchant_operation_logs,user_kyc_access_logs,user_kyc_review_logs,user_order_suspension_logs"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" minimum:"1" maximum:"100" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" minimum:"0" maximum:"10000" example:"0"`
}

// BackendListAuditLogsResponse 稽核紀錄列表。List 的項目型別依 Source 而定（見 AuditOrderStatusLog 等七種），
// Total 為該來源的總筆數。
type BackendListAuditLogsResponse struct {
	Source string `json:"source" example:"order_status_logs"`
	List   any    `json:"list" swaggertype:"array,object"`
	Total  int64  `json:"total" example:"1"`
}

// AuditOrderStatusLog 訂單狀態紀錄（order_status_logs）。operatorId 在買方、賣方時為 App 使用者 ID；
// operatorName 只有 operatorType 為 admin 時才有值。
type AuditOrderStatusLog struct {
	ID           int64   `json:"id" example:"1"`
	OrderID      int64   `json:"orderId" example:"12"`
	FromStatus   *string `json:"fromStatus" example:"matched"`
	ToStatus     string  `json:"toStatus" example:"cancelled"`
	OperatorType string  `json:"operatorType" enums:"buyer,seller,admin,system" example:"admin"`
	OperatorID   *int64  `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"客服王小明"`
	Remark       *string `json:"remark" example:"營運強制取消"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditBackendLoginLog 後台登入紀錄（backend_login_logs）。對應不到帳號時 username 只回傳輸入的前 2 個字元加上 ***；
// forwardedFor 由用戶端送出，未經驗證。
type AuditBackendLoginLog struct {
	ID           int64  `json:"id" example:"1"`
	AdminID      *int64 `json:"adminId" example:"2"`
	Username     string `json:"username" example:"admin001"`
	Success      bool   `json:"success" example:"false"`
	Reason       string `json:"reason" enums:",unknown_user,bad_password,disabled,throttled" example:"bad_password"`
	IP           string `json:"ip" example:"203.0.113.10"`
	ForwardedFor string `json:"forwardedFor" example:"198.51.100.7"`
	UserAgent    string `json:"userAgent" example:"Mozilla/5.0"`
	CreatedAt    string `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditListingOperationLog 掛單操作紀錄（listing_operation_logs）。
type AuditListingOperationLog struct {
	ID           int64   `json:"id" example:"1"`
	ListingID    int64   `json:"listingId" example:"5"`
	Action       string  `json:"action" example:"force_cancel"`
	StatusBefore string  `json:"statusBefore" example:"active"`
	StatusAfter  string  `json:"statusAfter" example:"cancelled"`
	OperatorID   int64   `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"超級管理員"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditMerchantOperationLog 商家操作紀錄（merchant_operation_logs）。
type AuditMerchantOperationLog struct {
	ID           int64   `json:"id" example:"1"`
	MerchantID   int64   `json:"merchantId" example:"3"`
	Action       string  `json:"action" enums:"create,suspend,resume,reset_password,reset_totp" example:"suspend"`
	StatusBefore string  `json:"statusBefore" example:"active"`
	StatusAfter  string  `json:"statusAfter" example:"suspended"`
	OperatorID   int64   `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"超級管理員"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditKYCAccessLog 實名資料查看紀錄（user_kyc_access_logs）；userId 為 App 使用者 ID。
type AuditKYCAccessLog struct {
	ID           int64   `json:"id" example:"1"`
	UserID       int64   `json:"userId" example:"12"`
	Resource     string  `json:"resource" enums:"detail,photo_front,photo_back" example:"detail"`
	OperatorID   int64   `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"客服王小明"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditKYCReviewLog 實名審核紀錄（user_kyc_review_logs）；userId 為 App 使用者 ID。
type AuditKYCReviewLog struct {
	ID           int64   `json:"id" example:"1"`
	UserID       int64   `json:"userId" example:"12"`
	Action       string  `json:"action" enums:"approve,reject" example:"reject"`
	Reason       string  `json:"reason" example:"照片模糊"`
	OperatorID   int64   `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"客服王小明"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}

// AuditOrderSuspensionLog 使用者下單暫停與恢復紀錄（user_order_suspension_logs）；userId 為 App 使用者 ID。
type AuditOrderSuspensionLog struct {
	ID           int64   `json:"id" example:"1"`
	UserID       int64   `json:"userId" example:"12"`
	Action       string  `json:"action" enums:"suspend,resume" example:"suspend"`
	Reason       string  `json:"reason" example:"疑似異常交易"`
	OperatorID   int64   `json:"operatorId" example:"2"`
	OperatorName *string `json:"operatorName" example:"客服王小明"`
	CreatedAt    string  `json:"createdAt" example:"2026-12-09T03:00:00Z"`
}
