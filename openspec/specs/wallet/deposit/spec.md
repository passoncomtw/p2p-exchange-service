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

USDT（TRC20）充值有兩種收款方式，由同一個掃描 Job 處理：

| 收款方式 | 對應使用者 | `crypto_deposits.deposit_address` |
|---------|-----------|----------------------------------|
| 專屬地址（主要） | 地址列的 `user_id` | 該專屬地址 |
| 熱錢包 + memo（過渡） | memo（8 位十六進位的使用者 ID） | 空字串 |

### 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 既有的待確認記錄（熱錢包 memo 充值），以固化收據重新驗證後才入帳 |
| `confirmed` | 固化收據驗證通過，餘額已增加 |
| `failed` | 保留狀態值，掃描流程不產生 |

```
（新偵測的交易）固化收據驗證通過 → confirmed（建立充值訂單與入帳同一事務）
pending → confirmed  (固化收據驗證通過，且使用者與金額與記錄一致)
```

### 充值訂單

- 每筆 `crypto_deposits` 即一張充值訂單：`order_no` 為 `CD` + 日期（UTC，YYYYMMDD）+ 12 位亂數，唯一。
- 入帳寫一筆 `crypto_deposit` 帳本：`ref_order_no` = `order_no`、`tx_hash` = 鏈上交易雜湊、`balance_after` = 入帳後的可用餘額，可由帳本追溯到充值訂單與鏈上交易。
- 充值記錄 API 回傳 `orderNo` 與 `status`。

### 不變式

1. **入帳依據**：只依固化節點（`/walletsolidity/gettransactioninfobyid`）的交易收據入帳。條件全部成立才入帳：收據 `result` 不是 `FAILED`、`receipt.result` 為 `SUCCESS`、事件由設定的 USDT 合約發出、`topics[0]` 為 Transfer 事件、`topics[2]` 為該收款地址（專屬地址或熱錢包）；金額取事件 `data`（6 位小數）。轉帳清單的欄位只用來發現交易雜湊，不作為金額或收款方依據。
2. **尚未固化**：收據為空物件代表尚未固化，不入帳，下輪重試。
3. **對應使用者**：專屬地址的轉入入帳給該地址列的使用者；熱錢包的轉入以 memo 對應，memo 取自固化節點的交易本體（`/walletsolidity/gettransactionbyid` 的 `raw_data.data`），須為 8 位十六進位的既有使用者 ID。
4. **同一交易多個事件**：同一交易中轉入同一收款地址的所有符合 Transfer 事件金額加總為一筆充值；同一交易轉入多個專屬地址時，每個地址各一筆。
5. **冪等**：冪等鍵為 `UNIQUE(tx_hash, deposit_address)`；寫入前先以 (tx_hash, deposit_address) 查既有記錄，已存在即視為已處理。寫入時撞唯一鍵（例如多個實例同時處理同一筆）整筆回滾、不入帳並視為已處理。
6. **原子性**：建立充值訂單、增加 wallet available_balance、寫 `crypto_deposit` 帳本在同一事務。
7. **節點錯誤**：TronGrid 回應非 2xx、無法解析或查詢失敗一律視為錯誤，不入帳，下輪重試。
8. **地址列驗證**：掃描專屬地址前，以目前 xpub 重新派生核對該列的地址、派生索引與指紋；不符時不查詢、不入帳，記錄錯誤留待人工處理。
9. **平台內部轉帳**：轉入熱錢包的事件中，轉出方為熱錢包本身或任一已配發的專屬地址時不入帳、不記錄為無法入帳。
10. **無法入帳紀錄**：鏈上確定已發生但無法自動入帳的轉入寫入 `crypto_deposit_anomalies`（`tx_hash`、`to_address`、`reason`、`amount_raw`，`UNIQUE(tx_hash, to_address, reason)`）後視為已處理，留待人工處理。原因：`invalid_memo`（熱錢包轉入無有效 memo）、`unknown_user`（memo 對應的使用者不存在）、`amount_out_of_range`（金額超出 NUMERIC(38,18) 可存範圍）。查詢錯誤、尚未固化等暫時性錯誤不寫入，下輪重試。
11. **實名認證**：專屬地址只在通過實名（或為商家專屬帳號）後配發與回傳；App 查詢充值地址（`GET /app/wallets/crypto/deposit-info`）未通過實名回 HTTP 403、body `code` 為 `40303`，且不配發地址（見 [`app/kyc`](../../app/kyc/spec.md)）。商家路由不受影響。

### 掃描

- **頻率與單一實例**：預設每 60 秒一輪（`Tron.ScanIntervalSeconds`）。每輪先取 Redis 鎖 `lock:tron-scanner`，鎖被其他實例持有時略過本輪；Redis 故障時不加鎖照常掃描，正確性由 DB 唯一鍵保證。
- **專屬地址批次**：每輪依最後掃描時間由舊到新（從未掃描者優先）取最多 `Tron.DepositAddressScanBatch`（預設 100）個地址；地址數超過上限時數輪內輪替掃到每個地址。單一地址或單筆失敗不影響其他地址。地址配發未啟用（未設定 xpub）時不掃描專屬地址。
- **游標**：游標（區塊時間毫秒）持久化於 DB：專屬地址各一（`crypto_deposit_addresses.scan_cursor_ms`、`last_scanned_at`），熱錢包一（`crypto_deposit_scan_cursors`）。查詢清單的起點為游標往前回看固定 10 分鐘，重疊部分以冪等鍵去重；清單以 fingerprint 取完所有分頁。
- **游標推進**：全部處理完成時游標推進到最大區塊時間 + 1；任何一筆因查詢錯誤、尚未固化或 DB 錯誤未處理完成時，游標停在其中最小的區塊時間。確定不入帳（非 Transfer、合約或收款方不符、執行失敗、平台內部轉帳）與已寫入無法入帳紀錄的交易視為已處理。
- **起點**：新地址的游標起點為配發時間；熱錢包首次使用 DB 游標時沿用先前 Redis 游標（`tron:scanner:last_ts`）的值，沒有則回看 24 小時。停機後依 DB 游標補掃。

### 邊界條件

**BC-1：同一 txHash 掃描多次**
- 游標回看重疊區間、游標未前進或 TronGrid 對同一交易的多個事件列出多筆時，會再次取到同一交易。
- 規則：同一輪內同一交易雜湊只處理一次；已有記錄的 (tx_hash, deposit_address) 直接視為已處理，DB 唯一鍵為最後防線。

**BC-2：鏈上重組（Chain Reorg）**
- 規則：只採用固化節點的資料，已固化的區塊不會被重組。

**BC-3：TRC20 USDT 精度換算**
- Tron USDT（TRC20）以 6 位小數計算（1 USDT = 1,000,000 最小單位）。
- 規則：事件 `data` 的整數除以 10^6 後存入 NUMERIC(38, 18)。

### 專屬充值地址（派生與配發）

每位使用者配發一個專屬的 TRON 充值地址，由帳戶層擴充公鑰（xpub）以非硬化路徑 `xpub/0/i` 派生；服務端只持有 xpub，不持有任何對應私鑰。xpub 與 Tron 掃描皆啟用時，充值地址 API 回傳專屬地址，掃描 Job 掃描所有專屬地址。

**設定**

- `TRON_DEPOSIT_XPUB`：帳戶層擴充公鑰，視為機敏值，只由環境變數注入，設定檔不提供預設值。
- 未設定：地址配發停用，服務照常啟動。
- 只接受主網公鑰版本（`xpub`）、深度為 3 且子索引為硬化的帳戶層金鑰；嚴格 Base58Check（不得有前後空白、解碼長度恰為 82 位元組、重新編碼須與輸入相同）、公鑰須為合法曲線點。私鑰版本或私鑰內容一律拒絕。任何錯誤訊息與日誌不得包含 xpub 的任何片段。
- 熱錢包必須來自與 xpub 不同的種子（至少為不同的硬化帳戶）；同帳戶的任何子私鑰不得出現在持有 xpub 的環境。啟動時熱錢包地址（含由熱錢包私鑰推得的地址）若等於 `xpub/0/i` 或 `xpub/1/i`（i = 0..999）即啟動失敗。
- Tron 功能啟用時，`TRON_GRID_URL` 須為含 host、不含帳密的 http(s) 網址；服務模式為正式（pro）或已設定 API key 時只接受 https（loopback 位址除外），否則啟動失敗。

**資料**

`crypto_deposit_addresses`：`user_id`（外鍵 `app_users`，不串聯刪除）、`chain`（`TRON`）、`address`（唯一）、`derivation_index`（唯一，0..2147483647）、`xpub_fingerprint`、`created_at`，`UNIQUE(user_id, chain)`。

- `xpub_fingerprint` = hex(SHA-256(chain code || 壓縮公鑰))，資料庫只存此值，不存 xpub。
- 派生索引取自序號 `crypto_deposit_address_index_seq`（MINVALUE 0、MAXVALUE 2147483647、不循環）；派生無效（parse256(IL) >= n 或無窮遠點）的索引直接略過，序號可能不連續。
- 已配發地址的使用者不可刪除。
- 日後歸集以資料庫中的 `derivation_index` 為準推導對應私鑰路徑。

**配發不變式**

1. **唯一且穩定**：同一使用者在同一鏈只有一個地址；重複查詢回傳相同地址。並發請求只產生一列（先查詢，查無才取序號；以 `ON CONFLICT (user_id, chain) DO NOTHING` 寫入後再讀）。地址或索引衝突回傳錯誤，不新增資料。
2. **回傳前驗證**：回傳任何地址前，以目前 xpub 重新派生比對地址與指紋，不一致時回傳錯誤且不回傳地址。
3. **保留地址**：新地址不得等於熱錢包地址或 USDT 合約地址，否則回傳錯誤。
4. **啟動檢查**：已設定 xpub 時，所有地址列的指紋須等於目前 xpub 的指紋，且派生索引最小與最大的兩列重新派生後地址相同；任一不符或查詢失敗即啟動失敗。檢查通過時日誌記錄指紋與 `xpub/0/0` 地址。未設定 xpub 時不查詢。

---

## API 摘要

### 法幣入金建立
`POST /app/wallets/fiat/deposit`

請求：`{ amount: string, currency: "TWD" }`
回應：`{ paymentUrl: "https://ecpay..." }`

### 加密貨幣入金地址查詢
`GET /app/wallets/crypto/deposit-info`（商家：`GET /merchant/wallets/crypto/deposit-info`）

回應：`{ address: "T...", memo: "", memoRequired: false, network: "nile", currency: "USDT", contractAddress: "T..." }`

- xpub 與 Tron 掃描皆啟用：`address` 為該使用者的專屬地址（重複查詢相同），`memo` 為空字串、`memoRequired` 為 `false`。
- 地址配發未啟用：`address` 為平台熱錢包地址，`memo` 為使用者專屬 memo、`memoRequired` 為 `true`。
- Tron 未設定：HTTP 503。

### 加密貨幣入金記錄
`GET /app/wallets/crypto/deposits`

每筆含 `orderNo`（充值訂單編號，與帳本 `ref_order_no` 相同）、`amount`、`txHash`、`status`、`confirmedAt`、`createdAt`。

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
| xpub 解析與派生 | `backend/pkg/tron/bip32.go` |
| 充值地址配發 | `backend/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/address_allocator.go` |
| 充值地址資料表 | `backend/migrations/022_crypto_deposit_addresses.sql` |
| 充值訂單編號、掃描游標、無法入帳紀錄 | `backend/migrations/023_crypto_deposit_scan.sql` |
