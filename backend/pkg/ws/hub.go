package ws

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	maxMessageSize = 512
)

// 連線的平台；決定連線在 Hub 中的分區。
const (
	PlatformApp      = "app"
	PlatformBackend  = "backend"
	PlatformMerchant = "merchant"
)

// pingPeriod 送出 ping 與重查連線（revalidate）的預設週期；宣告為變數僅供測試縮短。
var pingPeriod = 50 * time.Second

// Conn 包裝單一 WebSocket 連線。
type Conn struct {
	// UserID App 與商家連線為 app_users.id（商家為其專屬的 app_users 列），後台連線為後台帳號 ID。
	UserID   int64
	Platform string // PlatformApp | PlatformBackend | PlatformMerchant
	conn     *websocket.Conn
	send     chan []byte
	hub      *Hub
	// revalidate 每個 ping 週期呼叫一次；回傳 false 時以 1008 關閉連線（用於撤銷後台與商家連線）。nil 代表不重查。
	revalidate func() bool
	// pingPeriod 此連線的 ping 與重查週期；0 代表使用套件預設值。
	pingPeriod time.Duration
	// closed 由 Hub 的寫鎖保護；send 只會在持有寫鎖時關閉一次。
	closed bool
}

// Hub 管理所有 WebSocket 連線，提供依用戶 ID 發送與全體廣播功能。
//
// 送訊息時持有讀鎖並以非阻塞方式寫入 send；移除連線與關閉 send 時持有寫鎖，
// 因此不會對已關閉的 send 送訊息，也不會與移除連線的切片修改競爭。
type Hub struct {
	mu            sync.RWMutex
	userConns     map[int64][]*Conn // app 連線：app_users.id → conns
	merchantConns map[int64][]*Conn // 商家後台連線：商家專屬 app_users.id → conns
	backendConns  []*Conn           // backend 連線：全體廣播
}

func NewHub() *Hub {
	return &Hub{
		userConns:     make(map[int64][]*Conn),
		merchantConns: make(map[int64][]*Conn),
		backendConns:  make([]*Conn, 0),
	}
}

func (h *Hub) Register(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch c.Platform {
	case PlatformBackend:
		h.backendConns = append(h.backendConns, c)
	case PlatformMerchant:
		h.merchantConns[c.UserID] = append(h.merchantConns[c.UserID], c)
	default:
		h.userConns[c.UserID] = append(h.userConns[c.UserID], c)
	}
}

// Unregister 移除連線並關閉其 send；重複呼叫不會重複關閉。
func (h *Hub) Unregister(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch c.Platform {
	case PlatformBackend:
		h.backendConns = removeConn(h.backendConns, c)
	case PlatformMerchant:
		removeKeyedConn(h.merchantConns, c)
	default:
		removeKeyedConn(h.userConns, c)
	}
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

// SendToUser 非同步推送訊息給指定用戶的所有 App 連線。
func (h *Hub) SendToUser(userID int64, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.userConns[userID] {
		enqueue(c, msg)
	}
}

// SendToMerchant 非同步推送訊息給指定商家（以其專屬 app_users.id 識別）的所有商家後台連線。
func (h *Hub) SendToMerchant(appUserID int64, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.merchantConns[appUserID] {
		enqueue(c, msg)
	}
}

// BroadcastToBackend 非同步推送訊息給所有後台連線。
func (h *Hub) BroadcastToBackend(msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.backendConns {
		enqueue(c, msg)
	}
}

// enqueue 非阻塞寫入 send；呼叫端須持有 Hub 的讀鎖（或寫鎖）。
func enqueue(c *Conn, msg []byte) {
	if c.closed {
		return
	}
	select {
	case c.send <- msg:
	default:
		logx.Errorf("ws: send buffer full for %s conn %d, dropping message", c.Platform, c.UserID)
	}
}

// Serve 啟動 readPump 和 writePump goroutine，並在完成時從 Hub 移除。
func (h *Hub) Serve(c *Conn) {
	h.Register(c)
	go c.writePump()
	c.readPump(h)
}

// NewConn 建立新的 Conn 並關聯 Hub。
func NewConn(userID int64, platform string, wsConn *websocket.Conn, hub *Hub) *Conn {
	return &Conn{
		UserID:   userID,
		Platform: platform,
		conn:     wsConn,
		send:     make(chan []byte, 256),
		hub:      hub,
	}
}

// SetRevalidator 設定連線期間的重查函式，必須在 Serve 之前呼叫。
func (c *Conn) SetRevalidator(fn func() bool) {
	c.revalidate = fn
}

// SetPingPeriod 設定此連線的 ping 與重查週期（d <= 0 時沿用預設），必須在 Serve 之前呼叫。
func (c *Conn) SetPingPeriod(d time.Duration) {
	c.pingPeriod = d
}

func (c *Conn) period() time.Duration {
	if c.pingPeriod > 0 {
		return c.pingPeriod
	}
	return pingPeriod
}

// readPump 持續讀取客戶端訊息（pong）直到連線關閉。
func (c *Conn) readPump(h *Hub) {
	defer func() {
		h.Unregister(c)
		c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

// writePump 從 send channel 取訊息寫入 WebSocket，並定期重查連線與發送 ping。
func (c *Conn) writePump() {
	ticker := time.NewTicker(c.period())
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			if c.revalidate != nil && !c.revalidate() {
				_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				_ = c.conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "session revoked"))
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// removeConn 回傳不含 target 的新切片（不修改原切片的底層陣列）。
func removeConn(conns []*Conn, target *Conn) []*Conn {
	result := make([]*Conn, 0, len(conns))
	for _, c := range conns {
		if c != target {
			result = append(result, c)
		}
	}
	return result
}

func removeKeyedConn(byID map[int64][]*Conn, target *Conn) {
	conns := removeConn(byID[target.UserID], target)
	if len(conns) == 0 {
		delete(byID, target.UserID)
		return
	}
	byID[target.UserID] = conns
}
