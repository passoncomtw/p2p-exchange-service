package backend_account_service

import (
	"context"
	"errors"
	"testing"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	backenduserrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/backend_user"
	apierrors "p2p-exchange/internal/errors"
)

// fakeRepo 以記憶體模擬交易內的操作；Transact 直接執行 fn（不模擬鎖）。
type fakeRepo struct {
	backenduserrepo.BackendUserRepository
	users          map[int64]*entity.BackendUser
	activeSupers   []int64 // nil 時依 users 計算
	accessUpdates  int
	passwordResets int
	created        *entity.BackendUser
}

func (f *fakeRepo) Transact(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return fn(ctx, nil)
}

func (f *fakeRepo) LockActiveSupersInTx(context.Context, sqlx.Session) ([]int64, error) {
	if f.activeSupers != nil {
		return f.activeSupers, nil
	}
	var ids []int64
	for id, u := range f.users {
		if u.Role == "super" && u.Status == "active" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (f *fakeRepo) FindByIDForUpdateInTx(_ context.Context, _ sqlx.Session, id int64) (*entity.BackendUser, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	copied := *u
	return &copied, nil
}

func (f *fakeRepo) UpdateAccessInTx(_ context.Context, _ sqlx.Session, id int64, role, status string) error {
	f.accessUpdates++
	f.users[id].Role, f.users[id].Status = role, status
	f.users[id].TokenVersion++
	return nil
}

func (f *fakeRepo) UpdatePasswordInTx(_ context.Context, _ sqlx.Session, id int64, hash string, mustChange bool) error {
	f.passwordResets++
	f.users[id].PasswordHash, f.users[id].MustChangePassword = hash, mustChange
	f.users[id].TokenVersion++
	return nil
}

func (f *fakeRepo) Create(_ context.Context, u *entity.BackendUser) (int64, error) {
	for _, existing := range f.users {
		if existing.Username == u.Username {
			return 0, backenduserrepo.ErrUsernameTaken
		}
	}
	f.created = u
	return 99, nil
}

func newRepo() *fakeRepo {
	return &fakeRepo{users: map[int64]*entity.BackendUser{
		1: {ID: 1, Username: "super1", Role: "super", Status: "active"},
		2: {ID: 2, Username: "super2", Role: "super", Status: "active"},
		3: {ID: 3, Username: "cs1", Role: "cs", Status: "active"},
	}}
}

func TestUpdateAdminRejectsSelfDisableOrDemote(t *testing.T) {
	repo := newRepo()
	svc := New(repo)
	for _, in := range []UpdateAdminInput{
		{ActorID: 1, TargetID: 1, Status: "disabled"},
		{ActorID: 1, TargetID: 1, Role: "cs"},
	} {
		if err := svc.UpdateAdmin(context.Background(), in); !errors.Is(err, ErrCannotModifySelf) {
			t.Fatalf("%+v: got %v, want ErrCannotModifySelf", in, err)
		}
	}
	if repo.accessUpdates != 0 {
		t.Fatal("no update must be written")
	}
}

func TestUpdateAdminRevokesTargetTokens(t *testing.T) {
	repo := newRepo()
	svc := New(repo)
	if err := svc.UpdateAdmin(context.Background(), UpdateAdminInput{ActorID: 1, TargetID: 3, Role: "finance"}); err != nil {
		t.Fatal(err)
	}
	if repo.users[3].Role != "finance" || repo.users[3].TokenVersion != 1 {
		t.Fatalf("expected role change with token version bump, got %+v", repo.users[3])
	}
	if err := svc.UpdateAdmin(context.Background(), UpdateAdminInput{ActorID: 1, TargetID: 3, Status: "disabled"}); err != nil {
		t.Fatal(err)
	}
	if repo.users[3].Status != "disabled" || repo.users[3].TokenVersion != 2 {
		t.Fatalf("expected disable with token version bump, got %+v", repo.users[3])
	}
}

// TestUpdateAdminActorMustStillBeActiveSuper 操作人在請求期間已被降級或停用（鎖定後不在啟用中超級管理員集合）時拒絕。
func TestUpdateAdminActorMustStillBeActiveSuper(t *testing.T) {
	repo := newRepo()
	repo.activeSupers = []int64{2}
	svc := New(repo)
	err := svc.UpdateAdmin(context.Background(), UpdateAdminInput{ActorID: 1, TargetID: 2, Status: "disabled"})
	if !errors.Is(err, apierrors.ErrForbidden) {
		t.Fatalf("got %v, want ErrForbidden", err)
	}
}

// TestUpdateAdminKeepsLastActiveSuper 鎖定後的啟用中超級管理員只剩一位時，不可再降級或停用任何超級管理員。
// 正常流程中操作人本人也在集合內，此檢查為防禦性保護；以替身直接給定鎖定結果驗證判斷本身。
func TestUpdateAdminKeepsLastActiveSuper(t *testing.T) {
	repo := newRepo()
	repo.activeSupers = []int64{1}
	svc := New(repo)
	for _, in := range []UpdateAdminInput{
		{ActorID: 1, TargetID: 2, Status: "disabled"},
		{ActorID: 1, TargetID: 2, Role: "finance"},
	} {
		if err := svc.UpdateAdmin(context.Background(), in); !errors.Is(err, ErrLastSuper) {
			t.Fatalf("%+v: got %v, want ErrLastSuper", in, err)
		}
	}
	if repo.accessUpdates != 0 {
		t.Fatal("no update must be written")
	}
}

func TestUpdateAdminValidation(t *testing.T) {
	svc := New(newRepo())
	cases := []struct {
		in   UpdateAdminInput
		want error
	}{
		{UpdateAdminInput{ActorID: 1, TargetID: 3}, ErrNothingToUpdate},
		{UpdateAdminInput{ActorID: 1, TargetID: 3, Role: "admin"}, ErrInvalidRole},
		{UpdateAdminInput{ActorID: 1, TargetID: 3, Status: "deleted"}, ErrInvalidStatus},
		{UpdateAdminInput{ActorID: 1, TargetID: 404, Status: "disabled"}, ErrAdminNotFound},
	}
	for _, tc := range cases {
		if err := svc.UpdateAdmin(context.Background(), tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%+v: got %v, want %v", tc.in, err, tc.want)
		}
	}
}

func TestResetPassword(t *testing.T) {
	repo := newRepo()
	svc := New(repo)
	if _, err := svc.ResetPassword(context.Background(), 1, 1); !errors.Is(err, ErrCannotResetSelf) {
		t.Fatalf("got %v, want ErrCannotResetSelf", err)
	}
	out, err := svc.ResetPassword(context.Background(), 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if out.TemporaryPassword == "" || !repo.users[3].MustChangePassword || repo.users[3].TokenVersion != 1 {
		t.Fatalf("expected temporary password, must-change flag and revocation, got %+v / %+v", out, repo.users[3])
	}
	if repo.users[3].PasswordHash == out.TemporaryPassword {
		t.Fatal("password must be stored hashed")
	}
}

func TestCreateAdmin(t *testing.T) {
	repo := newRepo()
	svc := New(repo)
	invalid := []struct {
		req  backend_interface.CreateAdminRequest
		want error
	}{
		{backend_interface.CreateAdminRequest{Username: "ab", Name: "n", Role: "cs"}, ErrInvalidUsername},
		{backend_interface.CreateAdminRequest{Username: "has space", Name: "n", Role: "cs"}, ErrInvalidUsername},
		{backend_interface.CreateAdminRequest{Username: "cs002", Name: "  ", Role: "cs"}, ErrNameRequired},
		{backend_interface.CreateAdminRequest{Username: "cs002", Name: "n", Role: "admin"}, ErrInvalidRole},
		{backend_interface.CreateAdminRequest{Username: "cs1", Name: "n", Role: "cs"}, ErrUsernameTaken},
	}
	for _, tc := range invalid {
		if _, err := svc.CreateAdmin(context.Background(), 1, tc.req); !errors.Is(err, tc.want) {
			t.Errorf("%+v: got %v, want %v", tc.req, err, tc.want)
		}
	}

	out, err := svc.CreateAdmin(context.Background(), 1, backend_interface.CreateAdminRequest{Username: " cs002 ", Name: " 客服二號 ", Role: "cs"})
	if err != nil {
		t.Fatal(err)
	}
	if out.TemporaryPassword == "" || repo.created.Username != "cs002" || repo.created.Name != "客服二號" ||
		!repo.created.MustChangePassword || repo.created.Status != "active" || repo.created.PasswordHash == out.TemporaryPassword {
		t.Fatalf("unexpected create result %+v / %+v", out, repo.created)
	}
}
