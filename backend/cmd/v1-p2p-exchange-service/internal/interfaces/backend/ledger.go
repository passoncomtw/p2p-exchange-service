package backend_interface

// ListLedgersRequest 營運帳務流水查詢。
type ListLedgersRequest struct {
	// Type 流水類型精確篩選；未帶為全部。
	Type string `form:"type,optional" example:"fiat_dep_lock" enums:"deposit,withdraw,freeze,unfreeze,transfer_in,transfer_out,fee_deduct,crypto_deposit,crypto_withdraw,fiat_deposit,fiat_withdraw,fiat_dep_lock,fiat_dep_credit,fiat_dep_release,network_fee_deduct"`
	// Ref 關聯單號搜尋：前綴比對（輸入完整單號即精確），區分大小寫，至多 30 字元；未帶為不搜尋。
	Ref    string `form:"ref,optional" example:"P2P20261209"`
	Limit  int64  `form:"limit,optional,default=20" default:"20" example:"20"` // 1-100；小於 1 時為 20，超過 100 時為 100
	Offset int64  `form:"offset,optional,default=0" default:"0" example:"0"`
}

// LedgerItem 營運帳務流水單筆（只含可用與鎖定餘額的變動）。
//
// amount 為帶正負號的變動額，balanceAfter 為異動後的餘額，兩者針對 balanceKind 指定的那個餘額：
// available 為可用餘額（freeze、unfreeze、各種入帳），locked 為鎖定餘額（transfer_out、withdraw、crypto_withdraw、fee_deduct、
// network_fee_deduct、fiat_withdraw、fiat_dep_lock、fiat_dep_release）。freeze 與 unfreeze 同時使鎖定餘額反向變動相同金額。
type LedgerItem struct {
	ID           int64  `json:"id" example:"101"`
	UserID       int64  `json:"userId" example:"12"`
	OwnerName    string `json:"ownerName" example:"091****678"` // 使用者帳號（帳號為手機號碼時遮蔽中間四碼）；商家為商戶名稱
	Currency     string `json:"currency" example:"USDT"`
	Type         string `json:"type" example:"fiat_dep_credit"`
	Amount       string `json:"amount" example:"-10.5"`
	BalanceAfter string `json:"balanceAfter" example:"89.5"`
	BalanceKind  string `json:"balanceKind" enums:"available,locked" example:"available"`
	// Ref 關聯單號（ref_order_no），無關聯時為 null。
	Ref *string `json:"ref" swaggertype:"string" extensions:"x-nullable" example:"P20261209123456"`
	// RefKind 關聯單號的種類，由流水類型與單號格式判斷：
	// fiat_deposit 信用卡充值訂單（fiat_dep_lock、fiat_dep_credit、fiat_dep_release，ref 為 merchant_trade_no）；
	// crypto_deposit 鏈上充值訂單（"CD" 開頭，或 crypto_deposit 類型）；
	// withdrawal 提幣訂單（"CW" 開頭，或 crypto_withdraw、fee_deduct、network_fee_deduct 類型）；
	// order 交易訂單（"P2P" 開頭）；listing 掛單（"L" 加掛單 ID）；
	// none 無關聯單號；unknown 有單號但格式不在上列規則內。
	RefKind   string `json:"refKind" enums:"fiat_deposit,crypto_deposit,withdrawal,order,listing,none,unknown" example:"fiat_deposit"`
	CreatedAt string `json:"createdAt" example:"2026-12-09T02:00:00Z"` // UTC RFC3339
}

// ListLedgersResponse 營運帳務流水列表；total 為符合條件的總筆數。
type ListLedgersResponse struct {
	List  []LedgerItem `json:"list"`
	Total int64        `json:"total" example:"120"`
	// Counts 各流水類型的筆數：鍵為全部合法的流水類型（沒有資料為 0），只受 ref 搜尋影響、不受 type 篩選影響，
	// 供畫面在類型選單顯示各類筆數；所有類型的筆數加總等於不帶 type 時的 total。
	Counts map[string]int64 `json:"counts"`
}
