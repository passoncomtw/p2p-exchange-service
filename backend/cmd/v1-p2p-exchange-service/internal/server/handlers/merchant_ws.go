package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	merchant_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_auth"
	pkgws "p2p-exchange/pkg/ws"
)

// MerchantWSHandler 商家後台的即時通知：以商家 token 換取一次性票券，再以票券建立 WebSocket 連線。
// 連線以商家專屬的 app_users.id（取自 DB）登記，只收到本商家為賣方的訂單狀態事件。
type MerchantWSHandler struct {
	tickets merchant_auth_service.WSTicketService
	hub     *pkgws.Hub
	// pingPeriod 連線的 ping 與重查週期；0 代表沿用 pkg/ws 的預設（50 秒）。
	pingPeriod time.Duration
}

func NewMerchantWSHandler(tickets merchant_auth_service.WSTicketService, hub *pkgws.Hub) *MerchantWSHandler {
	return &MerchantWSHandler{tickets: tickets, hub: hub}
}

// SetPingPeriod 設定之後建立的連線的 ping 與重查週期；供測試縮短，正式服務不呼叫。
func (h *MerchantWSHandler) SetPingPeriod(d time.Duration) {
	h.pingPeriod = d
}

// Ticket 取得商家後台 WebSocket 連線票券。
//
//	@Summary		取得即時通知連線票券
//	@Description	以商家 token 換取一次性連線票券，30 秒內以 GET /ws/merchant?ticket=<ticket> 連線，使用一次即失效。
//	@Description	只開放正常（active）商家。連線後收到本商家為賣方的訂單狀態事件（order.status.changed）。
//	@Tags			merchant-ws
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=merchant_interface.WSTicketResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放，或即時通知暫不可用（Redis 未設定或無法使用）"
//	@Router			/merchant/ws-ticket [post]
func (h *MerchantWSHandler) Ticket(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	out, err := h.tickets.Issue(r.Context(), current.Session, merchantBearerToken(r))
	if err != nil {
		writeMerchantResult(w, r, nil, err)
		return
	}
	writeResult(w, r, merchant_interface.WSTicketResponse{Ticket: out.Ticket, ExpiresIn: out.ExpiresIn}, nil)
}

// Connect 商家後台 WebSocket 連線（/ws/merchant?ticket=<ticket>）。
//
//	@Summary		商家後台 WebSocket 連線
//	@Description	以 POST /merchant/ws-ticket 取得的一次性票券連線（不接受商家 token）。票券兌換後以 DB 現況確認：
//	@Description	商家未停權、token_version 與簽發票券時相同、狀態為正常、商家 token 未過期，通過後才升級為 WebSocket。
//	@Description	連線期間每個 ping 週期（50 秒）重查上述條件，不符或查詢失敗時以 1008 關閉。
//	@Description	訊息格式：{"type":"order.status.changed","data":{"order_id":1,"status":"paid","buyer_id":2,"seller_id":3}}。
//	@Tags			websocket
//	@Param			ticket	query		string	true	"一次性連線票券"
//	@Success		101		{string}	string	"Switching Protocols"
//	@Failure		401		{object}	response.ErrorBody	"票券缺少、無效、已使用或已過期，或商家已不符合連線條件"
//	@Failure		500		{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503		{object}	response.ErrorBody	"商家功能暫不開放，或即時通知暫不可用"
//	@Router			/ws/merchant [get]
func (h *MerchantWSHandler) Connect(w http.ResponseWriter, r *http.Request) {
	writeNoStore(w)
	if !h.tickets.Enabled() {
		middleware.WriteMerchantUnavailable(w, r)
		return
	}
	session, err := h.tickets.Redeem(r.Context(), r.URL.Query().Get("ticket"))
	if err != nil {
		writeMerchantResult(w, r, nil, err)
		return
	}
	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		logx.Errorf("ws merchant upgrade: %v", err)
		return
	}
	conn := pkgws.NewConn(session.AppUserID, pkgws.PlatformMerchant, wsConn, h.hub)
	conn.SetRevalidator(merchantWSRevalidator(h.tickets, *session))
	conn.SetPingPeriod(h.pingPeriod)
	go h.hub.Serve(conn)
}

// merchantWSRevalidator 回傳連線期間的重查函式；商家已不符合連線條件或查詢失敗時回傳 false（以 1008 關閉連線）。
func merchantWSRevalidator(tickets merchant_auth_service.WSTicketService, session merchant_auth_service.WSSession) func() bool {
	return func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), wsRecheckTimeout)
		defer cancel()
		if err := tickets.Recheck(ctx, session); err != nil {
			logx.Infof("ws merchant: close connection merchant=%d: %v", session.MerchantID, err)
			return false
		}
		return true
	}
}

// merchantBearerToken 取出 Authorization header 的商家 token（與商家授權中介層相同，可帶或不帶 Bearer 前綴）。
func merchantBearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return h
}
