package server

import (
	"net/http"
	"testing"

	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
)

// TestMerchantWithdrawInfoAndFeeGuard 商家下發：費用資訊可查；超過 6 位小數、超過可用額度與費用不符都被拒絕，
// 不建立提幣也不鎖定；費用相符才成立，建立時保存手續費與預估到帳。
func TestMerchantWithdrawInfoAndFeeGuard(t *testing.T) {
	h := newBizHarness(t)
	m := h.newActiveMerchant(t, "100")
	const withdrawPath = "/merchant/wallets/crypto/withdraw"

	h.expectStatus(t, "info without token", http.StatusUnauthorized, http.MethodGet, "/merchant/wallets/crypto/withdraw-info", "", nil)
	var info app_interface.CryptoWithdrawInfoResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/withdraw-info", m.token, nil, &info)
	if info.Currency != "USDT" || info.Network != "TRC20" || info.Fee != "1" || info.NetworkFee != "0" || info.MinAmount != "10" {
		t.Fatalf("withdraw info = %+v", info)
	}

	body := func(amount, expectedFee string) map[string]any {
		return map[string]any{"toAddress": bizTronAddress, "amount": amount, "expectedFee": expectedFee, "expectedNetworkFee": "0", "totpCode": h.freshCode(t, m)}
	}
	count := func() int64 {
		return h.count(t, `SELECT COUNT(*) FROM crypto_withdrawals WHERE user_id = $1`, m.appUserID)
	}

	h.expectStatus(t, "7 decimals", http.StatusBadRequest, http.MethodPost, withdrawPath, m.token, body("10.0000001", "1"))
	h.expectStatus(t, "below minimum", http.StatusBadRequest, http.MethodPost, withdrawPath, m.token, body("9.999999", "1"))
	h.expectStatus(t, "over available", http.StatusBadRequest, http.MethodPost, withdrawPath, m.token, body("100.000001", "1"))
	h.expectStatus(t, "stale fee", http.StatusConflict, http.MethodPost, withdrawPath, m.token, body("20", "2"))
	missingNetworkFee := body("20", "1")
	delete(missingNetworkFee, "expectedNetworkFee")
	h.expectStatus(t, "missing network fee", http.StatusBadRequest, http.MethodPost, withdrawPath, m.token, missingNetworkFee)
	if count() != 0 {
		t.Fatal("rejected requests created a withdrawal")
	}
	h.requireBalance(t, "after rejections", m.appUserID, "100", "0")

	var created app_interface.CryptoWithdrawalItem
	h.mustDo(t, http.MethodPost, withdrawPath, m.token, body("20.123456", info.Fee), &created)
	if created.Amount != "20.123456" || created.Fee != "1" || created.ReceiveAmount != "19.123456" || created.Status != "processing" {
		t.Fatalf("created = %+v", created)
	}
	h.requireBalance(t, "after withdraw", m.appUserID, "79.876544", "20.123456")
}

// TestMerchantCryptoRecordsAreOwnOnly 充值與下發紀錄只含登入商家本人，不因對方的紀錄而變動 total。
func TestMerchantCryptoRecordsAreOwnOnly(t *testing.T) {
	h := newBizHarness(t)
	a, b := h.newActiveMerchant(t, "100"), h.newActiveMerchant(t, "100")

	depositTx := bizUnique("txa")
	h.exec(t, `INSERT INTO crypto_deposits (user_id, amount, tx_hash, from_address, status, deposit_address)
		VALUES ($1, 5, $2, 'Tfrom', 'confirmed', 'Tdeposit')`, a.appUserID, depositTx)
	var withdrawn app_interface.CryptoWithdrawalItem
	h.mustDo(t, http.MethodPost, "/merchant/wallets/crypto/withdraw", a.token,
		map[string]any{"toAddress": bizTronAddress, "amount": "10", "expectedFee": "1", "expectedNetworkFee": "0", "totpCode": h.freshCode(t, a)}, &withdrawn)

	var deposits app_interface.AppListCryptoDepositsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/deposits", a.token, nil, &deposits)
	if deposits.Total != 1 || len(deposits.List) != 1 || deposits.List[0].TxHash != depositTx {
		t.Fatalf("merchant a deposits = %+v", deposits)
	}
	var withdrawals app_interface.AppListCryptoWithdrawalsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/withdrawals", a.token, nil, &withdrawals)
	if withdrawals.Total != 1 || withdrawals.List[0].ID != withdrawn.ID {
		t.Fatalf("merchant a withdrawals = %+v", withdrawals)
	}

	var peerDeposits app_interface.AppListCryptoDepositsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/deposits", b.token, nil, &peerDeposits)
	var peerWithdrawals app_interface.AppListCryptoWithdrawalsResponse
	h.mustDo(t, http.MethodGet, "/merchant/wallets/crypto/withdrawals?limit=100&offset=0", b.token, nil, &peerWithdrawals)
	if peerDeposits.Total != 0 || len(peerDeposits.List) != 0 || peerWithdrawals.Total != 0 || len(peerWithdrawals.List) != 0 {
		t.Fatalf("merchant b sees a's records: %+v / %+v", peerDeposits, peerWithdrawals)
	}
	h.expectStatus(t, "no token deposits", http.StatusUnauthorized, http.MethodGet, "/merchant/wallets/crypto/deposits", "", nil)
}
