// GET /app/wallets/crypto/deposit-info 在專屬地址啟用與停用時的整合測試（TEST_DATABASE_DSN 未設定時略過）。
// 擴充公鑰取自 BIP32 規格公布的測試向量；Tron 熱錢包私鑰為佔位字串（非金鑰），不連線任何外部服務。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/zeromicro/go-zero/rest/handler"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/router"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	cryptodepositrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	kyc_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/kyc"
	"p2p-exchange/internal/response"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

const depositInfoPath = "/app/wallets/crypto/deposit-info"

type depositInfoData struct {
	Address      string `json:"address"`
	Memo         string `json:"memo"`
	MemoRequired bool   `json:"memoRequired"`
}

// approveKYC 直接寫入已通過的實名資料（佔位密文）。
func (h *kycHarness) approveKYC(t *testing.T, u kycUser) {
	t.Helper()
	if _, err := h.db.Exec(context.Background(),
		`INSERT INTO user_kyc (user_id, status, name_enc, id_number_enc, front_photo_enc, front_photo_mime,
		   back_photo_enc, back_photo_mime, reviewed_at, reviewed_by)
		 VALUES ($1, 'approved', '\x00', '\x00', '\x00', 'image/png', '\x00', 'image/png', NOW(), $2)`,
		u.id, h.admins["super"]); err != nil {
		t.Fatal(err)
	}
}

// dedicatedDepositInfoRouter 組出專屬地址啟用（設定 xpub）時的充值資訊路由，與正式路由相同經 App JWT 驗證。
func (h *kycHarness) dedicatedDepositInfoRouter(t *testing.T) http.Handler {
	t.Helper()
	tronConf := config.TronConf{
		Network:             "nile",
		HotWalletAddress:    bizTronAddress,
		USDTContractAddress: "TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj",
		DepositXPub:         trontest.BIP32V1AccountXPub,
	}
	allocator, err := cryptodeposit_service.NewDepositAddressAllocator(&config.Config{Tron: tronConf}, cryptodepositaddressrepo.New(h.conn))
	if err != nil {
		t.Fatal(err)
	}
	serviceConf := tronConf
	serviceConf.HotWalletPrivateKey = "test-placeholder-not-a-key"
	svc := cryptodeposit_service.New(&config.Config{Tron: serviceConf}, cryptodepositrepo.New(h.conn), allocator, h.svc)
	deposit := handlers.NewCryptoDepositHandler(svc, h.svc)

	unauthorized := handler.WithUnauthorizedCallback(func(w http.ResponseWriter, r *http.Request, _ error) {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusUnauthorized, response.Fail(http.StatusUnauthorized, "Unauthorized"))
	})
	rt := router.NewRouter()
	if err := rt.Handle(http.MethodGet, depositInfoPath, handler.Authorize(testAppSecret, unauthorized)(http.HandlerFunc(deposit.GetInfo))); err != nil {
		t.Fatal(err)
	}
	return rt
}

func decodeDepositInfo(t *testing.T, res kycResult) depositInfoData {
	t.Helper()
	var d depositInfoData
	if err := json.Unmarshal(res.data, &d); err != nil {
		t.Fatalf("decode %s: %v", res.raw, err)
	}
	return d
}

// TestDepositInfoIntegration 啟用時已實名使用者取得專屬地址（不需 memo，重複查詢相同）、未實名回 403/40303 且不配發；
// 停用時回傳熱錢包地址與使用者 memo。
func TestDepositInfoIntegration(t *testing.T) {
	h := newKYCHarness(t, true)
	enabled := &kycHarness{handler: h.dedicatedDepositInfoRouter(t)}
	verified := h.newUser(t)
	h.approveKYC(t, verified)
	unverified := h.newUser(t)

	res := enabled.do(t, http.MethodGet, depositInfoPath, unverified.token, "")
	if res.status != http.StatusForbidden || res.code != kyc_service.CodeVerificationRequired {
		t.Fatalf("unverified: %d %s", res.status, res.raw)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM crypto_deposit_addresses WHERE user_id = $1`, unverified.id); n != 0 {
		t.Fatalf("address allocated for unverified user: %d", n)
	}

	res = enabled.do(t, http.MethodGet, depositInfoPath, verified.token, "")
	if res.status != http.StatusOK {
		t.Fatalf("verified: %d %s", res.status, res.raw)
	}
	info := decodeDepositInfo(t, res)
	var stored struct {
		Address string `db:"address"`
		Index   int64  `db:"derivation_index"`
	}
	if err := h.conn.QueryRowCtx(context.Background(), &stored,
		`SELECT address, derivation_index FROM crypto_deposit_addresses WHERE user_id = $1`, verified.id); err != nil {
		t.Fatal(err)
	}
	account, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := account.Address(tron.ExternalBranch, uint32(stored.Index))
	if err != nil {
		t.Fatal(err)
	}
	derived, _ := tron.BytesToTronBase58(raw)
	if info.Address != stored.Address || info.Address != derived || info.Memo != "" || info.MemoRequired {
		t.Fatalf("enabled response = %+v, stored %s, derived %s", info, stored.Address, derived)
	}
	if again := decodeDepositInfo(t, enabled.do(t, http.MethodGet, depositInfoPath, verified.token, "")); again.Address != info.Address {
		t.Fatalf("repeat address %s, want %s", again.Address, info.Address)
	}

	res = h.do(t, http.MethodGet, depositInfoPath, verified.token, "")
	if res.status != http.StatusOK {
		t.Fatalf("disabled: %d %s", res.status, res.raw)
	}
	memoInfo := decodeDepositInfo(t, res)
	if memoInfo.Address != bizTronAddress || memoInfo.Memo != fmt.Sprintf("%08x", verified.id) || !memoInfo.MemoRequired {
		t.Fatalf("disabled response = %+v", memoInfo)
	}
}
