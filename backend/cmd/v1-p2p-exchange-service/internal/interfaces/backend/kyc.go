package backend_interface

// ListKYCRequest 實名審核列表查詢；status 為空時不過濾。
type ListKYCRequest struct {
	Status string `form:"status,optional" example:"pending" enums:"pending,approved,rejected"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"` // 上限 100
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// KYCIDRequest 只帶路徑參數 id（App 使用者 ID）的請求。
type KYCIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// KYCPhotoRequest 查看單張身分證照片。
type KYCPhotoRequest struct {
	ID   int64  `path:"id" swaggerignore:"true"`
	Side string `path:"side" swaggerignore:"true"` // front | back
}

// RejectKYCRequest 駁回實名申請。Reason 會顯示給使用者，去除前後空白後須為 1-100 字；審核人一律取自授權中介層。
type RejectKYCRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Reason string `json:"reason" example:"照片模糊，請重新拍攝"`
}

// KYCListItem 實名審核列表單筆。不含姓名、身分證字號與照片；排除商家專屬帳號。
type KYCListItem struct {
	UserID           int64   `json:"userId" example:"12"`
	Username         string  `json:"username" example:"0912345678"`
	Phone            string  `json:"phone" example:"0912345678"` // 未設定手機時為空字串
	Status           string  `json:"status" enums:"pending,approved,rejected" example:"pending"`
	SubmittedAt      string  `json:"submittedAt" example:"2026-12-09T03:00:00Z"`
	ReviewedAt       *string `json:"reviewedAt" example:"2026-12-09T04:00:00Z"` // pending 時為 null
	ReviewerUsername string  `json:"reviewerUsername" example:"cs001"`          // pending 時為空字串
	RejectReason     string  `json:"rejectReason" example:""`                   // 只在 rejected 時有值
}

// KYCListRow 實名審核列表的一筆：共用的 KYCListItem 加上遮罩姓名（詳情回應不含此欄位）。
type KYCListRow struct {
	KYCListItem
	MaskedName string `json:"maskedName" example:"王*明"` // 保留首字與末字；金鑰未設定或解密失敗時為空字串
}

// ListKYCResponse 實名審核列表。
type ListKYCResponse struct {
	List  []KYCListRow `json:"list"`
	Total int64        `json:"total" example:"1"`
}

// KYCReviewLogItem 一筆審核紀錄（新到舊）。
type KYCReviewLogItem struct {
	Action           string `json:"action" enums:"approve,reject" example:"reject"`
	Reason           string `json:"reason" example:"照片模糊，請重新拍攝"`
	OperatorID       int64  `json:"operatorId" example:"2"`
	OperatorUsername string `json:"operatorUsername" example:"cs001"`
	CreatedAt        string `json:"createdAt" example:"2026-12-09T04:00:00Z"`
}

// KYCDetailResponse 實名詳情（含姓名與完整身分證字號，不含照片內容；照片另以照片端點取得）。
type KYCDetailResponse struct {
	KYCListItem
	Name           string             `json:"name" example:"測試用戶"`
	IDNumber       string             `json:"idNumber" example:"A123456789"`
	FrontPhotoMime string             `json:"frontPhotoMime" enums:"image/jpeg,image/png" example:"image/jpeg"`
	BackPhotoMime  string             `json:"backPhotoMime" enums:"image/jpeg,image/png" example:"image/png"`
	Reviews        []KYCReviewLogItem `json:"reviews"`
}

// KYCPhotoResponse 單張身分證照片。
type KYCPhotoResponse struct {
	Mime   string `json:"mime" enums:"image/jpeg,image/png" example:"image/jpeg"`
	Base64 string `json:"base64" example:"/9j/4AAQSkZJRg=="` // 標準 base64
}
