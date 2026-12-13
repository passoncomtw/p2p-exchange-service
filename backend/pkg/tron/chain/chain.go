// Package chain 是處理 Tron 鏈上事務的模組：Nile／主網端點設定、地址驗證、TRX 與 USDT 餘額、
// TRX 與 USDT（TRC-20）轉帳、交易狀態查詢。
//
// 端點設定與地址驗證使用 tron-go-sdk（github.com/mehdi124/tron-go-sdk）；
// 節點呼叫與轉帳走 pkg/tron：節點建立的未簽章交易一律先驗證轉出方、收款方、金額後才簽章廣播。
// 不使用 SDK 的轉帳 API，因其請求型別位於 SDK 的 internal 套件（外部無法帶入動態地址與金額），
// 且會直接簽署節點回傳的交易。
package chain

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/mehdi124/tron-go-sdk/sdk"
	"github.com/mehdi124/tron-go-sdk/sdk/wallet"
	"github.com/shopspring/decimal"

	"p2p-exchange/pkg/tron"
)

// Network Tron 網路。
type Network string

const (
	NetworkNile    Network = "nile"
	NetworkMainnet Network = "mainnet"
)

const (
	// NileEndpoint TronGrid 的 Nile 測試網節點。
	NileEndpoint = "https://nile.trongrid.io"
	// NileExEndpoint Nile 官方節點，可替代 NileEndpoint。
	NileExEndpoint = "https://api.nileex.io"
	// MainnetEndpoint TronGrid 主網節點（需 API key）。
	MainnetEndpoint = "https://api.trongrid.io"

	// NileUSDTContract Nile 測試網的 USDT 合約。
	NileUSDTContract = "TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj"
	// MainnetUSDTContract 主網的 USDT 合約。
	MainnetUSDTContract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"

	// maxTxExpirationAhead 節點建立的交易 expiration 最多可晚於現在多久，超過即拒絕簽章。
	maxTxExpirationAhead = 10 * time.Minute
)

// mainnetHosts 主網節點主機；Nile 設定連到這些主機視為設定錯誤。
var mainnetHosts = map[string]bool{"api.trongrid.io": true, "api.tronstack.io": true}

// nileHosts Nile 節點主機；主網設定連到這些主機視為設定錯誤。
var nileHosts = map[string]bool{"nile.trongrid.io": true, "api.nileex.io": true}

// Config 模組設定。Endpoint、USDTContract 空白時依 Network 取預設值。
type Config struct {
	Network      Network
	Endpoint     string
	APIKey       string
	USDTContract string
	// HTTPClient 選填；未設定時使用 pkg/tron 的預設逾時。
	HTTPClient *http.Client
}

// Account 轉出帳戶。PrivateKeyHex 須與 Address 對應，否則拒絕轉帳。
type Account struct {
	Address       string
	PrivateKeyHex string
}

// TxStatus 交易在固化節點上的狀態。
type TxStatus string

const (
	// TxPending 尚未固化（或尚未上鏈），呼叫端應稍後再查。
	TxPending TxStatus = "pending"
	// TxConfirmed 已固化且執行成功。
	TxConfirmed TxStatus = "confirmed"
	// TxFailed 已固化但合約執行失敗（REVERT、OUT_OF_ENERGY 等）。
	TxFailed TxStatus = "failed"
)

// Service Tron 鏈上事務模組。
type Service struct {
	network      Network
	endpoint     string
	usdtContract string
	node         *tron.Client
	wallet       *wallet.Wallet
	now          func() time.Time
}

// New 依設定建立模組；網路與端點不相符（例如 Nile 連到主網節點）或主網缺 API key 時回傳錯誤。
func New(cfg Config) (*Service, error) {
	sdkCfg, err := resolveSDKConfig(cfg)
	if err != nil {
		return nil, err
	}
	usdt := cfg.USDTContract
	if usdt == "" {
		usdt = defaultUSDTContract(cfg.Network)
	}
	if _, err := tron.ParseAddress(usdt); err != nil {
		return nil, fmt.Errorf("chain: invalid USDT contract address: %w", err)
	}
	if cfg.Network == NetworkNile && usdt == MainnetUSDTContract {
		return nil, errors.New("chain: nile network must not use the mainnet USDT contract")
	}

	node := tron.NewClient(sdkCfg.Endpoint, cfg.APIKey)
	if cfg.HTTPClient != nil {
		node = tron.NewClientWithHTTP(sdkCfg.Endpoint, cfg.APIKey, cfg.HTTPClient)
	}
	return &Service{
		network:      cfg.Network,
		endpoint:     sdkCfg.Endpoint,
		usdtContract: usdt,
		node:         node,
		wallet:       wallet.New(nil, &wallet.Config{}),
		now:          time.Now,
	}, nil
}

// resolveSDKConfig 以 tron-go-sdk 的設定決定端點，並檢查網路與端點一致。
func resolveSDKConfig(cfg Config) (*sdk.Config, error) {
	var sdkCfg *sdk.Config
	switch cfg.Network {
	case NetworkNile:
		endpoint := cfg.Endpoint
		if endpoint == "" {
			endpoint = NileEndpoint
		}
		sdkCfg = sdk.NewConfigWithCustomEndpoint(sdk.NetworkTestnet, cfg.APIKey, endpoint)
	case NetworkMainnet:
		if cfg.APIKey == "" {
			return nil, errors.New("chain: mainnet requires an API key")
		}
		sdkCfg = sdk.DefaultConfig(sdk.NetworkMainnet, cfg.APIKey)
		if cfg.Endpoint != "" {
			sdkCfg = sdk.NewConfigWithCustomEndpoint(sdk.NetworkMainnet, cfg.APIKey, cfg.Endpoint)
		}
	default:
		return nil, fmt.Errorf("chain: unsupported network %q", cfg.Network)
	}

	u, err := url.Parse(sdkCfg.Endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, errors.New("chain: endpoint must be an http(s) URL with a host and no credentials")
	}
	host := u.Hostname()
	if cfg.Network == NetworkNile && mainnetHosts[host] {
		return nil, errors.New("chain: nile network must not connect to a mainnet node")
	}
	if cfg.Network == NetworkMainnet && nileHosts[host] {
		return nil, errors.New("chain: mainnet network must not connect to a nile node")
	}
	return sdkCfg, nil
}

func defaultUSDTContract(n Network) string {
	if n == NetworkMainnet {
		return MainnetUSDTContract
	}
	return NileUSDTContract
}

// Network 目前連線的網路。
func (s *Service) Network() Network { return s.network }

// Endpoint 目前連線的節點網址。
func (s *Service) Endpoint() string { return s.endpoint }

// USDTContract 目前使用的 USDT 合約地址。
func (s *Service) USDTContract() string { return s.usdtContract }

// ValidateAddress 檢查是否為合法的 Base58Check Tron 地址（T 開頭、checksum 正確）。
func (s *Service) ValidateAddress(address string) bool {
	return s.wallet.ValidateAddress(address)
}

// TRXBalance 查詢 TRX 餘額；未啟用的帳戶為 0。
func (s *Service) TRXBalance(ctx context.Context, address string) (decimal.Decimal, error) {
	if !s.ValidateAddress(address) {
		return decimal.Zero, errors.New("chain: invalid address")
	}
	sun, err := s.node.GetTRXBalance(ctx, address)
	if err != nil {
		return decimal.Zero, err
	}
	return tron.TRXFromSun(sun), nil
}

// USDTBalance 查詢 USDT 餘額。
func (s *Service) USDTBalance(ctx context.Context, address string) (decimal.Decimal, error) {
	if !s.ValidateAddress(address) {
		return decimal.Zero, errors.New("chain: invalid address")
	}
	bal, err := s.node.GetTRC20Balance(ctx, address, s.usdtContract)
	if err != nil {
		return decimal.Zero, err
	}
	return decimal.NewFromString(bal)
}

// TransferTRX 從 from 轉出 amount TRX 給 to。
// 交易驗證通過後即回傳 txID；廣播失敗時同時回傳 txID 與錯誤，因廣播錯誤不代表交易一定未上鏈，
// 呼叫端應以 TransactionStatus 追蹤，不可直接重送。
func (s *Service) TransferTRX(ctx context.Context, from Account, to string, amount decimal.Decimal) (string, error) {
	owner, recipient, err := s.parseTransferParties(from, to)
	if err != nil {
		return "", err
	}
	sun, err := tron.TRXToSun(amount)
	if err != nil {
		return "", err
	}
	if sun <= 0 {
		return "", errors.New("chain: amount must be positive")
	}
	tx, err := s.node.CreateTRXTransfer(ctx, from.Address, to, sun)
	if err != nil {
		return "", err
	}
	verified, err := tron.VerifyUnsignedTRXTransfer(tx, tron.TRXTransferExpectation{
		Owner: owner, To: recipient, AmountSun: sun,
		Now: s.now(), MaxExpirationAhead: maxTxExpirationAhead,
	})
	if err != nil {
		return "", fmt.Errorf("chain: node returned an unexpected transaction: %w", err)
	}
	return s.signAndBroadcast(ctx, tx, verified.TxID, verified.RawDataHex, from.PrivateKeyHex)
}

// TransferUSDT 從 from 轉出 amount USDT 給 to。txID 與錯誤的語意同 TransferTRX。
func (s *Service) TransferUSDT(ctx context.Context, from Account, to string, amount decimal.Decimal) (string, error) {
	owner, recipient, err := s.parseTransferParties(from, to)
	if err != nil {
		return "", err
	}
	sun, err := tron.USDTToSun(amount.String())
	if err != nil {
		return "", err
	}
	if sun.Sign() <= 0 || !tron.USDTFromSunInt(sun).Equal(amount) {
		return "", errors.New("chain: amount must be positive with at most 6 decimals")
	}
	contract, err := tron.ParseAddress(s.usdtContract)
	if err != nil {
		return "", err
	}
	tx, err := s.node.TriggerTRC20Transfer(ctx, from.Address, to, s.usdtContract, sun)
	if err != nil {
		return "", err
	}
	verified, err := tron.VerifyUnsignedTRC20Transfer(tx, tron.TRC20TransferExpectation{
		Owner: owner, Contract: contract, To: recipient, Amount: sun,
		MaxFeeLimit: tron.TRC20TransferFeeLimitSun,
		Now:         s.now(), MaxExpirationAhead: maxTxExpirationAhead,
	})
	if err != nil {
		return "", fmt.Errorf("chain: node returned an unexpected transaction: %w", err)
	}
	return s.signAndBroadcast(ctx, tx, verified.TxID, verified.RawDataHex, from.PrivateKeyHex)
}

// TransactionStatus 查詢交易在固化節點上的狀態。
func (s *Service) TransactionStatus(ctx context.Context, txID string) (TxStatus, error) {
	if !tron.IsTxID(txID) {
		return "", errors.New("chain: invalid transaction id")
	}
	info, found, err := s.node.GetSolidTransactionInfo(ctx, txID)
	if err != nil {
		return "", err
	}
	switch {
	case !found:
		return TxPending, nil
	case info.Failed():
		return TxFailed, nil
	default:
		return TxConfirmed, nil
	}
}

// parseTransferParties 驗證轉出帳戶（私鑰須對應地址）與收款地址，回傳兩者的 21 位元組地址。
func (s *Service) parseTransferParties(from Account, to string) ([]byte, []byte, error) {
	if !s.ValidateAddress(from.Address) || !s.ValidateAddress(to) {
		return nil, nil, errors.New("chain: invalid address")
	}
	owner, err := tron.ParseAddress(from.Address)
	if err != nil {
		return nil, nil, err
	}
	recipient, err := tron.ParseAddress(to)
	if err != nil {
		return nil, nil, err
	}
	if bytes.Equal(owner, recipient) {
		return nil, nil, errors.New("chain: sender and recipient are the same address")
	}
	keyAddr, err := addressOfPrivateKey(from.PrivateKeyHex)
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(keyAddr, owner) {
		return nil, nil, errors.New("chain: private key does not match the sender address")
	}
	return owner, recipient, nil
}

// signAndBroadcast 簽章失敗時交易未送出，不回傳 txID；送出後才回傳 txID（廣播錯誤時一併回傳）。
func (s *Service) signAndBroadcast(ctx context.Context, tx *tron.UnsignedTx, txID, rawDataHex, privateKeyHex string) (string, error) {
	sig, err := tron.SignRawDataHex(rawDataHex, privateKeyHex)
	if err != nil {
		return "", err
	}
	return txID, s.node.BroadcastTransaction(ctx, tx.JSON, sig)
}

// addressOfPrivateKey 由 32 位元組私鑰算出 21 位元組 Tron 地址；錯誤訊息不含私鑰內容。
func addressOfPrivateKey(privateKeyHex string) ([]byte, error) {
	b, err := hex.DecodeString(privateKeyHex)
	if err != nil || len(b) != 32 {
		return nil, errors.New("chain: private key must be 32 bytes of hex")
	}
	key := secp256k1.PrivKeyFromBytes(b)
	return tron.PublicKeyToTronAddress(key.PubKey()), nil
}
