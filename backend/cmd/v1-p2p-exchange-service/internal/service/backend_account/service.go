// Package backend_account_service 提供後台管理員帳號管理與「我的」資料。
//
// 操作人（actorID）一律由 handler 從已驗證的 Backend JWT 取得，不接受 request body 指定。
// 臨時密碼只出現在回應中一次，不寫入任何 log。
package backend_account_service

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	backend_auth_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_auth"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/backend_permission"
	apierrors "p2p-exchange/internal/errors"
)

const (
	recentLoginLimit = 10
	maxNameRunes     = 100
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._@-]{3,50}$`)

var (
	ErrInvalidUsername  = apierrors.New(http.StatusBadRequest, "帳號需為 3 至 50 個英數字或 . _ @ -")
	ErrNameRequired     = apierrors.New(http.StatusBadRequest, "請輸入姓名")
	ErrNameTooLong      = apierrors.New(http.StatusBadRequest, "姓名不可超過 100 個字元")
	ErrInvalidRole      = apierrors.New(http.StatusBadRequest, "角色不正確")
	ErrInvalidStatus    = apierrors.New(http.StatusBadRequest, "狀態不正確")
	ErrNothingToUpdate  = apierrors.New(http.StatusBadRequest, "請指定要變更的角色或狀態")
	ErrUsernameTaken    = apierrors.New(http.StatusConflict, "此帳號已存在")
	ErrAdminNotFound    = apierrors.New(http.StatusNotFound, "管理員不存在")
	ErrCannotModifySelf = apierrors.New(http.StatusBadRequest, "不可停用自己或變更自己的角色")
	ErrCannotResetSelf  = apierrors.New(http.StatusBadRequest, "請由「我的」頁修改自己的密碼")
	ErrLastSuper        = apierrors.New(http.StatusConflict, "至少需保留一位啟用中的超級管理員")
)

// UpdateAdminInput 變更管理員角色或狀態；空字串代表不變更。
type UpdateAdminInput struct {
	ActorID  int64
	TargetID int64
	Role     string
	Status   string
}

type BackendAccountService interface {
	// Me 回傳 uid 本人的資料與最近登入紀錄（只限自己）。
	Me(ctx context.Context, uid int64) (*backend_interface.MeResponse, error)
	ListAdmins(ctx context.Context) (*backend_interface.ListAdminsResponse, error)
	CreateAdmin(ctx context.Context, actorID int64, req backend_interface.CreateAdminRequest) (*backend_interface.TemporaryPasswordResponse, error)
	// UpdateAdmin 變更角色或狀態並撤銷該帳號既有 token。
	// 交易內鎖定所有啟用中的超級管理員，保證至少保留一位，並確認操作人此刻仍是啟用中的超級管理員。
	UpdateAdmin(ctx context.Context, in UpdateAdminInput) error
	// ResetPassword 產生臨時密碼、標記須改密碼並撤銷該帳號既有 token。
	ResetPassword(ctx context.Context, actorID, targetID int64) (*backend_interface.TemporaryPasswordResponse, error)
}

type backendAccountService struct {
	repo backenduserrepo.BackendUserRepository
}

func New(repo backenduserrepo.BackendUserRepository) BackendAccountService {
	return &backendAccountService{repo: repo}
}

func (s *backendAccountService) Me(ctx context.Context, uid int64) (*backend_interface.MeResponse, error) {
	user, err := s.repo.FindByID(ctx, uid)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, apierrors.ErrUnauthorized
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] find me %d failed: %v", uid, err)
		return nil, apierrors.ErrInternal
	}
	logs, err := s.repo.ListLoginLogs(ctx, uid, recentLoginLimit)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] list login logs %d failed: %v", uid, err)
		return nil, apierrors.ErrInternal
	}
	records := make([]backend_interface.LoginRecord, 0, len(logs))
	for _, l := range logs {
		records = append(records, backend_interface.LoginRecord{
			Time:      formatTime(l.CreatedAt),
			Success:   l.Success,
			IP:        l.IP,
			UserAgent: l.UserAgent,
		})
	}
	return &backend_interface.MeResponse{
		ID:                 user.ID,
		Username:           user.Username,
		Name:               user.Name,
		Role:               user.Role,
		MustChangePassword: user.MustChangePassword,
		RecentLogins:       records,
	}, nil
}

func (s *backendAccountService) ListAdmins(ctx context.Context) (*backend_interface.ListAdminsResponse, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] list admins failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.AdminItem, 0, len(rows))
	for _, r := range rows {
		item := backend_interface.AdminItem{
			ID:                 r.ID,
			Username:           r.Username,
			Name:               r.Name,
			Role:               r.Role,
			Status:             r.Status,
			MustChangePassword: r.MustChangePassword,
			CreatedAt:          formatTime(r.CreatedAt),
		}
		if r.LastLoginAt.Valid {
			last := formatTime(r.LastLoginAt.Time)
			item.LastLoginAt = &last
		}
		items = append(items, item)
	}
	return &backend_interface.ListAdminsResponse{List: items}, nil
}

func (s *backendAccountService) CreateAdmin(ctx context.Context, actorID int64, req backend_interface.CreateAdminRequest) (*backend_interface.TemporaryPasswordResponse, error) {
	username := strings.TrimSpace(req.Username)
	name := strings.TrimSpace(req.Name)
	if !usernamePattern.MatchString(username) {
		return nil, ErrInvalidUsername
	}
	if err := validateName(name); err != nil {
		return nil, err
	}
	if !backend_permission.IsValidRole(req.Role) {
		return nil, ErrInvalidRole
	}

	tempPassword, hash, err := newTemporaryPassword()
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] generate temporary password failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	id, err := s.repo.Create(ctx, &entity.BackendUser{
		Username:           username,
		Name:               name,
		PasswordHash:       hash,
		Role:               req.Role,
		Status:             entity.BackendUserStatusActive,
		MustChangePassword: true,
	})
	if errors.Is(err, backenduserrepo.ErrUsernameTaken) {
		return nil, ErrUsernameTaken
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] create admin failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-admin] operator=%d action=create_admin target=%d role=%s", actorID, id, req.Role)
	return &backend_interface.TemporaryPasswordResponse{ID: id, Username: username, TemporaryPassword: tempPassword}, nil
}

func (s *backendAccountService) UpdateAdmin(ctx context.Context, in UpdateAdminInput) error {
	if in.Role == "" && in.Status == "" {
		return ErrNothingToUpdate
	}
	if in.Role != "" && !backend_permission.IsValidRole(in.Role) {
		return ErrInvalidRole
	}
	if in.Status != "" && in.Status != entity.BackendUserStatusActive && in.Status != entity.BackendUserStatusDisabled {
		return ErrInvalidStatus
	}

	var updated *entity.BackendUser
	err := s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 固定先鎖「啟用中的超級管理員」集合（依 ID 排序），再鎖目標列，避免交叉操作死結。
		activeSupers, err := s.repo.LockActiveSupersInTx(ctx, session)
		if err != nil {
			return err
		}
		// 操作人可能在本請求通過授權後才被其他人降級或停用；以鎖定後的現況為準。
		if !slices.Contains(activeSupers, in.ActorID) {
			return apierrors.ErrForbidden
		}

		target, err := s.repo.FindByIDForUpdateInTx(ctx, session, in.TargetID)
		if errors.Is(err, sqlx.ErrNotFound) {
			return ErrAdminNotFound
		}
		if err != nil {
			return err
		}

		newRole, newStatus := target.Role, target.Status
		if in.Role != "" {
			newRole = in.Role
		}
		if in.Status != "" {
			newStatus = in.Status
		}
		if newRole == target.Role && newStatus == target.Status {
			updated = target
			return nil
		}
		if target.ID == in.ActorID {
			return ErrCannotModifySelf
		}

		wasActiveSuper := target.Role == string(backend_permission.RoleSuper) && target.IsActive()
		staysActiveSuper := newRole == string(backend_permission.RoleSuper) && newStatus == entity.BackendUserStatusActive
		if wasActiveSuper && !staysActiveSuper && len(activeSupers) <= 1 {
			return ErrLastSuper
		}

		if err := s.repo.UpdateAccessInTx(ctx, session, target.ID, newRole, newStatus); err != nil {
			return err
		}
		target.Role, target.Status = newRole, newStatus
		updated = target
		return nil
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return err
		}
		logx.WithContext(ctx).Errorf("[backend-admin] update admin %d failed: %v", in.TargetID, err)
		return apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-admin] operator=%d action=update_admin target=%d role=%s status=%s",
		in.ActorID, updated.ID, updated.Role, updated.Status)
	return nil
}

func (s *backendAccountService) ResetPassword(ctx context.Context, actorID, targetID int64) (*backend_interface.TemporaryPasswordResponse, error) {
	if actorID == targetID {
		return nil, ErrCannotResetSelf
	}
	tempPassword, hash, err := newTemporaryPassword()
	if err != nil {
		logx.WithContext(ctx).Errorf("[backend-admin] generate temporary password failed: %v", err)
		return nil, apierrors.ErrInternal
	}

	var target *entity.BackendUser
	err = s.repo.Transact(ctx, func(ctx context.Context, session sqlx.Session) error {
		found, err := s.repo.FindByIDForUpdateInTx(ctx, session, targetID)
		if errors.Is(err, sqlx.ErrNotFound) {
			return ErrAdminNotFound
		}
		if err != nil {
			return err
		}
		target = found
		return s.repo.UpdatePasswordInTx(ctx, session, targetID, hash, true)
	})
	if err != nil {
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		logx.WithContext(ctx).Errorf("[backend-admin] reset password %d failed: %v", targetID, err)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[backend-admin] operator=%d action=reset_password target=%d", actorID, targetID)
	return &backend_interface.TemporaryPasswordResponse{ID: target.ID, Username: target.Username, TemporaryPassword: tempPassword}, nil
}

func validateName(name string) error {
	if name == "" {
		return ErrNameRequired
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return ErrNameTooLong
	}
	return nil
}

func newTemporaryPassword() (plain, hash string, err error) {
	plain, err = backend_auth_service.GenerateTemporaryPassword()
	if err != nil {
		return "", "", err
	}
	hash, err = backend_auth_service.HashPassword(plain)
	if err != nil {
		return "", "", err
	}
	return plain, hash, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
