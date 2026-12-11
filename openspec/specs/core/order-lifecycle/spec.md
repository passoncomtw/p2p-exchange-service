# 訂單生命週期（Order Lifecycle）

> v1.0.0 沒有付款步驟與付款逾時：訂單建立即為待放行（`matched` 且有放行期限），由掛單商家放行後完成，放行前使用者可取消、營運可強制取消，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為（B1：訂單改為待放行）。

## 狀態機

### 合法狀態

| 狀態 | 說明 |
|------|------|
| `matched` | 訂單已建立。建立時寫入放行期限者為待放行，可由掛單商家放行；放行期限為 NULL 者為本版之前建立的舊訂單，不可放行，只能取消 |
| `paid` | 舊資料：本版之前已付款、等待賣方確認的訂單。本版不再產生；賣幣（`sell`）訂單仍可放行，買幣（`buy`）訂單不可放行 |
| `releasing` | 資料表允許的狀態，現行程式不寫入（放行直接轉為 `completed`） |
| `completed` | 交易完成，加密貨幣已轉至買方 |
| `cancelled` | 訂單取消，加密貨幣退還賣方並恢復掛單剩餘量 |
| `timeout` | 舊資料：本版之前由付款逾時取消的訂單。本版不再產生 |

### 狀態轉換圖

```
matched（有放行期限） ──[掛單擁有者 confirm]──> completed
                     ──[取消／強制取消]──────> cancelled

matched（放行期限為 NULL，舊資料） ──[取消／強制取消]──> cancelled

paid（舊資料，sell 訂單） ──[掛單擁有者（賣方）confirm]──> completed
```

### 觸發者對照

| 轉換 | 觸發者 | API Endpoint |
|------|--------|-------------|
| → `matched` | 吃單方（sell 掛單為買方、buy 掛單為賣方） | `POST /app/orders` |
| `matched`（有放行期限）／`paid`（只有 sell 訂單）→ `completed` | 掛單擁有者（商家；sell 訂單為賣方、buy 訂單為買方） | `PUT /app/orders/:id/confirm`、`PUT /merchant/orders/:id/confirm` |
| `matched` → `cancelled` | 買方或賣方 | `PUT /app/orders/:id/cancel` |
| `matched` → `cancelled` | 管理員（超級管理員、客服，強制取消） | `POST /backend/orders/:id/force-cancel` |

- `PUT /app/orders/:id/pay` 與 `POST /app/orders/:id/payment` 已移除，沒有轉為 `paid` 的路徑；綠界訂單付款通知不改變訂單（見 [`order/payment`](../../order/payment/spec.md)）。
- 付款逾時已移除，不再產生 `timeout`。

---

## 不變式

1. **Escrow 完整性（sell listing）**：訂單存在期間，listing 的凍結池中對應的 cryptoAmount 必須被保留，直到 completed（轉移）或 cancelled（退還凍結池）。
2. **Escrow 完整性（buy listing）**：訂單存在期間，賣方錢包中對應加密貨幣的凍結量必須 >= 訂單 `cryptoAmount`，直到 completed 或 cancelled 釋放。
3. **狀態不可逆**：`completed`、`cancelled`、`timeout` 為終態，任何狀態均不得從這些狀態往回轉換。
4. **timeout 屬於 cancelled**：舊資料的 `timeout` 資產釋放邏輯與 `cancelled` 相同。
5. **放行前必須是待放行**：只有掛單擁有者可放行，且只能在 `matched` 且放行期限不為 NULL，或 sell 訂單的 `paid` 時觸發（buy 訂單的 `paid` 舊資料不可放行）；鎖內與鎖外以相同條件重新判斷，防止重複放幣。資金一律由賣方鎖定轉給買方。
6. **付款期限（paymentDeadline）**：建立時仍寫入（建立時間 + 系統設定的付款時限），僅為相容欄位，不觸發任何狀態轉換。
7. **放行數量**：放行數量 = 預計放行數量（見 [`order/payment`](../../order/payment/spec.md)「實付金額與放行數量」）；新訂單的 `paid_amount` 為 null，放行 `cryptoAmount`。退回數量 = `cryptoAmount` − 放行數量。兩者合計恆等於 `cryptoAmount`，每筆訂單只放行一次。
8. **放行期限（releaseDeadline）**：訂單建立時寫入，為建立時間 + 系統設定的放行時限（分鐘）；修改系統設定不影響既有訂單。舊資料的 `paid` 訂單保留轉為 `paid` 時寫入的值；本版之前建立且未付款的 `matched` 訂單為 null。
9. **放行逾時（releaseOverdue）**：`status IN ('matched', 'paid')` 且放行期限已過。放行逾時不是訂單狀態，不轉換狀態、不阻擋放行，僅供提醒、催辦與後台篩選。
10. **管理員強制取消**：只能取消 `matched` 訂單；資產釋放與 cancelled 相同；同一交易作廢該訂單待付款的綠界付款嘗試。取消原因寫入訂單（買賣雙方可見），不記錄取消用戶、不計入買方每日取消次數；狀態紀錄的操作人為管理員。
11. **收款帳戶**：訂單沿用掛單指定的收款帳戶；掛單未指定時 `payment_method_id` 為 NULL（migration 027 起允許）。

---

## 邊界條件

### BC-1：放行與取消競速
- 情境：掛單商家放行與買方取消（或強制取消）同時送出。
- 規則：放行先鎖訂單列並以條件式 `UPDATE ... WHERE status = <鎖內讀到的狀態>` 轉為 `completed`；取消以 `WHERE status='matched'` 轉為 `cancelled`。只有一個成功，資產只轉移或退回一次。

### BC-2：同一用戶同時發出兩個 confirm 請求（網路重試）
- 情境：賣方點擊「確認收款」後網路延遲，用戶重試。
- 規則：只有一個請求成功；其餘請求在交易外檢查到非待放行回 400，或在交易內條件式轉換影響 0 列回 409，不轉帳、不退回。App 與商家放行入口共用同一流程。

### BC-3：舊資料的待付款訂單
- 情境：本版之前建立、仍為 `matched` 且放行期限為 NULL 的訂單。
- 規則：放行回 400；買賣方可取消，營運可強制取消。部署時依 RUNBOOK 清查並處理。

### BC-4：掛單剩餘量恢復（sell listing）
- 情境：sell listing 訂單取消時，需恢復掛單剩餘量。
- 規則：`Listing.RestoreAmountInTx` 在 TransactCtx 內執行 `remaining_amount + amount`，且 `remaining_amount + amount <= total_amount`。恢復後 remainingAmount 增加，對應的凍結額度仍留在 listing 的凍結池中（未被此訂單消耗）。

### BC-5：分散式鎖逾時（Lock Acquisition Timeout）
- 情境：confirm 或 cancel 時，AcquireLock 等待超過 10 秒。
- 規則：回傳 `ErrInternal`（500），不修改任何狀態，由用戶重試。

### BC-6：部分放行與掛單狀態
- 退回數量依掛單當下狀態處理，與取消相同：sell 掛單 `active` / `paused` 還原剩餘量（掛單維持原狀態，不轉 `completed`）；已 `cancelled` / `completed` 以訂單編號解除鎖定；buy 掛單解除鎖定並還原剩餘量。
- 退回後剩餘量低於單筆最低金額的掛單仍維持 `active`（與取消時的剩餘量還原相同），由掛單者自行下架。

### BC-7：強制取消與用戶取消、放行、建立付款嘗試競速
- 規則：強制取消先取賣方錢包的 Redis 鎖，再於單一交易內依序鎖訂單列（`FOR UPDATE`）→ 付款嘗試列 → 掛單列 → 錢包列；鎖內讀到非 `matched` 回 409。條件式 `matched → cancelled` 保證與用戶取消、放行只有一個成功，資產只釋放一次。
- 付款嘗試：同一交易將該訂單 `pending` 的綠界付款嘗試改為 `void`，不因付款嘗試拒絕取消；之後送達的付款通知只記 `late_payment` 異常（見 [`order/payment`](../../order/payment/spec.md)）。強制取消成功後建立付款嘗試會因訂單非 `matched` 被拒。

### BC-8：催辦冷卻
- 規則：只有放行逾時的訂單可催辦；同一訂單兩次催辦須間隔 5 分鐘以上。更新催辦時間為條件式（放行逾時且超過冷卻），影響 0 列回 409，並發請求只有一個成功。

---

## API 摘要

### 建立訂單
`POST /app/orders`

- 前置條件：商家的 `sell` 或 `buy` 掛單且狀態為 `active`，剩餘量足夠，吃單方非掛單者本人；其餘條件見 [`order/matching`](../../order/matching/spec.md)。不要求吃單方或掛單有收款帳戶。
- buy 掛單另於同一交易鎖定吃單者（賣方）的 `cryptoAmount`，可用額度不足回 400 並整筆回滾。
- 副作用：INSERT order（狀態 `matched`，寫入 `release_deadline`；`payment_method_id` 沿用掛單，未指定為 NULL）、UPDATE listing.remainingAmount、INSERT escrow_records(lock)、INSERT order_status_logs
- 回傳：訂單 ID 與訂單編號

### 查詢訂單詳情
`GET /app/orders/:id`

- 只有該筆訂單的買方或賣方可查詢；其他使用者與訂單不存在回相同的 404，未登入回 401。
- 客服經後台訂單路由（`/backend/orders`，依後台權限）查詢，不經此路由。

### 確認收款
`PUT /app/orders/:id/confirm`

- 前置條件：呼叫者為掛單擁有者（sell 訂單的賣方、buy 訂單的買方；吃單者與其他使用者回 403），訂單待放行（`matched` 且放行期限不為 NULL，或 sell 訂單的 `paid`，否則 400）；商家端 `PUT /merchant/orders/:id/confirm` 為同一流程。
- 單一交易，鎖序為訂單列（`FOR UPDATE`）→ 掛單列（`FOR UPDATE`）→ 錢包列（另有雙方錢包的 Redis 鎖）：
  1. 鎖訂單列並依鎖內讀到的 `paid_amount` 計算放行與退回數量；放行數量為 0 時回 409，不做任何變更。
  2. 條件式 `<鎖內狀態> → completed`（`matched` 或 `paid`），同時寫入 confirmedAt、completedAt 與 `released_amount`；影響 0 列回 409。
  3. Wallet.TransferInTx（放行數量，由賣方鎖定轉給買方）、escrow_records(release)。
  4. 退回數量大於 0 時依 BC-6 退回、escrow_records(refund)。
  5. 掛單仍為 `active` / `paused`、剩餘量為 0 且沒有其他進行中訂單時轉為 `completed`。
  6. 寫入狀態紀錄（operator 依掛單擁有者的身分為 seller 或 buyer；部分放行時備註放行與退回數量）。
- 發布：NATS `order.status.changed`（status=completed）

### 取消訂單
`PUT /app/orders/:id/cancel`

- 前置條件：訂單狀態為 `matched`，呼叫者為買方或賣方；`ecpay` 訂單掛單擁有者不可取消（回 400），吃單者一律可取消；狀態紀錄的 operator 依呼叫者的身分為 seller 或 buyer
- sell listing 副作用：TransactCtx 內 status→cancelled、escrow_records(restore)、Listing.RestoreAmountInTx（恢復 remainingAmount，凍結金額退回 listing 凍結池）
- buy listing 副作用：TransactCtx 內 status→cancelled、escrow_records(refund)、Wallet.UnfreezeInTx、Listing.RestoreAmountInTx

### 後台訂單列表
`GET /backend/orders`（orders view）

- 參數：`tab`（`matched`、`paid`、`overdue`、`completed`、`cancelled`、`timeout`，其他值回 400）、`status`、`limit`（1-100）、`offset`（>= 0），超出範圍回 400。
- `matched` 與 `paid` 分頁不含放行逾時的訂單，放行逾時（`matched` 或 `paid`）另列於 `overdue`。
- 回傳：訂單列表（新到舊）與符合條件的總筆數 `total`；項目含 `releaseDeadline`、`releaseOverdue`、`remindedAt`。
- 後台首頁 `GET /backend/dashboard` 的 `overdueReleaseCount` 為放行逾時訂單筆數。

### 後台訂單詳情
`GET /backend/orders/:id`（orders view）

- 回傳：訂單欄位、`remindedAt`、綠界付款方式 `paymentMethod`（`manual` 訂單為 null）、綠界交易編號 `gatewayTradeNo`（僅已確認付款的訂單）、狀態紀錄（管理員操作附管理員名稱）、催辦紀錄。
- 不回傳付款資訊（虛擬帳號、銀行代碼、付款連結）、收款帳號與實名資料。
- 訂單不存在回 404。

### 催辦放行
`POST /backend/orders/:id/remind`（orders full）

- 前置條件：訂單放行逾時，且距上次催辦 5 分鐘以上（見 BC-8）；不符回 409，訂單不存在回 404。
- 副作用：單一交易內更新訂單 `reminded_at`、新增 `order_reminders` 紀錄（操作人取自 token）。不改變訂單狀態、不發送通知。
- `remindedAt` 只出現在後台與商家端的訂單回應。

### 強制取消
`POST /backend/orders/:id/force-cancel`（order_force_cancel）

- Body：`reason`（去除前後空白後 1-100 字，否則 400）。
- 權限：超級管理員與客服；財務 403。
- 前置條件：訂單為 `matched`（否則 409）；訂單不存在回 404。
- 副作用：同一交易作廢待付款的綠界付款嘗試；同用戶取消的資產釋放；寫入 `cancelled_at`、`cancel_reason`；狀態紀錄 operator=admin、操作人取自 token、備註為取消原因。
- 發布：NATS `order.status.changed`（status=cancelled）

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/internal/handler/apporderhandler.go` |
| Logic | `backend/internal/logic/apporderlogic.go` |
| Model | `backend/internal/model/order.go` |
| Timeout Job | `backend/internal/job/expired_order_job.go` |
| WS 事件 | `backend/internal/job/ws_event_job.go` |
