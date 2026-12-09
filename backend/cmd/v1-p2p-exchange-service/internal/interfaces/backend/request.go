package backend_interface

type LoginRequest struct {
	Username string `json:"username" example:"testdemo001"` // App 登入帳號；後台登入請用 admin001
	Password string `json:"password" example:"a12345678"`
}

// BackendListListingsRequest 營運掛單列表查詢；type、status 為空時不過濾。
type BackendListListingsRequest struct {
	Type   string `form:"type,optional" example:"sell" enums:"buy,sell"`
	Status string `form:"status,optional" example:"active" enums:"active,paused,completed,cancelled"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// ForceCancelListingRequest 營運強制下架掛單。
type ForceCancelListingRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// BackendListOrdersRequest 營運訂單列表查詢；tab、status 為空時不過濾，同時指定時皆須符合。
// tab 的 paid 不含放行逾時的訂單，放行逾時另列於 overdue。limit 為 1-100、offset 不可為負。
type BackendListOrdersRequest struct {
	Tab    string `form:"tab,optional" example:"overdue" enums:"matched,paid,overdue,completed,cancelled,timeout"`
	Status string `form:"status,optional" example:"matched" enums:"matched,paid,releasing,completed,cancelled,timeout"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" minimum:"1" maximum:"100" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" minimum:"0" example:"0"`
}

// OrderIDRequest 只帶路徑參數 id（訂單 ID）的請求。
type OrderIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// ForceCancelOrderRequest 營運強制取消待付款訂單。
// Reason 去除前後空白後須為 1-100 字，買賣雙方可見；操作人一律取自授權中介層，不在此結構出現。
type ForceCancelOrderRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Reason string `json:"reason" example:"買方聯繫客服表示無法付款"`
}

type BackendListMembersRequest struct {
	Keyword string `form:"keyword,optional" example:"testdemo"`
	Limit   int64  `form:"limit,optional,default=10" default:"20" example:"20"`
	Offset  int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// BackendDepositRequest 後台手動入金請求。
// ID 為入金對象（路徑參數）；操作人一律取自 JWT context，刻意不在此結構出現，
// 避免呼叫端從 body 偽造操作人。
type BackendDepositRequest struct {
	ID       int64  `path:"id" swaggerignore:"true"`
	Currency string `json:"currency" example:"USDT"` // 必須為 currencies 表內存在的幣別
	Amount   string `json:"amount" example:"100"`    // 字串，必須為正數
}

// SuspendMemberOrderingRequest 暫停會員下單請求。
// Reason 會顯示給該會員，去除前後空白後須為 1-100 字；操作人一律取自授權中介層，不在此結構出現。
type SuspendMemberOrderingRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Reason string `json:"reason" example:"交易糾紛處理中，請聯繫客服"`
}

// MemberIDRequest 只帶路徑參數 id（會員 ID）的請求。
type MemberIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// BackendListFiatWithdrawalsRequest 後台法幣提領申請列表查詢條件。
// Status 為空字串或 "all" 時回全部狀態。
type BackendListFiatWithdrawalsRequest struct {
	Status string `form:"status,optional,default=pending" example:"pending" enums:"pending,approved,rejected,all"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// BackendReviewFiatWithdrawalRequest 後台法幣提領審核請求。
// ID 為被審核的申請（路徑參數）；審核人一律取自 Backend JWT context，刻意不在此結構出現，
// 避免呼叫端從 body 偽造審核人。
type BackendReviewFiatWithdrawalRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Action string `json:"action" example:"approve" enums:"approve,reject"` // approve | reject
	Reason string `json:"reason,optional" example:"帳戶名稱與會員不符"`             // action 為 reject 時必填
}

// ChangePasswordRequest 修改自己的密碼。
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" example:"old-password"`
	NewPassword     string `json:"newPassword" example:"new-password-2026"` // 8 字元以上、不超過 72 bytes
}

// CreateAdminRequest 新增管理員；初始密碼由伺服器產生並於回應中回傳一次。
type CreateAdminRequest struct {
	Username string `json:"username" example:"cs001"` // 3 至 50 個英數字或 . _ @ -
	Name     string `json:"name" example:"客服一號"`
	Role     string `json:"role" example:"cs" enums:"super,cs,finance"`
}

// UpdateAdminRequest 變更管理員角色或狀態；兩者至少擇一。不可停用或變更自己的角色。
type UpdateAdminRequest struct {
	ID     int64  `path:"id" swaggerignore:"true"`
	Role   string `json:"role,optional" example:"finance" enums:"super,cs,finance"`
	Status string `json:"status,optional" example:"disabled" enums:"active,disabled"`
}

// AdminIDRequest 只帶路徑參數 id 的請求。
type AdminIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}
