package backend_interface

import app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"

// CreateMerchantRequest 營運開通商家；初始密碼由伺服器產生並於回應中回傳一次。
// 商戶名稱與登入 Email 不分大小寫、去除前後空白後不可重複。
type CreateMerchantRequest struct {
	Name         string `json:"name" example:"範例商行"`                    // 1 至 100 字
	LegalEntity  string `json:"legalEntity" example:"範例商行有限公司"`         // 認證主體，1 至 100 字
	TaxID        string `json:"taxId" example:"00000000"`               // 統一編號，8 位數字
	ContactName  string `json:"contactName" example:"王小明"`              // 1 至 50 字
	ContactPhone string `json:"contactPhone" example:"0912345678"`      // 數字開頭，可含 + - 空白，6 至 30 字元
	LoginEmail   string `json:"loginEmail" example:"owner@example.com"` // 登入 Email，以小寫儲存
}

// ListMerchantsRequest 商家列表查詢；status 為空時不過濾。
type ListMerchantsRequest struct {
	Status string `form:"status,optional" example:"pending" enums:"pending,active,suspended"`
	Limit  int64  `form:"limit,optional,default=10" default:"10" example:"10"`
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// MerchantIDRequest 只帶路徑參數 id（商家 ID）的請求。
type MerchantIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// MerchantItem 商家基本資料（列表與詳情共用）。不含密碼與二次驗證秘密。
// TOTPBound 為是否已完成二次驗證綁定；StatusBeforeSuspend 只在停權時有值，為復權後回到的狀態。
type MerchantItem struct {
	ID                  int64  `json:"id" example:"1"`
	Name                string `json:"name" example:"範例商行"`
	LegalEntity         string `json:"legalEntity" example:"範例商行有限公司"`
	TaxID               string `json:"taxId" example:"00000000"`
	ContactName         string `json:"contactName" example:"王小明"`
	ContactPhone        string `json:"contactPhone" example:"0912345678"`
	LoginEmail          string `json:"loginEmail" example:"owner@example.com"`
	Status              string `json:"status" example:"pending" enums:"pending,active,suspended"`
	StatusBeforeSuspend string `json:"statusBeforeSuspend" example:""`
	MustChangePassword  bool   `json:"mustChangePassword" example:"true"`
	TOTPBound           bool   `json:"totpBound" example:"false"`
	CreatedAt           string `json:"createdAt" example:"2026-12-09T08:00:00Z"`
	UpdatedAt           string `json:"updatedAt" example:"2026-12-09T08:00:00Z"`
}

// MerchantListItem 營運商家列表的一筆：共用的 MerchantItem 加上與詳情 stats 同定義的兩個統計欄位（詳情回應不含頂層欄位）。
type MerchantListItem struct {
	MerchantItem
	ActiveListings int64  `json:"activeListings" example:"2"`                    // 上架中掛單數
	LockedAmount   string `json:"lockedAmount" example:"500.000000000000000000"` // USDT 錢包的鎖定額度（十進位字串）
}

type ListMerchantsResponse struct {
	List  []MerchantListItem `json:"list"`
	Total int64              `json:"total" example:"1"`
}

// MerchantTemporaryPasswordResponse 開通或重設密碼後的臨時密碼，只在此回應出現一次，伺服器不保存明文。
type MerchantTemporaryPasswordResponse struct {
	ID                int64  `json:"id" example:"1"`
	LoginEmail        string `json:"loginEmail" example:"owner@example.com"`
	Status            string `json:"status" example:"pending" enums:"pending,active,suspended"`
	TemporaryPassword string `json:"temporaryPassword" example:"Xk7mPq2rTz9wNb4c"`
}

// MerchantStats 商家詳情統計（以商家專屬帳號查詢）。
// LockedAmount 為 USDT 錢包的鎖定額度（十進位字串）；MatchedOrders、PaidOrders 為待付款與待放行的訂單數。
type MerchantStats struct {
	ActiveListings int64  `json:"activeListings" example:"2"`
	PausedListings int64  `json:"pausedListings" example:"0"`
	LockedAmount   string `json:"lockedAmount" example:"500.000000000000000000"`
	MatchedOrders  int64  `json:"matchedOrders" example:"1"`
	PaidOrders     int64  `json:"paidOrders" example:"0"`
}

// MerchantDetailResponse 商家詳情：基本資料、統計與最近 20 筆充值、下發（提領）紀錄（皆新到舊）。
type MerchantDetailResponse struct {
	MerchantItem
	Stats             MerchantStats                        `json:"stats"`
	RecentDeposits    []app_interface.CryptoDepositItem    `json:"recentDeposits"`
	RecentWithdrawals []app_interface.CryptoWithdrawalItem `json:"recentWithdrawals"`
}
