// Package trontest 提供測試用的假 TronGrid 節點與交易、事件測試向量，不連線任何外部服務。
package trontest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"p2p-exchange/pkg/tron"
)

// Reply 假節點的單一回應：Status 為 0 時視為 200；Delay 大於 0 時延遲後才回應。
type Reply struct {
	Status int
	Body   string
	Delay  time.Duration
}

// JSON 以 200 回應 body。
func JSON(body string) Reply { return Reply{Body: body} }

// Status 以指定 HTTP 狀態回應。
func Status(code int) Reply {
	return Reply{Status: code, Body: `{"Error":"status ` + strconv.Itoa(code) + `"}`}
}

// TriggerRequest 假節點收到的 triggersmartcontract 請求（已解析）。
type TriggerRequest struct {
	Owner    []byte
	Contract []byte
	To       []byte
	Amount   *big.Int
	FeeLimit int64
}

// Node 假 TronGrid 節點。未設定的交易查詢一律回空物件（尚未固化）。
type Node struct {
	*httptest.Server

	mu        sync.Mutex
	pages     [][]tron.TRC20Transfer
	listReply *Reply
	// addrPages 依清單請求路徑中的地址分別設定；未設定的地址沿用 pages / listReply。
	addrPages map[string][][]tron.TRC20Transfer
	listAddrs []string
	infos     map[string]Reply
	txs       map[string]Reply
	solidHead Reply
	trigger   func(TriggerRequest) Reply
	createTx  func(TRXTransferRequest) Reply
	accounts  map[string]Reply
	// trc20Accounts /v1/accounts/{address} 的回應，依 Base58 地址設定。
	trc20Accounts map[string]Reply
	broadcast     func(map[string]json.RawMessage) Reply
	calls         []string
	listMins      []int64
}

// NewNode 啟動假節點；呼叫端負責 Close。
// 預設：清單為空、交易未固化、固化區塊為目前時間、trigger 回合法交易、broadcast 回成功。
func NewNode() *Node {
	n := &Node{
		addrPages:     map[string][][]tron.TRC20Transfer{},
		infos:         map[string]Reply{},
		txs:           map[string]Reply{},
		accounts:      map[string]Reply{},
		trc20Accounts: map[string]Reply{},
		createTx: func(req TRXTransferRequest) Reply {
			spec := LegitTRXSpec(req, time.Now())
			return TRXCreateReply(spec, spec)
		},
		solidHead: JSON(SolidHeadJSON(100, time.Now())),
		trigger: func(req TriggerRequest) Reply {
			spec := LegitSpec(req, time.Now())
			return TriggerReply(spec, spec)
		},
		broadcast: func(map[string]json.RawMessage) Reply { return JSON(`{"result":true}`) },
	}
	n.Server = httptest.NewServer(http.HandlerFunc(n.serve))
	return n
}

// SetTransferPages 設定清單分頁內容（依 fingerprint 逐頁回應，並依 min_timestamp 過濾）。
func (n *Node) SetTransferPages(pages ...[]tron.TRC20Transfer) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.pages = pages
}

// SetAddressTransferPages 設定指定地址的清單分頁內容（優先於 SetTransferPages）。
func (n *Node) SetAddressTransferPages(address string, pages ...[]tron.TRC20Transfer) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.addrPages[address] = pages
}

// ListedAddresses 依收到順序回傳每次清單請求的地址。
func (n *Node) ListedAddresses() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.listAddrs...)
}

// SetListReply 非 nil 時清單一律回此內容。
func (n *Node) SetListReply(r *Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.listReply = r
}

// SetTxInfo 設定 gettransactioninfobyid 對 txID 的回應。
func (n *Node) SetTxInfo(txID string, r Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.infos[strings.ToLower(txID)] = r
}

// SetTx 設定 gettransactionbyid 對 txID 的回應。
func (n *Node) SetTx(txID string, r Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.txs[strings.ToLower(txID)] = r
}

// SetSolidHead 設定 walletsolidity/getnowblock 的回應。
func (n *Node) SetSolidHead(r Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.solidHead = r
}

// SetTrigger 設定 triggersmartcontract 的回應產生方式。
func (n *Node) SetTrigger(f func(TriggerRequest) Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.trigger = f
}

// SetBroadcast 設定 broadcasttransaction 的回應產生方式。
func (n *Node) SetBroadcast(f func(map[string]json.RawMessage) Reply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.broadcast = f
}

// Calls 依收到順序回傳各請求的路徑。
func (n *Node) Calls() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.calls...)
}

// CallCount 回傳指定路徑被呼叫的次數。
func (n *Node) CallCount(path string) int {
	count := 0
	for _, c := range n.Calls() {
		if c == path {
			count++
		}
	}
	return count
}

// ListMinTimestamps 回傳每次清單請求帶的 min_timestamp。
func (n *Node) ListMinTimestamps() []int64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]int64(nil), n.listMins...)
}

const (
	PathInfo      = "/walletsolidity/gettransactioninfobyid"
	PathTx        = "/walletsolidity/gettransactionbyid"
	PathSolidHead = "/walletsolidity/getnowblock"
	PathTrigger   = "/wallet/triggersmartcontract"
	PathBroadcast = "/wallet/broadcasttransaction"
	PathList      = "trc20-list"
	PathAccount   = "/wallet/getaccount"
	PathCreateTx  = "/wallet/createtransaction"
	// PathTRC20Account /v1/accounts/{address}（帳戶的 TRC-20 餘額）。
	PathTRC20Account = "trc20-account"
)

func (n *Node) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path := r.URL.Path
	listAddress := ""
	if strings.HasPrefix(path, "/v1/accounts/") && strings.HasSuffix(path, "/transactions/trc20") {
		listAddress = strings.TrimSuffix(strings.TrimPrefix(path, "/v1/accounts/"), "/transactions/trc20")
		path = PathList
	} else if strings.HasPrefix(path, "/v1/accounts/") {
		listAddress = strings.TrimPrefix(path, "/v1/accounts/")
		path = PathTRC20Account
	}

	n.mu.Lock()
	n.calls = append(n.calls, path)
	var reply Reply
	switch path {
	case PathList:
		reply = n.listLocked(listAddress, r.URL.Query())
	case PathInfo:
		reply = lookup(n.infos, body)
	case PathTx:
		reply = lookup(n.txs, body)
	case PathSolidHead:
		reply = n.solidHead
	case PathTrigger:
		reply = n.triggerLocked(body)
	case PathCreateTx:
		reply = n.createTxLocked(body)
	case PathAccount:
		reply = n.accountLocked(body)
	case PathTRC20Account:
		reply = JSON(`{"success":true,"data":[]}`)
		if r, ok := n.trc20Accounts[listAddress]; ok {
			reply = r
		}
	case PathBroadcast:
		var m map[string]json.RawMessage
		if err := json.Unmarshal(body, &m); err != nil {
			reply = Status(http.StatusBadRequest)
		} else {
			reply = n.broadcast(m)
		}
	default:
		reply = Status(http.StatusNotFound)
	}
	n.mu.Unlock()

	if reply.Delay > 0 {
		time.Sleep(reply.Delay)
	}
	status := reply.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, reply.Body)
}

func lookup(m map[string]Reply, body []byte) Reply {
	var req struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return Status(http.StatusBadRequest)
	}
	if r, ok := m[strings.ToLower(req.Value)]; ok {
		return r
	}
	return JSON(`{}`)
}

func (n *Node) listLocked(address string, q url.Values) Reply {
	minTs, _ := strconv.ParseInt(q.Get("min_timestamp"), 10, 64)
	n.listMins = append(n.listMins, minTs)
	n.listAddrs = append(n.listAddrs, address)
	pages, ok := n.addrPages[address]
	if !ok {
		if n.listReply != nil {
			return *n.listReply
		}
		pages = n.pages
	}
	page := 0
	if fp := q.Get("fingerprint"); fp != "" {
		page, _ = strconv.Atoi(strings.TrimPrefix(fp, "p"))
	}
	var data []tron.TRC20Transfer
	if page < len(pages) {
		for _, t := range pages[page] {
			if t.BlockTimestamp >= minTs {
				data = append(data, t)
			}
		}
	}
	resp := map[string]any{"success": true, "data": data, "meta": map[string]any{}}
	if data == nil {
		resp["data"] = []tron.TRC20Transfer{}
	}
	if page+1 < len(pages) {
		resp["meta"] = map[string]any{"fingerprint": "p" + strconv.Itoa(page+1)}
	}
	b, _ := json.Marshal(resp)
	return JSON(string(b))
}

func (n *Node) triggerLocked(body []byte) Reply {
	var req struct {
		Owner     string `json:"owner_address"`
		Contract  string `json:"contract_address"`
		Selector  string `json:"function_selector"`
		Parameter string `json:"parameter"`
		FeeLimit  int64  `json:"fee_limit"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Selector != "transfer(address,uint256)" {
		return Status(http.StatusBadRequest)
	}
	owner, err1 := hex.DecodeString(req.Owner)
	contract, err2 := hex.DecodeString(req.Contract)
	param, err3 := hex.DecodeString(req.Parameter)
	if err1 != nil || err2 != nil || err3 != nil || len(param) != 64 {
		return Status(http.StatusBadRequest)
	}
	return n.trigger(TriggerRequest{
		Owner:    owner,
		Contract: contract,
		To:       append([]byte{0x41}, param[12:32]...),
		Amount:   new(big.Int).SetBytes(param[32:]),
		FeeLimit: req.FeeLimit,
	})
}

// ---------- 測試向量 ----------

// Address 以 seed 產生 21 位元組地址（0x41 + 20 個 seed）與其 Base58 字串。
func Address(seed byte) ([]byte, string) {
	b := make([]byte, 21)
	b[0] = 0x41
	for i := 1; i < 21; i++ {
		b[i] = seed
	}
	s, err := tron.BytesToTronBase58(b)
	if err != nil {
		panic(err)
	}
	return b, s
}

// TxID 以 seed 產生固定的 64 位十六進位交易雜湊。
func TxID(seed string) string {
	h := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(h[:])
}

// TransferLog 產生 TRC-20 Transfer 事件；contract 以 20 位元組十六進位表示（與節點相同，不帶 41 前綴）。
func TransferLog(contract, from, to []byte, amount *big.Int) tron.EventLog {
	return tron.EventLog{
		Address: hex.EncodeToString(contract[1:]),
		Topics:  []string{tron.TransferEventTopic, topic(from), topic(to)},
		Data:    hex.EncodeToString(word(amount)),
	}
}

// ApprovalEventTopic keccak256("Approval(address,address,uint256)")。
const ApprovalEventTopic = "8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925"

// ApprovalLog 產生 TRC-20 Approval 事件（owner → spender）。
func ApprovalLog(contract, owner, spender []byte, amount *big.Int) tron.EventLog {
	l := TransferLog(contract, owner, spender, amount)
	l.Topics[0] = ApprovalEventTopic
	return l
}

func topic(addr []byte) string {
	b := make([]byte, 32)
	copy(b[12:], addr[len(addr)-20:])
	return hex.EncodeToString(b)
}

func word(v *big.Int) []byte {
	b := make([]byte, 32)
	vb := v.Bytes()
	copy(b[32-len(vb):], vb)
	return b
}

// SuccessInfoJSON 執行成功的交易收據。
func SuccessInfoJSON(txID string, logs ...tron.EventLog) string {
	return infoJSON(txID, "", "SUCCESS", logs)
}

// FailedInfoJSON 執行失敗的交易收據（receipt 例如 REVERT、OUT_OF_ENERGY）。
func FailedInfoJSON(txID, receipt string) string {
	return infoJSON(txID, "FAILED", receipt, nil)
}

func infoJSON(txID, result, receipt string, logs []tron.EventLog) string {
	m := map[string]any{
		"id":             txID,
		"blockNumber":    1000,
		"blockTimeStamp": time.Now().UnixMilli(),
		"receipt":        map[string]any{"result": receipt, "energy_usage_total": 29631},
	}
	if result != "" {
		m["result"] = result
	}
	if len(logs) > 0 {
		m["log"] = logs
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// TxJSON gettransactionbyid 的回應；memo 為空時不帶 raw_data.data。
func TxJSON(txID, memo string) string {
	raw := map[string]any{"timestamp": time.Now().UnixMilli()}
	if memo != "" {
		raw["data"] = hex.EncodeToString([]byte(memo))
	}
	b, _ := json.Marshal(map[string]any{
		"txID":     txID,
		"raw_data": raw,
		"ret":      []map[string]any{{"contractRet": "SUCCESS"}},
	})
	return string(b)
}

// SolidHeadJSON walletsolidity/getnowblock 的回應。
func SolidHeadJSON(number int64, at time.Time) string {
	b, _ := json.Marshal(map[string]any{
		"blockID": TxID("block" + strconv.FormatInt(number, 10)),
		"block_header": map[string]any{
			"raw_data": map[string]any{"number": number, "timestamp": at.UnixMilli()},
		},
	})
	return string(b)
}

// TriggerSpec 一筆 TriggerSmartContract 交易的內容。
type TriggerSpec struct {
	Owner, Contract, To []byte
	Amount              *big.Int
	FeeLimit            int64
	Expiration          int64
	Timestamp           int64
	CallValue           int64
	// Memo 非空時寫入 raw_data.data（合法交易不應帶）。
	Memo []byte
}

// LegitSpec 依請求產生節點會建立的合法交易內容（expiration 為 now + 60 秒）。
func LegitSpec(req TriggerRequest, now time.Time) TriggerSpec {
	return TriggerSpec{
		Owner:      req.Owner,
		Contract:   req.Contract,
		To:         req.To,
		Amount:     req.Amount,
		FeeLimit:   req.FeeLimit,
		Expiration: now.Add(time.Minute).UnixMilli(),
		Timestamp:  now.UnixMilli(),
	}
}

var (
	refBlockBytes = []byte{0x12, 0x34}
	refBlockHash  = []byte{1, 2, 3, 4, 5, 6, 7, 8}
)

// EncodeRawData 以 protobuf 編碼 Transaction.raw。
func EncodeRawData(s TriggerSpec) []byte {
	var trig []byte
	trig = protowire.AppendTag(trig, 1, protowire.BytesType)
	trig = protowire.AppendBytes(trig, s.Owner)
	trig = protowire.AppendTag(trig, 2, protowire.BytesType)
	trig = protowire.AppendBytes(trig, s.Contract)
	if s.CallValue != 0 {
		trig = protowire.AppendTag(trig, 3, protowire.VarintType)
		trig = protowire.AppendVarint(trig, uint64(s.CallValue))
	}
	trig = protowire.AppendTag(trig, 4, protowire.BytesType)
	trig = protowire.AppendBytes(trig, callData(s.To, s.Amount))

	var anyMsg []byte
	anyMsg = protowire.AppendTag(anyMsg, 1, protowire.BytesType)
	anyMsg = protowire.AppendBytes(anyMsg, []byte("type.googleapis.com/protocol.TriggerSmartContract"))
	anyMsg = protowire.AppendTag(anyMsg, 2, protowire.BytesType)
	anyMsg = protowire.AppendBytes(anyMsg, trig)

	var contract []byte
	contract = protowire.AppendTag(contract, 1, protowire.VarintType)
	contract = protowire.AppendVarint(contract, 31)
	contract = protowire.AppendTag(contract, 2, protowire.BytesType)
	contract = protowire.AppendBytes(contract, anyMsg)

	var raw []byte
	raw = protowire.AppendTag(raw, 1, protowire.BytesType)
	raw = protowire.AppendBytes(raw, refBlockBytes)
	raw = protowire.AppendTag(raw, 4, protowire.BytesType)
	raw = protowire.AppendBytes(raw, refBlockHash)
	raw = protowire.AppendTag(raw, 8, protowire.VarintType)
	raw = protowire.AppendVarint(raw, uint64(s.Expiration))
	if len(s.Memo) > 0 {
		raw = protowire.AppendTag(raw, 10, protowire.BytesType)
		raw = protowire.AppendBytes(raw, s.Memo)
	}
	raw = protowire.AppendTag(raw, 11, protowire.BytesType)
	raw = protowire.AppendBytes(raw, contract)
	raw = protowire.AppendTag(raw, 14, protowire.VarintType)
	raw = protowire.AppendVarint(raw, uint64(s.Timestamp))
	raw = protowire.AppendTag(raw, 18, protowire.VarintType)
	raw = protowire.AppendVarint(raw, uint64(s.FeeLimit))
	return raw
}

func callData(to []byte, amount *big.Int) []byte {
	b := []byte{0xa9, 0x05, 0x9c, 0xbb}
	addr := make([]byte, 32)
	copy(addr[12:], to[len(to)-20:])
	return append(append(b, addr...), word(amount)...)
}

// RawDataJSON 產生節點回傳的 JSON raw_data（visible=false，地址為 41 開頭十六進位）。
func RawDataJSON(s TriggerSpec) map[string]any {
	value := map[string]any{
		"owner_address":    hex.EncodeToString(s.Owner),
		"contract_address": hex.EncodeToString(s.Contract),
		"data":             hex.EncodeToString(callData(s.To, s.Amount)),
	}
	if s.CallValue != 0 {
		value["call_value"] = s.CallValue
	}
	raw := map[string]any{
		"contract": []map[string]any{{
			"parameter": map[string]any{
				"value":    value,
				"type_url": "type.googleapis.com/protocol.TriggerSmartContract",
			},
			"type": "TriggerSmartContract",
		}},
		"ref_block_bytes": hex.EncodeToString(refBlockBytes),
		"ref_block_hash":  hex.EncodeToString(refBlockHash),
		"expiration":      s.Expiration,
		"fee_limit":       s.FeeLimit,
		"timestamp":       s.Timestamp,
	}
	if len(s.Memo) > 0 {
		raw["data"] = hex.EncodeToString(s.Memo)
	}
	return raw
}

// TransactionJSON 組出未簽章交易：raw_data 依 jsonSpec、raw_data_hex 依 hexSpec，txID = sha256(raw_data_hex)。
func TransactionJSON(jsonSpec, hexSpec TriggerSpec) map[string]any {
	raw := EncodeRawData(hexSpec)
	sum := sha256.Sum256(raw)
	return map[string]any{
		"visible":      false,
		"txID":         hex.EncodeToString(sum[:]),
		"raw_data":     RawDataJSON(jsonSpec),
		"raw_data_hex": hex.EncodeToString(raw),
	}
}

// TriggerReply 以 TransactionJSON 組出 triggersmartcontract 的成功回應。
func TriggerReply(jsonSpec, hexSpec TriggerSpec) Reply {
	return TriggerReplyWith(TransactionJSON(jsonSpec, hexSpec))
}

// TriggerReplyWith 以指定的交易物件組出 triggersmartcontract 的成功回應。
func TriggerReplyWith(tx map[string]any) Reply {
	b, _ := json.Marshal(map[string]any{
		"result":      map[string]any{"result": true},
		"transaction": tx,
	})
	return JSON(string(b))
}
