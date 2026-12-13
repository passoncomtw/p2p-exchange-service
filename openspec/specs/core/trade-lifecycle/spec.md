# 掛單生命週期（Trade/Listing Lifecycle）

> v1.0.0 的 `buy` 掛單可成交，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 狀態機

### 合法狀態

| 狀態 | 說明 |
|------|------|
| `active` | 上架中，符合可成交條件時可被吃單 |
| `paused` | 暫停，不可被吃單，商家可恢復 |
| `completed` | 剩餘量為 0 且沒有進行中訂單，放行後由系統設定（終態） |
| `cancelled` | 下架（商家、App 掛單者、營運強制下架或商家停權）（終態） |

### 狀態轉換圖

```
active ⇌ paused          （商家暫停 / 恢復）
active → completed        （放行後剩餘量為 0 且沒有其他進行中訂單）
active → cancelled        （下架；有進行中訂單也可下架）
paused → cancelled        （下架）
```

### 觸發者對照

| 轉換 | 觸發者 | API Endpoint |
|------|--------|-------------|
| 建立（active） | 商家 | `POST /merchant/listings` |
| 修改單價與單筆上下限 | 商家 | `PUT /merchant/listings/:id` |
| active → paused | 商家 | `PUT /merchant/listings/:id/pause` |
| paused → active | 商家 | `PUT /merchant/listings/:id/resume` |
| active / paused → cancelled | 商家 | `PUT /merchant/listings/:id/cancel` |
| active / paused → cancelled | App 掛單者（本版之前的掛單） | `PUT /app/listings/:id/cancel` |
| active / paused → cancelled | 營運（只有 `super`） | `POST /backend/listings/:id/force-cancel` |
| active / paused → cancelled | 系統（商家停權） | `POST /backend/merchants/:id/suspend` |
| active → completed | 系統（放行） | `PUT /merchant/orders/:id/confirm` 等放行入口 |

---

## 可成交條件

吃單交易在取得掛單列鎖後、任何寫入之前檢查，市場列表（`GET /app/listings`）與之一致：

1. `type` 為 `sell` 或 `buy`（市場列表依查詢的 `type` 只回其中一種）；
2. `status = active`；
3. 擁有者為 `active` 商家（商家狀態不加鎖讀取：吃單交易已持有掛單列鎖，不可再等待商家列）；
4. 市場列表另要求 `remainingAmount × price >= max(minOrderFiat, 系統單筆下限)`，剩餘量不足一筆最低金額的掛單不列出（吃單時由金額檢查拒絕）。

不符 1 至 3 時回 400 `listing is not available`，不透露原因、不留下任何資料。一般使用者的掛單、暫停中的掛單、停權或待啟用商家的掛單都不可被吃單。

---

## 不變式

1. **剩餘量範圍**：`0 <= remainingAmount <= totalAmount`；資料庫 CHECK 約束 `listings_remaining_in_range`（只檢查之後的寫入），訂單釋放時的剩餘量還原為條件式 UPDATE，超出總量時不寫入並回錯誤。
2. **鎖定量**：sell 掛單的擁有者鎖定額度 = 該人 `active` / `paused` 掛單的 `remainingAmount` 合計 + 其掛單上進行中（`matched`、`paid`）訂單的數量合計。
   `active` / `paused` 掛單另有：`remainingAmount` + 進行中訂單數量 + 已完成訂單的放行數量 = `totalAmount`。
   buy 掛單不鎖定擁有者的額度；其上進行中訂單的數量鎖定在吃單者（訂單賣方）的錢包，訂單取消、逾時或強制取消時以訂單編號解除並還原剩餘量（掛單已下架也還原），放行時由吃單者的鎖定轉給擁有者。
3. **下架只解除剩餘量**：下架交易以 `FOR UPDATE` 鎖定掛單列，條件式改為 `cancelled`（影響 0 列時 409，不解除任何額度），sell 掛單再把 `remainingAmount` 的鎖定轉回可用，流水 `type=unfreeze`、`ref_order_no = "L{listingID}"`。進行中訂單保留的數量不在剩餘量內：之後放行時由鎖定轉出（部分放行的退回數量以訂單編號解除鎖定），取消或逾時時以訂單編號解除鎖定，已下架掛單的剩餘量不還原。同一數量只會解除一次。
4. **完成**：放行交易的鎖序為訂單列（`FOR UPDATE` 與條件式 UPDATE）→ 掛單列（`FOR UPDATE`）→ 錢包列；轉帳與退回後在同一交易、同一把掛單列鎖內，若掛單仍為 `active` / `paused`、剩餘量為 0 且沒有其他進行中訂單，條件式改為 `completed`。部分放行的退回數量還原到剩餘量，因此最後一筆訂單部分放行後掛單維持原狀態。
5. **修改條件**：只有 `active` / `paused` 掛單可修改（否則 400）；可修改 `price`（最多 8 位小數）、`minOrderFiat`、`maxOrderFiat`，同樣受系統單筆上下限限制。只改掛單列，既有訂單的單價與法幣金額在成立時已寫入訂單，不受影響。
6. **暫停 / 恢復**：只改狀態，不動剩餘量與錢包；非 `active` 暫停、非 `paused` 恢復回 400。
7. **商家守衛與擁有者**：商家路由的修改、暫停、恢復、下架都在交易開頭以 `FOR SHARE` 讀取商家列（要求 `active` 且 token 版本相符，否則 401），再鎖定掛單列並確認為本人掛單（否則 403）。
8. **鎖序**：停權為商家列 → 掛單列（依 id）→ 錢包列；訂單路徑為訂單列 → 掛單列 → 錢包列；營運強制下架為掛單列 → 錢包列。任何路徑都不在持有掛單列鎖時等待商家列。
9. **不可更改欄位**：建立後 type、cryptoCurrency、fiatCurrency、totalAmount 不可修改。

---

## 邊界條件

### BC-1：下架時仍有進行中訂單
- 規則：允許下架，只解除剩餘量；`matched` 訂單照常付款或逾時，`paid` 訂單照常放行。
- 例：totalAmount=100，`matched` 30、`paid` 20、剩餘 50。下架解除 50；放行 `paid` 轉出 20；`matched` 逾時以訂單編號解除 30；結束後鎖定為 0。

### BC-2：下架與訂單取消 / 逾時並發
- 規則：兩者都以掛單列鎖序列化。訂單先釋放時剩餘量還原後一併由下架解除；下架先完成時剩餘量不再還原，訂單數量以訂單編號解除。兩種順序的解除總額都等於原本的鎖定量。

### BC-3：最後一筆放行與下架並發
- 規則：放行一定成功。放行先完成時：足額放行使掛單轉為 `completed`，下架回 400；部分放行的退回數量還原到剩餘量，掛單維持原狀態，下架照常成立並一併解除。下架先完成時掛單維持 `cancelled`，放行照常轉出，退回數量以訂單編號解除鎖定。各種順序下賣方在此掛單的鎖定最後都歸零。

### BC-3a：部分放行後剩餘量低於單筆下限
- 規則：退回數量還原後，剩餘量低於單筆最低金額的掛單仍維持 `active`（與取消時的剩餘量還原相同）；市場列表不列出，由掛單者自行下架。

### BC-4：多個吃單同時消耗剩餘量
- 規則：吃單交易以掛單列鎖序列化並條件式扣減剩餘量，不超賣。剩餘量為 0 的 `active` 掛單在最後一筆進行中訂單放行時轉為 `completed`；進行中訂單取消或逾時時剩餘量還原，掛單維持 `active`。

### BC-5：金額精度
- 規則：比較剩餘量與 0 一律使用 Decimal，不可用浮點。

---

## API 摘要

### 市場掛單
`GET /app/listings`（`type`、`limit`、`offset`）
- `type` 空值為 `sell`（賣幣掛單），`buy` 為買幣掛單，其他值 400；`status` 忽略。
- 只回該類型且符合可成交條件的掛單，依建立時間新到舊。
- 每筆為掛單欄位加上 `merchantName`、`completedOrders`（該商家為掛單擁有者的已完成訂單數：賣幣訂單的賣方、買幣訂單的買方）。

`GET /app/listings/:id`：同一格式的單筆資料。

### 自己的掛單
`GET /app/listings/mine`：目前登入使用者的掛單。

### 下架
`PUT /app/listings/:id/cancel`、`PUT /merchant/listings/:id/cancel`
- 前置條件：本人掛單，狀態為 `active` 或 `paused`（否則 400）。
- 副作用：同一交易內 `cancelled` + 解除剩餘量的鎖定。

### 修改、暫停、恢復（商家）
- `PUT /merchant/listings/:id`：`price`、`minOrderFiat`、`maxOrderFiat`。
- `PUT /merchant/listings/:id/pause`、`PUT /merchant/listings/:id/resume`。

### 營運掛單管理
- `GET /backend/listings`（listings view）：`type`、`status`、`limit`、`offset`；回 `list`、`total`。每筆為掛單欄位加上 `ownerName`（商家名稱，非商家為使用者名稱，名稱等於手機號碼時遮蔽中間四碼）、`merchantId`（非商家為 0）、`reservedAmount`（`matched`、`paid` 訂單保留的數量）、`filledAmount`（`completed` 訂單實際放行數量的總和，`released_amount` 為 null 時以 `cryptoAmount` 計，字串）、`activeOrderCount`（`matched`、`paid`、`releasing` 訂單筆數）。
- `POST /backend/listings/:id/force-cancel`（獨立權限 `listing_force_cancel`，只有 `super`）：與下架相同的額度處理，不檢查擁有者；同一交易寫入一筆 `listing_operation_logs`（`action = force_cancel`、`status_before`、`status_after`、`operator_id`，操作人取自後台 token）。不存在 404，已是終態 400。

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/cmd/v1-p2p-exchange-service/internal/server/handlers/listing.go`、`handlers/merchant_business.go`、`handlers/backend.go` |
| Service | `backend/cmd/v1-p2p-exchange-service/internal/service/listing/service.go`、`service/order/service.go: Create / Confirm`、`service/orderallocation`、`service/backend_admin/service.go: ListListings / ForceCancelListing` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/listing/repository.go` |
| Migration | `backend/migrations/015_merchant_listings.sql` |
| 整合測試 | `backend/cmd/v1-p2p-exchange-service/internal/service/walletflow/merchant_listing_integration_test.go` |
