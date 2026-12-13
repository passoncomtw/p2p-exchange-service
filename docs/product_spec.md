# 產品規格書 — P2P Exchange Service

本文件只描述目前程式中已實作的功能。業務規則細節見 `openspec/specs/`，請求與回應格式見後端 Swagger UI（`/swagger`），資料表定義以 `backend/migrations/` 為準。

本版為 Demo（Tron Nile 測試網、綠界測試站）：只有商家可以掛賣出單，沒有申訴與仲裁功能。

---

## 一、系統組成

| 元件 | 路徑 | 使用者 | API | 本機埠 |
|------|------|--------|-----|--------|
| 後端（REST 與 WebSocket 同埠） | `backend/` | 全部前端 | `/app/*`、`/merchant/*`、`/backend/*`、`/ws/*` | 8888 |
| 營運管理後台 | `frontend/service-console/` | 客服、財務、超級管理員 | `/backend/*`、`/ws/backend` | 3000 |
| 商戶後台 | `frontend/merchant-console/` | 商家 | `/merchant/*`、`/ws/merchant` | 3001 |
| 交易 App | `frontend/app/` | 買方 | `/app/*`、`/ws/app` | 8081（Metro） |

兩個後台的共用程式放在 `frontend/pkg/console-web`。三個 Docker 映像（後端、營運後台、商戶後台）容器內都聽 3000，後端以環境變數 `HTTP_PORT` 覆寫埠號，映像預設 3000。

| 層級 | 技術 |
|------|------|
| 後端 | Go、go-zero、uber-fx、gorilla/websocket |
| 資料 | PostgreSQL（Neon，pgx）、Redis、NATS JetStream |
| 外部整合 | 綠界 ECPay、Tron、幣安公開匯率 |
| 兩個後台 | React 19、MUI 9、Vite 8、Redux Toolkit、Redux-Saga、react-router、i18next |
| App | React Native 0.85、Expo SDK 56、React 19、TypeScript、Redux、Redux-Saga、React Navigation |

身分驗證：App、營運後台、商戶後台各用獨立的 JWT 密鑰。商戶另需 TOTP 二次驗證。回應格式為 `{ code, message, data }`（`/healthz` 除外）。

---

## 二、功能

### 2.1 App（買方）

- 以台灣手機號碼註冊、登入（種子帳號可用帳號名登入）
- 實名認證：送出姓名、身分證字號、身分證正反面照片，由營運後台人工審核
- 市場：瀏覽可成交的商家賣單，以新台幣整數金額下單
- 訂單：付款（手動標記，或綠界 ATM／信用卡）、取消、查看狀態；即時更新
- 錢包：USDT 可用與鎖定額度、帳本流水、充值與提幣紀錄
- 充值：鏈上充值（專屬地址）、綠界信用卡充值（建單先鎖定，付款確認後轉可用）
- 提幣：USDT（Tron），最低 10 USDT，收系統設定的手續費
- 登出、推播 token 登記

App 使用者不能建立掛單（`POST /app/listings` 回 403）。

### 2.2 商戶後台（商家）

- 由營運開通；首次登入須修改密碼並綁定二次驗證
- 訂單：列表、詳情（`manual` 訂單顯示收款帳戶）、紀錄、放行（需勾選確認，放行不可撤回）、放行逾時與催辦標示；列表分頁（每頁 20 筆），列表與開啟中的詳情即時更新
- 掛單：建立、修改單價與單筆上下限、暫停、恢復、下架
- 帳務流水
- 帳戶頁：錢包、鏈上充值地址、提幣（需二次驗證碼）、單一收款方式（可用二次驗證碼更換，既有訂單保留舊帳戶）。頁面中的新台幣結算區塊是示意資料，後端沒有對應 API

### 2.3 營運後台

- 總覽指標（待審實名、待審提幣、待審法幣提領、放行逾時、待處理異常、今日成交等）
- 訂單：查詢、詳情、放行逾時催辦（5 分鐘冷卻）、強制取消待付款訂單
- 掛單：查詢、強制下架
- 錢包：提幣審核（通過、駁回）、鏈上與法幣充值列表
- 商家管理：開通、停權、恢復、重設密碼、重設二次驗證
- 會員：列表、暫停與恢復下單
- 實名審核（查看個資會留下紀錄）
- 帳務流水、管理員帳號、系統設定、個人資料與改密碼、平台錢包資訊
- 手動入金（會員頁）、法幣提領審核（錢包頁，新申請即時更新）
- 付款異常：列表、依狀態與類型篩選、填寫說明標記為已處理（只記錄，不移動款項）
- 稽核紀錄（唯讀）：訂單狀態、登入、掛單與商家操作、實名查看與審核、停權紀錄

權限（`full` 可寫入、`view` 唯讀、`-` 無權限）：

| 模組 | super | cs | finance |
|------|-------|----|---------|
| 總覽 | full | view | view |
| 訂單（含付款異常） | full | full | - |
| 掛單 | full | - | - |
| 錢包 | full | - | full |
| 商家 | full | - | - |
| 會員 | full | full | - |
| 實名審核 | full | full | - |
| 帳務流水 | full | - | view |
| 稽核紀錄 | view | - | - |
| 管理員、系統設定 | full | - | - |

手動入金、強制下架掛單、強制取消訂單只有超級管理員可執行。信用卡充值的付款異常需訂單與錢包皆有寫入權限才能標記為已處理。

---

## 三、業務規則摘要

### 3.1 下單與放行

- 可成交掛單：賣單、`active`、擁有者為正常（`active`）商家。
- 下單者須通過實名且未被暫停下單；受單筆上下限（掛單與系統）、進行中訂單數與每日取消次數限制。
- 掛單建立時鎖定總量；訂單依單價換算 USDT（無條件捨去），本版訂單手續費為 0。
- 付款管道：綠界已設定且有 `ECPAY_PUBLIC_BASE_URL` 時，新訂單為 `ecpay`，只能由綠界付款通知轉為已付款；否則為 `manual`，由買方標記。
- 放行數量依實付金額換算且不超過訂單數量，未放行部分退回掛單。
- 逾期付款、金額不符、付款方式不符、回調缺漏記入付款異常。
- 放行逾時不是訂單狀態，只在 `paid` 超過放行期限時標示。

### 3.2 系統設定（超級管理員可調整，初始值）

| 項目 | 初始值 |
|------|--------|
| 付款時限、放行期限 | 各 15 分鐘（可設 5 至 60） |
| 單筆下限、上限（TWD） | 500、500000 |
| 同時進行中訂單、每日取消次數 | 1、3 |
| 提幣手續費、自動通過門檻（USDT） | 1、100 |
| 信用卡充值下限、上限（TWD） | 100、50000 |
| 匯率來源 | `binance_fiat_price`（每小時同步） |

### 3.3 狀態機

訂單：

```
matched ──> paid ──> releasing ──> completed
   ├──> cancelled   （使用者取消或營運強制取消）
   └──> timeout     （付款逾時）
```

| 其他物件 | 狀態 |
|----------|------|
| 掛單 | `active` ⇌ `paused`；剩餘量 0 且無進行中訂單 -> `completed`；`active`/`paused` -> `cancelled` |
| 商家 | `pending` -> `active`；可停權 `suspended` 與恢復 |
| 實名 | `pending` -> `approved` / `rejected` |
| 提幣 | 超過門檻 `pending_review` -> `approved` / `rejected`；門檻內直接 `approved`；`approved` -> `sending` -> `confirmed` / `failed`（`broadcasting` 僅限升級前資料） |
| 提幣（App 與商戶顯示） | `reviewing`、`processing`、`completed`、`failed`、`rejected` |
| 鏈上充值 | `pending`、`confirmed`、`failed` |
| 信用卡充值 | `pending` -> `paid` / `failed` / `expired` |
| 訂單付款嘗試 | `pending`、`paid`、`void` |
| 法幣提領 | `pending` -> `approved` / `rejected` |

### 3.4 即時通知

- WebSocket 事件來自 NATS `notify.*`：訂單狀態變更推送給買賣雙方與全體後台；法幣提領建立通知後台；充值入帳、提幣審核與結果、營運入金以 `wallet.balance.changed` 推送給該使用者。
- 訂單狀態變更同時推送給賣方商家的後台（`/ws/merchant`，以一次性票券連線）；停權或憑證失效的連線於 50 秒內關閉。
- 每個後端副本都訂閱 `notify.*`，只推送給本副本上的連線。
- 付款逾時由 `order.timeout.check`（每 60 秒）觸發。
- `notification.push`（Expo 推播）：訂單成立、付款、完成、取消、逾時，以及充值入帳、提幣結果、營運入金。
- `NATS_URL` 未設定時沒有即時推播與付款逾時處理。

---

## 四、API 路由

路徑中的 `:id` 等為參數。

### 4.1 公開與系統

| 路由 | 說明 |
|------|------|
| `GET /healthz`、`GET /api/v1/version`、`GET /swagger` | 健康檢查、版本、API 文件 |
| `POST /app/auth/register`、`POST /app/auth/login` | App 註冊、登入 |
| `POST /merchant/auth/login`、`POST /backend/auth/login` | 商戶、後台登入 |
| `POST /webhook/ecpay/notify`、`/order-notify`、`/order-payment-info` | 綠界通知（CheckMacValue 驗證） |
| `GET /pay/ecpay/...` | 付款頁一次性連結 |
| `GET /ws/app`、`GET /ws/backend`、`GET /ws/merchant` | WebSocket |

### 4.2 App（`/app`，需登入）

| 路由 | 說明 |
|------|------|
| `PUT /profile/push-token` | 推播 token |
| `GET /kyc`、`POST /kyc` | 實名狀態、送審 |
| `GET`、`POST /payment-methods`；`DELETE /payment-methods/:id` | 收款方式 |
| `GET /wallets`、`GET /wallets/:currency/ledgers` | 錢包、帳本 |
| `GET /exchange-rate` | 匯率 |
| `POST /wallets/fiat/deposit`、`GET /wallets/fiat/deposits` | 信用卡充值 |
| `POST /wallets/fiat/withdraw` | 法幣提領申請（App 沒有對應畫面） |
| `GET /wallets/crypto/deposit-info`、`/deposits` | 鏈上充值 |
| `GET /wallets/crypto/withdraw-info`、`/withdrawals`；`POST /wallets/crypto/withdraw` | 提幣 |
| `GET /listings`、`/listings/mine`、`/listings/:id`；`PUT /listings/:id/cancel`；`POST /listings`（固定 403） | 掛單 |
| `GET`、`POST /orders`；`GET /orders/:id` | 訂單 |
| `PUT /orders/:id/pay`、`/confirm`、`/cancel` | 付款標記、賣方確認、取消 |
| `GET`、`POST /orders/:id/payment` | 綠界付款資訊 |

### 4.3 商戶（`/merchant`，需登入）

| 路由 | 說明 |
|------|------|
| `GET /me`、`PUT /me/password`、`POST /me/totp`、`POST /me/totp/confirm` | 帳號與首次設定 |
| `GET /wallets`、`/wallets/USDT/ledgers` | 錢包、帳本 |
| `GET /wallets/crypto/deposit-info`、`/deposits`、`/withdraw-info`、`/withdrawals`；`POST /wallets/crypto/withdraw` | 充值與提幣 |
| `GET`、`POST /payment-methods`；`PUT /payment-methods/:id` | 收款方式（`PUT` 為更換，需二次驗證碼） |
| `GET`、`POST /listings`；`PUT /listings/:id`、`/:id/pause`、`/:id/resume`、`/:id/cancel` | 掛單 |
| `GET /orders`、`/orders/summary`、`/orders/:id`、`/orders/:id/logs`；`PUT /orders/:id/confirm` | 訂單、彙總與放行 |
| `POST /ws-ticket` | 取得 WebSocket 票券 |

### 4.4 營運後台（`/backend`，需登入與權限）

| 路由 | 說明 |
|------|------|
| `GET /dashboard`；`GET /me`、`PUT /me/password` | 總覽、本人帳號 |
| `GET /orders`、`/orders/:id`；`POST /orders/:id/remind`、`/force-cancel`；`GET /payment-anomalies`；`POST /payment-anomalies/:id/resolve` | 訂單與付款異常 |
| `GET /listings`；`POST /listings/:id/force-cancel` | 掛單 |
| `GET /members`；`POST /members/:id/deposit`、`/suspend`、`/resume` | 會員 |
| `GET /kyc`、`/kyc/:id`、`/kyc/:id/photos/:side`；`POST /kyc/:id/approve`、`/reject` | 實名審核 |
| `GET`、`POST /merchants`；`GET /merchants/:id`；`POST /merchants/:id/suspend`、`/resume`、`/reset-password`、`/reset-totp` | 商家 |
| `GET /crypto-withdrawals`；`POST /crypto-withdrawals/:id/approve`、`/reject` | 提幣審核 |
| `GET /fiat-withdrawals`；`PUT /fiat-withdrawals/:id/review` | 法幣提領審核 |
| `GET /crypto-deposits`、`/fiat-deposits`、`/ledgers`、`/platform/wallet-info` | 充值、流水、平台錢包 |
| `GET /audit-logs` | 稽核紀錄 |
| `GET`、`PUT /settings` | 系統設定 |
| `GET`、`POST /admins`；`PUT /admins/:id`；`POST /admins/:id/reset-password` | 管理員 |

---

## 五、資料表

| 分類 | 資料表 |
|------|--------|
| 帳號 | `app_users`、`backend_users`、`backend_login_logs` |
| 商家 | `merchants`、`merchant_operation_logs` |
| 實名與停權 | `user_kyc`、`user_kyc_review_logs`、`user_kyc_access_logs`、`user_order_suspension_logs` |
| 掛單與訂單 | `listings`、`listing_operation_logs`、`orders`、`order_status_logs`、`order_reminders`、`escrow_records`、`payment_methods` |
| 付款 | `order_payments`、`payment_anomalies` |
| 錢包 | `currencies`、`wallets`、`wallet_ledgers` |
| 充值與提領 | `crypto_deposits`、`crypto_deposit_addresses`、`crypto_deposit_scan_cursors`、`crypto_deposit_anomalies`、`crypto_withdrawals`、`fiat_deposits`、`fiat_withdrawals` |
| 設定與匯率 | `system_settings`、`system_setting_changes`、`exchange_rate_syncs` |
| 工具 | `schema_migrations` |

金額、價格欄位多為 `NUMERIC(38,18)`（`006`）；錢包可用與鎖定額度不得為負（`008`）；`wallet_ledgers` 只新增不修改。

---

## 六、畫面

| 前端 | 畫面 |
|------|------|
| App 未登入 | 登入、註冊 |
| App 分頁 | 市場、訂單、錢包、我的 |
| App 其他 | 掛單詳情、訂單詳情、充值、提幣、實名 |
| 商戶後台 | 登入、首次設定、訂單（首頁）、掛單、帳務流水、帳戶 |
| 營運後台 | 登入、改密碼、總覽、訂單、付款異常、稽核紀錄、掛單、錢包、商家（含新增）、會員、實名審核、帳務流水、管理員、系統設定、平台錢包、個人資料 |

---

## 七、種子帳號

`backend/migrations/002_seeds.sql`，密碼皆為 `a12345678`：營運後台 `admin001`（首次登入須改密碼）；App `testdemo001`、`testdemo002`、`testdemo003`、`seller001`、`buyer001`。執行方式見 [`RUNBOOK-v1.md`](RUNBOOK-v1.md)。

---

## 八、部署

K8s manifest 在 `k8s/`；`ci-build-push`、`db-migrate`、`expo-ios-testflight` 三個 workflow 皆手動觸發。步驟與環境變數見 [`RUNBOOK-v1.md`](RUNBOOK-v1.md)。
