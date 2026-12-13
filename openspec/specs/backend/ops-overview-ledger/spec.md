# 營運總覽指標與帳務流水

## 概述

後台總覽（`GET /backend/dashboard`）的營運指標、後台帳務流水（`GET /backend/ledgers`），以及商戶流水（`GET /merchant/wallets/USDT/ledgers`）的類型篩選與單號搜尋。

---

## 總覽指標

所有角色（super、cs、finance）皆可呼叫，回應除原有的 `pendingKycCount`、`overdueReleaseCount` 外新增：

| 欄位 | 定義 |
|------|------|
| `todayTradeAmount` | 台北時間今日（00:00 起 24 小時）內 `completed_at` 落在區間且 `status = completed` 的訂單 `fiat_amount` 加總，新台幣字串，去除尾端 0 |
| `todayTradeCount` | 同上條件的訂單筆數 |
| `activeOrderCount` | `status` 為 `matched`、`paid`、`releasing` 的訂單數 |
| `pendingAnomalyCount` | `payment_anomalies` 總筆數（資料表沒有處理狀態欄位，所有紀錄皆視為待處理） |
| `pendingWithdrawalCount` | `crypto_withdrawals.status = pending_review` 筆數 |

指標與直接查詢資料庫的結果須一致（整合測試 `TestBackendDashboardMetrics`）。

---

## 後台帳務流水 GET /backend/ledgers

- 權限：錢包模組檢視（super、finance）；cs 回 403，未登入回 401。
- 參數：`type`（wallet_ledgers.type，未知值回 400）、`ref`（單號前綴搜尋，區分大小寫，至多 30 字元，超過回 400；`% _ \` 視為一般字元）、`limit`（預設 20、上限 100）、`offset`。
- 排序：`created_at` 由新到舊，同時間以 `id` 由大到小；回 `{ list, total }`。
- 欄位白名單：`id, userId, ownerName, currency, type, amount, balanceAfter, balanceKind, ref, refKind, createdAt`。
- `ownerName`：商家為商家名稱；非商家為使用者帳號，帳號等於手機號碼時遮蔽中間四碼。
- `balanceKind`：`amount` 與 `balanceAfter` 所屬餘額，`locked` 或 `available`。
  - `locked`：`transfer_out`、`withdraw`、`crypto_withdraw`、`fee_deduct`、`network_fee_deduct`、`fiat_withdraw`、`fiat_dep_lock`、`fiat_dep_release`。
  - `available`：其餘類型（含 `freeze`、`unfreeze`，其金額記在可用餘額）。
- `refKind` 規則（單號追溯）：
  1. 類型為 `fiat_dep_lock`、`fiat_dep_credit`、`fiat_dep_release` 為 `fiat_deposit`（ref 即信用卡充值的 merchantTradeNo）。
  2. 類型為 `crypto_deposit` 為 `crypto_deposit`；`crypto_withdraw`、`fee_deduct`、`network_fee_deduct` 為 `withdrawal`。
  3. 其餘依 ref 前綴：`CW` 為 `withdrawal`、`CD` 為 `crypto_deposit`、`P2P` 為 `order`、`L` 加數字為 `listing`。
  4. ref 為空為 `none`；其他為 `unknown`。

---

## 商戶流水 GET /merchant/wallets/USDT/ledgers

- 參數新增 `category`（`deposit`、`lock`、`release`、`withdraw`，其他值回 400）與 `ref`（前綴搜尋，至多 30 字元）；`limit` 預設 20、上限 100，回 `{ list, total }`，`total` 為符合條件的總數。
- 分類：
  - `deposit`：`deposit`、`crypto_deposit`、`fiat_deposit`、`fiat_dep_lock`、`fiat_dep_credit`、`fiat_dep_release`
  - `lock`：`freeze`、`unfreeze`，且 ref 不以 `CW` 開頭
  - `release`：`transfer_out`
  - `withdraw`：`withdraw`、`crypto_withdraw`、`fiat_withdraw`、`fee_deduct`、`network_fee_deduct`，以及 ref 以 `CW` 開頭的 `freeze`、`unfreeze`（提幣的鎖定與解除）

---

## 前端

- 營運後台總覽六項指標取自 `/backend/dashboard`，不再有示意資料；帳務流水頁以 `/backend/ledgers` 提供類型篩選、單號搜尋、每頁 20 筆分頁，類型標籤支援 zh-TW 與 zh-CN。
- 商戶後台流水頁的分類、搜尋與分頁改由伺服端處理；信用卡充值三種流水（鎖定、入帳、移除鎖定）與提幣手續費歸為鎖定欄位。
