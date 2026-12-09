package app_interface

// SubmitKYCRequest 送審實名資料（Demo 只可使用測試資料）。
// 照片為標準 base64（不含 data URL 前綴），解碼後每張不超過 2 MiB，內容須為 JPEG 或 PNG；整個請求不超過 6 MiB。
type SubmitKYCRequest struct {
	Name       string `json:"name" example:"測試用戶"`                   // 去除前後空白後 1 至 50 字
	IDNumber   string `json:"idNumber" example:"A123456789"`         // 中華民國國民身分證字號（檢查碼須正確），不分大小寫
	FrontPhoto string `json:"frontPhoto" example:"/9j/4AAQSkZJRg=="` // 身分證正面照片（base64）
	BackPhoto  string `json:"backPhoto" example:"iVBORw0KGgo="`      // 身分證反面照片（base64）
}

// KYCStatusResponse 本人的實名狀態。status 為 none 時其餘欄位為空字串或 null。
// 商家專屬帳號一律為 approved。maskedIdNumber 只保留首字母與末 3 碼；實名功能未開放時為空字串。
type KYCStatusResponse struct {
	Status         string  `json:"status" enums:"none,pending,approved,rejected" example:"rejected"`
	RejectReason   string  `json:"rejectReason" example:"照片模糊，請重新拍攝"` // 只在 rejected 時有值
	MaskedIDNumber string  `json:"maskedIdNumber" example:"A******789"`
	SubmittedAt    *string `json:"submittedAt" example:"2026-12-09T03:00:00Z"` // 最近一次送審時間（RFC 3339）
	ReviewedAt     *string `json:"reviewedAt" example:"2026-12-09T04:00:00Z"`  // 審核時間（RFC 3339），pending 時為 null
}
