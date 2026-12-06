# 掛單生命週期（Trade/Listing Lifecycle）

## 狀態機

### 合法狀態

| 狀態 | 說明 |
|------|------|
| `active` | 掛單上架中，可被吃單 |
| `paused` | 暫停，不可被吃單，掛單者可重新啟用 |
| `completed` | 加密貨幣剩餘量歸零，自動結束 |
| `cancelled` | 掛單者手動清算結束（需所有訂單皆為終態） |

### 狀態轉換圖

```
active ⇌ paused          （掛單者手動切換，預留 API）
active → completed        （remainingAmount = 0 時系統自動設定）
active → cancelled        （掛單者手動清算，所有訂單已完成）
paused → cancelled        （掛單者從暫停狀態清算）
```

### 觸發者對照

| 轉換 | 觸發者 | API Endpoint |
|------|--------|-------------|
| 建立（active） | 掛單者 | `POST /app/listings` |
| active → cancelled | 掛單者 | `PUT /app/listings/:id/cancel` |
| active → completed | 系統（訂單 confirm 觸發） | 內部邏輯 |
| active ⇌ paused | 掛單者 | 待實作 |

---

## 不變式

1. **剩餘量非負**：`remainingAmount >= 0`，且 `remainingAmount <= totalAmount`。
2. **completed 時剩餘量為零**：掛單狀態轉為 `completed` 當且僅當 `remainingAmount == 0`。
3. **sell listing 凍結量不變式**：sell listing 存在期間，賣方錢包的凍結量必須 >= listing.remainingAmount（已分配給訂單的部分記在各訂單的 escrow_records 中）。
4. **cancelled 時剩餘量已歸還**：sell listing 取消時，`remainingAmount` 對應的凍結資產必須在同一事務內解凍退回賣方可用餘額。buy listing 取消時無需退款（凍結資產屬於各訂單的賣方，由訂單取消邏輯處理）。
5. **cancel 前所有訂單須為終態**：清算前需確認無進行中的訂單（`matched`、`paid`、`releasing` 皆為非終態），若有則拒絕清算並回傳錯誤提示。
6. **掛單類型不可更改**：建立後 type（buy/sell）、cryptoCurrency、fiatCurrency 均不可修改。

---

## 邊界條件

### BC-1：清算 active 掛單時有進行中的訂單
- 情境：掛單 A 有一筆狀態為 `matched` 的訂單，掛單者嘗試清算 A。
- 規則：cancel API 需先查詢所有屬於此 listing 的訂單，若存在非終態訂單（`matched`、`paid`、`releasing`），回傳 400 "pending orders exist, cannot cancel"。
- 終態定義：`completed`、`cancelled`、`timeout`。

### BC-2：多個吃單同時消耗 remainingAmount 至零
- 情境：高並發下，兩筆吃單同時成立，合計消耗量恰好等於剩餘量。
- 規則：每筆訂單 confirm 時在 TransactCtx 內執行 `remainingAmount - amount`，若結果為 0 則同步將 listing.status 設為 `completed`。Redis lock per listing 防止並發超賣。

### BC-3：buy listing 的銀行帳號來源
- 情境：buy listing 掛單者本身不需要銀行帳號（買方只需匯款給賣方）。
- 規則：buy listing 吃單時（賣方吃單），系統自動取賣方第一筆 paymentMethod。若賣方無 paymentMethod，拒絕吃單。

### BC-4：掛單建立時 totalAmount 精度問題
- 情境：加密貨幣金額（USDT）為小數，`totalAmount` 以 Decimal/string 儲存。
- 規則：比較 remainingAmount 與 0 必須使用 Decimal 比較，不可用浮點 `== 0`。

### BC-5：sell listing 清算時的凍結量計算
- 情境：sell listing totalAmount=1000，已有 2 筆已完成訂單（300+400），1 筆進行中（200），剩餘 100 未吃。
- 規則：清算前需等所有訂單完成（包括進行中的 200 那筆）。全部完成後，remainingAmount=100，清算時解凍 100 USDT 退回賣方。
- 注意：已完成訂單的 300+400 已轉移至買方，不再是凍結狀態。

---

## API 摘要

### 建立掛單
`POST /app/listings`

- 前置條件：
  - type=sell：掛單者有至少一筆 paymentMethod，且錢包餘額 >= totalAmount
  - 加密貨幣、法幣幣種為系統支援的幣種
- 副作用（sell listing）：TransactCtx 內 Wallet.FreezeInTx(totalAmount) + INSERT listing(status=active)
- 副作用（buy listing）：INSERT listing(status=active)（不凍結資產）

### 清算掛單
`PUT /app/listings/:id/cancel`

- 前置條件：
  - 掛單者本人
  - listing 狀態為 `active` 或 `paused`
  - 所有訂單皆為終態（`completed`、`cancelled`、`timeout`）
- 副作用（sell listing）：TransactCtx 內 Wallet.UnfreezeInTx(remainingAmount) + UPDATE listing(status=cancelled)
- 副作用（buy listing）：UPDATE listing(status=cancelled)（無凍結資產需退還）
- 失敗情況：存在非終態訂單 → 回傳 400 "pending orders exist, cannot cancel"

### 查詢市場掛單
`GET /app/listings`

- 回傳 active 的掛單列表，支援 type/currency 篩選

### 查詢自己的掛單
`GET /app/listings/mine`

- 回傳目前登入用戶的所有掛單

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/internal/handler/applistinghandler.go` |
| Logic | `backend/internal/logic/applistinglogic.go` |
| Model | `backend/internal/model/listing.go` |
