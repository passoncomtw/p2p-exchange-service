package tron

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	// contractTypeTriggerSmartContract Transaction.Contract.ContractType 的 TriggerSmartContract。
	contractTypeTriggerSmartContract = 31
	triggerSmartContractName         = "TriggerSmartContract"
	triggerSmartContractTypeURL      = "type.googleapis.com/protocol.TriggerSmartContract"
)

// transferSelector 為 transfer(address,uint256) 的函式選擇器。
var transferSelector = []byte{0xa9, 0x05, 0x9c, 0xbb}

// TRC20TransferExpectation 簽章前必須成立的交易內容。地址為 21 位元組（0x41 前綴）。
type TRC20TransferExpectation struct {
	Owner    []byte
	Contract []byte
	To       []byte
	Amount   *big.Int
	// MaxFeeLimit fee_limit 上限（sun）。
	MaxFeeLimit int64
	// Now 與 MaxExpirationAhead 限定 expiration 必須晚於 Now 且不超過 Now + MaxExpirationAhead。
	Now                time.Time
	MaxExpirationAhead time.Duration
}

// VerifiedTRC20Transfer 通過驗證、可簽章的交易。
type VerifiedTRC20Transfer struct {
	TxID       string
	RawDataHex string
	Expiration time.Time
}

// triggerTx 由 raw_data_hex 解碼出的欄位（Transaction.raw 與唯一的 TriggerSmartContract）。
type triggerTx struct {
	refBlockBytes  []byte
	refBlockNum    int64
	refBlockHash   []byte
	expiration     int64
	timestamp      int64
	feeLimit       int64
	contractType   int64
	typeURL        string
	permissionID   int64
	owner          []byte
	contract       []byte
	callData       []byte
	callValue      int64
	callTokenValue int64
	tokenID        int64
}

// VerifyUnsignedTRC20Transfer 驗證節點建立的未簽章交易：
//   - txID 等於 sha256(raw_data_hex)；
//   - raw_data_hex（實際被簽章的位元組）恰含一個 TriggerSmartContract，轉出方、合約、
//     收款方、金額與期望一致，不轉移 TRX 或其他代幣，fee_limit 與 expiration 在允許範圍內，
//     且不含其他欄位；
//   - JSON raw_data（實際被廣播的內容）與 raw_data_hex 的解碼結果完全一致。
//
// 任一項不符即回傳錯誤，呼叫端不得簽章。
func VerifyUnsignedTRC20Transfer(tx *UnsignedTx, want TRC20TransferExpectation) (*VerifiedTRC20Transfer, error) {
	if tx == nil {
		return nil, errors.New("nil transaction")
	}
	var envelope jsonTransaction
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

	decoded, err := decodeTriggerTx(raw)
	if err != nil {
		return nil, fmt.Errorf("decode raw_data_hex: %w", err)
	}
	if err := decoded.matches(want); err != nil {
		return nil, err
	}
	if err := envelope.RawData.matches(decoded); err != nil {
		return nil, fmt.Errorf("json raw_data differs from raw_data_hex: %w", err)
	}

	return &VerifiedTRC20Transfer{
		TxID:       txID,
		RawDataHex: hex.EncodeToString(raw),
		Expiration: time.UnixMilli(decoded.expiration),
	}, nil
}

func (t *triggerTx) matches(want TRC20TransferExpectation) error {
	if t.contractType != contractTypeTriggerSmartContract || t.typeURL != triggerSmartContractTypeURL {
		return errors.New("contract is not TriggerSmartContract")
	}
	if t.permissionID != 0 {
		return errors.New("unexpected permission id")
	}
	if !bytes.Equal(t.owner, want.Owner) {
		return errors.New("owner address mismatch")
	}
	if !bytes.Equal(t.contract, want.Contract) {
		return errors.New("contract address mismatch")
	}
	args, err := abiTransferArgs(want.To, want.Amount)
	if err != nil {
		return err
	}
	if !bytes.Equal(t.callData, append(append([]byte{}, transferSelector...), args...)) {
		return errors.New("call data does not match transfer(recipient, amount)")
	}
	if t.callValue != 0 || t.callTokenValue != 0 || t.tokenID != 0 {
		return errors.New("transaction transfers TRX or other tokens")
	}
	if t.feeLimit <= 0 || t.feeLimit > want.MaxFeeLimit {
		return fmt.Errorf("fee_limit %d out of range", t.feeLimit)
	}
	exp := time.UnixMilli(t.expiration)
	if !exp.After(want.Now) || exp.Sub(want.Now) > want.MaxExpirationAhead {
		return fmt.Errorf("expiration %s out of range", exp.UTC().Format(time.RFC3339))
	}
	return nil
}

// ---------- protobuf（raw_data_hex）----------

type protoFieldSpec struct {
	typ      protowire.Type
	repeated bool
}

type protoValue struct {
	varint uint64
	bytes  []byte
}

// decodeProto 依 spec 解碼一層 protobuf 訊息：未列出的欄位、型別不符或非 repeated 欄位重複出現都視為錯誤。
func decodeProto(b []byte, spec map[protowire.Number]protoFieldSpec) (map[protowire.Number][]protoValue, error) {
	out := map[protowire.Number][]protoValue{}
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		fs, ok := spec[num]
		if !ok {
			return nil, fmt.Errorf("unexpected field %d", num)
		}
		if typ != fs.typ {
			return nil, fmt.Errorf("field %d has wire type %d", num, typ)
		}
		if !fs.repeated && len(out[num]) > 0 {
			return nil, fmt.Errorf("field %d repeated", num)
		}
		var v protoValue
		switch typ {
		case protowire.VarintType:
			v.varint, n = protowire.ConsumeVarint(b)
		case protowire.BytesType:
			v.bytes, n = protowire.ConsumeBytes(b)
		default:
			return nil, fmt.Errorf("field %d unsupported wire type", num)
		}
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		out[num] = append(out[num], v)
	}
	return out, nil
}

func protoInt64(m map[protowire.Number][]protoValue, num protowire.Number) int64 {
	if vs := m[num]; len(vs) > 0 {
		return int64(vs[0].varint)
	}
	return 0
}

func protoBytes(m map[protowire.Number][]protoValue, num protowire.Number) []byte {
	if vs := m[num]; len(vs) > 0 {
		return vs[0].bytes
	}
	return nil
}

var (
	varintField   = protoFieldSpec{typ: protowire.VarintType}
	bytesField    = protoFieldSpec{typ: protowire.BytesType}
	repeatedBytes = protoFieldSpec{typ: protowire.BytesType, repeated: true}

	// Transaction.raw：ref_block_bytes=1、ref_block_num=3、ref_block_hash=4、expiration=8、
	// contract=11、timestamp=14、fee_limit=18。auths、data（memo）、scripts 等其他欄位不允許出現。
	rawSpec = map[protowire.Number]protoFieldSpec{
		1: bytesField, 3: varintField, 4: bytesField, 8: varintField,
		11: repeatedBytes, 14: varintField, 18: varintField,
	}
	// Transaction.Contract：type=1、parameter=2、Permission_id=5。provider、ContractName 不允許出現。
	contractSpec = map[protowire.Number]protoFieldSpec{1: varintField, 2: bytesField, 5: varintField}
	// google.protobuf.Any：type_url=1、value=2。
	anySpec = map[protowire.Number]protoFieldSpec{1: bytesField, 2: bytesField}
	// TriggerSmartContract：owner_address=1、contract_address=2、call_value=3、data=4、call_token_value=5、token_id=6。
	triggerSpec = map[protowire.Number]protoFieldSpec{
		1: bytesField, 2: bytesField, 3: varintField, 4: bytesField, 5: varintField, 6: varintField,
	}
)

// singleContractTx raw_data_hex 解出的 Transaction.raw、唯一的 Contract 與其 parameter（google.protobuf.Any）。
type singleContractTx struct {
	raw, contract, param map[protowire.Number][]protoValue
}

// decodeSingleContractTx 解碼 Transaction.raw，要求恰含一個 Contract，並解出其 parameter。
func decodeSingleContractTx(raw []byte) (*singleContractTx, error) {
	r, err := decodeProto(raw, rawSpec)
	if err != nil {
		return nil, fmt.Errorf("raw: %w", err)
	}
	contracts := r[11]
	if len(contracts) != 1 {
		return nil, fmt.Errorf("expected exactly 1 contract, got %d", len(contracts))
	}
	c, err := decodeProto(contracts[0].bytes, contractSpec)
	if err != nil {
		return nil, fmt.Errorf("contract: %w", err)
	}
	param := protoBytes(c, 2)
	if param == nil {
		return nil, errors.New("contract parameter missing")
	}
	a, err := decodeProto(param, anySpec)
	if err != nil {
		return nil, fmt.Errorf("parameter: %w", err)
	}
	return &singleContractTx{raw: r, contract: c, param: a}, nil
}

func decodeTriggerTx(raw []byte) (*triggerTx, error) {
	tx, err := decodeSingleContractTx(raw)
	if err != nil {
		return nil, err
	}
	r, c, a := tx.raw, tx.contract, tx.param
	trig, err := decodeProto(protoBytes(a, 2), triggerSpec)
	if err != nil {
		return nil, fmt.Errorf("trigger: %w", err)
	}
	return &triggerTx{
		refBlockBytes:  protoBytes(r, 1),
		refBlockNum:    protoInt64(r, 3),
		refBlockHash:   protoBytes(r, 4),
		expiration:     protoInt64(r, 8),
		timestamp:      protoInt64(r, 14),
		feeLimit:       protoInt64(r, 18),
		contractType:   protoInt64(c, 1),
		typeURL:        string(protoBytes(a, 1)),
		permissionID:   protoInt64(c, 5),
		owner:          protoBytes(trig, 1),
		contract:       protoBytes(trig, 2),
		callData:       protoBytes(trig, 4),
		callValue:      protoInt64(trig, 3),
		callTokenValue: protoInt64(trig, 5),
		tokenID:        protoInt64(trig, 6),
	}, nil
}

// ---------- JSON（實際被廣播的內容）----------

type jsonTransaction struct {
	Visible    bool        `json:"visible"`
	TxID       string      `json:"txID"`
	RawData    jsonRawData `json:"raw_data"`
	RawDataHex string      `json:"raw_data_hex"`
}

type jsonRawData struct {
	Contract      []jsonContract `json:"contract"`
	RefBlockBytes string         `json:"ref_block_bytes"`
	RefBlockNum   int64          `json:"ref_block_num"`
	RefBlockHash  string         `json:"ref_block_hash"`
	Expiration    int64          `json:"expiration"`
	Timestamp     int64          `json:"timestamp"`
	FeeLimit      int64          `json:"fee_limit"`
}

type jsonContract struct {
	Type         string `json:"type"`
	PermissionID int64  `json:"Permission_id"`
	Parameter    struct {
		TypeURL string `json:"type_url"`
		Value   struct {
			OwnerAddress    string `json:"owner_address"`
			ContractAddress string `json:"contract_address"`
			Data            string `json:"data"`
			CallValue       int64  `json:"call_value"`
			CallTokenValue  int64  `json:"call_token_value"`
			TokenID         int64  `json:"token_id"`
		} `json:"value"`
	} `json:"parameter"`
}

// decodeStrictJSON 解碼 JSON，出現未知欄位即失敗。
func decodeStrictJSON(data []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

func (j *jsonRawData) matches(t *triggerTx) error {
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
	case c.Type != triggerSmartContractName:
		return errors.New("contract type")
	case c.PermissionID != t.permissionID:
		return errors.New("Permission_id")
	case c.Parameter.TypeURL != t.typeURL:
		return errors.New("type_url")
	case !addressEqual(v.OwnerAddress, t.owner):
		return errors.New("owner_address")
	case !addressEqual(v.ContractAddress, t.contract):
		return errors.New("contract_address")
	case !hexEqual(v.Data, t.callData):
		return errors.New("data")
	case v.CallValue != t.callValue, v.CallTokenValue != t.callTokenValue, v.TokenID != t.tokenID:
		return errors.New("call_value / call_token_value / token_id")
	}
	return nil
}

func hexEqual(s string, b []byte) bool {
	d, err := hex.DecodeString(s)
	return err == nil && bytes.Equal(d, b)
}

func addressEqual(s string, b []byte) bool {
	addr, err := ParseAddress(s)
	return err == nil && bytes.Equal(addr, b)
}
