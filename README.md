# P2P Exchange Service

P2P C2C 加密貨幣交易平台：商家掛單賣出 USDT，買方以新台幣購買，平台擔任擔保方（escrow）。

## 專案結構

| 元件 | 路徑 | 使用者 | 本機 port |
|------|------|--------|-----------|
| 後端服務（REST 與 WebSocket 同埠） | `backend/` | 兩個後台與 App | 8888 |
| 營運管理後台 | `frontend/service-console/` | 客服與營運人員 | 3000 |
| 商戶後台 | `frontend/merchant-console/` | 商家 | 3001 |
| 交易 App（Expo） | `frontend/app/` | 買賣雙方 | 8081（Metro） |
| App 通知抽象層 | `frontend/pkg/notifications/` | App | - |
| 後台共用程式 | `frontend/pkg/console-web/` | 兩個後台 | - |

App 的型別、驗證與 i18n 程式位於 `frontend/app/src/shared/`（放在 App 目錄內，EAS Build 才打包得到）。兩個後台的共用元件與工具位於 `frontend/pkg/console-web/`。三個 Docker 映像容器內都監聽 3000，上表為本機直接執行的埠。

## 本機啟動

需要 Node 22 以上、Go 1.27 以上、Docker，以及可連線的 PostgreSQL。

啟動 Redis 與 NATS：

```bash
docker compose up -d
```

套用 migration（種子資料一併套用）：

```bash
cd backend && DATABASE_URL="<DSN>" go run ./cmd/migrate
```

**已知問題**：`026_fund_collection.sql` 與 `026_payment_anomaly_resolve.sql` 號碼衝突，migration runner 只套用按字母順序排在後面的 `026_payment_anomaly_resolve.sql`。若資料庫缺少 `system_settings` 的三個 collection 欄位，請手動執行：

```sql
ALTER TABLE system_settings
  ADD COLUMN IF NOT EXISTS collection_min_usdt NUMERIC(20,8) NOT NULL DEFAULT 100,
  ADD COLUMN IF NOT EXISTS collection_gas_refill_trx NUMERIC(20,8) NOT NULL DEFAULT 10,
  ADD COLUMN IF NOT EXISTS collection_max_retries INTEGER NOT NULL DEFAULT 3;
```

啟動後端。推薦使用 VS Code task（已設定）或直接執行 `.vscode/start-backend.sh`：

```bash
bash .vscode/start-backend.sh
```

此腳本依序載入 `~/Projects/basic-services/.env`（PostgreSQL、Redis 帳密）與 `backend/cmd/v1-p2p-exchange-service/.env`（ECPay 金鑰、Tron 設定等），再帶入商家、KYC、NATS 等必要環境變數後執行 `go run .`。商戶登入、實名、Tron、綠界等功能缺少對應變數時回 503，清單見 [`docs/RUNBOOK-v1.md`](docs/RUNBOOK-v1.md)。

啟動兩個後台與 App：

```bash
cd frontend/service-console && yarn install && yarn dev
```

```bash
cd frontend/merchant-console && yarn install && yarn dev
```

```bash
cd frontend/app && yarn install && npx expo start
```

## 測試

```bash
cd backend && go test ./...
```

整合測試需要設定 `TEST_DATABASE_DSN`、`TEST_REDIS_ADDR`、`TEST_NATS_URL`，未設定時略過。

```bash
cd frontend/service-console && yarn test && yarn build
```

```bash
cd frontend/merchant-console && yarn test && yarn build
```

```bash
cd frontend/app && yarn test && yarn test:screens && npx tsc --noEmit
```

端對端旅程與手動驗收見 [`docs/E2E-v1.md`](docs/E2E-v1.md)。

---

## Spec-Driven Development (SDD)

本專案採用 OpenSpec 進行規格驅動開發。

- **規格目錄**：[`openspec/specs/`](openspec/specs/) — 各領域業務規格
- **專案概覽**：[`openspec/project.md`](openspec/project.md) — 技術棧、領域表、核心狀態機

常用指令（需安裝 `@fission-ai/openspec`）：
- `/opsx:propose "描述"` — 提出新需求並產生規格與任務
- `/opsx:apply` — 根據任務清單開始實作
- `/opsx:explore "問題"` — 探索問題與釐清需求

---

## 原型設計 (Claude design)

v1 原型(使用者端手機 + 後台桌面)設計連結:

https://claude.ai/design/p/2c7b1880-aaf0-4e7c-9bd1-496d0b4560af?file=P2P+Exchange+v1.dc.html

匯出的原始檔位於 `prototypes/P2P-Exchange-v1.html`(Claude design 元件格式 `.dc.html`,需搭配設計執行階段 `support.js` 才能渲染;完整可互動版請於上方連結檢視)。詳見 `prototypes/README.md`。

## Mobile App 發版流程 (iOS / Android)

### 前置條件

在 GitHub 倉庫的 Settings → Secrets and variables → Actions 設定以下 Secrets：

| Secret | 用途 |
|---|---|
| `EXPO_TOKEN` | Expo 帳號 Access Token（[expo.dev](https://expo.dev) → Access Tokens） |
| `EXPO_APPLE_SPECIFIC_PASSWORD` | Apple ID 專用密碼（用於 TestFlight 上傳） |
| `GOOGLE_SERVICE_ACCOUNT_KEY` | Google Play 服務帳號 JSON 完整內容（CI 注入，不 commit） |

Google Play 服務帳號：`expo-ci@ecoinwallet.iam.gserviceaccount.com`，金鑰檔案名稱 `ecoinwallet-6394ffc01290.json`（已加入 `.gitignore`，由 CI 從 Secret 注入）。

### 觸發方式

Workflow 名稱：`expo-build-submit`，僅支援手動觸發：

1. GitHub → Actions → `expo-build-submit` → Run workflow
2. 輸入語義化版本號，例如 `v1.0.0`
3. 選擇平台：`ios`、`android`、或 `all`

### 流程說明

```
輸入版本號 + 平台
    ↓
版本號格式驗證（必須符合 vX.Y.Z）
    ↓
安裝依賴（yarn install）
    ↓
寫入 app.json expo.version
    ↓
EAS Build（在 Expo 伺服器上編譯，--wait 等待完成）
    ↓
iOS  → Submit to TestFlight（EXPO_APPLE_SPECIFIC_PASSWORD）
Android → 注入 Google Service Account Key → Submit to Google Play Internal
```

選擇 `all` 時，iOS 與 Android 會在 Expo 伺服器上同時編譯，完成後依序 submit。

### EAS 設定

`frontend/app/eas.json`：

- `production` build：distribution 為 `store`，iOS/Android 均使用 `credentialsSource: remote`（EAS 管理簽名憑證）
- Android submit：track 為 `internal`（Google Play Internal Testing）
- iOS submit：`ascAppId: 6477443899`，`appleTeamId: W6K7F9HNX5`

### 安全注意事項

- Google Service Account Key **不可 commit**（`.gitignore` 已封鎖 `ecoinwallet-*.json`）
- 定期到 GCP Console → IAM → 服務帳號 → 金鑰，輪換金鑰並更新 GitHub Secret

後端與兩個後台的映像建置（`ci-build-push`）與資料庫 migration（`db-migrate`）同樣僅手動觸發。

---

## P2P 訂單流程

本版只支援賣出掛單：商家掛單賣出 USDT，買方在 App 吃單。

```
matched ──[買方付款]──> paid ──[賣方確認收款]──> releasing ──> completed
   |
   ├──[取消 / 營運強制取消]──> cancelled
   └──[付款逾時]──────────────> timeout
```

| 狀態 | 說明 |
|------|------|
| `matched` | 訂單已建立，等待買方付款 |
| `paid` | 買方已付款，等待賣方確認 |
| `releasing` | 放行中（中間狀態） |
| `completed` | 完成，USDT 已入買方錢包 |
| `cancelled` | 已取消，USDT 退回掛單 |
| `timeout` | 付款逾時，資產處理同 `cancelled` |

- 付款管道為手動標記或綠界（付款結果由綠界通知確認）。
- 放行逾時不是訂單狀態，只在 `paid` 超過放行期限時於後台標示。
- 完整規則見 [`order-lifecycle`](openspec/specs/core/order-lifecycle/spec.md) 與 [`trade-lifecycle`](openspec/specs/core/trade-lifecycle/spec.md) 規格。

---

## 預設帳號

由 migration 的種子資料建立，僅供本機與測試。

| 身分 | 帳號 | 密碼 |
|------|------|------|
| App | `testdemo001`、`testdemo002`、`testdemo003` | `a12345678` |
| 後台 | `admin001` | `a12345678`，首次登入須修改密碼 |
| 商家 | `merchant001` | `a12345678` |
| 買方（KYC 已過） | `buyer001` | `a12345678` |

---

## 本機功能開關

`.vscode/start-backend.sh` 預設開啟以下功能，開發時不需額外設定。需要調整時直接修改腳本或覆寫對應環境變數。

| 功能 | 環境變數 | start-backend.sh 預設值 |
|------|---------|------------------------|
| 商家登入與 TOTP | `MERCHANT_JWT_ACCESS_SECRET`、`MERCHANT_TOTP_ENCRYPTION_KEY` | 本機固定值（已設定） |
| 實名制（KYC） | `KYC_ENCRYPTION_KEY` | 本機固定值（已設定） |
| 綠界模擬付款 | `ECPAY_ALLOW_SIMULATED_PAID` | `true` |
| 綠界公開基底 URL | `ECPAY_PUBLIC_BASE_URL` | `http://localhost:8888` |

以下功能預設關閉，須在 `backend/cmd/v1-p2p-exchange-service/.env` 中設定：

| 功能 | 環境變數 | 說明 |
|------|---------|------|
| 綠界金流（僅充值） | `ECPAY_HASH_KEY`、`ECPAY_HASH_IV` | 未設定時充值 API 回 503 |
| Tron 充值地址查詢與建立訂單 | `TRON_GRID_URL`、`TRON_HOT_WALLET_ADDRESS`、`TRON_HOT_WALLET_PRIVATE_KEY` | 未設定時 crypto/deposit-info API 回 503；Nile 測試網不需要 API key |
| Tron 充值地址派生 | `TRON_DEPOSIT_XPUB` | 未設定時不自動分配充值地址 |

Tron Nile 測試網端點：`https://nile.trongrid.io`，測試 USDT 合約：`TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj`。

Nile 測試網水龍頭（領取測試 TRX / USDT）：https://nileex.io/join/getJoinPage

#### 熱錢包掃鏈規則

充值掃描器（B 方案）的驗證流程：

1. 以帳號 TRC20 清單 API 查熱錢包所有入帳（不限合約），取得 `transaction_id`。
2. 以固化節點收據逐一嘗試 `Tron.TrustedDepositContracts` 清單中的合約，找到有符合 Transfer 事件者即採用。
3. 從固化交易本體的 Memo 解析 8 位十六進位 userID（例如 `00000001` = userID 1）。

**測試時的注意事項**：
- 轉帳所用的 TRC20 合約必須在 `TrustedDepositContracts` 清單內，否則掃描器會 skip 該筆交易。
- Memo 必須為 8 位十六進位 userID（不足補零）。
- 金額以固化收據的 Transfer 事件 data 為準，清單回傳的 `value` 欄位不可信。

---

## App 開發工具（Dev Tools）

### 啟動開發伺服器

```bash
cd frontend/app && npx expo start
```

**必須使用 `npx expo start`**，直接用 Xcode / Android Studio 啟動 Metro 時，Expo CLI 鍵盤指令（`shift+m` 等）不會作用。

### Redux DevTools

套件：`redux-devtools-expo-dev-plugin`（已安裝，`configureStore.ts` 已設定）

**開啟步驟：**

1. 在模擬器或實機上開啟 Dev Menu：
   - iOS 模擬器：`cmd + d`
   - Android 模擬器：`cmd + m`（Mac）/ `ctrl + m`（Windows/Linux）
   - 實機：物理搖晃裝置
2. 選擇 **Open DevTools Plugin**
3. Chrome 另開新視窗，顯示 Redux state 樹、action 歷程與 diff

或在 `npx expo start` 的終端按 `shift+m`，選擇 `redux-devtools-expo-dev-plugin`。

> **注意**：React Native Debugger（獨立桌面 App）不支援 Expo 56 / RN 0.85 的新架構（Bridgeless），請使用上述 Expo DevTools Plugin 方式。

### React Native JS Debugger（Fusebox）

用於 JS 執行、斷點、Console、網路請求（Expo Network 分頁）偵錯，與 Redux DevTools 是**不同視窗**。

- 開啟網址：`http://localhost:8081/json`，找到對應裝置的 `devtoolsFrontendUrl`
- 或從 Dev Menu 選擇 **Open JS Debugger**

### 查看已連線裝置

```bash
curl http://localhost:8081/json
```

---

## 通知系統架構

App (React Native) 與 Web (React + Vite) 統一使用 Redux 佇列管理通知，不在 component 層直接呼叫 `Alert.alert` 或內嵌錯誤 UI 顯示 API 回應。

### App (`frontend/app`)

| 元件 | 路徑 | 說明 |
|------|------|------|
| `notificationSlice` | `src/navigation/store/slices/notificationSlice.ts` | 佇列狀態，不持久化 |
| `NotificationHandler` | `src/components/NotificationHandler.tsx` | 根元件，監聽佇列呼叫 `Alert.alert` |
| `errorSaga` | `src/navigation/store/sagas/errorSaga.ts` | 統一攔截所有 `*Failure` action，dispatch `pushNotification` |

**觸發方式：**
```ts
// saga 成功路徑
yield put(pushNotification({ type: 'success', message: '掛單建立成功' }))

// screen 直接 API call 的 catch
dispatch(pushNotification({ type: 'error', message: t('order.message.submitFailed') }))
```

### Web (`frontend/service-console`、`frontend/merchant-console`)

| 元件 | 路徑 | 說明 |
|------|------|------|
| `notificationSlice` | `frontend/pkg/console-web/src/slices/notificationSlice.js` | 佇列狀態，不持久化 |
| `NotificationHandler` | `frontend/pkg/console-web/src/components/NotificationHandler.jsx` | MUI Snackbar，掛載於 `App.jsx` |

**通知類型：** `success` / `error` / `warning` / `info`

**保留使用 `Alert.alert` 的情境：**
- 需要使用者確認的操作（取消掛單確認等）
- 帶有導航按鈕的提示（尚未新增收款帳戶）
- 欄位格式驗證（金額格式錯誤）

---

## NATS JetStream

`NATS_URL` 未設定時 NATS 功能關閉，服務仍可啟動（沒有即時推播與付款逾時處理）。

使用的 subject：

| Subject | 用途 |
|---------|------|
| `notify.admin.*`、`notify.buyer.*`、`notify.seller.*` | WebSocket 推播 |
| `order.timeout.check` | 付款逾時檢查 |
| `notification.push` | App 推播通知 |

後端不會自動建立 stream。啟用前需先建立涵蓋上述 subject 的 stream，否則訂閱失敗（只記錄錯誤日誌）。後端以 `DeliverNew` 訂閱，retention 使用 `limits`。

```bash
nats stream add P2P_NOTIFY --subjects "notify.>" --storage file --retention limits --max-age 3d --defaults
```

```bash
nats stream add P2P_ORDERS --subjects "order.>" --storage file --retention limits --max-age 7d --defaults
```

```bash
nats stream add P2P_PUSH --subjects "notification.>" --storage file --retention limits --max-age 3d --defaults
```

本機 Docker Compose 的 NATS 位址為 `nats://localhost:4222`，不需帳密。

### Synadia Cloud 連線設定

| 項目 | 值 |
|---|---|
| Server URL | `tls://connect.ngs.global` |
| Cluster | `ngsprod-aws-apeast2`（Taipei, Taiwan） |
| Account ID | AC5PRLIT |
| 認證 | `.creds` 憑證檔（`NATS_CREDS_PATH`） |

憑證檔（`.creds`）從 Synadia Cloud → Get Connected 下載，**不得 commit 至 Git**。建議放置路徑：`~/.config/nats/NGS-Default-CLI.creds`

```bash
nats context add "NGS-Default-CLI" --server "tls://connect.ngs.global" --creds "~/.config/nats/NGS-Default-CLI.creds" --select
```

### Go 模組路徑

| 元件 | 路徑（`backend/` 下） |
|------|------|
| NATS 連線、發布、訂閱 | `pkg/mq/` |
| WebSocket 連線管理 | `pkg/ws/` |
| WebSocket 事件路由 | `cmd/v1-p2p-exchange-service/internal/service/notification/ws_event_consumer.go` |
| 付款逾時 | `cmd/v1-p2p-exchange-service/internal/service/order/` |

---

## 綠界（ECPay）金流整合

新台幣付款與充值使用綠界「全方位金流」（AioCheckOut V5）：後端組出帶 `CheckMacValue` 的付款表單，App 以瀏覽器開啟付款頁導向綠界，付款與 ATM 取號結果由綠界伺服器回呼後端。

### 官方文件

全方位金流 API 技術文件（本專案使用）：

| 主題 | 文件 |
|------|------|
| 測試介接資訊（測試商店代號、HashKey、HashIV、測試後台） | [測試介接資訊](https://developers.ecpay.com.tw/2856/) |
| 介接注意事項 | [介接注意事項](https://developers.ecpay.com.tw/2858/) |
| 建立交易 | [產生訂單](https://developers.ecpay.com.tw/2862/)、[全方位金流付款](https://developers.ecpay.com.tw/2864/)、[ATM 虛擬帳號](https://developers.ecpay.com.tw/2872/)、[信用卡一次付清](https://developers.ecpay.com.tw/2866/) |
| 伺服器回呼 | [付款結果通知](https://developers.ecpay.com.tw/2878/)、[ATM/CVS/BARCODE 取號結果通知](https://developers.ecpay.com.tw/2881/) |
| 查詢 | [查詢訂單](https://developers.ecpay.com.tw/2890/)、[查詢 ATM/CVS/BARCODE 取號結果](https://developers.ecpay.com.tw/5615/) |
| 簽章 | [檢查碼機制說明](https://developers.ecpay.com.tw/2902/)、[URLEncode 轉換表](https://developers.ecpay.com.tw/2904/) |
| 代碼表 | [交易訊息代碼一覽表](https://developers.ecpay.com.tw/5740/)、[回覆付款方式一覽表](https://developers.ecpay.com.tw/5686/)、[銀行代碼表](https://developers.ecpay.com.tw/44089/) |
| 其他 | [自行檢測表](https://developers.ecpay.com.tw/5735/)、[常見技術 FAQ](https://developers.ecpay.com.tw/61944/) |

「站內付 2.0」是另一套嵌入式付款 API（[測試介接資訊](https://developers.ecpay.com.tw/8981/)），本專案目前未使用，兩者的參數與測試商店代號不同，查閱時請確認文件所屬產品。

### 介接端點

| 用途 | 綠界端點 |
|------|----------|
| 建立交易（測試） | `https://payment-stage.ecpay.com.tw/Cashier/AioCheckOut/V5` |
| 建立交易（正式） | `https://payment.ecpay.com.tw/Cashier/AioCheckOut/V5` |
| 查詢訂單 | `<BaseURL>/Cashier/QueryTradeInfo/V5` |
| 廠商後台 | 測試 `https://vendor-stage.ecpay.com.tw/`，正式 `https://vendor.ecpay.com.tw/`（正式金鑰在「系統設定 → 系統介接設定」） |

`ECPay.BaseURL` 預設為測試站，切換正式站時改為 `https://payment.ecpay.com.tw` 並換成正式的 `MerchantID`、HashKey、HashIV。

### 測試環境帳號與信用卡

以下為綠界公開的測試資料，只能用於測試站。

| 項目 | 值 |
|------|----|
| 測試廠商後台 | `https://vendor-stage.ecpay.com.tw/`（帳號 `stagetest3` / 密碼 `test1234`） |
| MerchantID（一般特店，模擬 3D 驗證） | `3002607` |
| HashKey | `pwFHCqoQZGmho4w6` |
| HashIV | `EkRm7iFT261dpevs` |

`config.yaml` 的 `ECPay.MerchantID` 預設為 `2000132`（模擬無 3D 驗證），改用 `3002607` 時設定 `ECPAY_MERCHANT_ID=3002607`，並一併把 `ECPAY_HASH_KEY`、`ECPAY_HASH_IV` 換成上表的值；各測試商店的金鑰對照見 [`backend/README.md`](backend/README.md#ecpay-測試環境)。

| 信用卡欄位 | 填寫方式 |
|------------|----------|
| 卡號 | `4311-9522-2222-2222`（或 `4311-9511-1111-1111`） |
| 安全碼（CVV） | `222` |
| 有效月/年 | 須晚於目前年月，例如 `12/2030`；早於目前年月會判定刷卡失敗 |
| 3D 驗證簡訊（OTP） | 固定填 `1234`，不會發送真實簡訊 |
| 持卡人姓名與手機 | 姓名至少 2 個字元，手機只填數字 |

排錯提醒：

- 未收到付款通知時，確認 `ReturnURL`（由 `ECPAY_PUBLIC_BASE_URL` 組成）可由外部經 80 或 443 port 連入，且處理成功回傳 `1|OK`。
- 測試站信用卡不支援海外卡；分期或特殊卡別需使用對應的測試卡號或測試商店。
- **本機測試限制**：`ECPAY_PUBLIC_BASE_URL` 預設為 `http://localhost:8888`，綠界的 Akamai WAF 拒絕 `ReturnURL` 包含 `localhost` 的 form POST（返回 "Access Denied"）。本機完整測試充值流程需先用 ngrok 建立外部 tunnel，並將 `ECPAY_PUBLIC_BASE_URL`、`ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` 改為 ngrok 的外部 URL，再重啟後端：
  ```bash
  ngrok http 8888
  # 取得 https://abc123.ngrok.io 後在 .env 設定
  ```

### 本專案的回呼路由

綠界伺服器直接呼叫，不帶 JWT，以 `CheckMacValue` 驗證來源；處理成功回 `1|OK`，否則綠界依其規則重送。

| 路由 | 用途 |
|------|------|
| `POST /webhook/ecpay/notify` | 充值付款結果通知 |
| `POST /webhook/ecpay/deposit-payment-info` | 充值 ATM 取號結果通知 |
| `POST /webhook/ecpay/order-notify` | 訂單付款結果通知 |
| `POST /webhook/ecpay/order-payment-info` | 訂單 ATM 取號結果通知 |
| `GET /pay/ecpay/<token>` | App 開啟的付款頁，以一次性代碼送出綠界付款表單 |

### 設定

| 設定 | 說明 |
|------|------|
| `ECPay.MerchantID`、`ECPay.BaseURL` | `config.yaml` 預設為綠界公開測試商店與測試站；`MerchantID` 可用 `ECPAY_MERCHANT_ID` 覆寫 |
| `ECPAY_HASH_KEY`、`ECPAY_HASH_IV` | 金鑰，須與 `MerchantID` 對應；未設定時充值 API 回 503 |
| `ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` | 付款通知與付款完成返回頁 |
| `ECPAY_PUBLIC_BASE_URL` | 本 API 對外 https 基底網址，回呼網址由此組成，須可由綠界從外部連入；未設定時充值回 503。購買訂單固定人工匯款，不走綠界 |
| `ECPAY_ALLOW_SIMULATED_PAID` | 是否接受綠界後台模擬付款通知，預設關閉，`Mode=pro` 時一律不接受 |

金鑰只放環境變數或 Secret，不寫入程式碼與文件。部署檢查與測試站驗收見 [`docs/RUNBOOK-v1.md`](docs/RUNBOOK-v1.md)。

### Go 模組路徑

| 元件 | 路徑（`backend/` 下） |
|------|------|
| 檢查碼、付款表單、查詢訂單 client | `pkg/ecpay/` |
| 回呼處理 | `cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook/` |
| 回呼與付款頁路由 | `cmd/v1-p2p-exchange-service/internal/server/ecpay_webhook_route.go`、`payment_page_route.go` |
