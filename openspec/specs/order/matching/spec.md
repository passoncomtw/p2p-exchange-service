# 訂單撮合（Order Matching）

> v1.0.0 賣幣與買幣掛單都可成交，買幣下單時鎖定吃單者的 USDT；沒有付款方式與付款時限，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 概述

撮合（Matching）發生在吃單方呼叫 `POST /app/orders` 時。吃單方輸入新台幣金額，系統驗證掛單條件、依單價換算加密貨幣數量並建立訂單。
商家的賣幣（`sell`）與買幣（`buy`）掛單都可成交：吃賣幣掛單時從掛單已鎖定的額度分配；吃買幣掛單時鎖定吃單者（賣方）本人的 USDT。

---

## 不變式

1. **可成交掛單**：掛單類型為 `sell` 或 `buy`、狀態為 `active`，且擁有者為正常（`active`）商家。
2. **剩餘量足夠**：listing.remainingAmount >= 由 fiatAmount 換算的 cryptoAmount。
3. **不能吃自己的掛單**：listing.userID 不得等於呼叫者的 userID，否則回傳 400 "cannot take own listing"。
4. **收款帳戶**：訂單記錄掛單的收款方式（`listing.paymentMethodID`，買幣掛單為 NULL）。不要求吃單者有收款帳戶。
5. **買幣掛單鎖定吃單者**：吃 `buy` 掛單時，吃單者為訂單賣方、掛單擁有者為買方；同一交易內鎖定吃單者的 `cryptoAmount`（流水 `type=freeze`、`ref_order_no` 為訂單編號），可用額度不足回 400 `insufficient balance` 並整筆回滾。
6. **以新台幣下單**：請求的 `fiatAmount` 為新台幣元，必須為正整數，否則回 400 `fiatAmount must be a positive whole number`。
   `cryptoAmount = fiatAmount / price`，以 Decimal 計算並無條件捨去至 18 位小數（`money.FiatToCrypto`），`cryptoAmount * price <= fiatAmount`；換算結果須大於 0。
   訂單的 `fiatAmount` 存輸入值；換算量超過剩餘量時回 400 `insufficient remaining amount in listing`，不自動調整為剩餘量。
   本版不收手續費：訂單的 `platformFeeBase`、`platformFeeAmount`、`paymentFeeBase`、`paymentFeeAmount`、`totalFee` 皆為 0，`totalAmount = fiatAmount`。
7. **Escrow 原子性**：鎖定吃單者額度（只有買幣掛單）、扣減掛單剩餘量、寫入訂單、託管紀錄與狀態日誌必須在同一事務中完成。賣幣掛單的額度在建立掛單時已鎖定，吃單時不再異動錢包。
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

```
1. 驗證 fiatAmount 為正整數
2. 交易內：
   a. SELECT listing FOR UPDATE
   b. 驗證可成交條件（sell 或 buy、active、擁有者為 active 商家）
   c. 依序檢查暫停下單、實名認證、系統設定
   d. 驗證金額上下限與剩餘量，依單價換算 cryptoAmount（手續費為 0）
   e. 檢查吃單者的進行中訂單數與今日取消次數
   e2. 買幣掛單：鎖定吃單者的 cryptoAmount（可用不足回 400 並回滾）
   f. INSERT orders（status=matched, paymentDeadline=now+系統付款時限, payment_method_id=listing.paymentMethodID）
   g. UPDATE listings SET remaining_amount = remaining_amount - cryptoAmount
   h. INSERT escrow_records（action=lock）
   i. INSERT order_status_logs（→ matched）
3. 交易提交後發布 NATS 訂單狀態事件
```

付款管道：綠界已設定且可建立付款時為 `ecpay`，否則為 `manual`。

| 掛單者角色 | 吃單者角色 | 賣方（持有 USDT） | Escrow 來源 |
|-----------|-----------|----------------|------------|
| 賣方（商家） | 買方 | 掛單者（listing.userID） | 建立掛單時已鎖定，分配給訂單 |
| 買方（商家） | 賣方 | 吃單者 | 吃單時鎖定吃單者的 USDT |

---

## 邊界條件

### BC-1：吃單量超過 remainingAmount
- 情境：listing 剩餘 50 USDT、單價 30，吃單者輸入 1800 TWD（換算 60 USDT）。
- 規則：驗證換算的 cryptoAmount <= listing.remainingAmount，否則回傳 400 "insufficient remaining amount in listing"。
- 尾量：剩餘量乘單價不是整數時，四捨五入後的整數金額換算量可能超過剩餘量，此時同樣回 400，不自動吃尾；App 的上限取 min(掛單單筆上限, floor(剩餘量 x 單價))；超過系統單筆上限時由後端拒絕。

### BC-2：並發吃單（同一筆 listing 被多人同時吃）
- 情境：listing 剩餘 100 USDT，A 吃 60、B 吃 60 幾乎同時到達。
- 規則：交易內以掛單列的 `FOR UPDATE` 鎖序列化。先到者成功，後到者看到扣減後的剩餘量，不足時回 400。

### BC-3：吃自己的掛單（已補強）
- 情境：掛單者本人呼叫吃單 API。
- 規則：驗證 listing.userID != 呼叫者 userID，回傳 400 "cannot take own listing"。

### BC-4：paymentDeadline 計算時區
- 情境：伺服器與用戶時區不同導致期限顯示偏差。
- 規則：paymentDeadline 以 UTC 儲存，API 回傳 ISO 8601（UTC），前端自行轉換本地時間顯示。

### BC-5：事務失敗回滾
- 情境：DB 在 INSERT orders 時出現約束違反或超時。
- 規則：整個交易回滾，不扣減 remainingAmount，也不留下訂單與託管紀錄。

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
| orderNo | 訂單編號（`P2P` + 日期 + 12 位數字） |

訂單內容以 `GET /app/orders/:id` 查詢。

---

## 相關檔案

路徑相對於 `backend/cmd/v1-p2p-exchange-service/internal/`。

| 層級 | 路徑 |
|------|------|
| Handler | `server/handlers/order.go` |
| Service | `service/order/service.go` |
| Repository | `repository/order/repository.go`、`repository/listing/repository.go` |
