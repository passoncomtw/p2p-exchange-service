package cryptowithdraw_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptowithdrawrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_withdraw"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/mq"
	"p2p-exchange/pkg/tron"
	pkgws "p2p-exchange/pkg/ws"
)

// minUSDTWithdraw 單筆最低提幣數量（USDT，含平台手續費與網路費）。
var minUSDTWithdraw = decimal.NewFromInt(10)

// MinWithdrawAmount 回傳單筆最低提幣數量；系統設定的平台手續費加網路費須小於此值，兩處共用同一來源。
func MinWithdrawAmount() decimal.Decimal {
	return minUSDTWithdraw
}

const (
	// 預設分頁筆數與上限（超出上限一律退回預設值）。
	defaultWithdrawPageSize = 20
	maxWithdrawPageSize     = 100

	usdtCurrency = "USDT"
	usdtNetwork  = "TRC20"

	// usdtChainDecimals 鏈上 USDT（TRC20）的小數位數；提幣數量不得超過此位數。
	usdtChainDecimals = 6
	// maxPendingReviewPerUser 同一使用者同時待審核的提幣上限。
	maxPendingReviewPerUser = 3
)

var (
	errFeeChanged          = apierrors.New(409, "手續費已變更，請重新確認提幣資訊")
	errNetworkFeeChanged   = apierrors.New(409, "網路費已變更，請重新確認提幣資訊")
	errPendingReviewLimit  = apierrors.New(400, fmt.Sprintf("待審核的提幣已達上限（%d 筆），請待審核完成後再申請", maxPendingReviewPerUser))
	errAmountNotAboveFees  = apierrors.New(400, "提幣數量須大於手續費與網路費合計")
	errAmountTooManyDigits = apierrors.New(400, fmt.Sprintf("提幣數量最多 %d 位小數", usdtChainDecimals))
)

// CryptoWithdrawService 提供 App 與商家共用的鏈上 USDT 提幣申請與查詢。
type CryptoWithdrawService interface {
	// RequestWithdraw 在同一交易內鎖定使用者錢包、依系統設定計算手續費、網路費與是否需審核、鎖定可用額度並建立提幣。
	// 兩費用皆從 amount 內扣，鎖定總額為 amount；數量須大於兩費用合計。
	// 數量不超過自動通過門檻時直接通過，否則待後台審核；實際出金由 TronWithdrawRunner 非同步處理。
	// expectedFee 非空且與目前手續費不同時回 409；expectedNetworkFee 必填（空白或無效回 400），與目前網路費不同時回 409；
	// 回 409 時不建立提幣。
	RequestWithdraw(ctx context.Context, uid int64, toAddress, amount, expectedFee, expectedNetworkFee string) (*app_interface.CryptoWithdrawalItem, error)
	// ListWithdrawals 分頁回傳使用者的提幣記錄。
	ListWithdrawals(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListCryptoWithdrawalsResponse, error)
	// GetWithdrawInfo 回傳建立提幣前顯示的手續費、網路費與最低數量（不含自動通過門檻）。
	GetWithdrawInfo(ctx context.Context) (*app_interface.CryptoWithdrawInfoResponse, error)
}

type cryptoWithdrawService struct {
	db          sqlx.SqlConn
	walletRepo  walletrepo.WalletRepository
	repo        cryptowithdrawrepo.CryptoWithdrawRepository
	settingRepo systemsettingrepo.SystemSettingRepository
	publisher   mq.Publisher
}

func New(
	db sqlx.SqlConn,
	walletRepo walletrepo.WalletRepository,
	repo cryptowithdrawrepo.CryptoWithdrawRepository,
	settingRepo systemsettingrepo.SystemSettingRepository,
	publisher mq.Publisher,
) CryptoWithdrawService {
	return &cryptoWithdrawService{db: db, walletRepo: walletRepo, repo: repo, settingRepo: settingRepo, publisher: publisher}
}

// parseWithdrawAmount 解析提幣數量：十進位正數、不超過鏈上 6 位小數、不低於最低數量。
func parseWithdrawAmount(raw string) (decimal.Decimal, error) {
	parsed, err := money.Parse(raw)
	if err != nil || !parsed.IsPositive() {
		return decimal.Decimal{}, apierrors.New(400, "無效的提幣數量")
	}
	if !parsed.Equal(parsed.Truncate(usdtChainDecimals)) {
		return decimal.Decimal{}, errAmountTooManyDigits
	}
	if parsed.LessThan(minUSDTWithdraw) {
		return decimal.Decimal{}, apierrors.New(400, fmt.Sprintf("最低提幣數量為 %s USDT", minUSDTWithdraw))
	}
	return parsed, nil
}

func (s *cryptoWithdrawService) RequestWithdraw(ctx context.Context, uid int64, toAddress, amount, expectedFee, expectedNetworkFee string) (*app_interface.CryptoWithdrawalItem, error) {
	toAddress = strings.TrimSpace(toAddress)
	amount = strings.TrimSpace(amount)
	expectedFee = strings.TrimSpace(expectedFee)
	expectedNetworkFee = strings.TrimSpace(expectedNetworkFee)

	if toAddress == "" {
		return nil, apierrors.New(400, "toAddress 為必填")
	}
	if amount == "" {
		return nil, apierrors.New(400, "amount 為必填")
	}
	// 位址格式（含 Base58Check 檢查碼）先驗過，避免把資金鎖進一筆註定出金失敗的申請。
	if _, err := tron.TronBase58ToBytes(toAddress); err != nil {
		return nil, apierrors.New(400, "無效的 Tron 地址")
	}
	parsedAmount, err := parseWithdrawAmount(amount)
	if err != nil {
		return nil, err
	}
	var parsedExpectedFee *decimal.Decimal
	if expectedFee != "" {
		fee, err := money.Parse(expectedFee)
		if err != nil || fee.IsNegative() {
			return nil, apierrors.New(400, "無效的 expectedFee")
		}
		parsedExpectedFee = &fee
	}
	if expectedNetworkFee == "" {
		return nil, apierrors.New(400, "expectedNetworkFee 為必填")
	}
	parsedExpectedNetworkFee, err := money.Parse(expectedNetworkFee)
	if err != nil || parsedExpectedNetworkFee.IsNegative() {
		return nil, apierrors.New(400, "無效的 expectedNetworkFee")
	}

	var created *entity.CryptoWithdrawal
	if err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		// 先鎖錢包列：同一使用者的建單在此依序執行，之後讀到的待審核筆數與可用額度不會被並發的建單穿透。
		if err := s.walletRepo.LockInTx(ctx, session, uid, usdtCurrency); err != nil {
			return err
		}
		settings, err := s.settingRepo.GetInTx(ctx, session)
		if err != nil {
			return fmt.Errorf("read system settings: %w", err)
		}
		// 兩費用取自同一次讀取的設定，並保存在單上；之後的扣除與鏈上送出一律以單上的值計算。
		fee, networkFee := settings.WithdrawFee, settings.WithdrawNetworkFee
		if parsedExpectedFee != nil && !parsedExpectedFee.Equal(fee) {
			return errFeeChanged
		}
		if !parsedExpectedNetworkFee.Equal(networkFee) {
			return errNetworkFeeChanged
		}
		if !parsedAmount.GreaterThan(fee.Add(networkFee)) {
			return errAmountNotAboveFees
		}

		autoApprove := !parsedAmount.GreaterThan(settings.WithdrawAutoApproveThreshold)
		if !autoApprove {
			pending, err := s.repo.CountPendingReviewByUserInTx(ctx, session, uid)
			if err != nil {
				return err
			}
			if pending >= maxPendingReviewPerUser {
				return errPendingReviewLimit
			}
		}

		row, err := s.repo.CreateInTx(ctx, session, &entity.CryptoWithdrawal{
			UserID:     uid,
			Currency:   usdtCurrency,
			Amount:     parsedAmount.String(),
			Fee:        fee.String(),
			NetworkFee: networkFee.String(),
			ToAddress:  toAddress,
		}, autoApprove)
		if err != nil {
			return err
		}
		// 鎖定流水的 ref_order_no 為提幣訂單編號；餘額不足時整筆交易回滾，提幣與鎖定都不成立。
		if err := s.walletRepo.FreezeInTx(ctx, session, uid, usdtCurrency, parsedAmount.String(), row.OrderNo); err != nil {
			return err
		}
		created = row
		return nil
	}); err != nil {
		// 已具語意的錯誤（例如餘額不足 400、手續費變更 409）原樣回傳；其餘一律收斂成 500，
		// 不把底層錯誤訊息帶到 API 回應。
		var appErr *apierrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		logx.WithContext(ctx).Errorf("[crypto-withdraw] create user=%d: %v", uid, err)
		return nil, apierrors.ErrInternal
	}

	appevent.BackendChanged(s.publisher, pkgws.EventCryptoWithdrawalChanged)
	item := toWithdrawalItem(created)
	return &item, nil
}

func (s *cryptoWithdrawService) ListWithdrawals(ctx context.Context, uid int64, limit, offset int64) (*app_interface.AppListCryptoWithdrawalsResponse, error) {
	if limit <= 0 || limit > maxWithdrawPageSize {
		limit = defaultWithdrawPageSize
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.repo.ListByUserID(ctx, uid, limit, offset)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	total, err := s.repo.CountByUserID(ctx, uid)
	if err != nil {
		return nil, apierrors.ErrInternal
	}

	items := make([]app_interface.CryptoWithdrawalItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toWithdrawalItem(r))
	}

	return &app_interface.AppListCryptoWithdrawalsResponse{List: items, Total: total}, nil
}

func (s *cryptoWithdrawService) GetWithdrawInfo(ctx context.Context) (*app_interface.CryptoWithdrawInfoResponse, error) {
	settings, err := s.settingRepo.Get(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[crypto-withdraw] read system settings: %v", err)
		return nil, apierrors.ErrInternal
	}
	return &app_interface.CryptoWithdrawInfoResponse{
		Currency:   usdtCurrency,
		Network:    usdtNetwork,
		Fee:        settings.WithdrawFee.String(),
		NetworkFee: settings.WithdrawNetworkFee.String(),
		MinAmount:  minUSDTWithdraw.String(),
	}, nil
}

// publicStatus 內部狀態對應到 App 與商家看到的狀態。
func publicStatus(status string) string {
	switch status {
	case entity.CryptoWithdrawStatusPendingReview:
		return app_interface.CryptoWithdrawStatusReviewing
	case entity.CryptoWithdrawStatusConfirmed:
		return app_interface.CryptoWithdrawStatusCompleted
	case entity.CryptoWithdrawStatusRejected:
		return app_interface.CryptoWithdrawStatusRejected
	case entity.CryptoWithdrawStatusFailed:
		return app_interface.CryptoWithdrawStatusFailed
	default:
		// approved、sending 與既有的 broadcasting 都是出金處理中。
		return app_interface.CryptoWithdrawStatusProcessing
	}
}

// withdrawalAmounts 回傳單上的總額、手續費、網路費與鏈上送出數量 receive = amount - fee - networkFee。
// 任一欄位無法解析時回傳錯誤，呼叫端不得以預設值代替。
func withdrawalAmounts(w *entity.CryptoWithdrawal) (amount, fee, networkFee, receive decimal.Decimal, err error) {
	amount, err = decimal.NewFromString(w.Amount)
	if err != nil {
		return
	}
	fee, err = decimal.NewFromString(w.Fee)
	if err != nil {
		return
	}
	networkFee, err = decimal.NewFromString(w.NetworkFee)
	if err != nil {
		return
	}
	return amount, fee, networkFee, amount.Sub(fee).Sub(networkFee), nil
}

// toWithdrawalItem 組出 App 與商家的回應；不含審核人、通過方式與交易到期時間。
func toWithdrawalItem(w *entity.CryptoWithdrawal) app_interface.CryptoWithdrawalItem {
	item := app_interface.CryptoWithdrawalItem{
		ID:           w.ID,
		OrderNo:      w.OrderNo,
		Amount:       w.Amount,
		Fee:          w.Fee,
		NetworkFee:   w.NetworkFee,
		ToAddress:    w.ToAddress,
		Status:       publicStatus(w.Status),
		RejectReason: w.RejectReason,
		TxHash:       w.TxHash,
		CreatedAt:    w.CreatedAt.UTC().Format(time.RFC3339),
	}
	if amount, fee, networkFee, receive, err := withdrawalAmounts(w); err == nil {
		item.Amount, item.Fee, item.NetworkFee, item.ReceiveAmount = amount.String(), fee.String(), networkFee.String(), receive.String()
	} else {
		// 資料庫的 NUMERIC 皆可解析；萬一無法解析時保留原值、不回傳到帳數量。
		logx.Errorf("[crypto-withdraw] id=%d unparsable amount %q fee %q networkFee %q", w.ID, w.Amount, w.Fee, w.NetworkFee)
	}
	if w.ConfirmedAt != nil {
		confirmedAt := w.ConfirmedAt.UTC().Format(time.RFC3339)
		item.ConfirmedAt = &confirmedAt
	}
	return item
}
