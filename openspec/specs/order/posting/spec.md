# 掛單發布（Order Posting）

> v1.0.0 商家可建立賣幣與買幣掛單；買幣掛單建立時不鎖定額度，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 狀態機

掛單發布為單次動作，不涉及狀態機，建立後直接進入 `active`。
掛單生命週期（修改、暫停、恢復、下架、完成）詳見 [`core/trade-lifecycle`](../../core/trade-lifecycle/spec.md)。

---

## 適用範圍

- 本版只有正常（`active`）商家可以建立掛單，可建立賣幣（`sell`）與買幣（`buy`）掛單，入口為 `POST /merchant/listings`（見 [`backend/merchant-access`](../../backend/merchant-access/spec.md)）。
- App 的 `POST /app/listings` 一律回 403「本版不開放建立掛單」，不建立任何資料。

---

## 不變式

1. **商家守衛**：建立交易的第一步以 `FOR SHARE` 讀取商家列，要求仍為 `active` 且 token 版本相符，否則 401，不建立掛單、不鎖定額度。
2. **幣種**：本版 `fiatCurrency` 只接受 `TWD`（系統單筆上下限以 TWD 計），其他值回 400 `fiatCurrency must be TWD`。
3. **金額**：`totalAmount > 0` 且最多 18 位小數；`price > 0` 且最多 8 位小數（否則 400）；`minOrderFiat >= 0`、`maxOrderFiat >= minOrderFiat`。
4. **系統單筆上下限**：`minOrderFiat` 不得低於系統單筆下限（400「單筆最低金額不可低於 NT$ X」），`maxOrderFiat` 不得高於系統單筆上限（400「單筆最高金額不可高於 NT$ X」）。系統設定在建立交易內讀取。
5. **收款方式**：賣幣掛單的收款方式固定為商家唯一啟用中的收款方式，交易內以 `FOR SHARE` 讀取；請求中的 `paymentMethodId` 不採用。
   買幣掛單不讀取也不要求收款方式，`payment_method_id` 為 NULL。
   - 沒有啟用中的收款方式：400「請先新增收款方式」，不建立掛單、不鎖定額度。
   - 有兩筆以上啟用中的收款方式（本版之前的資料）：409，請商家以更換收款方式改為單一帳戶。
   - 商家新增收款方式時，已有啟用中的收款方式回 409；以商家列 `FOR UPDATE` 與部分唯一索引（`payment_methods_merchant_active_key`）保證每個商家最多一筆。
   - 商家更換收款方式（`PUT /merchant/payment-methods/:id`，須二次驗證碼，見 [`backend/merchant-access`](../../backend/merchant-access/spec.md)）時，同一交易內停用本人全部啟用中的收款方式、新增新帳戶，並把本人 `active` / `paused` 掛單的收款方式改為新帳戶；之後成立的訂單使用新帳戶，既有訂單與已結束的掛單不改寫。更換的交易先 `FOR UPDATE` 鎖定商家列，與建立掛單（商家列 `FOR SHARE`）互斥。
6. **付款時限**：請求中的 `paymentTimeLimit` 不採用；掛單的 `payment_time_limit` 寫入建立當下的系統付款時限，訂單一律取自系統設定（見 [`backend/system-settings`](../../backend/system-settings/spec.md)）。
7. **賣幣掛單建立時鎖定全額**：建立掛單與鎖定 `totalAmount` 在同一交易內完成；可用額度不足時回 400 `insufficient balance`，掛單與鎖定一起回滾，不留下掛單或流水。
   買幣掛單不取 Redis 錢包鎖、不鎖定額度也不寫流水，`totalAmount` 可超過目前餘額；商家守衛、系統單筆上下限與暫停下單檢查與賣幣掛單相同。
   - 交易內鎖序：商家列（`FOR SHARE`）→ 收款方式列（`FOR SHARE`）→ 新掛單列 → 使用者列（`FOR SHARE`，暫停下單檢查）→ 錢包列。
   - Redis 錢包鎖 `lock:wallet:{uid}:{currency}` 在交易外取得。
   - 鎖定流水 `type=freeze`、`ref_order_no = "L{listingID}"`。
8. **手續費參數**：platformFeeBase/Rate 與 paymentFeeBase/Rate 由平台設定填入，不由用戶自定義（目前均為 0）。
9. **暫停下單**：掛單者被暫停下單時，建立掛單回 403 並帶原因，整筆回滾。檢查在交易內寫入新掛單之後、鎖定錢包之前，以 `FOR SHARE` 讀取使用者列，詳見 [`backend/member-order-suspension`](../../backend/member-order-suspension/spec.md)。

---

## 邊界條件

### BC-1：餘額不足
- 情境：商家掛出 1000 USDT 但可用只有 500 USDT。
- 規則：交易內鎖定失敗，整筆回滾，回 400 `insufficient balance`。

### BC-2：minOrderFiat > maxOrderFiat
- 規則：回 400，不進入交易。

### BC-3：同一商家多筆 active 掛單
- 規則：每筆掛單建立時分別鎖定對應數量；可用額度足夠時允許並發建立，不足的個別失敗。

### BC-4：建立與停權並發
- 規則：商家列鎖使兩者依序執行；停權先完成時建立回 401，建立先完成時新掛單於停權交易內一併下架（見 [`backend/merchant-access`](../../backend/merchant-access/spec.md)）。

---

## API 摘要

### 建立掛單
`POST /merchant/listings`

| 欄位 | 型別 | 必填 | 說明 |
|------|------|------|------|
| type | string | 否 | `sell`（可省略）或 `buy`；其他值 400 |
| cryptoCurrency | string | 是 | 如 `USDT` |
| fiatCurrency | string | 是 | 本版只接受 `TWD` |
| totalAmount | string | 是 | 加密貨幣總量（Decimal string） |
| price | string | 是 | 每單位加密貨幣的法幣價格，最多 8 位小數 |
| minOrderFiat | string | 是 | 單筆最低法幣金額，不得低於系統單筆下限 |
| maxOrderFiat | string | 是 | 單筆最高法幣金額，不得高於系統單筆上限 |

回應：`{ id }`。

`POST /app/listings`：一律 403。

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/cmd/v1-p2p-exchange-service/internal/server/handlers/merchant_business.go`、`handlers/listing.go` |
| Service | `backend/cmd/v1-p2p-exchange-service/internal/service/merchant_trade/service.go`、`service/listing/service.go: Create` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/listing`、`repository/payment_method` |
| Migration | `backend/migrations/015_merchant_listings.sql` |
| 整合測試 | `backend/cmd/v1-p2p-exchange-service/internal/service/walletflow/`、`server/merchant_business_integration_test.go` |
