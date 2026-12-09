package cryptodeposit_service

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	cryptodepositaddressrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/crypto_deposit_address"
	"p2p-exchange/pkg/tron"
)

const (
	// depositAddressChain crypto_deposit_addresses.chain 的 TRON 值。
	depositAddressChain = "TRON"
	// hotWalletCollisionScanLimit 啟動時比對熱錢包地址的 xpub/0/i 與 xpub/1/i 索引數（i = 0..上限-1）。
	hotWalletCollisionScanLimit = 1000
	// maxDerivationAttempts 單次配發遇到派生無效索引時最多嘗試的索引數。
	maxDerivationAttempts = 8
	// depositAddressStartupTimeout 啟動檢查查詢 DB 的逾時。
	depositAddressStartupTimeout = 30 * time.Second
)

var (
	// ErrDepositAddressDisabled 未設定 TRON_DEPOSIT_XPUB，地址配發停用。
	ErrDepositAddressDisabled = errors.New("deposit address allocation is disabled")
	// ErrDepositAddressMismatch 既有地址列與目前設定的 xpub 重新派生結果不一致（不回傳地址）。
	ErrDepositAddressMismatch = errors.New("stored deposit address does not match the configured xpub")
	// ErrDepositAddressReserved 派生出的地址等於熱錢包或 USDT 合約地址。
	ErrDepositAddressReserved = errors.New("derived deposit address collides with a platform address")
	// ErrHotWalletInDepositAccount 熱錢包地址屬於充值 xpub 的同一帳戶（須來自不同種子或不同硬化帳戶）。
	ErrHotWalletInDepositAccount = errors.New("hot wallet address is derived from the deposit xpub account")
)

// DepositAddressAllocator 以帳戶層 xpub 為每位使用者配發唯一且穩定的 TRON 充值地址（xpub/0/i）。
// 服務端只持有 xpub，不持有任何對應私鑰。
type DepositAddressAllocator struct {
	repo cryptodepositaddressrepo.CryptoDepositAddressRepository
	// account 為 nil 代表未設定 xpub，配發停用。
	account *tron.AccountExtendedPublicKey
	// reserved 不得配發的平台地址（熱錢包、USDT 合約），21 位元組。
	reserved [][]byte
}

// NewDepositAddressAllocator 依設定建立配發器。
//
// 未設定 TRON_DEPOSIT_XPUB：配發停用，回傳停用的配發器（服務照常啟動）。
// 已設定時下列任一情況回傳錯誤（啟動失敗）：xpub 不是合法的帳戶層擴充公鑰、
// 熱錢包地址或私鑰格式錯誤、USDT 合約地址格式錯誤、熱錢包地址等於 xpub/0/i 或 xpub/1/i（i < 1000）。
// 錯誤訊息與日誌不含 xpub 或私鑰內容。
func NewDepositAddressAllocator(cfg *config.Config, repo cryptodepositaddressrepo.CryptoDepositAddressRepository) (*DepositAddressAllocator, error) {
	conf := cfg.Tron
	if conf.DepositXPub == "" {
		logx.Info("[deposit-address] disabled: TRON_DEPOSIT_XPUB is not set")
		return &DepositAddressAllocator{repo: repo}, nil
	}

	account, err := tron.ParseAccountExtendedPublicKey(conf.DepositXPub)
	if err != nil {
		return nil, fmt.Errorf("TRON_DEPOSIT_XPUB is invalid: %w", err)
	}

	hotWallets, err := hotWalletAddresses(conf)
	if err != nil {
		return nil, err
	}
	if err := checkHotWalletOutsideAccount(account, hotWallets); err != nil {
		return nil, err
	}

	contract, err := tron.ParseAddress(conf.USDTContractAddress)
	if err != nil {
		return nil, errors.New("Tron.USDTContractAddress is invalid")
	}

	return &DepositAddressAllocator{
		repo:     repo,
		account:  account,
		reserved: append(hotWallets, contract),
	}, nil
}

// hotWalletAddresses 熱錢包設定的地址，以及由熱錢包私鑰推得的地址（皆有設定時兩者都列入）。
func hotWalletAddresses(conf config.TronConf) ([][]byte, error) {
	var addrs [][]byte
	if conf.HotWalletAddress != "" {
		addr, err := tron.ParseAddress(conf.HotWalletAddress)
		if err != nil {
			return nil, errors.New("TRON_HOT_WALLET_ADDRESS is invalid")
		}
		addrs = append(addrs, addr)
	}
	if conf.HotWalletPrivateKey != "" {
		keyBytes, err := hex.DecodeString(conf.HotWalletPrivateKey)
		if err != nil || len(keyBytes) != 32 {
			return nil, errors.New("TRON_HOT_WALLET_PRIVATE_KEY must be 32-byte hex")
		}
		addrs = append(addrs, tron.PublicKeyToTronAddress(secp256k1.PrivKeyFromBytes(keyBytes).PubKey()))
	}
	return addrs, nil
}

// checkHotWalletOutsideAccount 熱錢包地址不得落在 xpub 帳戶的外部或內部分支前 1000 個索引。
// 熱錢包須來自不同種子（至少不同硬化帳戶），否則持有 xpub 與任一子私鑰即可推出整個帳戶的私鑰。
func checkHotWalletOutsideAccount(account *tron.AccountExtendedPublicKey, hotWallets [][]byte) error {
	if len(hotWallets) == 0 {
		return nil
	}
	for _, branch := range []uint32{tron.ExternalBranch, tron.InternalBranch} {
		for i := uint32(0); i < hotWalletCollisionScanLimit; i++ {
			derived, err := account.Address(branch, i)
			if errors.Is(err, tron.ErrDerivedKeyInvalid) {
				continue
			}
			if err != nil {
				return fmt.Errorf("derive deposit account address: %w", err)
			}
			for _, hot := range hotWallets {
				if bytes.Equal(derived, hot) {
					return ErrHotWalletInDepositAccount
				}
			}
		}
	}
	return nil
}

// Enabled 是否已設定 xpub（配發啟用）。
func (a *DepositAddressAllocator) Enabled() bool { return a.account != nil }

// GetOrCreate 回傳使用者的專屬充值地址，尚未配發時配發一個新地址。
//
// 並發呼叫只會產生一筆地址（UNIQUE(user_id, chain) 搭配 ON CONFLICT DO NOTHING 後再讀）；
// 回傳前一律以目前 xpub 重新派生比對地址與指紋，不一致時回傳 ErrDepositAddressMismatch 且不回傳地址。
// 派生索引被重複使用（地址或索引衝突）時回傳錯誤，不新增資料。
func (a *DepositAddressAllocator) GetOrCreate(ctx context.Context, userID int64) (string, error) {
	if a.account == nil {
		return "", ErrDepositAddressDisabled
	}

	existing, err := a.repo.FindByUser(ctx, userID, depositAddressChain)
	if err == nil {
		return a.verified(existing)
	}
	if !errors.Is(err, sqlx.ErrNotFound) {
		return "", fmt.Errorf("find deposit address: %w", err)
	}

	candidate, err := a.newCandidate(ctx, userID)
	if err != nil {
		return "", err
	}
	if _, err := a.repo.InsertIfUserAbsent(ctx, candidate); err != nil {
		return "", fmt.Errorf("insert deposit address: %w", err)
	}

	stored, err := a.repo.FindByUser(ctx, userID, depositAddressChain)
	if err != nil {
		return "", fmt.Errorf("re-read deposit address: %w", err)
	}
	return a.verified(stored)
}

// newCandidate 取下一個派生索引並派生地址；派生無效的索引略過，改用下一個。
func (a *DepositAddressAllocator) newCandidate(ctx context.Context, userID int64) (*entity.CryptoDepositAddress, error) {
	for attempt := 0; attempt < maxDerivationAttempts; attempt++ {
		index, err := a.repo.NextDerivationIndex(ctx)
		if err != nil {
			return nil, fmt.Errorf("next derivation index: %w", err)
		}
		if index < 0 || index > math.MaxInt32 {
			return nil, fmt.Errorf("derivation index %d out of range", index)
		}
		addr, err := a.account.Address(tron.ExternalBranch, uint32(index))
		if errors.Is(err, tron.ErrDerivedKeyInvalid) {
			logx.Errorf("[deposit-address] derivation index %d is invalid, skipping", index)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("derive deposit address: %w", err)
		}
		for _, reserved := range a.reserved {
			if bytes.Equal(addr, reserved) {
				return nil, ErrDepositAddressReserved
			}
		}
		encoded, err := tron.BytesToTronBase58(addr)
		if err != nil {
			return nil, fmt.Errorf("encode deposit address: %w", err)
		}
		return &entity.CryptoDepositAddress{
			UserID:          userID,
			Chain:           depositAddressChain,
			Address:         encoded,
			DerivationIndex: index,
			XPubFingerprint: a.account.KeyFingerprint(),
		}, nil
	}
	return nil, errors.New("no valid derivation index found")
}

// verified 以目前 xpub 重新派生比對地址列，一致時回傳地址。
func (a *DepositAddressAllocator) verified(row *entity.CryptoDepositAddress) (string, error) {
	if err := a.verifyRow(row); err != nil {
		logx.Errorf("[deposit-address] user %d index %d: %v", row.UserID, row.DerivationIndex, err)
		return "", err
	}
	return row.Address, nil
}

func (a *DepositAddressAllocator) verifyRow(row *entity.CryptoDepositAddress) error {
	if row.Chain != depositAddressChain || row.XPubFingerprint != a.account.KeyFingerprint() {
		return ErrDepositAddressMismatch
	}
	if row.DerivationIndex < 0 || row.DerivationIndex > math.MaxInt32 {
		return ErrDepositAddressMismatch
	}
	addr, err := a.account.Address(tron.ExternalBranch, uint32(row.DerivationIndex))
	if err != nil {
		return ErrDepositAddressMismatch
	}
	encoded, err := tron.BytesToTronBase58(addr)
	if err != nil || encoded != row.Address {
		return ErrDepositAddressMismatch
	}
	return nil
}

// VerifyStoredAddresses 啟動檢查：所有地址列的 xpub 指紋皆須等於目前 xpub 的指紋，
// 且派生索引最小與最大的兩列以目前 xpub 重新派生後地址相同。任一不符或查詢失敗回傳錯誤。
// 未設定 xpub 時不查詢 DB。
func (a *DepositAddressAllocator) VerifyStoredAddresses(ctx context.Context) error {
	if a.account == nil {
		return nil
	}
	fingerprints, err := a.repo.ListFingerprints(ctx)
	if err != nil {
		return fmt.Errorf("list deposit address fingerprints: %w", err)
	}
	for _, fp := range fingerprints {
		if fp != a.account.KeyFingerprint() {
			return fmt.Errorf("%w: a stored row uses a different xpub", ErrDepositAddressMismatch)
		}
	}
	lowest, highest, err := a.repo.FindIndexBounds(ctx)
	if err != nil {
		return fmt.Errorf("find deposit address index bounds: %w", err)
	}
	for _, row := range []*entity.CryptoDepositAddress{lowest, highest} {
		if row == nil {
			continue
		}
		if err := a.verifyRow(row); err != nil {
			return fmt.Errorf("%w: derivation index %d", err, row.DerivationIndex)
		}
	}

	firstAddress := "(invalid derivation)"
	if addr, err := a.account.Address(tron.ExternalBranch, 0); err == nil {
		firstAddress, _ = tron.BytesToTronBase58(addr)
	}
	logx.Infof("[deposit-address] enabled: xpub fingerprint=%s, /0/0 address=%s", a.account.KeyFingerprint(), firstAddress)
	return nil
}

// RunDepositAddressStartupCheck 供 fx.Invoke 於啟動時執行 VerifyStoredAddresses；回傳錯誤即啟動失敗。
func RunDepositAddressStartupCheck(a *DepositAddressAllocator) error {
	ctx, cancel := context.WithTimeout(context.Background(), depositAddressStartupTimeout)
	defer cancel()
	return a.VerifyStoredAddresses(ctx)
}
