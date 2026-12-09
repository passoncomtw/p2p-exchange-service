# 訂單撮合（Order Matching）

## 概述

撮合（Matching）發生在吃單方呼叫 `POST /app/orders` 時。吃單方輸入新台幣金額，系統驗證掛單條件、依單價換算加密貨幣數量、從凍結池分配（sell listing）或鎖定吃單方資產（buy listing），並建立訂單。

---

## 不變式

1. **掛單必須 active**：撮合前驗證 listing.status = `active`。
2. **剩餘量足夠**：listing.remainingAmount >= 由 fiatAmount 換算的 cryptoAmount。
3. **不能吃自己的掛單**：listing.userID 不得等於呼叫者的 userID，否則回傳 400 "cannot take your own listing"。
4. **sell listing：吃單者（買方）必須有收款帳號**：系統確認吃單者（買方）有至少一筆 paymentMethod，若無則拒絕撮合。
5. **buy listing：吃單者（賣方）必須有銀行帳號**：系統自動取第一筆，若無則拒絕撮合。
6. **以新台幣下單**：請求的 `fiatAmount` 為新台幣元，必須為正整數，否則回 400 `fiatAmount must be a positive whole number`。
   `cryptoAmount = fiatAmount / price`，以 Decimal 計算並無條件捨去至 18 位小數（`money.FiatToCrypto`），`cryptoAmount * price <= fiatAmount`；換算結果須大於 0。
   訂單的 `fiatAmount` 存輸入值；換算量超過剩餘量時回 400 `insufficient remaining amount in listing`，不自動調整為剩餘量。
   本版不收手續費：訂單的 `platformFeeBase`、`platformFeeAmount`、`paymentFeeBase`、`paymentFeeAmount`、`totalFee` 皆為 0，`totalAmount = fiatAmount`。
7. **Escrow 原子性**：訂單建立與資產分配（sell listing）或凍結（buy listing）必須在同一事務中完成。
8. **暫停下單**：吃單者被後台暫停下單時回 403 並帶原因；掛單者被暫停時，他人吃該掛單回 400 `listing is not available`，不透露原因。
   檢查在交易內鎖定掛單列之後、錢包之前，依 user id 升冪鎖定兩人的使用者列（吃單者 `FOR NO KEY UPDATE`、掛單者 `FOR SHARE`），詳見 [`backend/member-order-suspension`](../../backend/member-order-suspension/spec.md)。
9. **實名認證**：吃單者須已通過實名（商家專屬帳號視為通過），否則回 HTTP 403、body `code` 為 `40303` 並回滾。
   檢查在暫停下單檢查之後以一般讀取判斷；查無使用者或查詢失敗一律拒絕，詳見 [`app/kyc`](../../app/kyc/spec.md)。
10. **系統設定**：建單交易內讀取系統設定（[`backend/system-settings`](../../backend/system-settings/spec.md)），讀不到一律拒絕：
   - 只接受 `fiatCurrency = TWD` 的掛單，否則回 400 `listing fiat currency is not supported`。
   - `fiatAmount` 須同時落在掛單的 `minOrderFiat ~ maxOrderFiat` 與系統的單筆上下限內，低於或高於系統上下限回 400 `order amount below platform minimum` / `order amount above platform maximum`。
   - `paymentDeadline = 建立時間 + 系統付款時限`，不取自掛單的 `paymentTimeLimit`。
   - 吃單者本人為吃單者的進行中訂單（`matched`、`paid`、`releasing`）達上限回 400；本人為吃單者、且台北時間今日由本人取消或付款逾時的訂單合計達上限回 400。身為掛單方的訂單與對方取消不計。
   - 筆數在取得吃單者使用者列的鎖之後、寫入訂單之前查詢；同一吃單者並發吃不同掛單時，成立的進行中訂單不超過上限。

---

## 撮合流程

### sell listing（掛單者為賣方）

賣方於掛單建立時已凍結全額，吃單時從凍結池中分配：

```
1. 驗證 listing 狀態與剩餘量
2. 驗證 listing.userID != 呼叫者 userID
3. 查詢買方收款帳號
4. 依 fiatAmount 換算 cryptoAmount（手續費為 0）
5. AcquireLock（賣方 / listing 錢包）
6. TransactCtx：
   a. listing.remainingAmount -= cryptoAmount（從凍結池分配給此訂單）
   b. INSERT orders（status=matched, paymentDeadline=now+系統付款時限, sellerPaymentMethodID=listing.paymentMethodID）
   c. INSERT escrow_records（action=allocate, fromListingID=listingID）
   d. INSERT order_status_logs（→ matched）
7. 發送通知（買方、賣方）
8. 發布 NATS order.status.changed
```

### buy listing（掛單者為買方）

賣方為吃單者，吃單時凍結賣方的加密貨幣：

```
1. 驗證 listing 狀態與剩餘量
2. 驗證 listing.userID != 呼叫者 userID
3. 查詢賣方（吃單者）第一筆銀行帳號
4. 依 fiatAmount 換算 cryptoAmount（手續費為 0）
5. AcquireLock（賣方 / 吃單者錢包）
6. TransactCtx：
   a. Wallet.FreezeInTx（凍結吃單者 cryptoAmount）
   b. INSERT orders（status=matched, paymentDeadline=now+系統付款時限）
   c. UPDATE listings SET remaining_amount = remaining_amount - cryptoAmount
   d. INSERT escrow_records（action=lock）
   e. INSERT order_status_logs（→ matched）
7. 發送通知（買方、賣方）
8. 發布 NATS order.status.changed
```

### 掛單類型對應的角色

| listing.type | 掛單者角色 | 吃單者角色 | 賣方（持有 USDT） | Escrow 來源 |
|-------------|-----------|-----------|----------------|------------|
| `sell` | 賣方 | 買方 | 掛單者（listing.userID） | 掛單建立時已凍結，分配給訂單 |
| `buy` | 買方 | 賣方 | 吃單者（呼叫者） | 吃單時 FreezeInTx |

---

## 邊界條件

### BC-1：吃單量超過 remainingAmount
- 情境：listing 剩餘 50 USDT、單價 30，吃單者輸入 1800 TWD（換算 60 USDT）。
- 規則：驗證換算的 cryptoAmount <= listing.remainingAmount，否則回傳 400 "insufficient remaining amount in listing"。
- 尾量：剩餘量乘單價不是整數時，四捨五入後的整數金額換算量可能超過剩餘量，此時同樣回 400，不自動吃尾；App 的上限取 min(掛單單筆上限, floor(剩餘量 x 單價))；超過系統單筆上限時由後端拒絕。

### BC-2：buy listing 吃單者（賣方）無銀行帳號
- 情境：吃單者還沒有設定任何 paymentMethod。
- 規則：查詢 paymentMethod 為空時回傳 400 "no payment method"，引導用戶先新增收款帳號。

### BC-3：並發吃單（同一筆 listing 被多人同時吃）
- 情境：listing 剩餘 100 USDT，A 吃 60、B 吃 60 幾乎同時到達。
- 規則：TransactCtx 內以 Redis lock per listing 串行化。先到者成功，後到者回傳 409 或餘量不足錯誤。

### BC-4：吃自己的掛單（已補強）
- 情境：掛單者本人呼叫吃單 API。
- 規則：驗證 listing.userID != 呼叫者 userID，回傳 400 "cannot take your own listing"。

### BC-5：paymentDeadline 計算時區
- 情境：伺服器與用戶時區不同導致期限顯示偏差。
- 規則：paymentDeadline 以 UTC 儲存，API 回傳 ISO 8601（UTC），前端自行轉換本地時間顯示。

### BC-6：事務失敗回滾
- 情境：DB 在 INSERT orders 時出現約束違反或超時。
- 規則：整個 TransactCtx 回滾，sell listing 的分配不實際扣減 remainingAmount，buy listing 的 Freeze 操作隨之回滾，資產不受影響。

---

## API 摘要

### 吃單（建立訂單）
`POST /app/orders`

請求欄位：
| 欄位 | 型別 | 必填 | 說明 |
|------|------|------|------|
| listingId | int64 | 是 | 要吃的掛單 ID |
| fiatAmount | string | 是 | 新台幣金額（元），正整數；可得加密貨幣數量由單價換算 |

回應：
| 欄位 | 說明 |
|------|------|
| id | 訂單 ID |
| orderNo | 訂單編號（uuid） |
| status | `matched` |
| fiatAmount | 應付法幣金額 |
| paymentDeadline | 付款截止時間（ISO 8601 UTC） |
| bankInfo | 賣方銀行帳號資訊（帳號、戶名、行碼） |

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/internal/handler/apporderhandler.go` |
| Logic | `backend/internal/logic/apporderlogic.go: CreateOrderLogic` |
| Model | `backend/internal/model/order.go`, `listing.go`, `wallet.go` |
