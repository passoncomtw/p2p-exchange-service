package userrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

const uniqueViolationCode = "23505"

// ErrPhoneTaken 手機號碼已被註冊（phone 或作為 username 的同一號碼違反唯一約束）。
var ErrPhoneTaken = errors.New("userrepo: phone already registered")

type UserRepository interface {
	// FindByUsername 依帳號名精確比對；查無資料時回傳 sqlx.ErrNotFound。
	FindByUsername(ctx context.Context, username string) (*entity.AppUser, error)
	// FindByPhone 依正規化後的手機號碼（09 開頭 10 碼）精確比對 phone 欄位；查無資料時回傳 sqlx.ErrNotFound。
	FindByPhone(ctx context.Context, phone string) (*entity.AppUser, error)
	GetPushToken(ctx context.Context, userID int64) (string, error)
	// Transact 以單一 DB 交易執行 fn。
	Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error
	// CreateWithPhoneInTx 在交易內以手機號碼建立 App 使用者：username 與 phone 皆為呼叫端已正規化的號碼。
	// passwordHash 必須是呼叫端已雜湊過的密碼，本方法不做任何雜湊或明文處理。
	// 號碼已存在（含並發註冊）時回傳 ErrPhoneTaken。
	CreateWithPhoneInTx(ctx context.Context, session sqlx.Session, phone, passwordHash string, termsAgreedAt time.Time) (*entity.AppUser, error)
	// UpdatePushToken 將 Expo 推播 token 綁定到指定使用者，並在同一交易內解除其他使用者對同一 token 的綁定，
	// 確保一台裝置同時只會收到一個帳號的推播（換帳號登入後，前一個帳號的通知不再送達該裝置）。
	UpdatePushToken(ctx context.Context, userID int64, token string) error
	// FindByID 依主鍵查詢使用者；查無資料時回傳 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.AppUser, error)
	// FindMemberByID 依主鍵查詢 App 會員（不含商家專屬帳號）；查無資料或為商家帳號時回傳 sqlx.ErrNotFound。
	FindMemberByID(ctx context.Context, id int64) (*entity.AppUser, error)
	// List 分頁查詢 App 會員（不含商家專屬帳號），keyword 非空時比對 username / email（不分大小寫的模糊比對）。
	List(ctx context.Context, keyword string, limit, offset int64) ([]*entity.AppUser, error)
	// Count 回傳與 List 相同過濾條件下的總筆數。
	Count(ctx context.Context, keyword string) (int64, error)
	// MemberOrderStats 回傳指定會員的完成訂單數與台北時間今日取消次數，鍵為會員 ID；沒有訂單的會員為 0。
	// 完成訂單數：身為買方或賣方且狀態為 completed。今日取消次數與下單限制使用同一個口徑：
	// 身為吃單者、由本人取消或付款逾時的訂單，以 cancelled_at 的台北日期判斷；對方取消與營運強制取消不計。
	MemberOrderStats(ctx context.Context, ids []int64) (map[int64]MemberOrderStats, error)
}

// MemberOrderStats 會員的訂單統計。
type MemberOrderStats struct {
	UserID          int64 `db:"id"`
	CompletedOrders int64 `db:"completed_orders"`
	CancelledToday  int64 `db:"cancelled_today"`
}

// defaultMemberPageSize List 未指定（或給了非正數）limit 時的預設分頁筆數。
const defaultMemberPageSize = 10

type userRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) GetPushToken(ctx context.Context, userID int64) (string, error) {
	var token string
	err := r.db.QueryRowCtx(ctx, &token,
		`SELECT COALESCE(expo_push_token, '') FROM app_users WHERE id = $1`,
		userID,
	)
	return token, err
}

// userColumns 使用者查詢的共用欄位清單。
const userColumns = `id, username, password_hash, email, phone, terms_agreed_at, expo_push_token, created_at, updated_at,
	order_suspended_at, order_suspend_reason, order_suspended_by`

// keywordFilter 關鍵字過濾條件：keyword 為空字串時不過濾。
// 關鍵字一律以查詢參數傳入（不做字串拼接），避免 SQL injection；
// $1 明確標註 ::text，避免 PostgreSQL 在與空字串比較時無法推導參數型別。
const keywordFilter = `WHERE ($1::text = '' OR username ILIKE '%' || $1::text || '%' OR email ILIKE '%' || $1::text || '%')`

// notMerchantFilter 排除商家專屬的 app_users 列（商家由營運的商家管理處理，不列入會員）。
const notMerchantFilter = ` AND NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = app_users.id)`

func (r *userRepository) FindByID(ctx context.Context, id int64) (*entity.AppUser, error) {
	var user entity.AppUser
	err := r.db.QueryRowCtx(ctx, &user,
		`SELECT `+userColumns+` FROM app_users WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) FindMemberByID(ctx context.Context, id int64) (*entity.AppUser, error) {
	var user entity.AppUser
	err := r.db.QueryRowCtx(ctx, &user,
		`SELECT `+userColumns+` FROM app_users WHERE id = $1`+notMerchantFilter,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) List(ctx context.Context, keyword string, limit, offset int64) ([]*entity.AppUser, error) {
	if limit <= 0 {
		limit = defaultMemberPageSize
	}
	if offset < 0 {
		offset = 0
	}

	var rows []*entity.AppUser
	err := r.db.QueryRowsCtx(ctx, &rows,
		fmt.Sprintf(`SELECT %s FROM app_users %s%s ORDER BY id DESC LIMIT $2 OFFSET $3`, userColumns, keywordFilter, notMerchantFilter),
		keyword, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *userRepository) Count(ctx context.Context, keyword string) (int64, error) {
	var count int64
	err := r.db.QueryRowCtx(ctx, &count,
		`SELECT COUNT(*) FROM app_users `+keywordFilter+notMerchantFilter,
		keyword,
	)
	return count, err
}

func (r *userRepository) Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error {
	return r.db.TransactCtx(ctx, fn)
}

func (r *userRepository) CreateWithPhoneInTx(ctx context.Context, session sqlx.Session, phone, passwordHash string, termsAgreedAt time.Time) (*entity.AppUser, error) {
	var user entity.AppUser
	err := session.QueryRowCtx(ctx, &user,
		`INSERT INTO app_users (username, phone, password_hash, terms_agreed_at)
		 VALUES ($1, $1, $2, $3)
		 RETURNING `+userColumns,
		phone, passwordHash, termsAgreedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode &&
		(pgErr.ConstraintName == "app_users_phone_key" || pgErr.ConstraintName == "app_users_username_key") {
		return nil, ErrPhoneTaken
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) UpdatePushToken(ctx context.Context, userID int64, token string) error {
	return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 以 token 為鍵的交易級 advisory lock：同一 token 的並發註冊依序執行，
		// 後到的交易在 READ COMMITTED 下會看到先到者已提交的結果，確保最後只剩一位持有者。
		if _, err := session.ExecCtx(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, token); err != nil {
			return err
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE app_users SET expo_push_token = NULL, updated_at = NOW() WHERE expo_push_token = $1 AND id <> $2`,
			token, userID,
		); err != nil {
			return err
		}
		_, err := session.ExecCtx(ctx,
			`UPDATE app_users SET expo_push_token = $1, updated_at = NOW() WHERE id = $2`,
			token, userID,
		)
		return err
	})
}

func (r *userRepository) FindByPhone(ctx context.Context, phone string) (*entity.AppUser, error) {
	var user entity.AppUser
	err := r.db.QueryRowCtx(ctx, &user,
		`SELECT `+userColumns+` FROM app_users WHERE phone = $1`,
		phone,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) FindByUsername(ctx context.Context, username string) (*entity.AppUser, error) {
	var user entity.AppUser
	err := r.db.QueryRowCtx(ctx, &user,
		`SELECT `+userColumns+` FROM app_users WHERE username = $1`,
		username,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) MemberOrderStats(ctx context.Context, ids []int64) (map[int64]MemberOrderStats, error) {
	stats := make(map[int64]MemberOrderStats, len(ids))
	if len(ids) == 0 {
		return stats, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	var rows []MemberOrderStats
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT u.id,
		        (SELECT COUNT(*) FROM orders o WHERE o.status = 'completed' AND (o.buyer_id = u.id OR o.seller_id = u.id)) AS completed_orders,
		        (SELECT COUNT(*) FROM orders o
		          WHERE ((o.status = 'cancelled' AND o.cancelled_by_user_id = u.id) OR o.status = 'timeout')
		            AND ((o.listing_type = 'sell' AND o.buyer_id = u.id) OR (o.listing_type = 'buy' AND o.seller_id = u.id))
		            AND (o.cancelled_at AT TIME ZONE 'Asia/Taipei')::date = (NOW() AT TIME ZONE 'Asia/Taipei')::date) AS cancelled_today
		 FROM app_users u WHERE u.id IN (`+strings.Join(placeholders, ", ")+`)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		stats[row.UserID] = row
	}
	return stats, nil
}
