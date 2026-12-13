package merchant_auth_service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	merchantrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/merchant"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
)

const (
	// WSTicketTTL 商家 WebSocket 連線票券的有效時間；兌換一次即失效。
	WSTicketTTL = 30 * time.Second
	// wsTicketBytes 票券的隨機位元組數（base64url 編碼後 43 字元）。
	wsTicketBytes = 32
	// wsTicketKeyPrefix Redis 鍵前綴，其後接票券的 SHA-256（hex），不存放票券本身。
	wsTicketKeyPrefix = "merchant:ws_ticket:"
)

var (
	// ErrWSTicketInvalid 票券缺少、格式錯誤、偽造、已使用或已過期，或票券所屬商家已不符合連線條件。
	ErrWSTicketInvalid = apierrors.New(http.StatusUnauthorized, "連線票券無效或已過期")
	// ErrWSUnavailable 票券儲存（Redis）未設定或暫時無法使用。
	ErrWSUnavailable = apierrors.New(http.StatusServiceUnavailable, "即時通知暫不可用")
)

// WSTicket 簽發給商家後台的一次性 WebSocket 連線票券。
type WSTicket struct {
	Ticket    string
	ExpiresIn int64
}

// WSSession 已兌換票券的連線身分。AppUserID 一律取自 DB 的 merchants.app_user_id，作為連線的推播對象。
type WSSession struct {
	MerchantID   int64
	AppUserID    int64
	TokenVersion int64
	// ExpiresAt 簽發票券時商家 JWT 的到期時間；連線不可存活超過此時間。
	ExpiresAt time.Time
}

// WSTicketService 商家後台 WebSocket 連線票券：以商家 JWT 換取短效一次性票券，連線時以票券兌換身分並以 DB 現況驗證，
// 連線期間定期重查。商家 JWT 不放進 WebSocket 網址。
type WSTicketService interface {
	// Enabled 商家設定是否有效。
	Enabled() bool
	// Issue 為已通過商家授權的 token 簽發票券；Redis 只存票券的雜湊與 merchantId、tokenVersion、JWT exp，TTL 30 秒。
	// token 須與 session 為同一組（簽章、mid、tv、platform 相符）且尚未過期。Redis 未設定或失敗時回 ErrWSUnavailable。
	Issue(ctx context.Context, session Session, token string) (*WSTicket, error)
	// Redeem 以 GETDEL 取出並刪除票券（單次使用），再以 DB 現況驗證：商家存在、未停權、token_version 相符、狀態為正常、JWT 未過期。
	Redeem(ctx context.Context, ticket string) (*WSSession, error)
	// Recheck 連線期間重查 Redeem 的 DB 條件與 JWT 到期時間；不符回 ErrSessionInvalid，查詢失敗回 ErrInternal。
	Recheck(ctx context.Context, s WSSession) error
}

// wsTicketStore 票券儲存；*rdb.Client 即符合。
type wsTicketStore interface {
	Set(ctx context.Context, key, val string, ttl time.Duration) error
	GetDel(ctx context.Context, key string) (string, bool, error)
}

type wsTicketClaims struct {
	MerchantID   int64 `json:"mid"`
	TokenVersion int64 `json:"tv"`
	ExpiresAt    int64 `json:"exp"`
}

type wsTicketService struct {
	settings config.MerchantSettings
	repo     merchantrepo.MerchantRepository
	store    wsTicketStore
	now      func() time.Time
}

// NewWSTicketService 建立票券服務。rdbClient 為 nil（未設定 Redis）時簽發與兌換票券皆回 503。
func NewWSTicketService(settings config.MerchantSettings, repo merchantrepo.MerchantRepository, rdbClient *rdb.Client) WSTicketService {
	return NewWSTicketServiceWithClock(settings, repo, rdbClient, time.Now)
}

// NewWSTicketServiceWithClock 供測試注入時間（用於判斷 JWT 到期）。
func NewWSTicketServiceWithClock(settings config.MerchantSettings, repo merchantrepo.MerchantRepository, rdbClient *rdb.Client, now func() time.Time) WSTicketService {
	var store wsTicketStore
	if rdbClient != nil {
		store = rdbClient
	}
	return newWSTicketService(settings, repo, store, now)
}

func newWSTicketService(settings config.MerchantSettings, repo merchantrepo.MerchantRepository, store wsTicketStore, now func() time.Time) *wsTicketService {
	return &wsTicketService{settings: settings, repo: repo, store: store, now: now}
}

func (s *wsTicketService) Enabled() bool {
	return s.settings.Enabled
}

func (s *wsTicketService) Issue(ctx context.Context, session Session, token string) (*WSTicket, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	expiresAt, err := s.tokenExpiry(token, session)
	if err != nil {
		return nil, err
	}
	if !s.now().Before(expiresAt) {
		return nil, ErrSessionInvalid
	}
	if s.store == nil {
		return nil, ErrWSUnavailable
	}
	raw := make([]byte, wsTicketBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	ticket := base64.RawURLEncoding.EncodeToString(raw)
	value, err := json.Marshal(wsTicketClaims{MerchantID: session.MerchantID, TokenVersion: session.TokenVersion, ExpiresAt: expiresAt.Unix()})
	if err != nil {
		return nil, err
	}
	if err := s.store.Set(ctx, wsTicketKey(ticket), string(value), WSTicketTTL); err != nil {
		logx.WithContext(ctx).Errorf("[merchant-ws] store ticket for merchant %d failed: %v", session.MerchantID, err)
		return nil, ErrWSUnavailable
	}
	return &WSTicket{Ticket: ticket, ExpiresIn: int64(WSTicketTTL / time.Second)}, nil
}

func (s *wsTicketService) Redeem(ctx context.Context, ticket string) (*WSSession, error) {
	if !s.settings.Enabled {
		return nil, ErrMerchantUnavailable
	}
	if !validWSTicket(ticket) {
		return nil, ErrWSTicketInvalid
	}
	if s.store == nil {
		return nil, ErrWSUnavailable
	}
	value, found, err := s.store.GetDel(ctx, wsTicketKey(ticket))
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-ws] redeem ticket failed: %v", err)
		return nil, ErrWSUnavailable
	}
	if !found {
		return nil, ErrWSTicketInvalid
	}
	var claims wsTicketClaims
	if err := json.Unmarshal([]byte(value), &claims); err != nil || claims.MerchantID <= 0 {
		return nil, ErrWSTicketInvalid
	}
	session := WSSession{
		MerchantID:   claims.MerchantID,
		TokenVersion: claims.TokenVersion,
		ExpiresAt:    time.Unix(claims.ExpiresAt, 0),
	}
	m, err := s.eligibleMerchant(ctx, session)
	if errors.Is(err, ErrSessionInvalid) {
		return nil, ErrWSTicketInvalid
	}
	if err != nil {
		return nil, err
	}
	session.AppUserID = m.AppUserID
	return &session, nil
}

func (s *wsTicketService) Recheck(ctx context.Context, session WSSession) error {
	if !s.settings.Enabled {
		return ErrMerchantUnavailable
	}
	m, err := s.eligibleMerchant(ctx, session)
	if err != nil {
		return err
	}
	if m.AppUserID != session.AppUserID {
		return ErrSessionInvalid
	}
	return nil
}

// eligibleMerchant 以 DB 現況確認連線條件：JWT 未過期、商家存在、未停權、token_version 相符、狀態為正常。
func (s *wsTicketService) eligibleMerchant(ctx context.Context, session WSSession) (*entity.Merchant, error) {
	if !s.now().Before(session.ExpiresAt) {
		return nil, ErrSessionInvalid
	}
	m, err := s.repo.FindByID(ctx, session.MerchantID)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[merchant-ws] find merchant %d failed: %v", session.MerchantID, err)
		return nil, apierrors.ErrInternal
	}
	if err := checkSession(m, Session{MerchantID: session.MerchantID, TokenVersion: session.TokenVersion}); err != nil {
		return nil, err
	}
	if m.Status != entity.MerchantStatusActive || m.AppUserID <= 0 {
		return nil, ErrSessionInvalid
	}
	return m, nil
}

// tokenExpiry 重新驗證商家 JWT 簽章（僅 HS256）並取出 exp；mid、tv、platform 須與授權中介層放入的 session 相同。
func (s *wsTicketService) tokenExpiry(tokenStr string, session Session) (time.Time, error) {
	if tokenStr == "" || session.Platform != TokenPlatform {
		return time.Time{}, ErrSessionInvalid
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithJSONNumber())
	token, err := parser.Parse(tokenStr, func(*jwt.Token) (interface{}, error) {
		return []byte(s.settings.AccessSecret), nil
	})
	if err != nil || !token.Valid {
		return time.Time{}, ErrSessionInvalid
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return time.Time{}, ErrSessionInvalid
	}
	exp, okExp := int64Claim(claims["exp"])
	mid, okMid := int64Claim(claims[ClaimMerchantID])
	version, okVersion := int64Claim(claims[ClaimTokenVersion])
	platform, _ := claims[ClaimPlatform].(string)
	if !okExp || !okMid || !okVersion || mid != session.MerchantID || version != session.TokenVersion || platform != session.Platform {
		return time.Time{}, ErrSessionInvalid
	}
	return time.Unix(exp, 0), nil
}

// validWSTicket 票券須為 32 位元組的標準 base64url（無補位）編碼；格式不符時不查 Redis。
func validWSTicket(ticket string) bool {
	if len(ticket) != base64.RawURLEncoding.EncodedLen(wsTicketBytes) {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(ticket)
	return err == nil && len(raw) == wsTicketBytes
}

func wsTicketKey(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return wsTicketKeyPrefix + hex.EncodeToString(sum[:])
}
