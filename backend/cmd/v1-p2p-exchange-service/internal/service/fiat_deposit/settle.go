package fiatdeposit_service

import (
	"context"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	fiatdepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/fiat_deposit"
	paymentanomalyrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_anomaly"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	"p2p-exchange/internal/money"
	"p2p-exchange/pkg/appevent"
	"p2p-exchange/pkg/ecpay"
	"p2p-exchange/pkg/mq"
	pkgws "p2p-exchange/pkg/ws"
)

// paymentTypePrefixes 依充值訂單的付款方式，綠界確認的付款方式（PaymentType）必須具備的前綴：
// 信用卡為 Credit_（例如 Credit_CreditCard），ATM 為 ATM_（例如 ATM_TAISHIN）。
// 兩者互不接受；不在表內的付款方式一律不入帳。
var paymentTypePrefixes = map[string]string{
	entity.FiatDepositMethodCredit: "Credit_",
	entity.FiatDepositMethodATM:    "ATM_",
}

// paymentTypeMatches 綠界確認的付款方式是否與充值訂單建立時選擇的付款方式相符。
func paymentTypeMatches(method, paymentType string) bool {
	prefix, ok := paymentTypePrefixes[method]
	return ok && strings.HasPrefix(paymentType, prefix)
}

// SettleOutcome 付款確認的處理結果。
type SettleOutcome int

const (
	// OutcomeCredited 已入帳：鎖定移除 L，可用增加 min(C, L)。
	OutcomeCredited SettleOutcome = iota + 1
	// OutcomeRejected 已確認付款但不入帳（付款方式與訂單不符或實付換算為 0）：轉為 failed、移除鎖定、記異常。
	OutcomeRejected
	// OutcomeAlreadySettled 同一綠界交易已處理過（重送通知），不再異動。
	OutcomeAlreadySettled
	// OutcomeLatePayment 充值訂單已非待付款（逾期、未完成或已由其他交易入帳）時收到付款：記異常，不動錢包。
	OutcomeLatePayment
)

// Settler 充值訂單的結案：付款確認（入帳或不入帳）與逾期。兩者都依「錢包列 → 充值訂單條件式 UPDATE」的鎖序，
// 在同一交易內完成狀態轉換、錢包異動與流水，只有一個能讓訂單離開 pending。
type Settler interface {
	// SettleConfirmedPayment 依綠界查詢確認的付款內容（info，呼叫端已確認 TradeStatus=1 與商店代號、交易號相符）結案。
	// 金額只採 info.TradeAmt；入帳數量 C = FiatToCrypto(TradeAmt, 建立時匯率)，不超過鎖定數量 L。
	SettleConfirmedPayment(ctx context.Context, d *entity.FiatDeposit, info *ecpay.TradeInfo) (SettleOutcome, error)
	// ExpireUnpaid pending 且已逾付款期限時轉為 expired 並移除鎖定 L（可用不變）；回傳是否由本次轉換。
	// 呼叫端必須先向綠界確認未付款；本方法永不入帳。
	ExpireUnpaid(ctx context.Context, d *entity.FiatDeposit) (bool, error)
}

type settler struct {
	db        sqlx.SqlConn
	repo      fiatdepositrepo.FiatDepositRepository
	wallets   walletrepo.WalletRepository
	anomalies paymentanomalyrepo.PaymentAnomalyRepository
	publisher mq.Publisher
	now       func() time.Time
}

// NewSettler 建立充值訂單結案元件。
func NewSettler(db sqlx.SqlConn, repo fiatdepositrepo.FiatDepositRepository, wallets walletrepo.WalletRepository,
	anomalies paymentanomalyrepo.PaymentAnomalyRepository, publisher mq.Publisher) Settler {
	return &settler{db: db, repo: repo, wallets: wallets, anomalies: anomalies, publisher: publisher, now: time.Now}
}

// settlement 付款確認前（交易外）依不可變欄位（匯率、L）與綠界確認內容決定的處理方式。
type settlement struct {
	credit      decimal.Decimal // 入帳數量（> 0 時入帳）
	overpaid    bool            // C > L：只入帳 L，記 amount_mismatch
	rejectKind  string          // 非空時不入帳：轉 failed、移除鎖定、記此類異常（付款方式不符為 wrong_payment_type）
	unsupported bool            // 舊單（無匯率或鎖定），不可入帳
}

func planSettlement(d *entity.FiatDeposit, info *ecpay.TradeInfo) settlement {
	if !d.ExchangeRate.Valid || !d.LockedUSDT.Valid || !d.LockedUSDT.Decimal.IsPositive() {
		return settlement{unsupported: true}
	}
	if !paymentTypeMatches(d.PaymentMethod, info.PaymentType) {
		return settlement{rejectKind: entity.PaymentAnomalyWrongPaymentType}
	}
	converted := decimal.Zero
	if info.TradeAmt > 0 {
		c, err := money.FiatToCrypto(decimal.NewFromInt(info.TradeAmt), d.ExchangeRate.Decimal)
		if err == nil {
			converted = c
		}
	}
	if !converted.IsPositive() {
		return settlement{rejectKind: entity.PaymentAnomalyAmountMismatch}
	}
	locked := d.LockedUSDT.Decimal
	if converted.GreaterThan(locked) {
		return settlement{credit: locked, overpaid: true}
	}
	return settlement{credit: converted}
}

func (s *settler) SettleConfirmedPayment(ctx context.Context, d *entity.FiatDeposit, info *ecpay.TradeInfo) (SettleOutcome, error) {
	plan := planSettlement(d, info)
	payment := fiatdepositrepo.SettlePayment{
		GatewayTradeNo: info.TradeNo,
		PaymentType:    info.PaymentType,
		PaidAmount:     info.TradeAmt,
		CreditedUSDT:   plan.credit,
		PaidAt:         s.now(),
	}

	// 已結案（終態不會再變）或舊單：不需鎖錢包，只判斷冪等或記異常。
	if d.Status != entity.FiatDepositStatusPending || plan.unsupported {
		var outcome SettleOutcome
		err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			var err error
			outcome, err = s.judgeSettled(ctx, session, d.ID, info)
			return err
		})
		s.notifyAnomaly(outcome, false, err)
		return outcome, err
	}

	var outcome SettleOutcome
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := s.wallets.LockInTx(ctx, session, d.UserID, CreditCurrency); err != nil {
			return err
		}
		locked := d.LockedUSDT.Decimal

		if plan.rejectKind != "" {
			n, err := s.repo.MarkFailedInTx(ctx, session, d.ID, payment)
			if err != nil {
				return err
			}
			if n == 1 {
				if err := s.wallets.LockReleaseInTx(ctx, session, d.UserID, CreditCurrency, locked, LedgerTypeRelease, d.MerchantTradeNo); err != nil {
					return err
				}
				outcome = OutcomeRejected
				return s.recordAnomaly(ctx, session, d, info, plan.rejectKind)
			}
		} else {
			n, err := s.repo.MarkPaidInTx(ctx, session, d.ID, payment)
			if err != nil {
				return err
			}
			if n == 1 {
				if err := s.wallets.LockReleaseInTx(ctx, session, d.UserID, CreditCurrency, locked, LedgerTypeRelease, d.MerchantTradeNo); err != nil {
					return err
				}
				if err := s.wallets.DepositWithLedgerTypeInTx(ctx, session, d.UserID, CreditCurrency,
					plan.credit.StringFixed(money.Scale), LedgerTypeCredit, d.MerchantTradeNo); err != nil {
					return err
				}
				outcome = OutcomeCredited
				if plan.overpaid {
					return s.recordAnomaly(ctx, session, d, info, entity.PaymentAnomalyAmountMismatch)
				}
				return nil
			}
		}

		// 條件式 UPDATE 影響 0 列：已由其他流程結案，交易內重讀判斷。
		var err error
		outcome, err = s.judgeSettled(ctx, session, d.ID, info)
		return err
	})
	s.notifyAnomaly(outcome, plan.overpaid, err)
	return outcome, err
}

// notifyAnomaly 在交易提交後，本次結案有記錄付款異常時通知後台。
func (s *settler) notifyAnomaly(outcome SettleOutcome, overpaid bool, err error) {
	if err != nil {
		return
	}
	if outcome == OutcomeRejected || outcome == OutcomeLatePayment || (outcome == OutcomeCredited && overpaid) {
		appevent.BackendChanged(s.publisher, pkgws.EventPaymentAnomalyChanged)
	}
}

// judgeSettled 充值訂單已非 pending（或為舊單）時：已由同一綠界交易結案為冪等；其餘記逾期付款異常，不動錢包。
func (s *settler) judgeSettled(ctx context.Context, session sqlx.Session, id int64, info *ecpay.TradeInfo) (SettleOutcome, error) {
	cur, err := s.repo.FindByIDInTx(ctx, session, id)
	if err != nil {
		return 0, err
	}
	if (cur.Status == entity.FiatDepositStatusPaid || cur.Status == entity.FiatDepositStatusFailed) &&
		cur.EcpayOrderNo != nil && *cur.EcpayOrderNo == info.TradeNo {
		return OutcomeAlreadySettled, nil
	}
	return OutcomeLatePayment, s.recordAnomaly(ctx, session, cur, info, entity.PaymentAnomalyLatePayment)
}

func (s *settler) recordAnomaly(ctx context.Context, session sqlx.Session, d *entity.FiatDeposit, info *ecpay.TradeInfo, kind string) error {
	_, err := s.anomalies.Create(ctx, session, &entity.PaymentAnomaly{
		MerchantTradeNo: d.MerchantTradeNo,
		GatewayTradeNo:  info.TradeNo,
		Type:            kind,
		Amount:          info.TradeAmt,
	})
	return err
}

func (s *settler) ExpireUnpaid(ctx context.Context, d *entity.FiatDeposit) (bool, error) {
	if !d.LockedUSDT.Valid || !d.LockedUSDT.Decimal.IsPositive() {
		return false, nil
	}
	var expired bool
	err := s.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := s.wallets.LockInTx(ctx, session, d.UserID, CreditCurrency); err != nil {
			return err
		}
		n, err := s.repo.ExpireInTx(ctx, session, d.ID)
		if err != nil || n == 0 {
			return err
		}
		expired = true
		return s.wallets.LockReleaseInTx(ctx, session, d.UserID, CreditCurrency, d.LockedUSDT.Decimal, LedgerTypeRelease, d.MerchantTradeNo)
	})
	if err != nil {
		return false, err
	}
	return expired, nil
}
