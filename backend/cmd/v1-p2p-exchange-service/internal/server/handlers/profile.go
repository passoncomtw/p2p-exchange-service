package handlers

import (
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	userrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/user"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/response"
)

type ProfileHandler struct {
	userRepo userrepo.UserRepository
}

func NewProfileHandler(userRepo userrepo.UserRepository) *ProfileHandler {
	return &ProfileHandler{userRepo: userRepo}
}

// UpdatePushToken 處理 PUT /app/profile/push-token。
// 更新對象一律取自 JWT context 的 uid，不接受 body 指定使用者；uid 無效時回 401。
// token 為空字串時直接回成功且不寫入 DB（維持 legacy 行為：清空 token 的情境尚未支援）。
//
//	@Summary		更新 Expo 推播 token
//	@Description	token 為空字串時直接回成功且不寫入。
//	@Tags			app-profile
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.RegisterPushTokenRequest	true	"請求內容"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/profile/push-token [put]
func (h *ProfileHandler) UpdatePushToken(w http.ResponseWriter, r *http.Request) {
	var req app_interface.RegisterPushTokenRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}

	if req.Token == "" {
		httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
		return
	}

	uid := ctxUID(r)
	if uid <= 0 {
		// JWT 缺少有效 uid 時拒絕寫入，避免 token 綁定到不存在的使用者，或藉此解除他人的綁定。
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized,
			response.Fail(http.StatusUnauthorized, apierrors.ErrUnauthorized.Message))
		return
	}
	if err := h.userRepo.UpdatePushToken(r.Context(), uid, req.Token); err != nil {
		// 直接呼叫 repository，錯誤是原始 DB 錯誤：只記錄不外露，避免洩漏內部細節。
		logx.WithContext(r.Context()).Errorf("update push token for user %d failed: %v", uid, err)
		httpx.WriteJsonCtx(r.Context(), w, http.StatusInternalServerError,
			response.Fail(http.StatusInternalServerError, apierrors.ErrInternal.Message))
		return
	}

	httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
}
