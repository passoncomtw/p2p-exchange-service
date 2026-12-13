package backend_interface

// FundCollectionIDRequest 只帶路徑參數 id 的請求。
type FundCollectionIDRequest struct {
	ID int64 `path:"id" swaggerignore:"true"`
}

// TriggerFundCollectionResponse 手動觸發資金歸集的回應。
type TriggerFundCollectionResponse struct {
	RequestID int64 `json:"requestId" example:"1"` // 新建立的歸集請求 id
}

// ListFundCollectionRequest 資金歸集請求列表查詢。
type ListFundCollectionRequest struct {
	Limit  int64 `form:"limit,optional,default=20" default:"20" example:"20"` // 1-100
	Offset int64 `form:"offset,optional,default=0" default:"0" example:"0"`
}

// FundCollectionRequestItem 歸集請求列表單筆。
type FundCollectionRequestItem struct {
	ID             int64   `json:"id" example:"1"`
	TriggerType    string  `json:"triggerType" example:"manual" enums:"scheduled,manual"`
	TriggeredBy    *int64  `json:"triggeredBy" example:"1"`
	Status         string  `json:"status" example:"pending" enums:"pending,running,completed,failed"`
	TotalCount     int64   `json:"totalCount" example:"10"`
	CompletedCount int64   `json:"completedCount" example:"8"`
	FailedCount    int64   `json:"failedCount" example:"2"`
	StartedAt      *string `json:"startedAt" example:"2026-12-13T00:00:00Z"`
	CompletedAt    *string `json:"completedAt" example:"2026-12-13T00:05:00Z"`
	CreatedAt      string  `json:"createdAt" example:"2026-12-13T00:00:00Z"`
}

// ListFundCollectionResponse 歸集請求列表。
type ListFundCollectionResponse struct {
	List  []FundCollectionRequestItem `json:"list"`
	Total int64                       `json:"total" example:"1"`
}

// FundCollectionLogItem 單筆地址歸集記錄。
type FundCollectionLogItem struct {
	ID               int64   `json:"id" example:"1"`
	AddressID        int64   `json:"addressId" example:"1"`
	Address          string  `json:"address" example:"TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf"`
	Status           string  `json:"status" example:"completed" enums:"pending,collecting,completed,failed,abnormal"`
	USDTBalance      *string `json:"usdtBalance" example:"150.5"`
	CollectionAmount *string `json:"collectionAmount" example:"150.5"`
	GasTxID          *string `json:"gasTxId" example:"abc123"`
	CollectionTxID   *string `json:"collectionTxId" example:"def456"`
	RetryCount       int64   `json:"retryCount" example:"0"`
	ErrorMessage     *string `json:"errorMessage"`
	CreatedAt        string  `json:"createdAt" example:"2026-12-13T00:00:00Z"`
	UpdatedAt        string  `json:"updatedAt" example:"2026-12-13T00:05:00Z"`
}

// GetFundCollectionResponse 歸集請求詳情。
type GetFundCollectionResponse struct {
	FundCollectionRequestItem
	Logs []FundCollectionLogItem `json:"logs"`
}
