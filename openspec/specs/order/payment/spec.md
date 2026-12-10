# 訂單綠界付款（Order ECPay Payment）

> v1.0.0 的訂單不收付款、不經綠界，只做錢包額度轉移；綠界只用於入金與出金，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 付款管道

| 管道 | 說明 |
|------|------|
| `manual` | 買方線下轉帳後以 `PUT /app/orders/:id/pay` 標記付款（既有流程） |
| `ecpay` | 買方經綠界 ATM 或信用卡付款，由綠界通知並經查詢確認後轉為 `paid` |

- 訂單建立時決定管道並寫入 `orders.payment_channel`，之後不變。
- 綠界已設定（`ECPAY_MERCHANT_ID`、`ECPAY_HASH_KEY`、`ECPAY_HASH_IV`）且 `ECPAY_PUBLIC_BASE_URL` 非空時，新訂單為 `ecpay`；否則為 `manual`。

## 付款嘗試（order_payments）

| 狀態 | 說明 |
|------|------|
| `pending` | 已產生綠界交易，等待付款 |
| `paid` | 綠界確認付款，訂單已轉為 `paid` |
| `void` | 被同一訂單的新付款方式或已確認的付款取代 |

### 不變式

1. 同一訂單同時最多一筆 `pending` 付款嘗試（部分唯一索引）。
2. 特店交易編號（MerchantTradeNo）全域唯一，最多 20 碼英數字，以 `O` 開頭。
3. 金額為訂單 `totalAmount`（新台幣整數元）。
4. `paid` 必須有綠界交易編號（TradeNo）與付款時間。
5. 同一訂單最多一筆 `paid` 付款嘗試。

## 實付金額與放行數量

- `orders.paid_amount`：綠界查詢確認的實付金額（新台幣元，`TradeAmt`），只在訂單由 `matched` 轉為 `paid` 的同一交易寫入一次，之後不變；不採用通知內容的金額。`manual` 訂單與尚未付款的訂單為 null。
- 預計放行數量 = `paid_amount` 為 null 時為 `cryptoAmount`；否則為 min(`cryptoAmount`, `paid_amount` / 單價，無條件捨去到 18 位小數)。
- 放行時實際轉給買方的數量寫入 `orders.released_amount`；`completed` 且為 null 的訂單（019 套用前已完成，或舊版程式放行）一律視為 `cryptoAmount`。
- 訂單回應（App、商家、後台訂單列表）：`paidAmount`（字串或 null）、`releasableAmount`（只有 `paid` 訂單有值，為預計放行數量）、`releasedAmount`（只有 `completed` 訂單有值）。

## API

### 建立付款
`POST /app/orders/:id/payment`，body `{ "method": "atm" | "credit" }`

- 僅買方；第三人、賣方與不存在的訂單回相同的 404。
- 前置條件：訂單為 `ecpay` 管道、狀態 `matched`、未逾付款期限；否則回 400。綠界未設定回 503。
- 在鎖住訂單列的事務內處理：已有相同方式的 `pending` 嘗試時回傳該筆；方式不同時作廢舊嘗試並建立新嘗試。
- 回應：綠界付款網址與表單欄位（含 CheckMacValue），以及付款頁一次性連結 `pageUrl`（`ECPAY_PUBLIC_BASE_URL` + `/pay/ecpay/<token>`）。
- 每次呼叫都產生新的付款頁連結（同一筆付款嘗試亦同）；連結無法保存時回 503，不回 `pageUrl`。
- ATM：ExpireDate 為 1 天，附 PaymentInfoURL 接收取號結果。

### 付款頁
`GET /pay/ecpay/<token>`（不需 JWT，App 以瀏覽器開啟 `pageUrl`）

- 連結代碼為 32 位元組亂數（base64url）；Redis 以代碼的 SHA-256 為鍵、付款嘗試 ID 為值，存活 5 分鐘。
- 開啟時以單一指令取出並刪除（一次性）；再讀付款嘗試與訂單，須付款嘗試為 `pending`、訂單為 `ecpay` 管道且 `matched`、未逾付款期限。
- 不符合（代碼不存在、已使用、已過期、格式錯誤、付款嘗試或訂單已不可付款、非 GET）一律回相同的 404 頁面；Redis 或資料庫無法使用回 503。
- 成功回 HTML：表單以 POST 自動送往綠界 AioCheckOut（帶 nonce 的腳本），另有可手動點擊的送出鈕；欄位與「建立付款」回傳的表單相同。
- 頁面說明：請轉入與訂單完全相同的金額；少付依實付金額計算放行數量，多付部分由客服人工處理；逾時後付款不會成交，以人工退款處理。
- 回應標頭：`Cache-Control: no-store`、`Referrer-Policy: no-referrer`、`X-Content-Type-Options: nosniff`、
  `Content-Security-Policy: default-src 'none'; script-src 'nonce-<每次隨機>'; form-action <綠界來源>; frame-ancestors 'none'`（錯誤頁為 `default-src 'none'; frame-ancestors 'none'`），不帶跨來源存取標頭。
- `/pay/ecpay` 之下的請求不經一般路由中介層：任何狀態碼（含逾時 503、panic 500）都不記錄請求路徑與頁面內容；處理逾時 10 秒。
- 付款結果只以綠界通知與查詢確認為準，不以瀏覽器是否完成付款頁判定。

### 查詢付款
`GET /app/orders/:id/payment`

- 僅買方；回傳最新一筆付款嘗試（ATM 含銀行代碼、虛擬帳號與繳費期限）；沒有付款嘗試回 404。

### 手動付款與取消
- `ecpay` 訂單不可使用 `PUT /app/orders/:id/pay`（回 400）。
- `ecpay` 訂單在 `matched` 時賣方不可取消（回 400），買方可取消。
- `manual` 訂單行為不變。

## 綠界通知

| 路徑 | 用途 |
|------|------|
| `POST /webhook/ecpay/order-notify` | 付款結果（ReturnURL） |
| `POST /webhook/ecpay/order-payment-info` | ATM 取號結果（PaymentInfoURL） |

不需 JWT。回應純文字 `1|OK`（已處理，不需重送）或 `0|<原因>`（綠界會重送）。

三條綠界通知路由（含 `/webhook/ecpay/notify`）共同規則：
- 處理逾時為綠界查詢逾時（10 秒）加 10 秒；逾時回 HTTP 503 `0|timeout`，處理中 panic 回 HTTP 500 `0|internal error`，綠界會依其規則重送。
- 請求大小上限與其他路由相同（`MaxBytes`），超過回 413。
- 通知內容不寫入日誌（任何狀態碼皆同）。

### 共同前置檢查（依序，任一不通過即回 `0|` 且不寫入任何資料）
1. 綠界已設定。
2. CheckMacValue 驗證通過（固定時間比對）。
3. MerchantID 為本服務特店代號。
4. 依 MerchantTradeNo 找到付款嘗試。

### 付款結果
- `RtnCode != 1`：回 `1|OK`，不取消訂單、不釋放掛單。
- `SimulatePaid=1` 且不接受模擬付款：回 `1|OK`，不查詢、狀態不變。服務模式為正式（`Mode=pro`）時一律不接受，`ECPAY_ALLOW_SIMULATED_PAID` 只在非正式模式生效。法幣入金通知同此規則。
- `RtnCode = 1`：在事務外呼叫綠界 QueryTradeInfo 確認。查詢失敗、TradeStatus 不是 1、MerchantID 或 MerchantTradeNo 不符、TradeNo 與通知不符時回 `0|`，狀態不變。
- 確認無誤後在單一事務內依序鎖訂單列、付款嘗試列：
  - 付款嘗試已是 `paid` 且 TradeNo 相同：冪等，不重複轉換。
  - 訂單已不是 `matched`（逾時、取消等）或付款嘗試已由其他交易確認：記 `late_payment` 異常，回 `1|OK`。
  - 查詢金額不為正，或依查詢金額換算的放行數量為 0：記 `amount_mismatch` 異常，回 `1|OK`，訂單維持 `matched`、付款嘗試不變，之後照常逾時。
  - 否則以 `UPDATE ... WHERE status='matched'` 轉為 `paid`、寫入 paidAt 與 `paid_amount`（查詢金額）、將付款嘗試標為 `paid`、作廢其他 `pending` 嘗試、寫入狀態紀錄（system）。少付與多付都轉為 `paid`：狀態紀錄備註註明實付與應付金額（金額相符時為 `ecpay`）；多付另記一筆 `amount_mismatch` 異常，放行數量以 `cryptoAmount` 為上限，超出部分由人工處理。`void` 嘗試在訂單仍為 `matched` 時同樣轉換。
- 事務提交後發布 `order.status.changed`（status=paid）。不動掛單量與錢包。

### ATM 取號結果
- 僅 `RtnCode = 2` 且付款嘗試為 `pending` 的 ATM 嘗試寫入銀行代碼、虛擬帳號與繳費期限；其他情況回 `1|OK` 不變更。

## 付款異常（payment_anomalies）

| 類型 | 說明 |
|------|------|
| `late_payment` | 綠界確認付款時訂單已非待付款，或付款嘗試已由其他交易確認 |
| `amount_mismatch` | 訂單付款：多付（訂單照常轉為 `paid`），或金額不為正、換算放行數量為 0（訂單不轉換）；法幣入金：確認金額與記錄金額不符（不入帳，order_id 為空） |

- 以 (merchant_trade_no, type, gateway_trade_no) 去重，重送不重複記錄。
- 後台查詢：`GET /backend/payment-anomalies?limit=&offset=`，權限同後台訂單查詢（orders 模組 view）。
- 異常僅供人工處理，系統不自動退款。

## 設定

| 環境變數 | 說明 |
|----------|------|
| `ECPAY_PUBLIC_BASE_URL` | 綠界回呼使用的對外網址；空值時新訂單為 `manual` |
| `ECPAY_ALLOW_SIMULATED_PAID` | 預設 false；開啟且服務模式不是 `pro` 時才接受模擬付款通知，仍須經 QueryTradeInfo 確認 |

付款頁連結存於 Redis；未設定或無法連線 Redis 時，綠界訂單無法建立付款（503）。
