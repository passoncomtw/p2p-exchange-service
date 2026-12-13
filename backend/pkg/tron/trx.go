package tron

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	// trxDecimals TRX 的小數位數（1 TRX = 1,000,000 sun）。
	trxDecimals = 6

	// contractTypeTransferContract Transaction.Contract.ContractType 的 TransferContract（原生 TRX 轉帳）。
	contractTypeTransferContract = 1
	transferContractName         = "TransferContract"
	transferContractTypeURL      = "type.googleapis.com/protocol.TransferContract"
)

// TransferContract：owner_address=1、to_address=2、amount=3。
var transferContractSpec = map[protowire.Number]protoFieldSpec{1: bytesField, 2: bytesField, 3: varintField}

// TRXFromSun 把 sun 換算為 TRX。
func TRXFromSun(sun int64) decimal.Decimal {
	return decimal.New(sun, -trxDecimals)
}

// TRXToSun 把 TRX 金額換算為 sun；超過 6 位的小數或超出 int64 範圍視為錯誤。
func TRXToSun(amount decimal.Decimal) (int64, error) {
	sun := amount.Shift(trxDecimals)
	if !sun.Equal(sun.Truncate(0)) {
		return 0, fmt.Errorf("trx amount %s has more than %d decimals", amount, trxDecimals)
	}
	if !sun.BigInt().IsInt64() {
		return 0, fmt.Errorf("trx amount %s out of range", amount)
	}
	return sun.IntPart(), nil
}

// GetTRXBalance 查詢地址的 TRX 餘額（sun）。未啟用的帳戶節點回空物件，視為 0。
func (c *Client) GetTRXBalance(ctx context.Context, address string) (int64, error) {
	addr, err := ParseAddress(address)
	if err != nil {
		return 0, fmt.Errorf("invalid address: %w", err)
	}
	var resp struct {
		Balance int64 `json:"balance"`
	}
	body := map[string]any{"address": hex.EncodeToString(addr), "visible": false}
	if err := c.postJSON(ctx, "/wallet/getaccount", body, &resp); err != nil {
		return 0, err
	}
	return resp.Balance, nil
}

// CreateTRXTransfer 請節點建立原生 TRX 轉帳的未簽章交易。
// 回傳內容必須先經 VerifyUnsignedTRXTransfer 驗證才能簽章。
func (c *Client) CreateTRXTransfer(ctx context.Context, from, to string, amountSun int64) (*UnsignedTx, error) {
	if amountSun <= 0 {
		return nil, errors.New("trx amount must be positive")
	}
	owner, err := ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("invalid owner address: %w", err)
	}
	recipient, err := ParseAddress(to)
	if err != nil {
		return nil, fmt.Errorf("invalid recipient address: %w", err)
	}
	body := map[string]any{
		"owner_address": hex.EncodeToString(owner),
		"to_address":    hex.EncodeToString(recipient),
		"amount":        amountSun,
		"visible":       false,
	}
	data, err := c.do(ctx, "POST", "/wallet/createtransaction", body)
	if err != nil {
		return nil, err
	}
	var probe struct {
		Error string `json:"Error"`
		TxID  string `json:"txID"`
	}
	if err := decodeJSON(data, &probe, "/wallet/createtransaction"); err != nil {
		return nil, err
	}
	if probe.Error != "" {
		return nil, fmt.Errorf("createtransaction rejected: %s", probe.Error)
	}
	if probe.TxID == "" {
		return nil, errors.New("createtransaction: no transaction in response")
	}
	return &UnsignedTx{JSON: json.RawMessage(data)}, nil
}

// TRXTransferExpectation 簽章前必須成立的 TRX 轉帳內容。地址為 21 位元組（0x41 前綴）。
type TRXTransferExpectation struct {
	Owner     []byte
	To        []byte
	AmountSun int64
	// Now 與 MaxExpirationAhead 限定 expiration 必須晚於 Now 且不超過 Now + MaxExpirationAhead。
	Now                time.Time
	MaxExpirationAhead time.Duration
}

// VerifiedTRXTransfer 通過驗證、可簽章的 TRX 轉帳。
type VerifiedTRXTransfer struct {
	TxID       string
	RawDataHex string
	Expiration time.Time
}

// trxTransferTx 由 raw_data_hex 解碼出的欄位（Transaction.raw 與唯一的 TransferContract）。
type trxTransferTx struct {
	refBlockBytes []byte
	refBlockNum   int64
	refBlockHash  []byte
	expiration    int64
	timestamp     int64
	feeLimit      int64
	contractType  int64
	typeURL       string
	permissionID  int64
	owner         []byte
	to            []byte
	amount        int64
}

// VerifyUnsignedTRXTransfer 驗證節點建立的未簽章 TRX 轉帳：
//   - txID 等於 sha256(raw_data_hex)；
//   - raw_data_hex 恰含一個 TransferContract，轉出方、收款方、金額與期望一致，
//     不帶 fee_limit，expiration 在允許範圍內，且不含其他欄位；
//   - JSON raw_data（實際被廣播的內容）與 raw_data_hex 的解碼結果完全一致。
//
// 任一項不符即回傳錯誤，呼叫端不得簽章。
func VerifyUnsignedTRXTransfer(tx *UnsignedTx, want TRXTransferExpectation) (*VerifiedTRXTransfer, error) {
	if tx == nil {
		return nil, errors.New("nil transaction")
	}
	var envelope jsonTRXTransaction
	if err := decodeStrictJSON(tx.JSON, &envelope); err != nil {
		return nil, fmt.Errorf("transaction json: %w", err)
	}
	raw, err := hex.DecodeString(envelope.RawDataHex)
	if err != nil || len(raw) == 0 {
		return nil, errors.New("invalid raw_data_hex")
	}
	sum := sha256.Sum256(raw)
	txID := hex.EncodeToString(sum[:])
	if !strings.EqualFold(envelope.TxID, txID) {
		return nil, errors.New("txID does not match sha256(raw_data_hex)")
	}

	decoded, err := decodeTRXTransferTx(raw)
	if err != nil {
		return nil, fmt.Errorf("decode raw_data_hex: %w", err)
	}
	if err := decoded.matches(want); err != nil {
		return nil, err
	}
	if err := envelope.RawData.matches(decoded); err != nil {
		return nil, fmt.Errorf("json raw_data differs from raw_data_hex: %w", err)
	}

	return &VerifiedTRXTransfer{
		TxID:       txID,
		RawDataHex: hex.EncodeToString(raw),
		Expiration: time.UnixMilli(decoded.expiration),
	}, nil
}

func decodeTRXTransferTx(raw []byte) (*trxTransferTx, error) {
	tx, err := decodeSingleContractTx(raw)
	if err != nil {
		return nil, err
	}
	r, c, a := tx.raw, tx.contract, tx.param
	t, err := decodeProto(protoBytes(a, 2), transferContractSpec)
	if err != nil {
		return nil, fmt.Errorf("transfer: %w", err)
	}
	return &trxTransferTx{
		refBlockBytes: protoBytes(r, 1),
		refBlockNum:   protoInt64(r, 3),
		refBlockHash:  protoBytes(r, 4),
		expiration:    protoInt64(r, 8),
		timestamp:     protoInt64(r, 14),
		feeLimit:      protoInt64(r, 18),
		contractType:  protoInt64(c, 1),
		typeURL:       string(protoBytes(a, 1)),
		permissionID:  protoInt64(c, 5),
		owner:         protoBytes(t, 1),
		to:            protoBytes(t, 2),
		amount:        protoInt64(t, 3),
	}, nil
}

func (t *trxTransferTx) matches(want TRXTransferExpectation) error {
	if t.contractType != contractTypeTransferContract || t.typeURL != transferContractTypeURL {
		return errors.New("contract is not TransferContract")
	}
	if t.permissionID != 0 {
		return errors.New("unexpected permission id")
	}
	if !bytes.Equal(t.owner, want.Owner) {
		return errors.New("owner address mismatch")
	}
	if !bytes.Equal(t.to, want.To) {
		return errors.New("recipient address mismatch")
	}
	if want.AmountSun <= 0 || t.amount != want.AmountSun {
		return errors.New("amount mismatch")
	}
	if t.feeLimit != 0 {
		return errors.New("unexpected fee_limit")
	}
	exp := time.UnixMilli(t.expiration)
	if !exp.After(want.Now) || exp.Sub(want.Now) > want.MaxExpirationAhead {
		return fmt.Errorf("expiration %s out of range", exp.UTC().Format(time.RFC3339))
	}
	return nil
}

type jsonTRXTransaction struct {
	Visible    bool           `json:"visible"`
	TxID       string         `json:"txID"`
	RawData    jsonTRXRawData `json:"raw_data"`
	RawDataHex string         `json:"raw_data_hex"`
}

type jsonTRXRawData struct {
	Contract      []jsonTRXContract `json:"contract"`
	RefBlockBytes string            `json:"ref_block_bytes"`
	RefBlockNum   int64             `json:"ref_block_num"`
	RefBlockHash  string            `json:"ref_block_hash"`
	Expiration    int64             `json:"expiration"`
	Timestamp     int64             `json:"timestamp"`
	FeeLimit      int64             `json:"fee_limit"`
}

type jsonTRXContract struct {
	Type         string `json:"type"`
	PermissionID int64  `json:"Permission_id"`
	Parameter    struct {
		TypeURL string `json:"type_url"`
		Value   struct {
			OwnerAddress string `json:"owner_address"`
			ToAddress    string `json:"to_address"`
			Amount       int64  `json:"amount"`
		} `json:"value"`
	} `json:"parameter"`
}

func (j *jsonTRXRawData) matches(t *trxTransferTx) error {
	if len(j.Contract) != 1 {
		return fmt.Errorf("expected exactly 1 contract, got %d", len(j.Contract))
	}
	c := j.Contract[0]
	v := c.Parameter.Value
	switch {
	case !hexEqual(j.RefBlockBytes, t.refBlockBytes):
		return errors.New("ref_block_bytes")
	case j.RefBlockNum != t.refBlockNum:
		return errors.New("ref_block_num")
	case !hexEqual(j.RefBlockHash, t.refBlockHash):
		return errors.New("ref_block_hash")
	case j.Expiration != t.expiration:
		return errors.New("expiration")
	case j.Timestamp != t.timestamp:
		return errors.New("timestamp")
	case j.FeeLimit != t.feeLimit:
		return errors.New("fee_limit")
	case c.Type != transferContractName:
		return errors.New("contract type")
	case c.PermissionID != t.permissionID:
		return errors.New("Permission_id")
	case c.Parameter.TypeURL != t.typeURL:
		return errors.New("type_url")
	case !addressEqual(v.OwnerAddress, t.owner):
		return errors.New("owner_address")
	case !addressEqual(v.ToAddress, t.to):
		return errors.New("to_address")
	case v.Amount != t.amount:
		return errors.New("amount")
	}
	return nil
}
