# 掛單發布（Order Posting）

## 狀態機

掛單發布為單次動作，不涉及狀態機，建立後直接進入 `active`。
掛單生命週期詳見 [`core/trade-lifecycle`](../../core/trade-lifecycle/spec.md)。

---

## 不變式

1. **幣種合法性**：`cryptoCurrency` 與 `fiatCurrency` 必須在 `currencies` 表中存在且啟用；本版 `fiatCurrency` 只接受 `TWD`（系統單筆上下限以 TWD 計），其他值回 400 `fiatCurrency must be TWD`。
2. **金額正數**：`totalAmount > 0`，`price > 0`，`minOrderFiat <= maxOrderFiat`。
3. **sell listing 須有收款帳號**：type=sell 的掛單者必須有至少一筆 paymentMethod 記錄。
   - 帶 `paymentMethodId` 時（sell 與 buy 皆同），該收款方式必須屬於掛單者且為啟用中；交易內寫入掛單前以 `FOR SHARE` 讀取，不符回 400 `paymentMethodId must be one of your active payment methods`，不留下掛單或鎖定。
   - 商家路由（`POST /merchant/listings`）另有限制：只能建立 sell、`paymentMethodId` 必填，見 [`backend/merchant-access`](../../backend/merchant-access/spec.md)。
4. **sell listing 建立時鎖定全額**：type=sell 的掛單建立時，立即凍結掛單者錢包中等於 `totalAmount` 的加密貨幣。資產凍結與掛單建立在同一事務內完成，確保原子性。type=buy 掛單建立時不凍結任何資產（凍結發生在吃單時，由賣方吃單者提供）。
   - 交易內先寫入掛單，再以 `FreezeInTx` 鎖定（鎖序：新掛單列 → 錢包列）；可用額度不足時掛單與鎖定一起回滾，不留下掛單或流水。
   - Redis 錢包鎖 `lock:wallet:{uid}:{currency}` 在交易外取得（與下架相同）。
   - 鎖定流水 `type=freeze`、`ref_order_no = "L{listingID}"`。
5. **手續費參數**：platformFeeBase/Rate 與 paymentFeeBase/Rate 由平台設定填入，不由用戶自定義（目前均為 0）。
6. **暫停下單**：掛單者被後台暫停下單時，建立掛單（sell 與 buy）回 403 並帶原因，整筆回滾。
   檢查在交易內寫入新掛單之後、鎖定錢包之前，以 `FOR SHARE` 讀取使用者列，詳見 [`backend/member-order-suspension`](../../backend/member-order-suspension/spec.md)。
   下架不受暫停影響。
7. **下架解除鎖定**：sell 掛單無進行中訂單時下架，剩餘可購（`remainingAmount`）的鎖定轉回可用，流水 `type=unfreeze`、`ref_order_no = "L{listingID}"`；
   鎖定額度不足時回 400 `insufficient frozen balance` 且掛單維持原狀態。掛單鎖定數量恆等於「訂單保留中 + 剩餘可購」。

---

## 邊界條件

### BC-1：sell listing 掛單者帳戶餘額不足
- 情境：賣方掛出 1000 USDT 但帳戶只有 500 USDT。
- 規則：掛單建立時立即嘗試凍結 `totalAmount`，若餘額不足則事務回滾，回傳 400 "insufficient balance"。
- 注意：與舊設計不同，現在**掛單建立時必須驗證餘額**並凍結，不允許掛出超過持有量的掛單。

### BC-2：minOrderFiat > maxOrderFiat
- 情境：用戶誤填 min=10000, max=1000。
- 規則：API 驗證 minOrderFiat <= maxOrderFiat，否則回傳 400。

### BC-3：paymentTimeLimit
- 規則：欄位保留相容，必須大於 0，否則回傳 400；存於掛單但不決定訂單的付款期限，訂單一律取自系統設定的付款時限（見 [`backend/system-settings`](../../backend/system-settings/spec.md)）。

### BC-4：用戶同時有多筆 active 掛單
- 情境：同一用戶發布 10 筆 sell listing。
- 規則：每筆掛單建立時分別凍結對應金額。若用戶總餘額足夠，允許並發掛單；不足則個別失敗。未來可加入每用戶最大 active 掛單數的風控規則。

### BC-5：price 精度
- 情境：USDT/TWD 匯率輸入 30.12345678901234（超長小數）。
- 規則：price 以 `NUMERIC(20,8)` 儲存，超過 8 位小數時截斷或四捨五入（需確認 DB schema）。

---

## API 摘要

### 建立掛單
`POST /app/listings`

請求欄位：
| 欄位 | 型別 | 必填 | 說明 |
|------|------|------|------|
| type | string | 是 | `buy` 或 `sell` |
| cryptoCurrency | string | 是 | 如 `USDT` |
| fiatCurrency | string | 是 | 本版只接受 `TWD` |
| totalAmount | string | 是 | 加密貨幣總量（Decimal string） |
| price | string | 是 | 每單位加密貨幣的法幣價格 |
| minOrderFiat | string | 是 | 單筆最低法幣金額 |
| maxOrderFiat | string | 是 | 單筆最高法幣金額 |
| paymentTimeLimit | int | 是 | 保留相容，須大於 0；訂單付款期限取自系統設定 |
| paymentMethodID | int64 | sell only | 綁定的收款帳號 ID；須為本人啟用中的收款方式 |

回應：建立的 listing 詳情（含 id, status=active, remainingAmount=totalAmount）

**sell listing 副作用**：TransactCtx 內 INSERT listings + Wallet.FreezeInTx（凍結 totalAmount，ref `L{listingID}`）

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Handler | `backend/internal/handler/applistinghandler.go` |
| Logic | `backend/cmd/v1-p2p-exchange-service/internal/service/listing/service.go: Create / Cancel` |
| Model | `backend/internal/model/listing.go` |
| 請求型別 | `backend/internal/types/types.go: CreateListingRequest` |
