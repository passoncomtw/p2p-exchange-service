# 訂單生命週期（Order Lifecycle）

## 狀態機

### 合法狀態

| 狀態 | 說明 |
|------|------|
| `matched` | 訂單已建立，等待買方付款 |
| `paid` | 買方已標記付款，等待賣方確認 |
| `releasing` | 賣方已確認收款，系統正在釋放加密貨幣（中間態） |
| `completed` | 交易完成，加密貨幣已轉至買方 |
| `cancelled` | 訂單取消，加密貨幣退還賣方並恢復掛單剩餘量 |
| `timeout` | 付款期限超過，系統自動取消（與 cancelled 資產釋放邏輯相同） |

### 狀態轉換圖

```
matched ──[買方 pay]──────────────────> paid
        ──[取消]────────────────────── > cancelled

paid    ──[賣方 confirm]──────────────> releasing ──> completed

matched ──[NATS timeout job]─────────> timeout
timeout  是 cancelled 的特殊形式，資產釋放邏輯相同
```

### 觸發者對照

| 轉換 | 觸發者 | API Endpoint |
|------|--------|-------------|
| → `matched` | 買方或賣方（吃單方） | `POST /app/orders` |
| → `paid` | 買方（付款方，`manual` 管道） | `PUT /app/orders/:id/pay` |
| → `paid` | 系統（綠界確認付款，`ecpay` 管道） | `POST /webhook/ecpay/order-notify`（見 [`order/payment`](../../order/payment/spec.md)） |
| → `releasing` | 賣方（確認方） | `PUT /app/orders/:id/confirm`（內部自動） |
| → `completed` | 系統（confirm 觸發） | confirm 邏輯 |
| → `cancelled` | 買方或賣方（matched 階段） | `PUT /app/orders/:id/cancel` |
| → `timeout` | NATS `order.timeout.check` consumer | 內部 job |

---

## 不變式

1. **Escrow 完整性（sell listing）**：訂單存在期間，listing 的凍結池中對應的 cryptoAmount 必須被保留，直到 completed（轉移）或 cancelled/timeout（退還凍結池）。
2. **Escrow 完整性（buy listing）**：訂單存在期間，賣方錢包中對應加密貨幣的凍結量必須 >= 訂單 `cryptoAmount`，直到 completed 或 cancelled/timeout 釋放。
3. **狀態不可逆**：`completed` 和 `cancelled` 為終態，任何狀態均不得從這兩個狀態往回轉換。
4. **timeout 屬於 cancelled**：`timeout` 觸發後，資產釋放邏輯與 `cancelled` 完全相同。
5. **confirm 前必須是 paid**：賣方確認只能在 `paid` 狀態下觸發，防止重複放幣。
6. **付款期限（paymentDeadline）**：在訂單建立（`matched`）時設定，為建立時間 + 系統設定的付款時限（分鐘），不取自掛單；修改系統設定不影響既有訂單。
7. **放行數量**：放行數量 = 預計放行數量（見 [`order/payment`](../../order/payment/spec.md)「實付金額與放行數量」），`manual` 訂單為 `cryptoAmount`；退回數量 = `cryptoAmount` − 放行數量。兩者合計恆等於 `cryptoAmount`，每筆訂單只放行一次。

---

## 邊界條件

### BC-1：付款期限到期時訂單已進入 paid 狀態
- 情境：用戶剛好在 paymentDeadline 前 1 秒按下付款，timeout job 此時也被觸發。
- 規則：timeout job 只能取消 `matched` 狀態的訂單。若狀態已是 `paid`，跳過處理。
- 實作依據：job 在執行前應先 SELECT FOR UPDATE 確認狀態。

### BC-2：同一用戶同時發出兩個 confirm 請求（網路重試）
- 情境：賣方點擊「確認收款」後網路延遲，用戶重試。
- 規則：只有一個請求成功；其餘請求在交易外檢查到非 `paid` 回 400，或在交易內條件式轉換影響 0 列回 409，不轉帳、不退回。App 與商家放行入口共用同一流程。

### BC-3：cancel 與 timeout 競速（Race Condition）
- 情境：用戶手動取消與 timeout job 同時觸發。
- 規則：兩個路徑均使用 TransactCtx + `WHERE status='matched'` 條件更新，只有一個能成功（另一個 affected=0）。Redis 鎖確保 Wallet 操作串行。

### BC-4：掛單剩餘量恢復（sell listing）
- 情境：sell listing 訂單取消或 timeout 時，需恢復掛單剩餘量。
- 規則：`Listing.RestoreAmountInTx` 在 TransactCtx 內執行 `remaining_amount + amount`，且 `remaining_amount + amount <= total_amount`。恢復後 remainingAmount 增加，對應的凍結額度仍留在 listing 的凍結池中（未被此訂單消耗）。

### BC-5：分散式鎖逾時（Lock Acquisition Timeout）
- 情境：confirm 或 cancel 時，AcquireLock 等待超過 10 秒。
- 規則：回傳 `ErrInternal`（500），不修改任何狀態，由用戶重試。

### BC-6：部分放行與掛單狀態
- 退回數量依掛單當下狀態處理，與取消相同：sell 掛單 `active` / `paused` 還原剩餘量（掛單維持原狀態，不轉 `completed`）；已 `cancelled` / `completed` 以訂單編號解除鎖定；buy 掛單解除鎖定並還原剩餘量。
- 退回後剩餘量低於單筆最低金額的掛單仍維持 `active`（與取消時的剩餘量還原相同），由掛單者自行下架。

---

## API 摘要

### 建立訂單
`POST /app/orders`

- 前置條件：listing 狀態為 `active`，剩餘量足夠，吃單方非掛單者本人，吃單方有收款帳號
- sell listing 副作用：UPDATE listing.remainingAmount -= cryptoAmount、INSERT escrow_records(allocate)、INSERT order
- buy listing 副作用：Wallet.FreezeInTx、UPDATE listing.remainingAmount、INSERT escrow_records(lock)、INSERT order
- 回傳：訂單詳情（含 paymentDeadline、對方銀行帳號）

### 查詢訂單詳情
`GET /app/orders/:id`

- 只有該筆訂單的買方或賣方可查詢；其他使用者與訂單不存在回相同的 404，未登入回 401。
- 客服經後台訂單路由（`/backend/orders`，依後台權限）查詢，不經此路由。

### 標記付款
`PUT /app/orders/:id/pay`

- 前置條件：訂單狀態為 `matched`，呼叫者為買方，付款管道為 `manual`（`ecpay` 訂單回 400）
- 副作用：更新狀態為 `paid`、記錄 paidAt、發送通知給賣方、發布 NATS `order.status.changed`

### 確認收款
`PUT /app/orders/:id/confirm`

- 前置條件：訂單狀態為 `paid`，呼叫者為賣方；商家端 `PUT /merchant/orders/:id/confirm` 為同一流程。
- 單一交易，鎖序為訂單列（`FOR UPDATE`）→ 掛單列（`FOR UPDATE`）→ 錢包列（另有雙方錢包的 Redis 鎖）：
  1. 鎖訂單列並依鎖內讀到的 `paid_amount` 計算放行與退回數量；放行數量為 0 時回 409，不做任何變更。
  2. 條件式 `paid → completed`，同時寫入 confirmedAt、completedAt 與 `released_amount`；影響 0 列回 409。
  3. Wallet.TransferInTx（放行數量，由賣方鎖定轉給買方）、escrow_records(release)。
  4. 退回數量大於 0 時依 BC-6 退回、escrow_records(refund)。
  5. 掛單仍為 `active` / `paused`、剩餘量為 0 且沒有其他進行中訂單時轉為 `completed`。
  6. 寫入狀態紀錄（operator=seller；部分放行時備註放行與退回數量）。
- 發布：NATS `order.status.changed`（status=completed）

### 取消訂單
`PUT /app/orders/:id/cancel`

- 前置條件：訂單狀態為 `matched`，呼叫者為買方或賣方；`ecpay` 訂單僅買方可取消（賣方回 400）
- sell listing 副作用：TransactCtx 內 status→cancelled、escrow_records(restore)、Listing.RestoreAmountInTx（恢復 remainingAmount，凍結金額退回 listing 凍結池）
- buy listing 副作用：TransactCtx 內 status→cancelled、escrow_records(refund)、Wallet.UnfreezeInTx、Listing.RestoreAmountInTx

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/internal/handler/apporderhandler.go` |
| Logic | `backend/internal/logic/apporderlogic.go` |
| Model | `backend/internal/model/order.go` |
| Timeout Job | `backend/internal/job/expired_order_job.go` |
| WS 事件 | `backend/internal/job/ws_event_job.go` |
