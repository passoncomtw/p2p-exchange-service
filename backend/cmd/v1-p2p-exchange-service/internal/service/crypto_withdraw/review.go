package cryptowithdraw_service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	backend_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/backend"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

const (
	// rejectReasonMaxLength 駁回原因上限（字元數，去除前後空白後計算）。
	rejectReasonMaxLength = 100

	reviewListDefaultLimit = 20
	reviewListMaxLimit     = 100
)

var (
	// ErrNotPendingReview 提幣已不是待審核狀態（已被審核或並發審核的另一方先完成）。
	ErrNotPendingReview = apierrors.New(409, "提幣已非待審核狀態")
	// ErrRejectReasonInvalid 駁回原因去除前後空白後須為 1-100 字。
	ErrRejectReasonInvalid = apierrors.New(400, "駁回原因須為 1-100 字")
	// ErrReviewTabInvalid 分頁籤不正確。
	ErrReviewTabInvalid = apierrors.New(400, "tab 須為 pending_review、auto、processed 或 all")
)

// CryptoWithdrawReviewService 後台下發（USDT 提幣）列表與審核。審核人一律由呼叫端自授權中介層取得後傳入。
type CryptoWithdrawReviewService interface {
	// List 依分頁籤分頁查詢提幣，含使用者帳號、通過方式與審核人。
	List(ctx context.Context, req backend_interface.ListCryptoWithdrawalsRequest) (*backend_interface.ListCryptoWithdrawalsResponse, error)
	// Approve 人工通過待審核的提幣（pending_review → approved），之後由出金程序送出。
	// 並發或重複審核只有一筆生效，其餘回 409；提幣不存在回 404。
	Approve(ctx context.Context, operatorID, withdrawalID int64) error
	// Reject 駁回待審核的提幣並在同一交易內把全額鎖定退回可用，記錄原因。
	// 並發或重複審核只有一筆生效，其餘回 409；提幣不存在回 404；原因不合規定回 400。
	Reject(ctx context.Context, operatorID, withdrawalID int64, reason string) error
}

type cryptoWithdrawReviewService struct {
	db         sqlx.SqlConn
	walletRepo walletrepo.WalletRepository
	repo       cryptowithdrawrepo.CryptoWithdrawRepository
	publisher  mq.Publisher
	now        func() time.Time
}

func NewReviewService(
	db sqlx.SqlConn,
	walletRepo walletrepo.WalletRepository,
	repo cryptowithdrawrepo.CryptoWithdrawRepository,
	publisher mq.Publisher,
) CryptoWithdrawReviewService {
	return &cryptoWithdrawReviewService{db: db, walletRepo: walletRepo, repo: repo, publisher: publisher, now: time.Now}
}

func (s *cryptoWithdrawReviewService) List(ctx context.Context, req backend_interface.ListCryptoWithdrawalsRequest) (*backend_interface.ListCryptoWithdrawalsResponse, error) {
	tab := cryptowithdrawrepo.ReviewTab(req.Tab)
	if req.Tab == "" {
		tab = cryptowithdrawrepo.ReviewTabAll
	}
	if !cryptowithdrawrepo.IsValidReviewTab(tab) {
		return nil, ErrReviewTabInvalid
	}
	limit, offset := req.Limit, req.Offset
	if limit <= 0 {
		limit = reviewListDefaultLimit
	}
	if limit > reviewListMaxLimit {
		limit = reviewListMaxLimit
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.repo.ListForReview(ctx, tab, limit, offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("[crypto-withdraw-review] list tab=%s: %v", tab, err)
		return nil, apierrors.ErrInternal
	}
	total, err := s.repo.CountForReview(ctx, tab)
	if err != nil {
		logx.WithContext(ctx).Errorf("[crypto-withdraw-review] count tab=%s: %v", tab, err)
		return nil, apierrors.ErrInternal
	}

	items := make([]backend_interface.CryptoWithdrawalReviewItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toReviewItem(r))
	}
	return &backend_interface.ListCryptoWithdrawalsResponse{List: items, Total: total}, nil
}

func (s *cryptoWithdrawReviewService) Approve(ctx context.Context, operatorID, withdrawalID int64) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	var approved *entity.CryptoWithdrawal
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		w, err := s.repo.ApproveInTx(ctx, session, withdrawalID, operatorID, s.now())
		approved = w
		return err
	})
	if err != nil {
		return s.reviewError(ctx, "approve", operatorID, withdrawalID, err)
	}
	appevent.WalletChanged(s.publisher, approved.UserID, approved.Currency)
	appevent.BackendChanged(s.publisher, pkgws.EventCryptoWithdrawalChanged)
	logx.WithContext(ctx).Infof("[crypto-withdraw-review] approved id=%d operator=%d", withdrawalID, operatorID)
	return nil
}

func (s *cryptoWithdrawReviewService) Reject(ctx context.Context, operatorID, withdrawalID int64, reason string) error {
	if operatorID <= 0 {
		return apierrors.ErrUnauthorized
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > rejectReasonMaxLength {
		return ErrRejectReasonInvalid
	}
	var rejected *entity.CryptoWithdrawal
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 鎖序：先以條件式 UPDATE 鎖提幣列，再鎖錢包列解除鎖定（與出金程序相同），避免與其他流程互相等待。
		w, err := s.repo.RejectInTx(ctx, session, withdrawalID, operatorID, reason, s.now())
		if err != nil {
			return err
		}
		rejected = w
		amount, _, _, _, err := withdrawalAmounts(w)
		if err != nil {
			return err
		}
		return s.walletRepo.UnfreezeInTx(ctx, session, w.UserID, w.Currency, amount, w.OrderNo)
	})
	if err != nil {
		return s.reviewError(ctx, "reject", operatorID, withdrawalID, err)
	}
	appevent.WalletChangedWithPush(s.publisher, rejected.UserID, rejected.Currency, "提幣申請未通過", "提幣訂單 "+rejected.OrderNo+" 未通過審核，款項已退回可用餘額")
	appevent.BackendChanged(s.publisher, pkgws.EventCryptoWithdrawalChanged)
	logx.WithContext(ctx).Infof("[crypto-withdraw-review] rejected id=%d operator=%d", withdrawalID, operatorID)
	return nil
}

// reviewError 條件式 UPDATE 沒有命中時，依提幣是否存在回 404 或 409；其餘錯誤收斂為 500。
func (s *cryptoWithdrawReviewService) reviewError(ctx context.Context, action string, operatorID, withdrawalID int64, err error) error {
	if errors.Is(err, sqlx.ErrNotFound) {
		exists, existsErr := s.repo.Exists(ctx, withdrawalID)
		if existsErr != nil {
			logx.WithContext(ctx).Errorf("[crypto-withdraw-review] %s id=%d exists check: %v", action, withdrawalID, existsErr)
			return apierrors.ErrInternal
		}
		if !exists {
			return apierrors.ErrNotFound
		}
		return ErrNotPendingReview
	}
	logx.WithContext(ctx).Errorf("[crypto-withdraw-review] %s id=%d operator=%d: %v", action, withdrawalID, operatorID, err)
	return apierrors.ErrInternal
}

func toReviewItem(r *entity.CryptoWithdrawalReviewRow) backend_interface.CryptoWithdrawalReviewItem {
	item := backend_interface.CryptoWithdrawalReviewItem{
		ID:           r.ID,
		OrderNo:      r.OrderNo,
		UserID:       r.UserID,
		Username:     r.Username,
		Amount:       r.Amount,
		Fee:          r.Fee,
		NetworkFee:   r.NetworkFee,
		ToAddress:    r.ToAddress,
		Status:       r.Status,
		ApprovalMode: r.ApprovalMode,
		ReviewerName: r.ReviewerName,
		RejectReason: r.RejectReason,
		TxHash:       r.TxHash,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if amount, fee, networkFee, receive, err := withdrawalAmounts(&r.CryptoWithdrawal); err == nil {
		item.Amount, item.Fee, item.NetworkFee, item.ReceiveAmount = amount.String(), fee.String(), networkFee.String(), receive.String()
	}
	if r.ReviewedAt != nil {
		reviewedAt := r.ReviewedAt.UTC().Format(time.RFC3339)
		item.ReviewedAt = &reviewedAt
	}
	if r.ConfirmedAt != nil {
		confirmedAt := r.ConfirmedAt.UTC().Format(time.RFC3339)
		item.ConfirmedAt = &confirmedAt
	}
	return item
}
