package app_interface

// LoginRequest App 登入請求。
// username 符合台灣手機格式（可含空白、連字號、+886 前綴）時以正規化號碼比對手機號碼，
// 否則以原值比對既有帳號名；兩者不互相 fallback。
type LoginRequest struct {
	Username string `json:"username" example:"testdemo001"` // 手機號碼（例如 0912345678）或既有帳號名（例如種子帳號 testdemo001）
	Password string `json:"password" example:"a12345678"`
}

// RegisterRequest App 手機號碼註冊請求。帳號名由伺服器設為正規化後的號碼，不接受客戶端指定。
type RegisterRequest struct {
	Phone       string `json:"phone" example:"0912345678"`  // 台灣手機號碼：09xxxxxxxx、+886 9xxxxxxxx，可含空白與連字號
	Password    string `json:"password" example:"abc12345"` // 至少 8 字元，含英文字母與數字，不超過 72 bytes
	AgreedTerms bool   `json:"agreedTerms" example:"true"`  // 必須為 true（同意服務條款與隱私權政策）
}
