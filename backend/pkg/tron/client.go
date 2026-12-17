package tron

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// defaultHTTPTimeout 單次 TronGrid 呼叫的逾時。
	defaultHTTPTimeout = 15 * time.Second
	// maxResponseBytes 單次回應本文的讀取上限，超過視為錯誤。
	maxResponseBytes = 8 << 20

	// trc20PageLimit TRC-20 轉帳清單每頁筆數（TronGrid 上限 200）。
	trc20PageLimit = 200
	// maxTRC20Pages 單次掃描最多讀取的頁數；超過時整次掃描視為失敗，不採用部分結果。
	maxTRC20Pages = 100

	// TRC20TransferFeeLimitSun 建立 TRC-20 轉帳時要求的 fee_limit（sun），亦為簽章前允許的上限。
	TRC20TransferFeeLimitSun int64 = 10_000_000
)

// Client wraps TronGrid HTTP API calls.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return NewClientWithHTTP(baseURL, apiKey, &http.Client{Timeout: defaultHTTPTimeout})
}

// NewClientWithHTTP 以指定的 http.Client 建立 Client（自訂逾時等）。
func NewClientWithHTTP(baseURL, apiKey string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: httpClient,
	}
}

// HTTPStatusError TronGrid 回應非 2xx。
type HTTPStatusError struct {
	Method     string
	Path       string
	StatusCode int
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("trongrid %s %s: http status %d", e.Method, e.Path, e.StatusCode)
}

// do 送出請求並回傳本文；非 2xx、讀取失敗或超過大小上限一律回傳錯誤。
func (c *Client) do(ctx context.Context, method, path string, reqBody any) ([]byte, error) {
	var body io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("TRON-PRO-API-KEY", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("trongrid %s %s: response too large", method, pathOnly(path))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPStatusError{Method: method, Path: pathOnly(path), StatusCode: resp.StatusCode}
	}
	return data, nil
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	data, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return decodeJSON(data, out, pathOnly(path))
}

func (c *Client) postJSON(ctx context.Context, path string, in, out any) error {
	data, err := c.do(ctx, http.MethodPost, path, in)
	if err != nil {
		return err
	}
	return decodeJSON(data, out, path)
}

func decodeJSON(data []byte, out any, path string) error {
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("trongrid %s: decode response: %w", path, err)
	}
	return nil
}

func pathOnly(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		return path[:i]
	}
	return path
}

// IsTxID 回傳 s 是否為 64 位十六進位的交易雜湊。
func IsTxID(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// TRC20Transfer is one item from the TronGrid TRC-20 transfer list.
// 清單欄位只用來發現交易雜湊；金額與收款方一律以固化節點的交易收據為準。
type TRC20Transfer struct {
	TransactionID  string `json:"transaction_id"`
	From           string `json:"from"`
	To             string `json:"to"`
	Type           string `json:"type"`
	Value          string `json:"value"`
	BlockTimestamp int64  `json:"block_timestamp"`
}

type trc20ListResp struct {
	Success *bool           `json:"success"`
	Data    []TRC20Transfer `json:"data"`
	Meta    struct {
		Fingerprint string `json:"fingerprint"`
	} `json:"meta"`
}

// GetIncomingTRC20Transfers returns all incoming TRC-20 transfers to address for the given contract
// since minTimestampMs (milliseconds, inclusive), following fingerprint pagination to the last page.
// 任何一頁失敗即整體回傳錯誤，不回傳部分結果。
func (c *Client) GetIncomingTRC20Transfers(ctx context.Context, address, contractAddress string, minTimestampMs int64) ([]TRC20Transfer, error) {
	var all []TRC20Transfer
	fingerprint := ""
	seen := map[string]bool{}
	for page := 0; ; page++ {
		if page >= maxTRC20Pages {
			return nil, fmt.Errorf("trc20 transfer list exceeds %d pages", maxTRC20Pages)
		}
		q := url.Values{}
		q.Set("only_to", "true")
		q.Set("contract_address", contractAddress)
		q.Set("min_timestamp", strconv.FormatInt(minTimestampMs, 10))
		q.Set("order_by", "block_timestamp,asc")
		q.Set("limit", strconv.Itoa(trc20PageLimit))
		if fingerprint != "" {
			q.Set("fingerprint", fingerprint)
		}
		path := "/v1/accounts/" + url.PathEscape(address) + "/transactions/trc20?" + q.Encode()

		var resp trc20ListResp
		if err := c.getJSON(ctx, path, &resp); err != nil {
			return nil, err
		}
		if resp.Success != nil && !*resp.Success {
			return nil, errors.New("trc20 transfer list: success=false")
		}
		all = append(all, resp.Data...)

		next := resp.Meta.Fingerprint
		if next == "" {
			return all, nil
		}
		if seen[next] {
			return nil, errors.New("trc20 transfer list: repeated fingerprint")
		}
		seen[next] = true
		fingerprint = next
	}
}

// GetContractTRC20Transfers returns TRC-20 Transfer events for the given contract
// since minTimestampMs by querying the contract events API, following fingerprint pagination.
// 與帳號交易清單 API 相比，合約事件 API 在 Nile 測試網的索引更可靠。
// 呼叫端須自行過濾收款方地址。
// 回傳的 From / To 已從合約事件的 EVM hex（0x 前綴）轉為 Tron hex（41 前綴），可直接傳入 ParseAddress。
func (c *Client) GetContractTRC20Transfers(ctx context.Context, contractAddress string, minTimestampMs int64) ([]TRC20Transfer, error) {
	var all []TRC20Transfer
	fingerprint := ""
	seen := map[string]bool{}
	for page := 0; ; page++ {
		if page >= maxTRC20Pages {
			return nil, fmt.Errorf("contract event list exceeds %d pages", maxTRC20Pages)
		}
		q := url.Values{}
		q.Set("event_name", "Transfer")
		q.Set("min_block_timestamp", strconv.FormatInt(minTimestampMs, 10))
		q.Set("order_by", "block_timestamp,asc")
		q.Set("limit", strconv.Itoa(trc20PageLimit))
		if fingerprint != "" {
			q.Set("fingerprint", fingerprint)
		}
		path := "/v1/contracts/" + url.PathEscape(contractAddress) + "/events?" + q.Encode()

		var resp contractEventResp
		if err := c.getJSON(ctx, path, &resp); err != nil {
			return nil, err
		}
		if resp.Success != nil && !*resp.Success {
			return nil, errors.New("contract event list: success=false")
		}
		for _, e := range resp.Data {
			all = append(all, TRC20Transfer{
				TransactionID:  e.TransactionID,
				BlockTimestamp: e.BlockTimestamp,
				From:           evmHexToTronHex(e.Result["from"]),
				To:             evmHexToTronHex(e.Result["to"]),
				Value:          e.Result["value"],
			})
		}

		next := resp.Meta.Fingerprint
		if next == "" {
			return all, nil
		}
		if seen[next] {
			return nil, errors.New("contract event list: repeated fingerprint")
		}
		seen[next] = true
		fingerprint = next
	}
}

type contractEventResp struct {
	Success *bool           `json:"success"`
	Data    []contractEvent `json:"data"`
	Meta    struct {
		Fingerprint string `json:"fingerprint"`
	} `json:"meta"`
}

type contractEvent struct {
	TransactionID  string            `json:"transaction_id"`
	BlockTimestamp int64             `json:"block_timestamp"`
	Result         map[string]string `json:"result"`
}

type txIDRequest struct {
	Value string `json:"value"`
}

// GetSolidTransactionInfo 查詢固化節點上的交易收據。
// found=false 代表交易尚未固化（節點回空物件），呼叫端應於下輪重試。
func (c *Client) GetSolidTransactionInfo(ctx context.Context, txID string) (*TransactionInfo, bool, error) {
	data, found, err := c.getSolidObject(ctx, "/walletsolidity/gettransactioninfobyid", txID)
	if err != nil || !found {
		return nil, found, err
	}
	var info TransactionInfo
	if err := decodeJSON(data, &info, "/walletsolidity/gettransactioninfobyid"); err != nil {
		return nil, false, err
	}
	if !strings.EqualFold(info.ID, txID) {
		return nil, false, fmt.Errorf("transaction info id mismatch for %s", txID)
	}
	return &info, true, nil
}

// SolidTransaction 固化節點回傳的交易本體（僅取用到的欄位）。
type SolidTransaction struct {
	TxID    string `json:"txID"`
	RawData struct {
		Data string `json:"data"` // hex-encoded memo bytes
	} `json:"raw_data"`
}

// Memo 解出交易附帶的 memo 字串；沒有 memo 時回傳空字串。
func (t *SolidTransaction) Memo() (string, error) {
	if t.RawData.Data == "" {
		return "", nil
	}
	b, err := hex.DecodeString(t.RawData.Data)
	if err != nil {
		return "", fmt.Errorf("invalid memo hex: %w", err)
	}
	return string(b), nil
}

// GetSolidTransaction 查詢固化節點上的交易本體（用於讀取 memo）。found=false 代表尚未固化。
func (c *Client) GetSolidTransaction(ctx context.Context, txID string) (*SolidTransaction, bool, error) {
	data, found, err := c.getSolidObject(ctx, "/walletsolidity/gettransactionbyid", txID)
	if err != nil || !found {
		return nil, found, err
	}
	var tx SolidTransaction
	if err := decodeJSON(data, &tx, "/walletsolidity/gettransactionbyid"); err != nil {
		return nil, false, err
	}
	if !strings.EqualFold(tx.TxID, txID) {
		return nil, false, fmt.Errorf("transaction id mismatch for %s", txID)
	}
	return &tx, true, nil
}

// getSolidObject 以 txID 查詢固化節點；回應為空物件時 found=false。
func (c *Client) getSolidObject(ctx context.Context, path, txID string) ([]byte, bool, error) {
	if !IsTxID(txID) {
		return nil, false, fmt.Errorf("invalid transaction id %q", txID)
	}
	data, err := c.do(ctx, http.MethodPost, path, txIDRequest{Value: txID})
	if err != nil {
		return nil, false, err
	}
	var fields map[string]json.RawMessage
	if err := decodeJSON(data, &fields, path); err != nil {
		return nil, false, err
	}
	if len(fields) == 0 {
		return nil, false, nil
	}
	return data, true, nil
}

// BlockHead 區塊高度與區塊時間（毫秒）。
type BlockHead struct {
	Number    int64
	Timestamp int64
}

// GetSolidNowBlock 回傳固化節點目前最新的固化區塊。
func (c *Client) GetSolidNowBlock(ctx context.Context) (*BlockHead, error) {
	var resp struct {
		BlockHeader struct {
			RawData struct {
				Number    int64 `json:"number"`
				Timestamp int64 `json:"timestamp"`
			} `json:"raw_data"`
		} `json:"block_header"`
	}
	if err := c.postJSON(ctx, "/walletsolidity/getnowblock", struct{}{}, &resp); err != nil {
		return nil, err
	}
	raw := resp.BlockHeader.RawData
	if raw.Number <= 0 || raw.Timestamp <= 0 {
		return nil, errors.New("solid now block: missing number or timestamp")
	}
	return &BlockHead{Number: raw.Number, Timestamp: raw.Timestamp}, nil
}

// UnsignedTx 節點建立、尚未簽章的交易 JSON（原樣保存，驗證與廣播都使用同一份位元組）。
type UnsignedTx struct {
	JSON json.RawMessage
}

// TriggerTRC20Transfer 請節點建立 TRC-20 transfer(address,uint256) 的未簽章交易。
// 回傳內容必須先經 VerifyUnsignedTRC20Transfer 驗證才能簽章。
func (c *Client) TriggerTRC20Transfer(ctx context.Context, from, to, contractAddr string, amount *big.Int) (*UnsignedTx, error) {
	owner, err := ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("invalid owner address: %w", err)
	}
	contract, err := ParseAddress(contractAddr)
	if err != nil {
		return nil, fmt.Errorf("invalid contract address: %w", err)
	}
	param, err := encodeTRC20TransferParam(to, amount)
	if err != nil {
		return nil, err
	}

	body := map[string]any{
		"owner_address":     hex.EncodeToString(owner),
		"contract_address":  hex.EncodeToString(contract),
		"function_selector": "transfer(address,uint256)",
		"parameter":         param,
		"fee_limit":         TRC20TransferFeeLimitSun,
		"call_value":        0,
		"visible":           false,
	}
	var resp struct {
		Result struct {
			Result  bool   `json:"result"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"result"`
		Transaction json.RawMessage `json:"transaction"`
	}
	if err := c.postJSON(ctx, "/wallet/triggersmartcontract", body, &resp); err != nil {
		return nil, err
	}
	if !resp.Result.Result {
		return nil, fmt.Errorf("triggersmartcontract rejected: code=%s message=%s", resp.Result.Code, decodeNodeMessage(resp.Result.Message))
	}
	if len(resp.Transaction) == 0 || string(resp.Transaction) == "null" {
		return nil, errors.New("triggersmartcontract: no transaction in response")
	}
	return &UnsignedTx{JSON: resp.Transaction}, nil
}

// BroadcastTransaction broadcasts a signed transaction.
// txJSON is the full transaction JSON; signature is the hex-encoded 65-byte signature.
// 回傳 nil 只代表節點接受；任何錯誤都不代表交易一定未上鏈。
func (c *Client) BroadcastTransaction(ctx context.Context, txJSON json.RawMessage, signature string) error {
	var tx map[string]json.RawMessage
	if err := json.Unmarshal(txJSON, &tx); err != nil {
		return err
	}
	sigBytes, err := json.Marshal([]string{signature})
	if err != nil {
		return err
	}
	tx["signature"] = sigBytes

	var result struct {
		Result  bool   `json:"result"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := c.postJSON(ctx, "/wallet/broadcasttransaction", tx, &result); err != nil {
		return err
	}
	if !result.Result {
		return fmt.Errorf("broadcast rejected: code=%s message=%s", result.Code, decodeNodeMessage(result.Message))
	}
	return nil
}

// decodeNodeMessage 節點錯誤訊息多為十六進位編碼，可解時轉為文字。
func decodeNodeMessage(msg string) string {
	if b, err := hex.DecodeString(msg); err == nil && len(b) > 0 {
		return string(b)
	}
	return msg
}

// usdtDecimals 為 Tron 上 TRC-20 USDT 的小數位數。
const usdtDecimals = 6

// USDTAmountFromSun converts TRC-20 USDT value (6-decimal sun units) to a display string.
func USDTAmountFromSun(sun string) (decimal.Decimal, bool) {
	sunInt, ok := new(big.Int).SetString(sun, 10)
	if !ok {
		return decimal.Decimal{}, false
	}
	// USDT on Tron uses 6 decimal places
	return decimal.NewFromBigInt(sunInt, -usdtDecimals), true
}

// USDTFromSunInt 把 6 位小數的最小單位整數換算為 USDT 金額。
func USDTFromSunInt(sun *big.Int) decimal.Decimal {
	return decimal.NewFromBigInt(sun, -usdtDecimals)
}

// USDTToSun converts a USDT amount string to sun (6 decimal places).
func USDTToSun(amount string) (*big.Int, error) {
	d, err := decimal.NewFromString(amount)
	if err != nil {
		return nil, fmt.Errorf("invalid amount: %s", amount)
	}
	// multiply by 10^6，超過 6 位的小數截斷
	return d.Shift(usdtDecimals).Truncate(0).BigInt(), nil
}

// GetTRC20Balance queries the TRC-20 token balance for the given wallet address
// via the TronGrid accounts endpoint. Returns the balance string in USDT (6-decimal).
func (c *Client) GetTRC20Balance(ctx context.Context, address, contractAddress string) (string, error) {
	var result struct {
		Data []struct {
			TRC20 []map[string]string `json:"trc20"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, "/v1/accounts/"+url.PathEscape(address), &result); err != nil {
		return "0", err
	}
	if len(result.Data) == 0 {
		return "0", nil
	}
	for _, tokenMap := range result.Data[0].TRC20 {
		if sunStr, ok := tokenMap[contractAddress]; ok {
			if bal, ok := USDTAmountFromSun(sunStr); ok {
				return bal.StringFixed(usdtDecimals), nil
			}
		}
	}
	return "0", nil
}

// HashRawData returns SHA256(rawDataBytes) for Tron transaction signing.
func HashRawData(rawDataHex string) ([]byte, error) {
	b, err := hex.DecodeString(rawDataHex)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(b)
	return h[:], nil
}

// encodeTRC20TransferParam ABI-encodes the arguments for transfer(address,uint256).
// Returns hex string (without function selector).
func encodeTRC20TransferParam(toAddr string, amount *big.Int) (string, error) {
	addrBytes, err := ParseAddress(toAddr)
	if err != nil {
		return "", fmt.Errorf("invalid to address: %w", err)
	}
	param, err := abiTransferArgs(addrBytes, amount)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(param), nil
}

// abiTransferArgs 產生 transfer(address,uint256) 的 64 位元組參數：12 位元組補零 + 20 位元組地址、32 位元組金額。
func abiTransferArgs(to []byte, amount *big.Int) ([]byte, error) {
	to20, ok := evmAddress(to)
	if !ok {
		return nil, errors.New("invalid recipient address length")
	}
	if amount == nil || amount.Sign() <= 0 {
		return nil, errors.New("amount must be positive")
	}
	amountBytes := amount.Bytes()
	if len(amountBytes) > 32 {
		return nil, errors.New("amount too large")
	}
	param := make([]byte, 64)
	copy(param[12:32], to20)
	copy(param[64-len(amountBytes):], amountBytes)
	return param, nil
}
