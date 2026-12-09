# 暫停與恢復使用者下單（Member Order Suspension）

超級管理員與客服可暫停或恢復 App 使用者下單。「下單」指吃單（`POST /app/orders`）與建立掛單（`POST /app/listings`）。

## 狀態機

```
正常   → 暫停  (POST /backend/members/:id/suspend，必填原因)
暫停   → 正常  (POST /backend/members/:id/resume)
```

| 欄位（`app_users`） | 正常 | 暫停 |
|------|------|------|
| `order_suspended_at` | NULL | 暫停時間 |
| `order_suspend_reason` | NULL | 原因（會顯示給該使用者） |
| `order_suspended_by` | NULL | 操作人（`backend_users.id`） |

三個欄位同時有值或同時為 NULL（資料庫 CHECK 約束）。

## 不變式

1. **權限**：兩個端點需 `members` 模組 `full`（`super`、`cs`）；`finance` 回 403。
2. **操作人**：一律取自已驗證的後台 token（授權中介層放入的目前管理員），不接受 request body 指定。
3. **原因**：去除前後空白後 1-100 字，否則回 400；儲存去除空白後的值。恢復不需原因。
4. **條件式變更**：暫停與恢復在同一交易內以條件式 UPDATE 變更狀態並寫入紀錄；狀態未變更回 409、不寫紀錄；使用者不存在或為商家專屬帳號回 404（商家由商家管理端點處理，見 [`backend/merchant-access`](../merchant-access/spec.md)）。
5. **操作紀錄**：`user_order_suspension_logs` 每次成功操作新增一筆（`user_id`、`action` = `suspend` / `resume`、`reason`、`operator_id`、`created_at`），只新增不修改。
6. **下單檢查**：吃單與建立掛單在下單交易內，於掛單列之後、錢包之前，依 user id 升冪鎖定使用者列並讀取暫停狀態：
   - 建立掛單：掛單者以 `SELECT ... FOR SHARE`。
   - 吃單：吃單者以 `SELECT ... FOR NO KEY UPDATE`（同一吃單者的建單依序執行，見 [`system-settings`](../system-settings/spec.md) 的進行中與每日取消上限），掛單者以 `SELECT ... FOR SHARE`。
     兩種鎖都與暫停的條件式 UPDATE 互斥，且都不阻擋其他交易的外鍵檢查。
   - 吃單檢查吃單者與掛單者；建立掛單檢查掛單者。
   - 本人被暫停：HTTP 403，訊息含原因（只回給本人）。
   - 掛單者被暫停，他人吃該掛單：HTTP 400 `listing is not available`，不透露原因。
   - 查不到使用者或查詢失敗一律拒絕，整筆交易回滾，不留下掛單、訂單、鎖定或流水。
7. **不受影響的操作**：付款、放行、取消訂單、下架掛單、付款逾時與出入金。被暫停者既有的掛單維持原狀態，錢包不異動。

## 邊界條件

**BC-1：暫停與下單同時發生**
- 規則：下單交易持有使用者列的鎖，暫停的條件式 UPDATE 需等待下單交易結束；反之下單需等待暫停交易結束後讀到最新狀態。結果只會是「下單先成立」或「下單被拒」。

**BC-2：重複暫停或重複恢復**
- 規則：第二次回 409，操作紀錄只有一筆。

**BC-3：恢復後下單**
- 規則：恢復提交後即可吃單與建立掛單。

## API 摘要

| Method | Path | 說明 |
|--------|------|------|
| POST | `/backend/members/:id/suspend` | body `reason`；400 原因不合規定、404 使用者不存在、409 已暫停 |
| POST | `/backend/members/:id/resume` | 404 使用者不存在、409 未暫停 |
| GET | `/backend/members` | 每筆含 `orderSuspended`、`orderSuspendReason`（未暫停為空字串）、`orderSuspendedAt`（未暫停為 null，RFC 3339） |

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/010_user_order_suspension.sql` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/order_suspension` |
| 下單檢查 | `backend/cmd/v1-p2p-exchange-service/internal/service/ordersuspension` |
| 後台服務 | `backend/cmd/v1-p2p-exchange-service/internal/service/backend_admin/member_suspension.go` |
| 營運後台 | `frontend/service-console/src/screens/MemberListScreen` |
