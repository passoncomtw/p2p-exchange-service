package fiatdeposit_service

import (
	"testing"

	"github.com/shopspring/decimal"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/pkg/ecpay"
)

// TestPlanSettlementPaymentType 綠界確認的付款方式依充值訂單的付款方式比對：信用卡只接受 Credit_、ATM 只接受 ATM_，
// 其餘（含大小寫不同、空值與未知的訂單付款方式）一律不入帳並記 wrong_payment_type；相符時入帳數量照常換算。
func TestPlanSettlementPaymentType(t *testing.T) {
	cases := []struct {
		method, paymentType string
		credit              bool
	}{
		{entity.FiatDepositMethodCredit, "Credit_CreditCard", true},
		{entity.FiatDepositMethodCredit, "ATM_TAISHIN", false},
		{entity.FiatDepositMethodCredit, "", false},
		{entity.FiatDepositMethodATM, "ATM_TAISHIN", true},
		{entity.FiatDepositMethodATM, "ATM_BOT", true},
		{entity.FiatDepositMethodATM, "Credit_CreditCard", false},
		{entity.FiatDepositMethodATM, "atm_TAISHIN", false},
		{entity.FiatDepositMethodATM, "CVS_CVS", false},
		{entity.FiatDepositMethodATM, "", false},
		{"", "Credit_CreditCard", false},
		{"cvs", "CVS_CVS", false},
	}
	for _, tc := range cases {
		d := &entity.FiatDeposit{
			PaymentMethod: tc.method,
			ExchangeRate:  decimal.NewNullDecimal(decimal.NewFromInt(32)),
			LockedUSDT:    decimal.NewNullDecimal(decimal.RequireFromString("31.25")),
		}
		plan := planSettlement(d, &ecpay.TradeInfo{PaymentType: tc.paymentType, TradeAmt: 1000})
		if tc.credit {
			if plan.rejectKind != "" || !plan.credit.Equal(decimal.RequireFromString("31.25")) {
				t.Errorf("%s/%s: plan = %+v, want credit 31.25", tc.method, tc.paymentType, plan)
			}
			continue
		}
		if plan.rejectKind != entity.PaymentAnomalyWrongPaymentType || plan.credit.IsPositive() {
			t.Errorf("%s/%s: plan = %+v, want wrong_payment_type", tc.method, tc.paymentType, plan)
		}
	}
}
