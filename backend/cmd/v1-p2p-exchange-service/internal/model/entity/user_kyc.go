package entity

import "time"

// 實名認證狀態。KYCStatusNone 代表未送出（user_kyc 沒有該使用者的列），不寫入資料庫。
const (
	KYCStatusNone     = "none"
	KYCStatusPending  = "pending"
	KYCStatusApproved = "approved"
	KYCStatusRejected = "rejected"
)

// 實名審核動作（user_kyc_review_logs.action）。
const (
	KYCReviewActionApprove = "approve"
	KYCReviewActionReject  = "reject"
)

// 後台查看實名資料的資源（user_kyc_access_logs.resource）。
const (
	KYCAccessDetail     = "detail"
	KYCAccessPhotoFront = "photo_front"
	KYCAccessPhotoBack  = "photo_back"
)

// KYCSubmission 送審寫入的資料；所有個資欄位皆為密文（nonce || 密文）。
type KYCSubmission struct {
	UserID         int64
	NameEnc        []byte
	IDNumberEnc    []byte
	FrontPhotoEnc  []byte
	FrontPhotoMIME string
	BackPhotoEnc   []byte
	BackPhotoMIME  string
}

// KYCUserState 使用者本人查詢的實名狀態。UserExists 為 false 代表 App 使用者不存在；
// IsMerchant 為 true 時視為已通過（商家沿用營運開通的認證主體）；Status 為 none 時其餘實名欄位皆為零值。
type KYCUserState struct {
	UserExists   bool
	IsMerchant   bool
	Status       string
	RejectReason string
	SubmittedAt  *time.Time
	ReviewedAt   *time.Time
	IDNumberEnc  []byte
}

// KYCListItem 後台實名列表單筆（不含任何個資密文）。
type KYCListItem struct {
	UserID       int64
	Username     string
	Phone        *string
	Status       string
	SubmittedAt  time.Time
	ReviewedAt   *time.Time
	ReviewerName *string
	RejectReason *string
}

// KYCListRow 後台實名列表的一列：列表欄位加姓名密文（只供遮罩顯示，不回傳明文）。
type KYCListRow struct {
	KYCListItem
	NameEnc []byte
}

// KYCDetail 後台實名詳情（姓名與身分證字號為密文，不含照片內容）。
type KYCDetail struct {
	KYCListItem
	NameEnc        []byte
	IDNumberEnc    []byte
	FrontPhotoMIME string
	BackPhotoMIME  string
}

// KYCReviewLog 一筆審核紀錄。
type KYCReviewLog struct {
	Action       string
	Reason       string
	OperatorID   int64
	OperatorName string
	CreatedAt    time.Time
}

// KYCPhoto 單張照片密文與 MIME 類型。
type KYCPhoto struct {
	Enc  []byte
	MIME string
}
