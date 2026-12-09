# 入金（Wallet Deposit）

## 子領域

入金分為兩種渠道，各自獨立：

| 渠道 | 幣種 | 觸發方式 |
|------|------|---------|
| 法幣入金（ECPay） | TWD | 用戶在 ECPay 付款，Webhook 回呼確認 |
| 加密貨幣入金（Tron 鏈上） | TRX / USDT | 鏈上掃描 Scanner Job 自動偵測 |

---

## 法幣入金（ECPay）

### 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 已建立入金單，等待用戶付款 |
| `paid` | ECPay Webhook 確認付款成功，餘額已增加 |
| `failed` | 付款失敗或逾時 |

```
pending → paid     (ECPay Webhook 通知付款成功)
pending → failed   (付款失敗/逾時)
```

### 不變式

1. **Webhook 驗簽**：ECPay 回呼必須驗證 HashKey/HashIV 簽名（固定時間比對），簽名錯誤一律拒絕；MerchantID 必須為本服務特店代號。
2. **冪等**：同一筆 ECPay MerchantTradeNo 的 Webhook 可能重複回呼，系統需先查詢 fiat_deposits 狀態，已處理過的跳過。
3. **原子性**：Webhook 收到後，更新 fiat_deposit.status + wallet.available_balance 必須在同一事務中完成。
4. **實名認證**：App 建立法幣充值（`POST /app/wallets/fiat/deposit`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`，不建立紀錄（見 [`app/kyc`](../../app/kyc/spec.md)）。商家路由不受影響。
5. **查詢確認**：`RtnCode=1` 的通知須經綠界 QueryTradeInfo 確認（TradeStatus=1、MerchantID 與 MerchantTradeNo 相符、TradeNo 與通知相符）才入帳；查詢失敗或未確認回 `0|` 讓綠界重送，不入帳。
6. **金額相符**：查詢確認的金額必須等於入金單金額才入帳；不符時不入帳、入金單維持 `pending`，記一筆 `amount_mismatch` 付款異常（order_id 為空，見 [`order/payment`](../../order/payment/spec.md)）並回 `1|OK`。
7. **模擬付款**：`SimulatePaid=1` 且 `ECPAY_ALLOW_SIMULATED_PAID` 未開啟時回 `1|OK`，不入帳。

### 邊界條件

**BC-1：Webhook 重複回呼**
- ECPay 可能在付款後多次發送 Webhook（如網路重試）。
- 規則：SELECT fiat_deposit WHERE merchant_trade_no 若狀態已為 `paid`，直接回傳 OK，不重複加帳。

**BC-2：Webhook 到達時系統維護**
- 情境：DB 連線中斷，Webhook 處理失敗。
- 規則：回傳非 200 讓 ECPay 重試；系統恢復後重新處理。

**BC-3：HashKey/HashIV 洩漏**
- 安全規則：HashKey 與 HashIV 僅存於環境變數，不 commit 至 git。

---

## 加密貨幣入金（Tron 鏈上）

### 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 既有的待確認記錄，以固化收據重新驗證後才入帳 |
| `confirmed` | 固化收據驗證通過，餘額已增加 |
| `failed` | 保留狀態值，掃描流程不產生 |

```
（新偵測的交易）固化收據驗證通過 → confirmed（建檔與入帳同一事務）
pending → confirmed  (固化收據驗證通過，且使用者與金額與記錄一致)
```

### 不變式

1. **入帳依據**：只依固化節點（`/walletsolidity/gettransactioninfobyid`）的交易收據入帳。條件全部成立才入帳：收據 `result` 不是 `FAILED`、`receipt.result` 為 `SUCCESS`、事件由設定的 USDT 合約發出、`topics[0]` 為 Transfer 事件、`topics[2]` 為平台收款地址；金額取事件 `data`（6 位小數）。轉帳清單的欄位只用來發現交易雜湊，不作為金額或收款方依據。
2. **尚未固化**：收據為空物件代表尚未固化，不入帳，下輪重試。
3. **對應使用者**：memo 取自固化節點的交易本體（`/walletsolidity/gettransactionbyid` 的 `raw_data.data`），須為 8 位十六進位的既有使用者 ID；無法對應時不入帳、不建檔，留待人工處理。
4. **同一交易多個事件**：同一交易中所有符合條件的 Transfer 事件金額加總為一筆充值。
5. **防重複入帳**：`crypto_deposits.tx_hash` 唯一；寫入前先查既有記錄，重複掃描同一交易不重複入帳。
6. **原子性**：INSERT crypto_deposits 與 wallet available_balance 增加、`crypto_deposit` 帳本在同一事務。
7. **節點錯誤**：TronGrid 回應非 2xx、無法解析或查詢失敗一律視為錯誤，不入帳，下輪重試。
8. **掃描游標**：轉帳清單以 fingerprint 取完所有分頁；任何一筆因查詢錯誤、尚未固化或 DB 錯誤未處理完成時，游標不越過該筆的區塊時間。確定不入帳的交易（非 Transfer、合約或收款方不符、執行失敗、無有效 memo）視為已處理。
9. **實名認證**：App 查詢充值地址（`GET /app/wallets/crypto/deposit-info`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`（見 [`app/kyc`](../../app/kyc/spec.md)）。商家路由不受影響。

### 邊界條件

**BC-1：同一 txHash 掃描多次**
- Scanner Job 定期掃描，游標未前進時會再次取到同一交易；TronGrid 對同一交易的多個事件會列出多筆。
- 規則：同一輪內同一交易雜湊只處理一次；已有記錄的交易直接視為已處理，DB 的 tx_hash 唯一約束為最後防線。

**BC-2：鏈上重組（Chain Reorg）**
- 規則：只採用固化節點的資料，已固化的區塊不會被重組。

**BC-3：TRC20 USDT 精度換算**
- Tron USDT（TRC20）以 6 位小數計算（1 USDT = 1,000,000 最小單位）。
- 規則：事件 `data` 的整數除以 10^6 後存入 NUMERIC(38, 18)。

---

## API 摘要

### 法幣入金建立
`POST /app/wallets/fiat/deposit`

請求：`{ amount: string, currency: "TWD" }`
回應：`{ paymentUrl: "https://ecpay..." }`

### 加密貨幣入金地址查詢
`GET /app/wallets/crypto/deposit-info`

回應：`{ address: "T...", currency: "USDT", network: "TRC20" }`

### ECPay Webhook（系統內部）
`POST /webhook/ecpay/notify`

- 由 ECPay 主動呼叫，不需 JWT
- 驗簽後更新 fiat_deposit.status → paid 並增加 TWD 餘額

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| ECPay Webhook | `backend/internal/handler/webhookhandler.go` |
| Fiat Deposit Logic | `backend/internal/logic/appwalletlogic.go` |
| Tron Scanner | `backend/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/scanner_runner.go` |
| Model | `backend/internal/model/fiatdeposit.go`, `backend/cmd/v1-p2p-exchange-service/internal/model/entity/crypto_deposits.go` |
| Tron 節點用戶端 | `backend/pkg/tron/` |
