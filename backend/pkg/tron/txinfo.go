package tron

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"strings"
)

// TransferEventTopic 為 keccak256("Transfer(address,address,uint256)")，TRC-20 Transfer 事件的 topics[0]。
const TransferEventTopic = "ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

const (
	receiptResultSuccess = "SUCCESS"
	txResultFailed       = "FAILED"
)

// TransactionInfo 固化節點的交易收據（gettransactioninfobyid，僅取用到的欄位）。
type TransactionInfo struct {
	ID             string `json:"id"`
	BlockNumber    int64  `json:"blockNumber"`
	BlockTimeStamp int64  `json:"blockTimeStamp"`
	// Result 執行失敗時為 "FAILED"，成功時節點省略此欄位。
	Result  string `json:"result"`
	Receipt struct {
		Result string `json:"result"`
	} `json:"receipt"`
	Log []EventLog `json:"log"`
}

// EventLog 合約事件：Address 為發出事件的合約（20 位元組十六進位，部分節點帶 41 前綴），
// Topics 與 Data 為十六進位字串。
type EventLog struct {
	Address string   `json:"address"`
	Topics  []string `json:"topics"`
	Data    string   `json:"data"`
}

// Succeeded 合約執行成功：result 不是 FAILED 且 receipt.result 為 SUCCESS。
func (i *TransactionInfo) Succeeded() bool {
	return i.Result != txResultFailed && i.Receipt.Result == receiptResultSuccess
}

// Failed 合約執行明確失敗：result 為 FAILED，或 receipt.result 存在且不是 SUCCESS（REVERT、OUT_OF_ENERGY 等）。
func (i *TransactionInfo) Failed() bool {
	return i.Result == txResultFailed || (i.Receipt.Result != "" && i.Receipt.Result != receiptResultSuccess)
}

// TRC20Credit 收據中符合條件的 Transfer 事件合計。
type TRC20Credit struct {
	// Amount 金額合計（最小單位）；沒有符合的事件時為 0。
	Amount *big.Int
	// From 第一筆符合事件的轉出方（21 位元組，0x41 前綴）。
	From []byte
	// Senders 每一筆符合事件的轉出方（21 位元組，0x41 前綴，依事件順序，可能重複）。
	Senders [][]byte
	// Events 符合條件的事件筆數。
	Events int
}

// TRC20TransfersTo 加總收據中由 contract 發出、收款方為 to 的 Transfer 事件金額。
// contract 與 to 為 21 位元組地址（0x41 前綴）或 20 位元組地址；格式不符的事件一律略過。
func (i *TransactionInfo) TRC20TransfersTo(contract, to []byte) TRC20Credit {
	credit := TRC20Credit{Amount: new(big.Int)}
	contract20, ok := evmAddress(contract)
	if !ok {
		return credit
	}
	to20, ok := evmAddress(to)
	if !ok {
		return credit
	}
	topic, _ := hex.DecodeString(TransferEventTopic)

	for _, l := range i.Log {
		emitter, ok := evmAddress(decodeHex(l.Address))
		if !ok || !bytes.Equal(emitter, contract20) {
			continue
		}
		if len(l.Topics) != 3 || !bytes.Equal(decodeHex(l.Topics[0]), topic) {
			continue
		}
		from20, ok := topicAddress(l.Topics[1])
		if !ok {
			continue
		}
		recipient, ok := topicAddress(l.Topics[2])
		if !ok || !bytes.Equal(recipient, to20) {
			continue
		}
		data := decodeHex(l.Data)
		if len(data) != 32 {
			continue
		}
		amount := new(big.Int).SetBytes(data)
		if amount.Sign() == 0 {
			continue
		}
		credit.Amount.Add(credit.Amount, amount)
		sender := append([]byte{tronAddressPrefix}, from20...)
		if credit.Events == 0 {
			credit.From = sender
		}
		credit.Senders = append(credit.Senders, sender)
		credit.Events++
	}
	return credit
}

// topicAddress 解出 32 位元組 topic 中的 20 位元組地址（前 12 位元組必須為 0）。
func topicAddress(topic string) ([]byte, bool) {
	b := decodeHex(topic)
	if len(b) != 32 {
		return nil, false
	}
	for _, v := range b[:12] {
		if v != 0 {
			return nil, false
		}
	}
	return b[12:], true
}

// decodeHex 解十六進位字串（允許 0x 前綴）；格式錯誤回傳 nil。
func decodeHex(s string) []byte {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}
