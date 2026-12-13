package handlers

import (
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/response"
)

type ListingHandler struct {
	svc listing_service.ListingService
}

func NewListingHandler(svc listing_service.ListingService) *ListingHandler {
	return &ListingHandler{svc: svc}
}

// errListingCreationClosed 本版只有商家可以建立掛單（經商戶後台），App 使用者不能建立掛單。
var errListingCreationClosed = apierrors.New(http.StatusForbidden, "本版不開放建立掛單")

// Create 建立掛單（本版不開放）。
//
//	@Summary		建立掛單（本版不開放）
//	@Description	本版只有商家可以經商戶後台建立賣出掛單；App 使用者呼叫一律回 403，不建立掛單也不鎖定額度。
//	@Tags			app-listings
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		app_interface.CreateListingRequest	true	"掛單內容（不處理）"
//	@Failure		403		{object}	response.ErrorBody	"本版不開放建立掛單"
//	@Router			/app/listings [post]
func (h *ListingHandler) Create(w http.ResponseWriter, r *http.Request) {
	writeResult(w, r, nil, errListingCreationClosed)
}

// List 市場掛單列表。
//
//	@Summary		市場掛單列表
//	@Description	只回 type 指定類型的可成交掛單：type 空值為 sell（賣幣，使用者買入），buy 為買幣（使用者賣出），其他值 400。
//	@Description	可成交為上架中、擁有者為正常商家，且剩餘可下單金額（剩餘量 × 單價）不低於 max(掛單單筆最低, 系統單筆下限)。
//	@Description	status 參數忽略。每筆附商戶名稱與該商家已完成訂單數。
//	@Tags			app-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	app_interface.ListListingsRequest	false	"類型與分頁（status 忽略）"
//	@Success		200	{object}	response.Body{data=app_interface.ListMarketListingsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、驗證失敗或 type 不是 sell、buy"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/listings [get]
func (h *ListingHandler) List(w http.ResponseWriter, r *http.Request) {
	var req app_interface.ListListingsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.ListMarket(r.Context(), req)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// ListMine 查詢我的掛單。
//
//	@Summary		查詢我的掛單
//	@Tags			app-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	app_interface.ListListingsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.ListListingsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/listings/mine [get]
func (h *ListingHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	var req app_interface.ListListingsRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	resp, err := h.svc.ListMine(r.Context(), uid, req)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Get 查詢掛單詳情。
//
//	@Summary		查詢掛單詳情
//	@Description	擁有者是商家時附商戶名稱與該商家已完成訂單數。
//	@Tags			app-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=app_interface.MarketListingItem}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或驗證失敗"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/listings/{id} [get]
func (h *ListingHandler) Get(w http.ResponseWriter, r *http.Request) {
	var req app_interface.GetListingRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	resp, err := h.svc.Get(r.Context(), req.ID)
	if err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.WriteJsonCtx(r.Context(), w, http.StatusOK, response.Success(resp))
}

// Cancel 下架本人既有的掛單。
//
//	@Summary		下架掛單
//	@Description	僅本人 active / paused 的掛單可下架；sell 掛單的剩餘可購數量立即解除鎖定，
//	@Description	進行中訂單保留的數量待訂單結束（取消或逾時解除鎖定、放行轉給買方）。
//	@Tags			app-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path		int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或掛單已結束"
//	@Failure		403	{object}	response.ErrorBody	"不是本人的掛單"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Router			/app/listings/{id}/cancel [put]
func (h *ListingHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	var req app_interface.CancelListingRequest
	if err := httpx.Parse(r, &req); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, err.Error()))
		return
	}
	uid := ctxUID(r)
	if err := h.svc.Cancel(r.Context(), uid, req.ID, nil); err != nil {
		code := appErrCode(err)
		httpx.WriteJsonCtx(r.Context(), w, code, response.Fail(code, err.Error()))
		return
	}
	httpx.OkJsonCtx(r.Context(), w, response.Success(nil))
}

func appErrCode(err error) int {
	var ae *apierrors.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return http.StatusInternalServerError
}
