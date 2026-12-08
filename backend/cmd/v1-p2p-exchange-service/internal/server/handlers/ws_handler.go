package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/websocket"
	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	pkgws "p2p-exchange/pkg/ws"
)

// wsRecheckTimeout 連線期間每次重查後台帳號狀態的逾時。
const wsRecheckTimeout = 5 * time.Second

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type WSHandler struct {
	config  *config.Config
	hub     *pkgws.Hub
	authSvc backend_auth_service.BackendAuthService
}

func NewWSHandler(c *config.Config, hub *pkgws.Hub, authSvc backend_auth_service.BackendAuthService) *WSHandler {
	return &WSHandler{config: c, hub: hub, authSvc: authSvc}
}

// AppWS 處理 App 端 WebSocket 連線（/ws/app?token=<app_jwt>）。
//
//	@Summary		App WebSocket 連線
//	@Description	以 query 的 token 驗證（App JWT），驗證成功後升級為 WebSocket。
//	@Tags			websocket
//	@Param			token	query		string	true	"App JWT"
//	@Success		101		{string}	string	"Switching Protocols"
//	@Failure		401		{string}	string	"unauthorized"
//	@Router			/ws/app [get]
func (h *WSHandler) AppWS(w http.ResponseWriter, r *http.Request) {
	uid, ok := parseWSJWT(r, h.config.App.AccessSecret)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		logx.Errorf("ws app upgrade: %v", err)
		return
	}
	conn := pkgws.NewConn(uid, "app", wsConn, h.hub)
	go h.hub.Serve(conn)
}

// BackendWS 處理後台 WebSocket 連線（/ws/backend?token=<backend_jwt>）。
//
//	@Summary		後台 WebSocket 連線
//	@Description	以 query 的 token 驗證（Backend JWT），並以 DB 現況檢查帳號：須存在、啟用中、token 未被撤銷、不須改密碼。
//	@Description	連線期間每個 ping 週期重查一次，帳號被停用、變更角色、改密碼或重設密碼後即關閉連線。
//	@Tags			websocket
//	@Param			token	query		string	true	"Backend JWT"
//	@Success		101		{string}	string	"Switching Protocols"
//	@Failure		401		{string}	string	"unauthorized"
//	@Failure		403		{string}	string	"須先修改密碼"
//	@Router			/ws/backend [get]
func (h *WSHandler) BackendWS(w http.ResponseWriter, r *http.Request) {
	session, err := h.authSvc.AuthorizeWebSocket(r.Context(), ExtractWSToken(r))
	if err != nil {
		http.Error(w, err.Error(), appErrCode(err))
		return
	}
	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		logx.Errorf("ws backend upgrade: %v", err)
		return
	}
	conn := pkgws.NewConn(session.UID, "backend", wsConn, h.hub)
	conn.SetRevalidator(BackendWSRevalidator(h.authSvc, session))
	go h.hub.Serve(conn)
}

// BackendWSRevalidator 回傳連線期間的重查函式；帳號失效或查詢失敗時回傳 false（關閉連線）。
// 8888 與 8889（wsserver）兩個後台 WebSocket 入口共用。
func BackendWSRevalidator(authSvc backend_auth_service.BackendAuthService, session backend_auth_service.Session) func() bool {
	return func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), wsRecheckTimeout)
		defer cancel()
		if err := authSvc.RecheckWebSocket(ctx, session); err != nil {
			logx.Infof("ws backend: close connection uid=%d: %v", session.UID, err)
			return false
		}
		return true
	}
}

// ExtractWSToken 從 ?token= 或 Authorization: Bearer 取出 token 字串。
func ExtractWSToken(r *http.Request) string {
	if t := r.URL.Query().Get("token"); t != "" {
		return t
	}
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// parseWSJWT 從 ?token= 或 Authorization: Bearer 解析 JWT，回傳 uid。
func parseWSJWT(r *http.Request, secret string) (int64, bool) {
	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		auth := r.Header.Get("Authorization")
		tokenStr = strings.TrimPrefix(auth, "Bearer ")
	}
	if tokenStr == "" {
		return 0, false
	}
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		return 0, false
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return 0, false
	}
	uidFloat, ok := claims["uid"].(float64)
	if !ok {
		return 0, false
	}
	return int64(uidFloat), true
}
