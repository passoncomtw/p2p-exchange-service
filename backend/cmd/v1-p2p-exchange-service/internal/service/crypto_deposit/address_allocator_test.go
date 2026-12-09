// 充值地址配發器的單元測試：不連 DB，以會在被呼叫時失敗的假 repository 確認停用與啟動拒絕的情境不查詢 DB。
// 擴充金鑰皆取自 BIP32 規格公布的測試向量（見 pkg/tron/trontest/bip32.go）。
package cryptodeposit_service

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	"p2p-exchange/pkg/tron"
	"p2p-exchange/pkg/tron/trontest"
)

// failingAddressRepo 任何呼叫都記錄並回傳錯誤。
type failingAddressRepo struct{ calls int }

var errUnexpectedQuery = errors.New("unexpected repository call")

func (r *failingAddressRepo) FindByUser(context.Context, int64, string) (*entity.CryptoDepositAddress, error) {
	r.calls++
	return nil, errUnexpectedQuery
}
func (r *failingAddressRepo) NextDerivationIndex(context.Context) (int64, error) {
	r.calls++
	return 0, errUnexpectedQuery
}
func (r *failingAddressRepo) InsertIfUserAbsent(context.Context, *entity.CryptoDepositAddress) (bool, error) {
	r.calls++
	return false, errUnexpectedQuery
}
func (r *failingAddressRepo) ListFingerprints(context.Context) ([]string, error) {
	r.calls++
	return nil, errUnexpectedQuery
}
func (r *failingAddressRepo) FindIndexBounds(context.Context) (*entity.CryptoDepositAddress, *entity.CryptoDepositAddress, error) {
	r.calls++
	return nil, nil, errUnexpectedQuery
}
func (r *failingAddressRepo) ListForScan(context.Context, int) ([]*entity.CryptoDepositAddressScan, error) {
	r.calls++
	return nil, errUnexpectedQuery
}
func (r *failingAddressRepo) MarkScanned(context.Context, int64, *int64) error {
	r.calls++
	return errUnexpectedQuery
}
func (r *failingAddressRepo) IsAllocated(context.Context, string) (bool, error) {
	r.calls++
	return false, errUnexpectedQuery
}

// depositTronConf 以 trontest 的固定地址作為熱錢包與 USDT 合約（皆與 xpub 帳戶無關）。
func depositTronConf(xpub string) config.TronConf {
	return config.TronConf{
		HotWalletAddress:    platformAddr,
		USDTContractAddress: usdtAddr,
		DepositXPub:         xpub,
	}
}

// captureLogs 在 fn 執行期間收集 logx 輸出。
func captureLogs(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	logx.SetWriter(logx.NewWriter(&buf))
	defer logx.Reset()
	fn()
	return buf.String()
}

func assertNoInputFragment(t *testing.T, text, input string) {
	t.Helper()
	for i := 0; i+8 <= len(input); i++ {
		if strings.Contains(text, input[i:i+8]) {
			t.Fatalf("output leaks input fragment %q", input[i:i+8])
		}
	}
}

// TestDepositAddressAllocatorDisabledWithoutXPub 未設定 xpub：建立成功（服務照常啟動）、啟動檢查不查詢 DB、配發回停用錯誤。
func TestDepositAddressAllocatorDisabledWithoutXPub(t *testing.T) {
	repo := &failingAddressRepo{}
	a, err := NewDepositAddressAllocator(&config.Config{Tron: depositTronConf("")}, repo)
	if err != nil {
		t.Fatalf("disabled allocator must not fail startup: %v", err)
	}
	if a.Enabled() {
		t.Fatal("allocator must be disabled without xpub")
	}
	if err := RunDepositAddressStartupCheck(a); err != nil {
		t.Fatalf("startup check without xpub: %v", err)
	}
	if _, err := a.GetOrCreate(context.Background(), 1); !errors.Is(err, ErrDepositAddressDisabled) {
		t.Fatalf("GetOrCreate err = %v, want ErrDepositAddressDisabled", err)
	}
	if repo.calls != 0 {
		t.Fatalf("repository called %d times while disabled", repo.calls)
	}
}

// TestDepositAddressAllocatorRejectsInvalidXPub 格式錯誤的 xpub 使啟動失敗，錯誤與日誌不含輸入的任何 8 字元片段。
func TestDepositAddressAllocatorRejectsInvalidXPub(t *testing.T) {
	cc := [32]byte{1}
	variant, err := trontest.ReplaceExtendedKeyFields(trontest.BIP32V1AccountXPub, []byte{0x04, 0x35, 0x87, 0xCF}, nil, nil, cc[:])
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		trontest.BIP32V1AccountXPrv,
		trontest.BIP32V2MasterXPub,
		trontest.BIP32V1Depth4XPub,
		trontest.BIP32V2NonHardenedDepth3XPub,
		variant,
		trontest.BIP32V1AccountXPub + " ",
		"zzQQ-garbage-9876-input",
	} {
		repo := &failingAddressRepo{}
		var buildErr error
		logs := captureLogs(t, func() {
			_, buildErr = NewDepositAddressAllocator(&config.Config{Tron: depositTronConf(input)}, repo)
		})
		if buildErr == nil {
			t.Fatalf("invalid xpub accepted")
		}
		assertNoInputFragment(t, buildErr.Error(), input)
		assertNoInputFragment(t, logs, input)
		if repo.calls != 0 {
			t.Fatalf("repository called while rejecting xpub")
		}
	}
}

// TestDepositAddressAllocatorRejectsHotWalletInAccount 熱錢包為同一 xpub 帳戶的子金鑰時啟動失敗：
// 以 BIP32 公開向量私鑰路徑派生 /0/5 私鑰作為熱錢包、同帳戶 xpub 作為充值 xpub。
func TestDepositAddressAllocatorRejectsHotWalletInAccount(t *testing.T) {
	account, err := tron.ParseAccountExtendedPublicKey(trontest.BIP32V1AccountXPub)
	if err != nil {
		t.Fatal(err)
	}
	external5Key, err := trontest.DerivePrivateKeyHex(trontest.BIP32V1AccountXPrv, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	external5, _ := account.Address(tron.ExternalBranch, 5)
	internal999, _ := account.Address(tron.InternalBranch, 999)
	external5Addr, _ := tron.BytesToTronBase58(external5)
	internal999Addr, _ := tron.BytesToTronBase58(internal999)

	cases := []struct {
		name    string
		address string
		key     string
	}{
		{"private key and address of /0/5", external5Addr, external5Key},
		{"private key of /0/5 with unrelated address", platformAddr, external5Key},
		{"address of /1/999", internal999Addr, ""},
	}
	for _, tc := range cases {
		conf := depositTronConf(trontest.BIP32V1AccountXPub)
		conf.HotWalletAddress = tc.address
		conf.HotWalletPrivateKey = tc.key
		_, err := NewDepositAddressAllocator(&config.Config{Tron: conf}, &failingAddressRepo{})
		if !errors.Is(err, ErrHotWalletInDepositAccount) {
			t.Fatalf("%s: err = %v, want ErrHotWalletInDepositAccount", tc.name, err)
		}
		if strings.Contains(err.Error(), external5Key[:8]) {
			t.Fatalf("%s: error leaks private key", tc.name)
		}
	}

	// 與帳戶無關的熱錢包可正常啟用。
	a, err := NewDepositAddressAllocator(&config.Config{Tron: depositTronConf(trontest.BIP32V1AccountXPub)}, &failingAddressRepo{})
	if err != nil || !a.Enabled() {
		t.Fatalf("unrelated hot wallet: enabled=%v err=%v", a != nil && a.Enabled(), err)
	}
}

// TestDepositAddressAllocatorRejectsMalformedPlatformConfig 已設定 xpub 時，熱錢包或合約地址格式錯誤即啟動失敗，錯誤不含私鑰內容。
func TestDepositAddressAllocatorRejectsMalformedPlatformConfig(t *testing.T) {
	for name, mutate := range map[string]func(*config.TronConf){
		"hot wallet address": func(c *config.TronConf) { c.HotWalletAddress = "T-not-an-address" },
		"hot wallet key":     func(c *config.TronConf) { c.HotWalletPrivateKey = "zz-secret-material-zz" },
		"usdt contract":      func(c *config.TronConf) { c.USDTContractAddress = "" },
	} {
		conf := depositTronConf(trontest.BIP32V1AccountXPub)
		mutate(&conf)
		_, err := NewDepositAddressAllocator(&config.Config{Tron: conf}, &failingAddressRepo{})
		if err == nil {
			t.Fatalf("%s: malformed config accepted", name)
		}
		if strings.Contains(err.Error(), "secret-material") {
			t.Fatalf("%s: error leaks key content", name)
		}
	}
}
