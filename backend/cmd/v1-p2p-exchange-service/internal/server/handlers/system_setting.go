package handlers

import (
	"net/http"

	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
)

// SystemSettingHandler App 唯讀查詢交易限制。
type SystemSettingHandler struct {
	svc systemsetting_service.SystemSettingService
}

func NewSystemSettingHandler(svc systemsetting_service.SystemSettingService) *SystemSettingHandler {
	return &SystemSettingHandler{svc: svc}
}

// Get 查詢 App 適用的交易限制。
//
//	@Summary		查詢交易限制
//	@Description	回傳系統設定中 App 適用的交易限制子集：付款時限、放行時限、單筆上下限、進行中訂單上限、每日取消上限、信用卡充值上下限。
//	@Description	不含提幣自動通過門檻、匯率來源與修改人。
//	@Description	金額為 TWD 十進位字串。後台修改設定後立即反映。
//	@Tags			app-system-settings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.SystemSettingsResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/system-settings [get]
func (h *SystemSettingHandler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetPublic(r.Context())
	writeResult(w, r, resp, err)
}
