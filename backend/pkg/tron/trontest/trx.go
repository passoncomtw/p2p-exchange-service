package trontest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// TRXTransferRequest 假節點收到的 createtransaction 請求（已解析）。
type TRXTransferRequest struct {
	Owner, To []byte
	Amount    int64
}

// TRXTransferSpec 一筆 TransferContract 交易的內容。
type TRXTransferSpec struct {
	Owner, To  []byte
	Amount     int64
	Expiration int64
	Timestamp  int64
	// FeeLimit 非 0 時寫入 raw_data.fee_limit（合法 TRX 轉帳不應帶）。
	FeeLimit int64
}

// LegitTRXSpec 依請求產生節點會建立的合法 TRX 轉帳（expiration 為 now + 60 秒）。
func LegitTRXSpec(req TRXTransferRequest, now time.Time) TRXTransferSpec {
	return TRXTransferSpec{
		Owner:      req.Owner,
		To:         req.To,
		Amount:     req.Amount,
		Expiration: now.Add(time.Minute).UnixMilli(),
		Timestamp:  now.UnixMilli(),
	}
}

// EncodeTRXRawData 以 protobuf 編碼 TRX 轉帳的 Transaction.raw。
func EncodeTRXRawData(s TRXTransferSpec) []byte {
	var transfer []byte
	transfer = protowire.AppendTag(transfer, 1, protowire.BytesType)
	transfer = protowire.AppendBytes(transfer, s.Owner)
	transfer = protowire.AppendTag(transfer, 2, protowire.BytesType)
	transfer = protowire.AppendBytes(transfer, s.To)
	transfer = protowire.AppendTag(transfer, 3, protowire.VarintType)
	transfer = protowire.AppendVarint(transfer, uint64(s.Amount))

	var anyMsg []byte
	anyMsg = protowire.AppendTag(anyMsg, 1, protowire.BytesType)
	anyMsg = protowire.AppendBytes(anyMsg, []byte("type.googleapis.com/protocol.TransferContract"))
	anyMsg = protowire.AppendTag(anyMsg, 2, protowire.BytesType)
	anyMsg = protowire.AppendBytes(anyMsg, transfer)

	var contract []byte
	contract = protowire.AppendTag(contract, 1, protowire.VarintType)
	contract = protowire.AppendVarint(contract, 1)
	contract = protowire.AppendTag(contract, 2, protowire.BytesType)
	contract = protowire.AppendBytes(contract, anyMsg)

	var raw []byte
	raw = protowire.AppendTag(raw, 1, protowire.BytesType)
	raw = protowire.AppendBytes(raw, refBlockBytes)
	raw = protowire.AppendTag(raw, 4, protowire.BytesType)
	raw = protowire.AppendBytes(raw, refBlockHash)
	raw = protowire.AppendTag(raw, 8, protowire.VarintType)
	raw = protowire.AppendVarint(raw, uint64(s.Expiration))
	raw = protowire.AppendTag(raw, 11, protowire.BytesType)
	raw = protowire.AppendBytes(raw, contract)
	raw = protowire.AppendTag(raw, 14, protowire.VarintType)
	raw = protowire.AppendVarint(raw, uint64(s.Timestamp))
	if s.FeeLimit != 0 {
		raw = protowire.AppendTag(raw, 18, protowire.VarintType)
		raw = protowire.AppendVarint(raw, uint64(s.FeeLimit))
	}
	return raw
}

// TRXRawDataJSON 產生節點回傳的 JSON raw_data（visible=false，地址為 41 開頭十六進位）。
func TRXRawDataJSON(s TRXTransferSpec) map[string]any {
	raw := map[string]any{
		"contract": []map[string]any{{
			"parameter": map[string]any{
				"value": map[string]any{
					"owner_address": hex.EncodeToString(s.Owner),
					"to_address":    hex.EncodeToString(s.To),
					"amount":        s.Amount,
				},
				"type_url": "type.googleapis.com/protocol.TransferContract",
			},
			"type": "TransferContract",
		}},
		"ref_block_bytes": hex.EncodeToString(refBlockBytes),
		"ref_block_hash":  hex.EncodeToString(refBlockHash),
		"expiration":      s.Expiration,
		"timestamp":       s.Timestamp,
	}
	if s.FeeLimit != 0 {
		raw["fee_limit"] = s.FeeLimit
	}
	return raw
}

// TRXTransactionJSON 組出未簽章 TRX 轉帳：raw_data 依 jsonSpec、raw_data_hex 依 hexSpec，txID = sha256(raw_data_hex)。
func TRXTransactionJSON(jsonSpec, hexSpec TRXTransferSpec) map[string]any {
	raw := EncodeTRXRawData(hexSpec)
	sum := sha256.Sum256(raw)
	return map[string]any{
		"visible":      false,
		"txID":         hex.EncodeToString(sum[:]),
		"raw_data":     TRXRawDataJSON(jsonSpec),
		"raw_data_hex": hex.EncodeToString(raw),
	}
}

// TRXCreateReply createtransaction 的成功回應（節點直接回傳交易物件）。
func TRXCreateReply(jsonSpec, hexSpec TRXTransferSpec) Reply {
	b, _ := json.Marshal(TRXTransactionJSON(jsonSpec, hexSpec))
	return JSON(string(b))
}

// AccountJSON getaccount 的回應：帳戶 TRX 餘額（sun）。
func AccountJSON(balanceSun int64) string {
	return `{"balance":` + strconv.FormatInt(balanceSun, 10) + `}`
}

// TRC20AccountJSON /v1/accounts/{address} 的回應：單一 TRC-20 合約的餘額（最小單位）。
func TRC20AccountJSON(contractBase58, amount string) string {
	b, _ := json.Marshal(map[string]any{
		"success": true,
		"data":    []map[string]any{{"trc20": []map[string]string{{contractBase58: amount}}}},
	})
	return string(b)
}

// SetCreateTx 設定 createtransaction 的回應。
func (n *Node) SetCreateTx(f func(TRXTransferRequest) Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.createTx = f
}

// SetAccount 設定 getaccount 對指定地址（21 位元組）的回應；未設定的地址回空物件（未啟用帳戶）。
func (n *Node) SetAccount(addr []byte, r Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.accounts[hex.EncodeToString(addr)] = r
}

// SetTRC20Account 設定 /v1/accounts/{address} 對指定 Base58 地址的回應。
func (n *Node) SetTRC20Account(base58 string, r Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.trc20Accounts[base58] = r
}

func (n *Node) createTxLocked(body []byte) Reply {
	var req struct {
		Owner  string `json:"owner_address"`
		To     string `json:"to_address"`
		Amount int64  `json:"amount"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return Status(http.StatusBadRequest)
	}
	owner, err1 := hex.DecodeString(req.Owner)
	to, err2 := hex.DecodeString(req.To)
	if err1 != nil || err2 != nil {
		return Status(http.StatusBadRequest)
	}
	return n.createTx(TRXTransferRequest{Owner: owner, To: to, Amount: req.Amount})
}

func (n *Node) accountLocked(body []byte) Reply {
	var req struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return Status(http.StatusBadRequest)
	}
	if r, ok := n.accounts[strings.ToLower(req.Address)]; ok {
		return r
	}
	return JSON(`{}`)
}
