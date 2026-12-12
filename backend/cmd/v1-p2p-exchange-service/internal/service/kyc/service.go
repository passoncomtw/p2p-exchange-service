// Package kyc_service 實名認證：App 送審與狀態查詢、後台人工審核，以及受限功能的實名檢查。
//
// 個資（姓名、身分證字號、照片）只以 AES-256-GCM 密文存放，且不得出現在任何日誌或錯誤訊息中；
// 本套件的日誌只記錄使用者 ID、操作人 ID 與錯誤。
package kyc_service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/mask"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"

	"github.com/zeromicro/go-zero/core/logx"
)

// CodeVerificationRequired 未通過實名的使用者呼叫受限功能時，回 HTTP 403 並以此作為 body 的 code。
const CodeVerificationRequired = 40303

const (
	// rejectReasonMaxLength 駁回原因去除前後空白後的字數上限（與 user_kyc.reject_reason 的 VARCHAR(100) 一致）。
	rejectReasonMaxLength = 100
	listDefaultLimit      = 20
	listMaxLimit          = 100

	PhotoSideFront = "front"
	PhotoSideBack  = "back"
)

var (
	// ErrVerificationRequired 未通過實名（含查無使用者）時呼叫受限功能；handler 以 body code 40303 回應。
	ErrVerificationRequired = apierrors.New(http.StatusForbidden, "請先完成實名認證")
	ErrUnavailable          = apierrors.New(http.StatusServiceUnavailable, "實名認證功能暫不開放")
	ErrAlreadyPending       = apierrors.New(http.StatusConflict, "實名資料審核中，請等待審核結果")
	ErrAlreadyApproved      = apierrors.New(http.StatusConflict, "已通過實名認證")
	ErrNotPending           = apierrors.New(http.StatusConflict, "此申請不是審核中狀態")
	ErrNameInvalid          = apierrors.New(http.StatusBadRequest, "請填寫姓名（1 至 50 字）")
	ErrIDNumberInvalid      = apierrors.New(http.StatusBadRequest, "身分證字號格式不正確")
	ErrPhotoInvalid         = apierrors.New(http.StatusBadRequest, "身分證照片須為 JPEG 或 PNG 圖片")
	ErrPhotoTooLarge        = apierrors.New(http.StatusBadRequest, "身分證照片每張不得超過 2MB")
	ErrRejectReasonInvalid  = apierrors.New(http.StatusBadRequest, "請填寫駁回原因（1 至 100 字）")
	ErrStatusInvalid        = apierrors.New(http.StatusBadRequest, "status 必須為 pending、approved 或 rejected")
	ErrPhotoSideInvalid     = apierrors.New(http.StatusBadRequest, "side 必須為 front 或 back")
)

type KYCService interface {
	// GetStatus 本人的實名狀態（商家專屬帳號為 approved）。金鑰未設定時仍可查詢，但不回遮罩身分證字號。
	GetStatus(ctx context.Context, uid int64) (*app_interface.KYCStatusResponse, error)
	// PrecheckSubmit 讀取請求內容前的檢查：金鑰未設定回 503；審核中或已通過（含商家）回 409。
	PrecheckSubmit(ctx context.Context, uid int64) error
	// Submit 驗證並加密後送審；只有未送出或已駁回可送出，並發或重複送出回 409。
	Submit(ctx context.Context, uid int64, req app_interface.SubmitKYCRequest) (*app_interface.KYCStatusResponse, error)
	// RequireVerified 受限功能（充值地址、法幣充值、兩種提領）呼叫前檢查：
	// 商家或已通過才放行；未通過或查無使用者回 ErrVerificationRequired，查詢失敗回 500。
	RequireVerified(ctx context.Context, uid int64) error

	// List 後台列表（不含個資、排除商家專屬帳號）。
	List(ctx context.Context, req backend_interface.ListKYCRequest) (*backend_interface.ListKYCResponse, error)
	// Get 後台詳情：先寫查看紀錄再回資料；金鑰未設定回 503。
	Get(ctx context.Context, operatorID, userID int64) (*backend_interface.KYCDetailResponse, error)
	// GetPhoto 後台查看單張照片：先寫查看紀錄再回資料；金鑰未設定回 503。
	GetPhoto(ctx context.Context, operatorID, userID int64, side string) (*backend_interface.KYCPhotoResponse, error)
	// Approve 通過；只有審核中可通過，審核與審核紀錄同一交易。金鑰未設定回 503。
	Approve(ctx context.Context, operatorID, userID int64) error
	// Reject 駁回（原因必填 1-100 字）；只有審核中可駁回。金鑰未設定回 503。
	Reject(ctx context.Context, operatorID, userID int64, reason string) error
	// CountPending 審核中的申請數（不含商家專屬帳號）。
	CountPending(ctx context.Context) (int64, error)
}

type kycService struct {
	settings  config.KYCSettings
	repo      kycrepo.KYCRepository
	publisher mq.Publisher
}

func New(settings config.KYCSettings, repo kycrepo.KYCRepository, publisher mq.Publisher) KYCService {
	return &kycService{settings: settings, repo: repo, publisher: publisher}
}

func (s *kycService) GetStatus(ctx context.Context, uid int64) (*app_interface.KYCStatusResponse, error) {
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	state, err := s.repo.FindUserState(ctx, uid)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] get status user=%d failed: %v", uid, err)
		return nil, apierrors.ErrInternal
	}
	if !state.UserExists {
		return nil, apierrors.ErrUnauthorized
	}
	if state.IsMerchant {
		return &app_interface.KYCStatusResponse{Status: entity.KYCStatusApproved}, nil
	}
	resp := &app_interface.KYCStatusResponse{
		Status:      state.Status,
		SubmittedAt: formatTimePtr(state.SubmittedAt),
		ReviewedAt:  formatTimePtr(state.ReviewedAt),
	}
	if state.Status == entity.KYCStatusRejected {
		resp.RejectReason = state.RejectReason
	}
	if s.settings.Enabled && len(state.IDNumberEnc) > 0 {
		id, err := openField(s.settings.Key, state.IDNumberEnc, uid, fieldIDNumber)
		if err != nil {
			logx.WithContext(ctx).Errorf("[kyc] decrypt id number user=%d failed", uid)
		} else {
			resp.MaskedIDNumber = maskIDNumber(string(id))
		}
	}
	return resp, nil
}

func (s *kycService) PrecheckSubmit(ctx context.Context, uid int64) error {
	if !s.settings.Enabled {
		return ErrUnavailable
	}
	if uid <= 0 {
		return apierrors.ErrUnauthorized
	}
	state, err := s.repo.FindUserState(ctx, uid)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] precheck user=%d failed: %v", uid, err)
		return apierrors.ErrInternal
	}
	return submitBlockedBy(state)
}

// submitBlockedBy 依目前狀態判斷能否送審：未送出與已駁回可送出。
func submitBlockedBy(state *entity.KYCUserState) error {
	switch {
	case !state.UserExists:
		return apierrors.ErrUnauthorized
	case state.IsMerchant, state.Status == entity.KYCStatusApproved:
		return ErrAlreadyApproved
	case state.Status == entity.KYCStatusPending:
		return ErrAlreadyPending
	}
	return nil
}

func (s *kycService) Submit(ctx context.Context, uid int64, req app_interface.SubmitKYCRequest) (*app_interface.KYCStatusResponse, error) {
	if !s.settings.Enabled {
		return nil, ErrUnavailable
	}
	if uid <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	name, ok := normalizeName(req.Name)
	if !ok {
		return nil, ErrNameInvalid
	}
	idNumber, ok := normalizeIDNumber(req.IDNumber)
	if !ok {
		return nil, ErrIDNumberInvalid
	}
	front, frontMIME, err := decodePhoto(req.FrontPhoto)
	if err != nil {
		return nil, err
	}
	back, backMIME, err := decodePhoto(req.BackPhoto)
	if err != nil {
		return nil, err
	}

	sub := entity.KYCSubmission{UserID: uid, FrontPhotoMIME: frontMIME, BackPhotoMIME: backMIME}
	for _, f := range []struct {
		plain []byte
		field string
		dst   *[]byte
	}{
		{[]byte(name), fieldName, &sub.NameEnc},
		{[]byte(idNumber), fieldIDNumber, &sub.IDNumberEnc},
		{front, fieldFrontPhoto, &sub.FrontPhotoEnc},
		{back, fieldBackPhoto, &sub.BackPhotoEnc},
	} {
		sealed, err := sealField(s.settings.Key, f.plain, uid, f.field)
		if err != nil {
			logx.WithContext(ctx).Errorf("[kyc] encrypt %s user=%d failed", f.field, uid)
			return nil, apierrors.ErrInternal
		}
		*f.dst = sealed
	}

	written, err := s.repo.Submit(ctx, &sub)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] submit user=%d failed: %v", uid, err)
		return nil, apierrors.ErrInternal
	}
	if !written {
		// 條件式寫入未生效：讀取當下狀態決定 409 的訊息（並發送審時只有一筆生效）。
		state, err := s.repo.FindUserState(ctx, uid)
		if err != nil {
			logx.WithContext(ctx).Errorf("[kyc] submit recheck user=%d failed: %v", uid, err)
			return nil, apierrors.ErrInternal
		}
		if blocked := submitBlockedBy(state); blocked != nil {
			return nil, blocked
		}
		return nil, ErrAlreadyPending
	}
	appevent.BackendChanged(s.publisher, pkgws.EventKYCReviewChanged)
	logx.WithContext(ctx).Infof("[kyc] submitted user=%d", uid)
	return &app_interface.KYCStatusResponse{
		Status:         entity.KYCStatusPending,
		MaskedIDNumber: maskIDNumber(idNumber),
		SubmittedAt:    formatTimePtr(ptrTime(time.Now())),
	}, nil
}

func (s *kycService) RequireVerified(ctx context.Context, uid int64) error {
	if uid <= 0 {
		return apierrors.ErrUnauthorized
	}
	verified, err := s.repo.IsVerified(ctx, uid)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] verification lookup user=%d failed: %v", uid, err)
		return apierrors.ErrInternal
	}
	if !verified {
		return ErrVerificationRequired
	}
	return nil
}

func (s *kycService) List(ctx context.Context, req backend_interface.ListKYCRequest) (*backend_interface.ListKYCResponse, error) {
	switch req.Status {
	case "", entity.KYCStatusPending, entity.KYCStatusApproved, entity.KYCStatusRejected:
	default:
		return nil, ErrStatusInvalid
	}
	limit, offset := req.Limit, req.Offset
	if limit <= 0 {
		limit = listDefaultLimit
	}
	if limit > listMaxLimit {
		limit = listMaxLimit
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.repo.List(ctx, req.Status, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] list failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.Count(ctx, req.Status)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] count failed: %v", err)
		return nil, apierrors.ErrInternal
	}
	items := make([]backend_interface.KYCListRow, 0, len(rows))
	for _, r := range rows {
		items = append(items, backend_interface.KYCListRow{
			KYCListItem: toListItem(r.KYCListItem),
			MaskedName:  s.maskedName(ctx, r),
		})
	}
	return &backend_interface.ListKYCResponse{List: items, Total: total}, nil
}

// maskedName 解密姓名後只回遮罩結果，明文不離開本函式；金鑰未設定或解密失敗回空字串，日誌只記 user id。
// 列表不寫查看紀錄（回應不含完整姓名）。
func (s *kycService) maskedName(ctx context.Context, r entity.KYCListRow) string {
	if !s.settings.Enabled {
		return ""
	}
	name, err := openField(s.settings.Key, r.NameEnc, r.UserID, fieldName)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] list name decrypt failed user=%d", r.UserID)
		return ""
	}
	return mask.Name(string(name))
}

func (s *kycService) Get(ctx context.Context, operatorID, userID int64) (*backend_interface.KYCDetailResponse, error) {
	if !s.settings.Enabled {
		return nil, ErrUnavailable
	}
	if operatorID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	detail, logs, err := s.repo.FindDetailWithAccessLog(ctx, userID, operatorID)
	if errors.Is(err, kycrepo.ErrNotFound) {
		return nil, apierrors.ErrNotFound
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] get detail user=%d operator=%d failed: %v", userID, operatorID, err)
		return nil, apierrors.ErrInternal
	}
	name, err := openField(s.settings.Key, detail.NameEnc, userID, fieldName)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] decrypt name user=%d failed", userID)
		return nil, apierrors.ErrInternal
	}
	idNumber, err := openField(s.settings.Key, detail.IDNumberEnc, userID, fieldIDNumber)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] decrypt id number user=%d failed", userID)
		return nil, apierrors.ErrInternal
	}
	reviews := make([]backend_interface.KYCReviewLogItem, 0, len(logs))
	for _, l := range logs {
		reviews = append(reviews, backend_interface.KYCReviewLogItem{
			Action:           l.Action,
			Reason:           l.Reason,
			OperatorID:       l.OperatorID,
			OperatorUsername: l.OperatorName,
			CreatedAt:        formatTime(l.CreatedAt),
		})
	}
	logx.WithContext(ctx).Infof("[kyc] detail viewed user=%d operator=%d", userID, operatorID)
	return &backend_interface.KYCDetailResponse{
		KYCListItem:    toListItem(detail.KYCListItem),
		Name:           string(name),
		IDNumber:       string(idNumber),
		FrontPhotoMime: detail.FrontPhotoMIME,
		BackPhotoMime:  detail.BackPhotoMIME,
		Reviews:        reviews,
	}, nil
}

func (s *kycService) GetPhoto(ctx context.Context, operatorID, userID int64, side string) (*backend_interface.KYCPhotoResponse, error) {
	var resource, field string
	switch side {
	case PhotoSideFront:
		resource, field = entity.KYCAccessPhotoFront, fieldFrontPhoto
	case PhotoSideBack:
		resource, field = entity.KYCAccessPhotoBack, fieldBackPhoto
	default:
		return nil, ErrPhotoSideInvalid
	}
	if !s.settings.Enabled {
		return nil, ErrUnavailable
	}
	if operatorID <= 0 {
		return nil, apierrors.ErrUnauthorized
	}
	photo, err := s.repo.FindPhotoWithAccessLog(ctx, userID, operatorID, resource)
	if errors.Is(err, kycrepo.ErrNotFound) {
		return nil, apierrors.ErrNotFound
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] get photo %s user=%d operator=%d failed: %v", side, userID, operatorID, err)
		return nil, apierrors.ErrInternal
	}
	data, err := openField(s.settings.Key, photo.Enc, userID, field)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] decrypt photo %s user=%d failed", side, userID)
		return nil, apierrors.ErrInternal
	}
	logx.WithContext(ctx).Infof("[kyc] photo %s viewed user=%d operator=%d", side, userID, operatorID)
	return &backend_interface.KYCPhotoResponse{Mime: photo.MIME, Base64: base64.StdEncoding.EncodeToString(data)}, nil
}

func (s *kycService) Approve(ctx context.Context, operatorID, userID int64) error {
	return s.review(ctx, operatorID, userID, entity.KYCReviewActionApprove, "")
}

func (s *kycService) Reject(ctx context.Context, operatorID, userID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > rejectReasonMaxLength {
		return ErrRejectReasonInvalid
	}
	return s.review(ctx, operatorID, userID, entity.KYCReviewActionReject, reason)
}

// review 以條件式 UPDATE（只有 pending）變更狀態並在同一交易寫入審核紀錄；
// 並發審核只有一筆生效，其餘回 409；對象沒有實名資料或為商家專屬帳號回 404。
func (s *kycService) review(ctx context.Context, operatorID, userID int64, action, reason string) error {
	if !s.settings.Enabled {
		return ErrUnavailable
	}
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	changed, exists, err := s.repo.Review(ctx, userID, operatorID, action, reason)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] %s user=%d operator=%d failed: %v", action, userID, operatorID, err)
		return apierrors.ErrInternal
	}
	if !changed {
		if !exists {
			return apierrors.ErrNotFound
		}
		return ErrNotPending
	}
	appevent.BackendChanged(s.publisher, pkgws.EventKYCReviewChanged)
	logx.WithContext(ctx).Infof("[kyc] %s user=%d operator=%d", action, userID, operatorID)
	return nil
}

func (s *kycService) CountPending(ctx context.Context) (int64, error) {
	n, err := s.repo.Count(ctx, entity.KYCStatusPending)
	if err != nil {
		logx.WithContext(ctx).Errorf("[kyc] count pending failed: %v", err)
		return 0, apierrors.ErrInternal
	}
	return n, nil
}

func toListItem(r entity.KYCListItem) backend_interface.KYCListItem {
	item := backend_interface.KYCListItem{
		UserID:      r.UserID,
		Username:    r.Username,
		Status:      r.Status,
		SubmittedAt: formatTime(r.SubmittedAt),
		ReviewedAt:  formatTimePtr(r.ReviewedAt),
	}
	if r.Phone != nil {
		item.Phone = *r.Phone
	}
	if r.ReviewerName != nil {
		item.ReviewerUsername = *r.ReviewerName
	}
	if r.RejectReason != nil {
		item.RejectReason = *r.RejectReason
	}
	return item
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
