package backendledger_service

import "testing"

func strPtr(s string) *string { return &s }

func TestRefKindOf(t *testing.T) {
	cases := []struct {
		name       string
		ledgerType string
		ref        *string
		want       string
	}{
		{"信用卡充值建立", "fiat_dep_lock", strPtr("P000000000000001"), refKindFiatDeposit},
		{"信用卡充值入帳", "fiat_dep_credit", strPtr("P000000000000001"), refKindFiatDeposit},
		{"信用卡充值移除鎖定", "fiat_dep_release", strPtr("P000000000000001"), refKindFiatDeposit},
		{"鏈上充值", "crypto_deposit", strPtr("CD20261209000000000001"), refKindCryptoDeposit},
		{"提幣出金", "crypto_withdraw", strPtr("CW20261209000000000001"), refKindWithdrawal},
		{"提幣手續費", "fee_deduct", strPtr("CW20261209000000000001"), refKindWithdrawal},
		{"提幣網路費", "network_fee_deduct", strPtr("CW20261209000000000001"), refKindWithdrawal},
		{"提幣鎖定", "freeze", strPtr("CW20261209000000000001"), refKindWithdrawal},
		{"提幣解除", "unfreeze", strPtr("CW20261209000000000001"), refKindWithdrawal},
		{"訂單鎖定", "freeze", strPtr("P2P20261209000000000001"), refKindOrder},
		{"訂單轉出", "transfer_out", strPtr("P2P20261209000000000001"), refKindOrder},
		{"掛單鎖定", "freeze", strPtr("L12"), refKindListing},
		{"掛單解除", "unfreeze", strPtr("L12"), refKindListing},
		{"無單號", "deposit", nil, refKindNone},
		{"空字串單號", "deposit", strPtr(""), refKindNone},
		{"L 開頭但非數字", "freeze", strPtr("L12x"), refKindUnknown},
		{"未知格式", "transfer_in", strPtr("ZZ-1"), refKindUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := refKindOf(tc.ledgerType, tc.ref); got != tc.want {
				t.Fatalf("refKindOf(%s, %v) = %s, want %s", tc.ledgerType, tc.ref, got, tc.want)
			}
		})
	}
}

func TestEveryLedgerTypeHasBalanceKind(t *testing.T) {
	// 與 migration 029 的 wallet_ledgers_type_check 一致：每種類型都必須有對應的餘額種類，否則篩選會拒絕合法類型。
	for _, ledgerType := range []string{"deposit", "withdraw", "freeze", "unfreeze", "transfer_in", "transfer_out", "fee_deduct",
		"crypto_deposit", "crypto_withdraw", "fiat_deposit", "fiat_withdraw", "fiat_dep_lock", "fiat_dep_credit", "fiat_dep_release",
		"network_fee_deduct"} {
		if kind := balanceKindByType[ledgerType]; kind != balanceAvailable && kind != balanceLocked {
			t.Fatalf("type %s has no balance kind (%q)", ledgerType, kind)
		}
	}
	if kind := balanceKindByType["network_fee_deduct"]; kind != balanceLocked {
		t.Fatalf("network_fee_deduct balance kind = %q, want locked", kind)
	}
}
