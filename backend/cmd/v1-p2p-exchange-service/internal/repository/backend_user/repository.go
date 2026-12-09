package backenduserrepo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// uniqueViolationCode PostgreSQL unique_violation 的 SQLSTATE。
const uniqueViolationCode = "23505"

// ErrUsernameTaken 新增管理員時帳號已存在。
var ErrUsernameTaken = errors.New("backend user: username already exists")

// ErrVersionConflict 條件式更新時 token_version 已被其他請求改變（0 列受影響）。
var ErrVersionConflict = errors.New("backend user: token version changed")

const backendUserColumns = `id, username, name, password_hash, role, status, token_version, must_change_password`

type BackendUserRepository interface {
	// FindByUsername 依帳號查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByUsername(ctx context.Context, username string) (*entity.BackendUser, error)
	// FindByID 依主鍵查詢；查無資料時回傳 sqlx.ErrNotFound。
	FindByID(ctx context.Context, id int64) (*entity.BackendUser, error)
	// List 回傳全部管理員與最近一次成功登入時間。
	List(ctx context.Context) ([]entity.BackendUserSummary, error)
	// Create 新增管理員並回傳 ID；帳號重複時回傳 ErrUsernameTaken。
	Create(ctx context.Context, u *entity.BackendUser) (int64, error)
	// UpdatePassword 在 token_version 仍為 expectedVersion 時更新密碼並遞增 token_version，
	// 回傳新的 token_version；版本已變更時回傳 ErrVersionConflict。
	UpdatePassword(ctx context.Context, id, expectedVersion int64, passwordHash string, mustChange bool) (int64, error)

	// Transact 以單一 DB 交易執行 fn。
	Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error
	// LockActiveSupersInTx 依 ID 遞增順序鎖定所有啟用中的超級管理員並回傳其 ID。
	// 所有會影響「啟用中超級管理員」集合的交易都先取這組鎖，順序固定以避免死結。
	LockActiveSupersInTx(ctx context.Context, session sqlx.Session) ([]int64, error)
	// FindByIDForUpdateInTx 在交易內鎖定並讀取單一管理員；查無資料時回傳 sqlx.ErrNotFound。
	FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.BackendUser, error)
	// UpdateAccessInTx 更新角色與狀態並遞增 token_version。
	UpdateAccessInTx(ctx context.Context, session sqlx.Session, id int64, role, status string) error
	// UpdatePasswordInTx 更新密碼、須改密碼旗標並遞增 token_version。
	UpdatePasswordInTx(ctx context.Context, session sqlx.Session, id int64, passwordHash string, mustChange bool) error

	// InsertLoginLog 寫入一筆登入紀錄。
	InsertLoginLog(ctx context.Context, log *entity.BackendLoginLog) error
	// ListLoginLogs 依時間倒序回傳指定管理員最近的登入紀錄。
	ListLoginLogs(ctx context.Context, backendUserID int64, limit int64) ([]entity.BackendLoginLog, error)
}

type backendUserRepository struct {
	db sqlx.SqlConn
}

func New(db sqlx.SqlConn) BackendUserRepository {
	return &backendUserRepository{db: db}
}

func (r *backendUserRepository) FindByUsername(ctx context.Context, username string) (*entity.BackendUser, error) {
	var u entity.BackendUser
	err := r.db.QueryRowCtx(ctx, &u,
		`SELECT `+backendUserColumns+` FROM backend_users WHERE username = $1`,
		username,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *backendUserRepository) FindByID(ctx context.Context, id int64) (*entity.BackendUser, error) {
	var u entity.BackendUser
	err := r.db.QueryRowCtx(ctx, &u,
		`SELECT `+backendUserColumns+` FROM backend_users WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *backendUserRepository) List(ctx context.Context) ([]entity.BackendUserSummary, error) {
	var rows []entity.BackendUserSummary
	err := r.db.QueryRowsCtx(ctx, &rows, `
		SELECT u.id, u.username, u.name, u.role, u.status, u.must_change_password, u.created_at,
		       (SELECT MAX(l.created_at) FROM backend_login_logs l
		         WHERE l.backend_user_id = u.id AND l.success) AS last_login_at
		FROM backend_users u
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *backendUserRepository) Create(ctx context.Context, u *entity.BackendUser) (int64, error) {
	var id int64
	err := r.db.QueryRowCtx(ctx, &id, `
		INSERT INTO backend_users (username, name, password_hash, role, status, must_change_password)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		u.Username, u.Name, u.PasswordHash, u.Role, u.Status, u.MustChangePassword,
	)
	if isUniqueViolation(err) {
		return 0, ErrUsernameTaken
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *backendUserRepository) UpdatePassword(ctx context.Context, id, expectedVersion int64, passwordHash string, mustChange bool) (int64, error) {
	var newVersion int64
	err := r.db.QueryRowCtx(ctx, &newVersion, `
		UPDATE backend_users
		SET password_hash = $3, must_change_password = $4,
		    token_version = token_version + 1, updated_at = NOW()
		WHERE id = $1 AND token_version = $2
		RETURNING token_version`,
		id, expectedVersion, passwordHash, mustChange,
	)
	if errors.Is(err, sqlx.ErrNotFound) {
		return 0, ErrVersionConflict
	}
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

func (r *backendUserRepository) Transact(ctx context.Context, fn func(ctx context.Context, session sqlx.Session) error) error {
	return r.db.TransactCtx(ctx, fn)
}

func (r *backendUserRepository) LockActiveSupersInTx(ctx context.Context, session sqlx.Session) ([]int64, error) {
	var ids []int64
	err := session.QueryRowsCtx(ctx, &ids, `
		SELECT id FROM backend_users
		WHERE role = 'super' AND status = 'active'
		ORDER BY id
		FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *backendUserRepository) FindByIDForUpdateInTx(ctx context.Context, session sqlx.Session, id int64) (*entity.BackendUser, error) {
	var u entity.BackendUser
	err := session.QueryRowCtx(ctx, &u,
		`SELECT `+backendUserColumns+` FROM backend_users WHERE id = $1 FOR UPDATE`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *backendUserRepository) UpdateAccessInTx(ctx context.Context, session sqlx.Session, id int64, role, status string) error {
	_, err := session.ExecCtx(ctx, `
		UPDATE backend_users
		SET role = $2, status = $3, token_version = token_version + 1, updated_at = NOW()
		WHERE id = $1`,
		id, role, status,
	)
	return err
}

func (r *backendUserRepository) UpdatePasswordInTx(ctx context.Context, session sqlx.Session, id int64, passwordHash string, mustChange bool) error {
	_, err := session.ExecCtx(ctx, `
		UPDATE backend_users
		SET password_hash = $2, must_change_password = $3,
		    token_version = token_version + 1, updated_at = NOW()
		WHERE id = $1`,
		id, passwordHash, mustChange,
	)
	return err
}

func (r *backendUserRepository) InsertLoginLog(ctx context.Context, log *entity.BackendLoginLog) error {
	_, err := r.db.ExecCtx(ctx, `
		INSERT INTO backend_login_logs (backend_user_id, username, success, reason, ip, forwarded_for, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		log.BackendUserID, log.Username, log.Success, log.Reason, log.IP, log.ForwardedFor, log.UserAgent,
	)
	return err
}

func (r *backendUserRepository) ListLoginLogs(ctx context.Context, backendUserID int64, limit int64) ([]entity.BackendLoginLog, error) {
	var rows []entity.BackendLoginLog
	err := r.db.QueryRowsCtx(ctx, &rows, `
		SELECT id, backend_user_id, username, success, reason, ip, forwarded_for, user_agent, created_at
		FROM backend_login_logs
		WHERE backend_user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2`,
		backendUserID, limit,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// isUniqueViolation 判斷錯誤是否為 PostgreSQL 的 unique_violation。
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}
