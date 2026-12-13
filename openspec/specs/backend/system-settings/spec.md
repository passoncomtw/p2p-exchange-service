# 系統設定（System Settings）

後台可調整的交易規則與風控參數，存於資料庫。只有超級管理員可查詢與修改完整設定；已登入的 App 使用者可唯讀查詢交易限制子集。

## 設定項目

| 欄位（API） | 資料表欄位 | 說明 | 範圍 | 預設 |
|------|------|------|------|------|
| `paymentTimeLimitMinutes` | `payment_time_limit_minutes` | 買家付款時限（分鐘） | 5-60 整數 | 15 |
| `releaseTimeoutMinutes` | `release_timeout_minutes` | 放行逾時（分鐘） | 5-60 整數 | 15 |
| `orderMinFiat` | `order_min_fiat` | 單筆下限（TWD） | >= 1 | 500 |
| `orderMaxFiat` | `order_max_fiat` | 單筆上限（TWD） | >= 下限且 <= 100000000 | 500000 |
| `maxActiveOrders` | `max_active_orders` | 使用者同時進行中訂單上限 | 1-100 整數 | 1 |
| `maxDailyCancellations` | `max_daily_cancellations` | 每日取消上限 | 1-100 整數 | 3 |
| `withdrawFee` | `withdraw_fee` | 提幣平台手續費（USDT） | 0-100000000 | 1 |
| `withdrawNetworkFee` | `withdraw_network_fee` | 提幣鏈上網路費（USDT，固定金額） | >= 0，且與 `withdrawFee` 合計須小於最低提幣數量 10 | 0 |
| `withdrawAutoApproveThreshold` | `withdraw_auto_approve_threshold` | 小額提幣自動通過門檻（USDT） | 0-100000000 | 100 |
| `cardDepositMinFiat` | `card_deposit_min_fiat` | 充值下限（TWD，信用卡與 ATM 共用） | >= 1 | 100 |
| `cardDepositMaxFiat` | `card_deposit_max_fiat` | 充值上限（TWD，信用卡與 ATM 共用） | >= 下限且 <= 100000000 | 50000 |
| `rateSource` | `rate_source` | 使用中的匯率來源，見 [`backend/exchange-rate`](../exchange-rate/spec.md) | `binance_currency` 或 `binance_fiat_price` | `binance_fiat_price` |

金額為十進位字串、小數最多 4 位。預設值為示意值。

本版套用於下單的項目：付款時限、單筆上下限、進行中訂單上限、每日取消上限。
放行逾時套用於訂單轉為 `paid` 時寫入的放行期限（見不變式 8）。
充值上下限套用於建立充值（`POST /app/wallets/fiat/deposit`），信用卡與 ATM 共用同一組，ATM 沒有獨立上下限。
提幣手續費與自動通過門檻目前只儲存與顯示，由對應功能另行套用。
提幣網路費套用於建立提幣：寫入提幣記錄並自輸入數量內扣（見 [`wallet/withdrawal`](../../wallet/withdrawal/spec.md)），修改只影響之後建立的提幣；不出現在 `GET /app/system-settings`。
匯率來源決定 `GET /app/exchange-rate` 與匯率服務回傳的匯率，切換後立即生效。

## 不變式

1. **單列**：`system_settings` 以固定主鍵 `id = 1` 加 CHECK 保證只有一列；migration 寫入預設值。各欄位以 CHECK 限制範圍，與應用層驗證一致。
2. **權限**：`GET /backend/settings` 需 `settings` view、`PUT /backend/settings` 需 `settings` full，目前只有 `super`；其他角色回 403。`GET /app/system-settings` 需 App JWT，僅回傳 `paymentTimeLimitMinutes`、`releaseTimeoutMinutes`、`orderMinFiat`、`orderMaxFiat`、`maxActiveOrders`、`maxDailyCancellations`、`cardDepositMinFiat`、`cardDepositMaxFiat` 8 欄，不得包含 `withdrawAutoApproveThreshold`、`rateSource`、`updatedBy`。
3. **整份取代**：PUT 的欄位全部必填，缺欄或格式錯誤回 400；任一欄位超出範圍回 400，不寫入任何資料。
4. **操作人與紀錄**：操作人一律取自已驗證的後台 token。更新設定（`updated_by`、`updated_at`）與新增 `system_setting_changes`（`operator_id`、修改前後的完整設定）在同一交易內完成；紀錄只新增不修改。
5. **下單套用**：吃單交易內讀取設定，讀不到一律拒絕；修改只影響之後建立的訂單，既有訂單的付款期限不變。細節見 [`order/matching`](../../order/matching/spec.md) 不變式 10：
   - 付款期限 = 建立時間 + 付款時限，不取自掛單的 `paymentTimeLimit`。
   - 單筆上下限比較訂單的 `fiatAmount`，與掛單的上下限同時適用；只接受 TWD 掛單（建立掛單也只接受 TWD）。
   - 進行中訂單上限：只計吃單者本人為吃單者（吃 sell 掛單為買方、吃 buy 掛單為賣方）且狀態為 `matched`、`paid`、`releasing` 的訂單。
   - 每日取消上限：只計吃單者本人為吃單者的訂單中，`status = cancelled` 且 `cancelled_by_user_id` 為本人、或 `status = timeout` 者，以 `cancelled_at`（取消與逾時轉換都會寫入）的台北日期（`Asia/Taipei`）為準。對方取消不計。
6. **取消人**：使用者取消訂單時，`orders.cancelled_by_user_id` 與狀態在同一條件式 UPDATE 寫入；付款逾時不寫。
7. **並發**：吃單交易依 user id 升冪鎖定使用者列，吃單者為 `FOR NO KEY UPDATE`、掛單者為 `FOR SHARE`；筆數在鎖之後、寫入訂單之前查詢，同一吃單者並發下單不會超過上限。兩種鎖都不阻擋外鍵檢查，與提幣等寫入參照使用者的交易並發時不互相等待。
8. **放行期限**：訂單由 `matched` 轉為 `paid` 時（買方手動標記付款、綠界付款確認兩條路徑）寫入 `orders.release_deadline` = 付款時間 + 當下的 `release_timeout_minutes`；讀不到設定時不轉換（手動標記付款回 500，綠界付款確認回 `0|` 讓綠界重送）。修改設定只影響之後轉為 `paid` 的訂單。`020` migration 對既有 `paid` 且有付款時間的訂單以套用當下的設定回填。放行逾時的定義與用途見 [`order-lifecycle`](../../core/order-lifecycle/spec.md)。

## API 摘要

| Method | Path | 說明 |
|--------|------|------|
| GET | `/backend/settings` | 回傳全部設定與 `updatedBy`（未修改過為 null）、`updatedAt`（RFC 3339），另附唯讀的匯率同步狀態 `rateAvailable`、`exchangeRates` |
| PUT | `/backend/settings` | body 為全部設定欄位（含 `rateSource`）；成功回傳更新後的設定與匯率同步狀態；400 缺欄、超出範圍或來源不在列舉內 |
| GET | `/app/system-settings` | App JWT；唯讀回傳交易限制 8 欄（見不變式 2，金額為十進位字串），不查詢匯率狀態；未登入 401 |

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/011_system_settings.sql`、`016_exchange_rates.sql`（`rate_source`）、`020_order_release_deadline.sql`（放行期限） |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/system_setting` |
| 後台服務 | `backend/cmd/v1-p2p-exchange-service/internal/service/system_setting` |
| 下單套用 | `backend/cmd/v1-p2p-exchange-service/internal/service/order/service.go` |
| 放行期限 | `service/order/service.go`（`ReleaseDeadlineFor`、手動標記付款）、`service/ecpay_webhook/service.go`（綠界付款確認） |
| 營運後台 | `frontend/service-console/src/screens/SettingsScreen` |
