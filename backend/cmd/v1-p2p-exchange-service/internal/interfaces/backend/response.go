package backend_interface

import (
	"github.com/shopspring/decimal"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
)

type LoginResponse struct {
	Token     string `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1aWQiOjEsImV4cCI6MTc5NTI0MjYwMH0.abc123"`
	ExpiresIn int64  `json:"expiresIn" example:"86400"`
	// MustChangePassword 為 true 時，除「目前管理員」與「修改密碼」外的後台 API 皆回 403（code 40301）。
	MustChangePassword bool `json:"mustChangePassword" example:"false"`
}

// DashboardResponse 目前登入的管理員；role 取自 DB。PendingKYCCount 為審核中的實名申請數（不含商家專屬帳號）。
type DashboardResponse struct {
	Username        string `json:"username" example:"admin001"`
	Role            string `json:"role" example:"super" enums:"super,cs,finance"`
	PendingKYCCount int64  `json:"pendingKycCount" example:"3"`
	// OverdueReleaseCount 放行逾時（待放行且超過放行期限）的訂單數。
	OverdueReleaseCount int64 `json:"overdueReleaseCount" example:"2"`
	// TodayTradeAmount 台北時間今日完成（completed_at 落在今日）訂單的新台幣成交額（orders.fiat_amount 加總）；字串避免浮點誤差。
	TodayTradeAmount string `json:"todayTradeAmount" example:"97550"`
	// TodayTradeCount 台北時間今日完成的訂單筆數。
	TodayTradeCount int64 `json:"todayTradeCount" example:"2"`
	// ActiveOrderCount 進行中訂單數（matched、paid、releasing；含放行逾時的 paid）。
	ActiveOrderCount int64 `json:"activeOrderCount" example:"4"`
	// PendingAnomalyCount 待處理（尚未標記為已處理，status = pending）的付款異常筆數。
	PendingAnomalyCount int64 `json:"pendingAnomalyCount" example:"1"`
	// PendingWithdrawalCount 待審核下發（USDT 提幣，status = pending_review）筆數。
	PendingWithdrawalCount int64 `json:"pendingWithdrawalCount" example:"3"`
	// PendingFiatWithdrawalCount 待審核法幣提領（status = pending）筆數。
	PendingFiatWithdrawalCount int64 `json:"pendingFiatWithdrawalCount" example:"1"`
}

// BackendOrderItem 營運訂單列表的一筆：共用訂單欄位加上最近一次催辦時間。
type BackendOrderItem struct {
	app_interface.OrderItem
	// SellerName、BuyerName 賣方與買方的顯示名稱：商家為商戶名稱，其餘為帳號名；帳號名即手機號碼時遮蔽中間四碼。
	SellerName string `json:"sellerName" example:"王大明商行"`
	BuyerName  string `json:"buyerName" example:"091****678"`
	// RemindedAt 最近一次營運催辦放行的時間（UTC RFC3339）；未催辦為 null。
	RemindedAt *string `json:"remindedAt" swaggertype:"string" extensions:"x-nullable" example:"2026-12-09T02:30:00Z"`
}

// BackendListOrdersResponse 營運訂單列表；total 為符合條件的總筆數。
type BackendListOrdersResponse struct {
	List  []BackendOrderItem `json:"list"`
	Total int64              `json:"total" example:"35"`
}

// BackendOrderLogItem 訂單處理紀錄（狀態轉換）。
type BackendOrderLogItem struct {
	FromStatus   *string `json:"fromStatus" swaggertype:"string" extensions:"x-nullable" example:"matched"` // 建立訂單的第一筆為 null
	ToStatus     string  `json:"toStatus" example:"cancelled"`
	OperatorType string  `json:"operatorType" enums:"buyer,seller,admin,system" example:"admin"`
	// AdminName 操作管理員名稱，只有 operatorType 為 admin 的紀錄有值。
	AdminName *string `json:"adminName" swaggertype:"string" extensions:"x-nullable" example:"客服小明"`
	Remark    *string `json:"remark" swaggertype:"string" extensions:"x-nullable" example:"買方聯繫客服表示無法付款"`
	CreatedAt string  `json:"createdAt" example:"2026-12-09T02:00:00Z"` // UTC RFC3339
}

// BackendOrderReminderItem 催辦放行紀錄。
type BackendOrderReminderItem struct {
	AdminName string `json:"adminName" example:"客服小明"`
	CreatedAt string `json:"createdAt" example:"2026-12-09T02:30:00Z"` // UTC RFC3339
}

// BackendOrderDetailResponse 營運訂單詳情：訂單欄位、付款方式、綠界交易編號、處理紀錄與催辦紀錄。
// 不含虛擬帳號、銀行代碼、付款連結、收款帳號與實名資料。
type BackendOrderDetailResponse struct {
	BackendOrderItem
	// PaymentMethod 綠界付款方式：已確認付款的付款嘗試，沒有時為最新的付款嘗試；manual 訂單或尚未選擇付款方式為 null。
	PaymentMethod *string `json:"paymentMethod" enums:"atm,credit" swaggertype:"string" extensions:"x-nullable" example:"atm"`
	// GatewayTradeNo 綠界交易編號，只有已確認付款的訂單有值，其餘為 null。
	GatewayTradeNo *string                    `json:"gatewayTradeNo" swaggertype:"string" extensions:"x-nullable" example:"2612091000000001"`
	Logs           []BackendOrderLogItem      `json:"logs"`      // 依時間舊到新
	Reminders      []BackendOrderReminderItem `json:"reminders"` // 依時間舊到新
}

// LoginRecord 單筆登入紀錄。IP 為連線來源位址，經由代理時可能是代理位址。
type LoginRecord struct {
	Time      string `json:"time" example:"2026-12-08T09:02:00Z"`
	Success   bool   `json:"success" example:"true"`
	IP        string `json:"ip" example:"192.0.2.10"`
	UserAgent string `json:"userAgent" example:"Mozilla/5.0"`
}

// MeResponse 目前登入的管理員資料與自己的最近登入紀錄。
type MeResponse struct {
	ID                 int64         `json:"id" example:"1"`
	Username           string        `json:"username" example:"admin001"`
	Name               string        `json:"name" example:"王小明"`
	Role               string        `json:"role" example:"super" enums:"super,cs,finance"`
	MustChangePassword bool          `json:"mustChangePassword" example:"false"`
	RecentLogins       []LoginRecord `json:"recentLogins"`
}

// ChangePasswordResponse 改密碼成功後的新 token；舊 token 立即失效。
type ChangePasswordResponse struct {
	Token     string `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1aWQiOjEsImV4cCI6MTc5NTI0MjYwMH0.abc123"`
	ExpiresIn int64  `json:"expiresIn" example:"86400"`
}

// AdminItem 管理員列表單筆資料；LastLoginAt 為最近一次成功登入，從未登入為 null。
type AdminItem struct {
	ID                 int64   `json:"id" example:"2"`
	Username           string  `json:"username" example:"cs001"`
	Name               string  `json:"name" example:"客服一號"`
	Role               string  `json:"role" example:"cs" enums:"super,cs,finance"`
	Status             string  `json:"status" example:"active" enums:"active,disabled"`
	MustChangePassword bool    `json:"mustChangePassword" example:"true"`
	LastLoginAt        *string `json:"lastLoginAt" example:"2026-12-08T09:02:00Z"`
	CreatedAt          string  `json:"createdAt" example:"2026-12-08T08:00:00Z"`
}

type ListAdminsResponse struct {
	List []AdminItem `json:"list"`
}

// TemporaryPasswordResponse 新增或重設密碼後的臨時密碼，只在此回應出現一次，伺服器不保存明文。
type TemporaryPasswordResponse struct {
	ID                int64  `json:"id" example:"2"`
	Username          string `json:"username" example:"cs001"`
	TemporaryPassword string `json:"temporaryPassword" example:"Xk7mPq2rTz9wNb4c"`
}

// MemberItem 後台會員列表單筆資料（Email 為 NULL 時輸出空字串）。
// 未暫停下單時 OrderSuspended 為 false、OrderSuspendReason 為空字串、OrderSuspendedAt 為 null。
type MemberItem struct {
	ID       int64  `json:"id" example:"1"`
	Username string `json:"username" example:"testdemo001"`
	Email    string `json:"email" example:"testdemo001@example.com"`
	// Phone 手機號碼，中間四碼遮蔽（091****678）；以帳號名建立、沒有手機號碼的帳號為 null。帳號名即手機號碼時 username 同樣遮蔽。
	Phone *string `json:"phone" swaggertype:"string" extensions:"x-nullable" example:"091****678"`
	// CompletedOrderCount 身為買方或賣方且已完成的訂單數。
	CompletedOrderCount int64 `json:"completedOrderCount" example:"12"`
	// CancelledTodayCount 台北時間今日由本人取消或付款逾時的吃單訂單數（與下單每日取消上限同一口徑）。
	CancelledTodayCount int64   `json:"cancelledTodayCount" example:"1"`
	CreatedAt           string  `json:"createdAt" example:"2026-11-21T04:30:00Z"`
	UpdatedAt           string  `json:"updatedAt" example:"2026-11-21T04:30:00Z"`
	OrderSuspended      bool    `json:"orderSuspended" example:"false"`
	OrderSuspendReason  string  `json:"orderSuspendReason" example:""`
	OrderSuspendedAt    *string `json:"orderSuspendedAt" example:"2026-12-08T04:30:00Z"`
}

type BackendListMembersResponse struct {
	List  []MemberItem `json:"list"`
	Total int64        `json:"total" example:"1"`
}

// BackendDepositResponse 手動入金後的錢包餘額快照。
type BackendDepositResponse struct {
	Currency         string `json:"currency" example:"USDT"`
	AvailableBalance string `json:"available_balance" example:"1100.000000000000000000"`
	FrozenBalance    string `json:"frozen_balance" example:"0.000000000000000000"`
}

// TronWalletInfo 平台 Tron 熱錢包資訊。
// OnChainBalance 為鏈上實際餘額，PlatformVirtualBalance 為 DB 內所有使用者 USDT 餘額總和；
// 任一來源查詢失敗時該欄位為 "0"（不中斷回應）。
type TronWalletInfo struct {
	Enabled                bool   `json:"enabled" example:"true"`
	Network                string `json:"network" example:"nile"`
	HotWalletAddress       string `json:"hotWalletAddress" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	USDTContractAddress    string `json:"usdtContractAddress" example:"TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"`
	ConfirmationBlocks     int    `json:"confirmationBlocks" example:"6"`
	OnChainBalance         string `json:"onChainBalance" example:"5000.000000"`                     // 查詢失敗時為 "0"
	PlatformVirtualBalance string `json:"platformVirtualBalance" example:"4800.000000000000000000"` // 查詢失敗時為 "0"
}

// ECPayInfo 平台 ECPay 金流設定資訊（僅輸出非機敏欄位，不含 HashKey / HashIV）。
type ECPayInfo struct {
	Enabled    bool   `json:"enabled" example:"true"`
	MerchantID string `json:"merchantId" example:"2000132"`
	BaseURL    string `json:"baseUrl" example:"https://payment-stage.ecpay.com.tw"`
}

type PlatformWalletInfoResponse struct {
	Tron  TronWalletInfo `json:"tron"`
	ECPay ECPayInfo      `json:"ecpay"`
}

// FiatWithdrawalItem 後台法幣提領申請列表單筆資料。
// BankAccount 為完整帳號（後台審核人員需核對匯款資訊，刻意不遮蔽），
// 與 App 端列表（只回後 4 碼）不同；此結構只會經 Backend JWT 保護的路由輸出。
type FiatWithdrawalItem struct {
	ID           int64   `json:"id" example:"1"`
	UserID       int64   `json:"userId" example:"1"`
	Currency     string  `json:"currency" example:"TWD"`
	Amount       string  `json:"amount" example:"1000.00"`
	BankCode     string  `json:"bankCode" example:"004"`
	BankAccount  string  `json:"bankAccount" example:"123456789012"`
	AccountName  string  `json:"accountName" example:"王小明"`
	Status       string  `json:"status" example:"pending" enums:"pending,approved,rejected"` // pending / approved / rejected
	ReviewedBy   *int64  `json:"reviewedBy" example:"1"`                                     // 尚未審核時為 null
	RejectReason *string `json:"rejectReason" example:"帳戶名稱與會員不符"`                           // 未駁回時為 null
	CreatedAt    string  `json:"createdAt" example:"2026-11-21T04:30:00Z"`
}

type BackendListFiatWithdrawalsResponse struct {
	List  []FiatWithdrawalItem `json:"list"`
	Total int64                `json:"total" example:"1"`
}

// BackendListingItem 營運掛單列表的單筆：掛單欄位加上擁有者名稱（商家為商戶名稱，否則為使用者帳號；帳號為手機號碼時遮蔽中間四碼）、
// 擁有者的商家 ID（非商家為 0）、matched 與 paid 訂單保留的數量、completed 訂單的成交數量
// 與進行中訂單（matched、paid、releasing）筆數。
type BackendListingItem struct {
	app_interface.ListingItem
	OwnerName        string          `json:"ownerName" example:"範例商行"`
	MerchantID       int64           `json:"merchantId" example:"1"`
	ReservedAmount   decimal.Decimal `json:"reservedAmount" swaggertype:"string" example:"30"`
	FilledAmount     decimal.Decimal `json:"filledAmount" swaggertype:"string" example:"20"` // completed 訂單實際放行數量的總和
	ActiveOrderCount int64           `json:"activeOrderCount" example:"2"`
}

// BackendListListingsResponse 營運掛單列表；total 為相同篩選條件下的總筆數。
type BackendListListingsResponse struct {
	List  []BackendListingItem `json:"list"`
	Total int64                `json:"total" example:"1"`
}
