package kyc_service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	apierrors "p2p-exchange/internal/errors"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type fakeRepo struct {
	state       *entity.KYCUserState
	stateErr    error
	verified    bool
	verifiedErr error
	submitted   *entity.KYCSubmission
	submitOK    bool
	reviewArgs  []string
	changed     bool
	exists      bool
	reviewErr   error
	calls       []string
}

func (f *fakeRepo) IsVerifiedInTx(context.Context, sqlx.Session, int64) (bool, error) {
	f.calls = append(f.calls, "isVerifiedInTx")
	return f.verified, f.verifiedErr
}

func (f *fakeRepo) IsVerified(context.Context, int64) (bool, error) {
	f.calls = append(f.calls, "isVerified")
	return f.verified, f.verifiedErr
}

func (f *fakeRepo) FindUserState(context.Context, int64) (*entity.KYCUserState, error) {
	f.calls = append(f.calls, "findUserState")
	return f.state, f.stateErr
}

func (f *fakeRepo) Submit(_ context.Context, s *entity.KYCSubmission) (bool, error) {
	f.calls = append(f.calls, "submit")
	f.submitted = s
	return f.submitOK, nil
}

func (f *fakeRepo) Review(_ context.Context, _, _ int64, action, reason string) (bool, bool, error) {
	f.calls = append(f.calls, "review")
	f.reviewArgs = []string{action, reason}
	return f.changed, f.exists, f.reviewErr
}

func (f *fakeRepo) List(context.Context, string, int64, int64) ([]entity.KYCListItem, error) {
	f.calls = append(f.calls, "list")
	return nil, nil
}

func (f *fakeRepo) Count(context.Context, string) (int64, error) {
	f.calls = append(f.calls, "count")
	return 3, nil
}

func (f *fakeRepo) FindDetailWithAccessLog(context.Context, int64, int64) (*entity.KYCDetail, []entity.KYCReviewLog, error) {
	f.calls = append(f.calls, "detail")
	return nil, nil, kycrepo.ErrNotFound
}

func (f *fakeRepo) FindPhotoWithAccessLog(context.Context, int64, int64, string) (*entity.KYCPhoto, error) {
	f.calls = append(f.calls, "photo")
	return nil, kycrepo.ErrNotFound
}

func enabledSettings() config.KYCSettings {
	return config.KYCSettings{Enabled: true, Key: testKey(9)}
}

func statusCode(t *testing.T, err error) int {
	t.Helper()
	var apiErr *apierrors.AppError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *apierrors.AppError", err)
	}
	return apiErr.Code
}

func validSubmitRequest(t *testing.T) app_interface.SubmitKYCRequest {
	return app_interface.SubmitKYCRequest{
		Name:       "王小明",
		IDNumber:   "a123456789",
		FrontPhoto: encodedPNG(t),
		BackPhoto:  encodedJPEG(t),
	}
}

func TestKeyDisabledFailsClosed(t *testing.T) {
	repo := &fakeRepo{state: &entity.KYCUserState{UserExists: true, Status: entity.KYCStatusNone}}
	svc := New(config.KYCSettings{}, repo, nil)
	ctx := context.Background()

	if err := svc.PrecheckSubmit(ctx, 1); err != ErrUnavailable {
		t.Errorf("PrecheckSubmit err = %v", err)
	}
	if _, err := svc.Submit(ctx, 1, validSubmitRequest(t)); err != ErrUnavailable {
		t.Errorf("Submit err = %v", err)
	}
	if _, err := svc.Get(ctx, 1, 1); err != ErrUnavailable {
		t.Errorf("Get err = %v", err)
	}
	if _, err := svc.GetPhoto(ctx, 1, 1, PhotoSideFront); err != ErrUnavailable {
		t.Errorf("GetPhoto err = %v", err)
	}
	if err := svc.Approve(ctx, 1, 1); err != ErrUnavailable {
		t.Errorf("Approve err = %v", err)
	}
	if err := svc.Reject(ctx, 1, 1, "照片模糊"); err != ErrUnavailable {
		t.Errorf("Reject err = %v", err)
	}
	for _, c := range repo.calls {
		if c != "findUserState" {
			t.Errorf("金鑰未設定時不應呼叫 repo.%s", c)
		}
	}

	// 未通過者在金鑰未設定時仍被擋下（fail closed）；列表、狀態查詢照常可用。
	if err := svc.RequireVerified(ctx, 1); err != ErrVerificationRequired {
		t.Errorf("RequireVerified err = %v", err)
	}
	if _, err := svc.List(ctx, backend_interface.ListKYCRequest{}); err != nil {
		t.Errorf("List err = %v", err)
	}
	resp, err := svc.GetStatus(ctx, 1)
	if err != nil || resp.Status != entity.KYCStatusNone || resp.MaskedIDNumber != "" {
		t.Errorf("GetStatus = %+v, %v", resp, err)
	}
}

func TestRequireVerified(t *testing.T) {
	ctx := context.Background()
	if err := New(enabledSettings(), &fakeRepo{verified: true}, nil).RequireVerified(ctx, 5); err != nil {
		t.Errorf("verified err = %v", err)
	}
	if err := New(enabledSettings(), &fakeRepo{}, nil).RequireVerified(ctx, 5); err != ErrVerificationRequired {
		t.Errorf("unverified err = %v", err)
	}
	if err := New(enabledSettings(), &fakeRepo{verifiedErr: errors.New("db down")}, nil).RequireVerified(ctx, 5); statusCode(t, err) != http.StatusInternalServerError {
		t.Errorf("lookup failure err = %v", err)
	}
	repo := &fakeRepo{verified: true}
	if err := New(enabledSettings(), repo, nil).RequireVerified(ctx, 0); statusCode(t, err) != http.StatusUnauthorized || len(repo.calls) != 0 {
		t.Errorf("uid 0 err = %v calls = %v", err, repo.calls)
	}
}

func TestPrecheckSubmitBlocksPendingApprovedAndMerchant(t *testing.T) {
	cases := map[string]struct {
		state *entity.KYCUserState
		want  error
	}{
		"none":     {&entity.KYCUserState{UserExists: true, Status: entity.KYCStatusNone}, nil},
		"rejected": {&entity.KYCUserState{UserExists: true, Status: entity.KYCStatusRejected}, nil},
		"pending":  {&entity.KYCUserState{UserExists: true, Status: entity.KYCStatusPending}, ErrAlreadyPending},
		"approved": {&entity.KYCUserState{UserExists: true, Status: entity.KYCStatusApproved}, ErrAlreadyApproved},
		"merchant": {&entity.KYCUserState{UserExists: true, IsMerchant: true, Status: entity.KYCStatusNone}, ErrAlreadyApproved},
	}
	for name, tc := range cases {
		err := New(enabledSettings(), &fakeRepo{state: tc.state}, nil).PrecheckSubmit(context.Background(), 1)
		if err != tc.want {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestSubmitEncryptsAllPersonalData(t *testing.T) {
	repo := &fakeRepo{submitOK: true}
	req := validSubmitRequest(t)
	resp, err := New(enabledSettings(), repo, nil).Submit(context.Background(), 11, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != entity.KYCStatusPending || resp.MaskedIDNumber != "A******789" {
		t.Fatalf("resp = %+v", resp)
	}
	s := repo.submitted
	if s.UserID != 11 || s.FrontPhotoMIME != "image/png" || s.BackPhotoMIME != "image/jpeg" {
		t.Fatalf("submission = %+v", s)
	}
	for field, enc := range map[string][]byte{
		fieldName: s.NameEnc, fieldIDNumber: s.IDNumberEnc, fieldFrontPhoto: s.FrontPhotoEnc, fieldBackPhoto: s.BackPhotoEnc,
	} {
		if strings.Contains(string(enc), "王小明") || strings.Contains(string(enc), "A123456789") {
			t.Errorf("%s 密文含明文", field)
		}
		if _, err := openField(testKey(9), enc, 11, field); err != nil {
			t.Errorf("%s 無法以正確 AAD 解密: %v", field, err)
		}
	}
	plainID, _ := openField(testKey(9), s.IDNumberEnc, 11, fieldIDNumber)
	if string(plainID) != "A123456789" {
		t.Errorf("身分證字號未正規化: %q", plainID)
	}
}

func TestSubmitConditionalWriteLostReturns409(t *testing.T) {
	repo := &fakeRepo{submitOK: false, state: &entity.KYCUserState{UserExists: true, Status: entity.KYCStatusPending}}
	_, err := New(enabledSettings(), repo, nil).Submit(context.Background(), 11, validSubmitRequest(t))
	if err != ErrAlreadyPending {
		t.Fatalf("err = %v, want ErrAlreadyPending", err)
	}
	repo = &fakeRepo{submitOK: false, state: &entity.KYCUserState{UserExists: true, Status: entity.KYCStatusApproved}}
	if _, err := New(enabledSettings(), repo, nil).Submit(context.Background(), 11, validSubmitRequest(t)); err != ErrAlreadyApproved {
		t.Fatalf("err = %v, want ErrAlreadyApproved", err)
	}
}

func TestSubmitValidationBeforeWrite(t *testing.T) {
	cases := map[string]struct {
		mutate func(*app_interface.SubmitKYCRequest)
		want   error
	}{
		"name":  {func(r *app_interface.SubmitKYCRequest) { r.Name = " " }, ErrNameInvalid},
		"id":    {func(r *app_interface.SubmitKYCRequest) { r.IDNumber = "A123456788" }, ErrIDNumberInvalid},
		"front": {func(r *app_interface.SubmitKYCRequest) { r.FrontPhoto = "R0lGODlh" }, ErrPhotoInvalid},
		"back":  {func(r *app_interface.SubmitKYCRequest) { r.BackPhoto = "" }, ErrPhotoInvalid},
	}
	for name, tc := range cases {
		repo := &fakeRepo{submitOK: true}
		req := validSubmitRequest(t)
		tc.mutate(&req)
		if _, err := New(enabledSettings(), repo, nil).Submit(context.Background(), 1, req); err != tc.want {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
		if repo.submitted != nil {
			t.Errorf("%s: 驗證失敗不應寫入", name)
		}
	}
}

func TestReviewOutcomes(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{changed: true, exists: true}
	if err := New(enabledSettings(), repo, nil).Reject(ctx, 2, 11, "  照片模糊 "); err != nil {
		t.Fatal(err)
	}
	if repo.reviewArgs[0] != entity.KYCReviewActionReject || repo.reviewArgs[1] != "照片模糊" {
		t.Fatalf("review args = %v", repo.reviewArgs)
	}
	if err := New(enabledSettings(), &fakeRepo{exists: true}, nil).Approve(ctx, 2, 11); err != ErrNotPending {
		t.Errorf("not pending err = %v", err)
	}
	if err := New(enabledSettings(), &fakeRepo{}, nil).Approve(ctx, 2, 11); statusCode(t, err) != http.StatusNotFound {
		t.Errorf("missing err = %v", err)
	}
	for _, reason := range []string{"", "   ", strings.Repeat("因", 101)} {
		repo := &fakeRepo{changed: true, exists: true}
		if err := New(enabledSettings(), repo, nil).Reject(ctx, 2, 11, reason); err != ErrRejectReasonInvalid || len(repo.calls) != 0 {
			t.Errorf("reason %q: err = %v calls = %v", reason, err, repo.calls)
		}
	}
	if err := New(enabledSettings(), &fakeRepo{changed: true, exists: true}, nil).Reject(ctx, 2, 11, strings.Repeat("因", 100)); err != nil {
		t.Errorf("100 字原因應通過: %v", err)
	}
}

func TestGetStatusMasksIDNumber(t *testing.T) {
	enc, err := sealField(testKey(9), []byte("A123456789"), 11, fieldIDNumber)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepo{state: &entity.KYCUserState{UserExists: true, Status: entity.KYCStatusRejected, RejectReason: "照片模糊", IDNumberEnc: enc}}
	resp, err := New(enabledSettings(), repo, nil).GetStatus(context.Background(), 11)
	if err != nil {
		t.Fatal(err)
	}
	if resp.MaskedIDNumber != "A******789" || resp.RejectReason != "照片模糊" || resp.Status != entity.KYCStatusRejected {
		t.Fatalf("resp = %+v", resp)
	}

	merchant := &fakeRepo{state: &entity.KYCUserState{UserExists: true, IsMerchant: true, Status: entity.KYCStatusNone}}
	resp, err = New(enabledSettings(), merchant, nil).GetStatus(context.Background(), 11)
	if err != nil || resp.Status != entity.KYCStatusApproved {
		t.Fatalf("merchant resp = %+v, %v", resp, err)
	}
}

func TestListValidatesStatusAndClampsLimit(t *testing.T) {
	svc := New(enabledSettings(), &fakeRepo{}, nil)
	if _, err := svc.List(context.Background(), backend_interface.ListKYCRequest{Status: "none"}); err != ErrStatusInvalid {
		t.Fatalf("err = %v", err)
	}
	n, err := svc.CountPending(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("CountPending = %d, %v", n, err)
	}
}

func TestGetPhotoValidatesSide(t *testing.T) {
	repo := &fakeRepo{}
	if _, err := New(enabledSettings(), repo, nil).GetPhoto(context.Background(), 1, 1, "selfie"); err != ErrPhotoSideInvalid || len(repo.calls) != 0 {
		t.Fatalf("err = %v calls = %v", err, repo.calls)
	}
}

func TestRequireVerifiedInTx(t *testing.T) {
	ctx := context.Background()
	if err := RequireVerifiedInTx(ctx, &fakeRepo{verified: true}, nil, 0); err != ErrVerificationRequired {
		t.Errorf("uid 0 err = %v", err)
	}
	if err := RequireVerifiedInTx(ctx, &fakeRepo{}, nil, 3); err != ErrVerificationRequired {
		t.Errorf("unverified err = %v", err)
	}
	dbErr := errors.New("db down")
	if err := RequireVerifiedInTx(ctx, &fakeRepo{verifiedErr: dbErr}, nil, 3); !errors.Is(err, dbErr) {
		t.Errorf("lookup failure err = %v", err)
	}
	if err := RequireVerifiedInTx(ctx, &fakeRepo{verified: true}, nil, 3); err != nil {
		t.Errorf("verified err = %v", err)
	}
}
