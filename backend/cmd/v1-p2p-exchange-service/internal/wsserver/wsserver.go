package wsserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"go.uber.org/fx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	apierrors "p2p-exchange/internal/errors"
	wsnotification "p2p-exchange/pkg/notification_module/ws_notification"
)

// parseToken 嘗試以 secret 驗證 JWT，回傳 uid。
func parseToken(tokenStr, secret string) (int64, bool) {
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

// extractToken 從 ?token= 或 Authorization header 取出 token 字串。
func extractToken(r *http.Request) string {
	if t := r.URL.Query().Get("token"); t != "" {
		return t
	}
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// wsErrorStatus 將授權錯誤轉成 HTTP 狀態碼。
func wsErrorStatus(err error) int {
	var appErr *apierrors.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return http.StatusInternalServerError
}

func New(c *config.Config, ws *wsnotification.Websocket, authSvc backend_auth_service.BackendAuthService, lc fx.Lifecycle) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/ws/app", func(w http.ResponseWriter, r *http.Request) {
		uid, ok := parseToken(extractToken(r), c.App.AccessSecret)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ws.ServeWS(w, r, uid, "app", nil)
	})

	// 後台連線與 8888 的 /ws/backend 共用同一組檢查（簽章、帳號現況、不須改密碼）與連線期間重查。
	mux.HandleFunc("/ws/backend", func(w http.ResponseWriter, r *http.Request) {
		session, err := authSvc.AuthorizeWebSocket(r.Context(), handlers.ExtractWSToken(r))
		if err != nil {
			http.Error(w, err.Error(), wsErrorStatus(err))
			return
		}
		ws.ServeWS(w, r, session.UID, "backend", handlers.BackendWSRevalidator(authSvc, session))
	})

	addr := fmt.Sprintf("%s:%d", c.WebSocket.Host, c.WebSocket.Port)
	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			if !c.WebSocket.Enabled {
				logx.Info("wsserver: disabled, skipping")
				return nil
			}
			go func() {
				logx.Infof("wsserver: listening on %s", addr)
				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					logx.Errorf("wsserver: %v", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logx.Info("wsserver: shutting down")
			return server.Shutdown(ctx)
		},
	})

	return server
}
