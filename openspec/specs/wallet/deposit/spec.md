# 入金（Wallet Deposit）

> v1.0.0 新增帳戶匯款入金，做法比照信用卡充值，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 子領域

入金分為兩種渠道，各自獨立：

| 渠道 | 幣種 | 觸發方式 |
|------|------|---------|
| 充值（ECPay，信用卡或 ATM） | 新台幣付款、入帳 USDT | 用戶在 ECPay 以信用卡付款或 ATM 虛擬帳號轉帳，Webhook 回呼並經查詢確認 |
| 加密貨幣入金（Tron 鏈上） | TRX / USDT | 鏈上掃描 Scanner Job 自動偵測 |

---

## 充值（ECPay，新台幣換 USDT，信用卡或 ATM）

用戶以新台幣付款，依建立時固定的匯率取得 USDT。建立時以 `method` 選擇付款方式（`payment_method`）：空值或 `credit` 為信用卡，
`atm` 為 ATM 虛擬帳號（其他值 400）；兩者共用金額上下限、鎖定、結案與逾期流程，差別只在付款頁表單、ATM 取號與付款方式比對。鎖定與入帳的 USDT 沒有鏈上支撐：本版沿用手動入金的增發做法，
入帳時直接增加可用額度。

### 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 已建立充值訂單並鎖定 L（預計取得的 USDT），等待付款；付款期限 30 分鐘（ATM 取號後延長，見「ATM 取號」） |
| `paid` | 綠界確認付款，已移除鎖定 L 並入帳 min(C, L) |
| `failed` | 綠界確認付款但不入帳（付款方式與訂單不符、實付換算為 0），已移除鎖定 L，記付款異常；或改版前未完成的舊單（migration 025 轉入，無匯率與鎖定） |
| `expired` | 逾期且綠界確認未付款或查無交易，已移除鎖定 L，可用不變 |

```
pending → paid     (付款通知 + 查詢確認，入帳)
pending → failed   (付款通知 + 查詢確認，但不可入帳)
pending → expired  (逾期處理程序：綠界確認未付款或查無交易)
```

`paid`、`failed`、`expired` 為終態。付款未成功的通知（`RtnCode≠1`）不改變狀態，只記錄 `notified_at`。ATM 取號通知不改變狀態與錢包。

### 數量定義

- 匯率：建立時取 `GET /app/exchange-rate` 的使用中來源（期限內最近一筆成功同步），保存 `exchange_rate`、`rate_record_id`、`rate_source`；匯率不可用時回 503，不建立。
- L（`locked_usdt`）= 金額 ÷ 匯率，18 位小數無條件捨去。
- C = 綠界查詢確認的實付金額（`TradeAmt`）÷ 建立時匯率，18 位小數無條件捨去；入帳數量 = min(C, L)，寫入 `credited_usdt`。

### 不變式

1. **Webhook 驗簽**：ECPay 回呼必須驗證 HashKey/HashIV 簽名（固定時間比對），簽名錯誤一律拒絕；MerchantID 必須為本服務特店代號。
2. **查詢確認**：`RtnCode=1` 的通知須經綠界 QueryTradeInfo 確認（TradeStatus=1、MerchantID 與 MerchantTradeNo 相符、TradeNo 與通知相符）才結案；查詢失敗或未確認回 `0|` 讓綠界重送。金額只採查詢確認的 `TradeAmt`，通知內容不參與入帳。
3. **原子性與鎖序**：建立、付款確認、逾期都在單一交易內完成狀態轉換、錢包異動與流水；鎖序固定為「使用者 USDT 錢包列 → 充值訂單條件式 UPDATE（`WHERE status = 'pending'`）」，只有一個流程能讓訂單離開 `pending`。
4. **冪等**：條件式 UPDATE 影響 0 列時於同一交易重讀：已由同一綠界交易編號結案（`paid` 或 `failed`）視為重送，不再異動；其餘（已逾期、已由其他交易結案）記 `late_payment` 異常，不動錢包，回 `1|OK`。
5. **實名認證**：App 建立充值（`POST /app/wallets/fiat/deposit`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`，不建立紀錄（見 [`app/kyc`](../../app/kyc/spec.md)）。
6. **一筆待付款**：每位使用者同時最多一筆 `pending`（部分唯一索引），重複建立回 409。
7. **金額**：只接受新台幣整數元字串，範圍取自系統設定 `card_deposit_min_fiat` ~ `card_deposit_max_fiat`；客戶端不可指定匯率或 USDT 數量。
8. **鎖定不可動用**：L 計入 `frozen_balance`，不可用於掛單、訂單或提幣；USDT 錢包的鎖定額度 = 進行中掛單 + 賣方進行中訂單 + 未結案提幣 + 待付款充值的 L。
9. **多付與異常**：C > L 只入帳 L，記 `amount_mismatch`；C = 0 不入帳、轉 `failed`、移除鎖定，記 `amount_mismatch`；付款方式與訂單不符（`credit` 訂單的 `PaymentType` 不以 `Credit_` 開頭、`atm` 訂單的 `PaymentType` 不以 `ATM_` 開頭）不入帳、轉 `failed`、移除鎖定，記 `wrong_payment_type`，人工退款。異常的 `order_id` 為空，沿用後台付款異常列表（見 [`order/payment`](../../order/payment/spec.md)）。
10. **模擬付款**：`SimulatePaid=1` 且 `ECPAY_ALLOW_SIMULATED_PAID` 未開啟時回 `1|OK`，不查詢、不入帳。
11. **逾期處理程序不入帳**：每 60 秒處理逾期的 `pending`，先在交易外查詢綠界：確認未付款（TradeStatus 0）、交易未成立（10200095）、查無交易（10200047），或已收到付款失敗通知（`notified_at` 有值）且查詢結果不是已付款，才轉 `expired` 並移除 L；查詢錯誤、回應不符或狀態不明保持原狀；查詢為已付款時不逾期、等待通知，逾期超過 10 分鐘仍未收到通知記 `callback_missing`，不入帳也不移除鎖定，交人工處理。
12. **舊單**：migration 025 將既有 `pending` 轉為 `failed`（新欄位為 NULL）；舊單收到付款確認不入帳，記 `late_payment`。

### 付款頁

- 建立回應的 `paymentUrl` 為一次性付款頁 `GET /pay/ecpay/deposit/<token>`：5 分鐘內有效、開啟一次即失效，與訂單付款頁 `/pay/ecpay/<token>` 的代碼分開存放（Redis 鍵前綴 `fiat_deposit:page:`，值為 `fiat_deposits.id`），互不相通。
- 表單只由充值訂單組出：信用卡 `ChoosePayment=Credit`；ATM `ChoosePayment=ATM`，並明確送出 `ExpireDate=1`（繳費期限 1 天）與 `PaymentInfoURL`（一律以 `ECPAY_PUBLIC_BASE_URL` 組出 `/webhook/ecpay/deposit-payment-info`，不受 `ECPAY_RETURN_URL` 覆寫）。
- 綠界對同一 `MerchantTradeNo` 只接受一次表單：付款頁開啟時以條件式 UPDATE 記錄 `page_opened_at`（`WHERE status = 'pending' AND page_opened_at IS NULL`），影響 0 列表示已開啟過，不再送出表單。同一訂單同時有多個有效連結時，只有第一個被開啟者送出表單。
- 訂單非 `pending`、已逾付款期限或付款頁已開啟過時一律 404。標頭、CSP、逾時與不記錄請求的處理與訂單付款頁相同。
- 重取連結：`POST /app/wallets/fiat/deposits/:id/payment-url`，只限本人、`pending`、未逾付款期限且 `page_opened_at` 為空，產生新的一次性連結（5 分鐘內有效），不改訂單與錢包、不作廢舊連結；實名檢查同建立充值；每位使用者 10 分鐘內最多 5 次（固定時間窗，自第一次起算，Redis 鍵 `fiat_deposit:refresh:<uid>`），超過 429。

### ATM 取號

- 綠界以 `POST /webhook/ecpay/deposit-payment-info` 通知取號結果。驗簽與 MerchantID 同付款通知；查無訂單回 `0|`。
- 只處理 `RtnCode=2` 且訂單為 `atm`：`BankCode` 須為 3 位數字、`vAccount` 為 1-16 位數字、`ExpireDate` 須存在且可解析（只有日期時取台灣時間當日 23:59:59）、`TradeAmt` 須為整數元且等於訂單金額；任一不符只記日誌（不含帳號與簽章），不寫入，回 `1|OK`。
- 寫入以單一條件式 UPDATE（`WHERE status = 'pending' AND payment_method = 'atm' AND virtual_account IS NULL`）寫入 `bank_code`、`virtual_account`、`payment_expire_at`，並將 `expires_at` 延長為 `GREATEST(expires_at, LEAST(payment_expire_at + 60 分鐘, NOW() + 3 天))`（只延長、不縮短）；只寫入一次，重送或亂序影響 0 列，回 `1|OK`。不改狀態、不碰錢包。
- 條件不含 `expires_at`：已過原期限但逾期程序尚未處理的訂單仍可延長。與逾期（`status = 'pending' AND expires_at <= NOW()`）的互斥由同一列的列鎖與 READ COMMITTED 重新評估保證，只有一方影響 1 列。
- 取號失敗或取號結果無效時 `expires_at` 維持原本的 30 分鐘，逾期後照常移除鎖定。
- 已知殘餘風險：取號通知在訂單逾期之後才到達或遺失時，虛擬帳號在綠界仍有效，之後的繳費依 BC-4 記 `late_payment`，人工退款，不自動救回。
- 取號結果只回給本人（App 單筆與列表），後台充值列表不顯示虛擬帳號。

### 流水

| 類型 | 時機 | 金額 | `balance_after` |
|------|------|------|-----------------|
| `fiat_dep_lock` | 建立 | +L | 鎖定額度 |
| `fiat_dep_release` | 付款確認（含不入帳）或逾期 | −L | 鎖定額度 |
| `fiat_dep_credit` | 付款確認且入帳 | +min(C, L) | 可用額度 |

`ref_order_no` 皆為充值訂單的 `merchant_trade_no`。

### 邊界條件

**BC-1：Webhook 重複或並發回呼**
- 規則：只有條件式 UPDATE 成功的那次入帳；其餘依不變式 4 判斷為冪等，回 `1|OK`。

**BC-2：Webhook 到達時系統維護**
- 規則：回傳 `0|` 讓 ECPay 重試；系統恢復後重新處理。

**BC-3：付款失敗後再付款**
- 規則：失敗通知只記錄 `notified_at`，鎖定保留到逾期；期限內同一訂單付款成功仍正常入帳。

**BC-4：逾期後才付款**
- 規則：不入帳、記 `late_payment`，回 `1|OK`，人工處理退款。

**BC-5：HashKey/HashIV 洩漏**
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

### 充值建立
`POST /app/wallets/fiat/deposit`

請求：`{ amount: "1000", method: "atm" }`（新台幣整數元；`method` 選填，空值或 `credit` 為信用卡、`atm` 為 ATM）
回應：`{ id, merchantTradeNo, paymentMethod, status: "pending", amount, exchangeRate, rateSource, rateUpdatedAt, expectedUsdt, expiresAt, paymentUrl }`
錯誤：400 金額或付款方式不合法、403（`40303`）未通過實名、409 已有待付款、503 ECPay 未啟用／匯率不可用／付款頁無法使用。

### 充值記錄與單筆
`GET /app/wallets/fiat/deposits`、`GET /app/wallets/fiat/deposits/:id`

每筆含 `id`、`currency`、`merchantTradeNo`、`amount`、`status`（`pending`／`paid`／`failed`／`expired`）、`exchangeRate`、`lockedUsdt`、`creditedUsdt`、`paidAmount`、`paymentType`、`expiresAt`、`paidAt`、`createdAt`、`paymentMethod`、`bankCode`、`virtualAccount`、`paymentExpireAt`（後三者 ATM 取號後才有值，否則 null）。
單筆以 `WHERE id = $1 AND user_id = $2` 單一查詢：不存在與非本人回相同的 404；id 不是正整數 400。

### 重取付款頁連結
`POST /app/wallets/fiat/deposits/:id/payment-url`

回應：`{ id, paymentUrl }`。錯誤：400 id 格式錯誤、403（`40303`）未通過實名、404 不存在或非本人、409 付款頁已開啟過／已逾期／已結案、429 重取次數過多、503 ECPay 未啟用或付款頁無法使用。規則見「付款頁」。

### 加密貨幣入金地址查詢
`GET /app/wallets/crypto/deposit-info`（商家：`GET /merchant/wallets/crypto/deposit-info`）

回應：`{ address: "T...", memo: "", memoRequired: false, network: "nile", currency: "USDT", contractAddress: "T..." }`

- xpub 與 Tron 掃描皆啟用：`address` 為該使用者的專屬地址（重複查詢相同），`memo` 為空字串、`memoRequired` 為 `false`。
- 地址配發未啟用：`address` 為平台熱錢包地址，`memo` 為使用者專屬 memo、`memoRequired` 為 `true`。
- Tron 未設定：HTTP 503。

### 加密貨幣入金記錄
`GET /app/wallets/crypto/deposits`

每筆含 `orderNo`（充值訂單編號，與帳本 `ref_order_no` 相同）、`amount`、`txHash`、`status`、`confirmedAt`、`createdAt`。

### 後台充值列表（唯讀）
`GET /backend/crypto-deposits?status=&limit=&offset=`、`GET /backend/fiat-deposits?status=&limit=&offset=`（錢包模組檢視權限：超級管理員與財務；客服 403）

- 依建立時間新到舊分頁（limit 預設 20、上限 100），回傳 `{ list, total }`；`status` 未帶或 `all` 為全部，不合法為 400
- 鏈上：`status` 為 `pending`、`confirmed`、`failed`；每筆含使用者帳號、`orderNo`、專屬充值地址 `depositAddress`（熱錢包 memo 的舊資料為 null）、`amount`、`txHash`、`status`、`createdAt`、`confirmedAt`
- 充值（新台幣）：每筆含使用者帳號、`merchantTradeNo`、`amount`（新台幣）、`paidAmount`、`exchangeRate`、`lockedUsdt`、`creditedUsdt`、`ecpayOrderNo`、`status`、`createdAt`、`expiresAt`、`paidAt`；改版前舊單的匯率與鎖定欄位為 null
- 充值對外 `status`：

| 對外狀態 | 條件 |
|----------|------|
| `waiting_payment` 待付款 | `pending`，未逾期、尚未收到付款失敗通知、無 `callback_missing` 異常 |
| `awaiting_result` 等待結果 | `pending`，且已收到付款失敗通知，或存在 `callback_missing` 異常，或已逾付款期限尚未結案 |
| `credited` 已入帳 | `paid` |
| `incomplete` 未完成 | `failed` 或 `expired` |

- 回應只含上列白名單欄位，不含密鑰、簽章或付款頁 token
- 本版不提供財務人工補單，也沒有任何寫入端點（避免增發入口）

### ECPay Webhook（系統內部）
`POST /webhook/ecpay/notify`、`POST /webhook/ecpay/deposit-payment-info`

- 由 ECPay 主動呼叫，不需 JWT；回應一律 HTTP 200 純文字 `1|OK` 或 `0|訊息`
- 付款通知：驗簽並經查詢確認後依上述規則結案（入帳 USDT 或不入帳並記異常）
- 取號通知：依「ATM 取號」只寫入一次取號結果並延長付款期限

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| ECPay Webhook | `backend/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook/service.go` |
| 充值（建立、付款頁、重取連結、結案、逾期） | `backend/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit/` |
| 後台充值列表 | `backend/cmd/v1-p2p-exchange-service/internal/service/backend_deposit/service.go` |
| 充值資料表變更 | `backend/migrations/025_fiat_deposit_card_usdt.sql`、`backend/migrations/028_fiat_deposit_atm.sql`（付款方式與 ATM 取號欄位） |
| Tron Scanner | `backend/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/scanner_runner.go` |
| Model | `backend/cmd/v1-p2p-exchange-service/internal/model/entity/fiat_deposits.go`, `backend/cmd/v1-p2p-exchange-service/internal/model/entity/crypto_deposits.go` |
| Tron 節點用戶端 | `backend/pkg/tron/` |
| xpub 解析與派生 | `backend/pkg/tron/bip32.go` |
| 充值地址配發 | `backend/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/address_allocator.go` |
| 充值地址資料表 | `backend/migrations/022_crypto_deposit_addresses.sql` |
| 充值訂單編號、掃描游標、無法入帳紀錄 | `backend/migrations/023_crypto_deposit_scan.sql` |
