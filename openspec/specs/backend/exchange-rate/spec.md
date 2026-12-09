# USDT／新台幣匯率同步（Exchange Rate）

每小時自幣安公開端點同步 USDT／新台幣匯率（1 USDT 可換多少 TWD），兩個來源都記錄，使用哪一個由系統設定 `rateSource` 決定。加價為 0。
來源：issue #36。下單與信用卡充值套用匯率（#41、#29）不在本規格範圍。

## 來源

| `rateSource` | 端點（程式寫死的 https 網址） | 取值 | 換算 |
|------|------|------|------|
| `binance_currency` | `GET https://www.binance.com/bapi/asset/v1/public/asset-service/product/currency` | `data[]` 中 `pair = "TWD_USD"` 的 `rate`（JSON 數字，1 USD 可換多少 TWD） | 以 1 USDT = 1 USD 換算 |
| `binance_fiat_price`（預設） | `GET https://www.binance.com/bapi/fiat/v1/public/fiatpayment/agent/get-price?fiatCurrency=TWD&cryptoCurrency=USDT&country=TW` | `data.bestPrice`（JSON 字串，`data.fiatCurrency = "TWD"`、`data.cryptoCurrency = "USDT"`） | 直接使用 |

兩個端點皆為公開端點、不需金鑰；端點使用條款尚未確認（`binance_currency` 未找到官方文件）。

## 不變式

1. **同步**：服務啟動時先同步一次（不阻塞啟動），之後每小時一次。每次同步每個來源各新增一筆 `exchange_rate_syncs`（成功或失敗），單一來源失敗、逾時或 panic 只記為該來源失敗。紀錄只新增不修改；多個實例重複同步只會多出紀錄。服務關閉中（context 已取消）不寫入。
2. **HTTP**：只發唯讀 GET，10 秒逾時，拒絕一切轉址，非 200 視為失敗，回應（解壓後）超過 1 MiB 視為失敗；不關閉 TLS 驗證，不帶 cookie、憑證或任何專案與使用者識別（User-Agent 為一般瀏覽器字串）。
3. **嚴格解析**：回應須 `success = true` 且 `code = "000000"`、`data` 存在；數值字面值須為非負的一般十進位（不接受正負號、科學記號、空白，整數最多 20 位、小數最多 18 位），比對後才轉為 decimal，不經過 float64。
4. **範圍**：換算後的匯率四捨五入至小數 8 位，必須在 10 至 100（含）之間，否則該次記為失敗（`out_of_range`）。資料庫 CHECK 同樣限制：成功列 `rate` 在 10 至 100、`raw_rate > 0`、沒有錯誤摘要；失敗列沒有匯率、必須有錯誤摘要。
5. **錯誤摘要**：失敗只保存分類後的摘要（`timeout`、`network`、`redirect`、`http_status: <碼>`、`too_large`、`api_failure`、`bad_format`、`out_of_range`、`internal`），最多 200 字，不保存也不記錄回應內容。
6. **可用性（fail closed）**：只看使用中來源最近一筆成功紀錄；以資料庫目前時間判斷，超過 180 分鐘即不可用。不可用時不退回另一個來源，也不改用較舊的紀錄。切換來源立即生效。
7. **來源白名單**：`system_settings.rate_source` 只能是上表兩個值（應用層驗證、go-zero `options` 與資料庫 CHECK 三層），只有超級管理員能經由 `PUT /backend/settings` 修改，並寫入 `system_setting_changes`（修改前後的 `rateSource`）。

## 資料表

`exchange_rate_syncs`（`backend/migrations/016_exchange_rates.sql`）

| 欄位 | 說明 |
|------|------|
| `source` | 來源（同 `rateSource` 列舉） |
| `success` | 是否成功 |
| `rate` | NUMERIC(20, 8)，1 USDT 可換多少 TWD；失敗為 NULL |
| `raw_rate` | NUMERIC(38, 18)，端點原始值；失敗為 NULL |
| `error_message` | VARCHAR(200)，失敗摘要；成功為 NULL |
| `fetched_at` | 資料庫時間 |

## API

| Method | Path | 授權 | 說明 |
|--------|------|------|------|
| GET | `/app/exchange-rate` | App JWT | `{available, source, rate?, updatedAt?}`；不可用時 `available = false` 且不回傳 `rate`、`updatedAt` |
| GET / PUT | `/backend/settings` | `settings` view / full（只有 `super`） | 設定含 `rateSource`；回應另附 `rateAvailable` 與 `exchangeRates[]`（各來源的 `lastSyncAt`、`lastSyncSuccess`、`lastError`、`lastSuccessAt`、`lastSuccessRate`、`lastSuccessRawRate`） |

服務另提供 `Current`：回傳使用中來源期限內最近一筆成功紀錄（紀錄 id、來源、匯率、時間），不可用時回 503 `exchange rate unavailable`，供之後套用匯率的功能使用並保存紀錄 id。

## 待決

- 兩個來源沒有交叉比對，合理範圍 10 至 100 較寬；套用到下單或信用卡充值（#29、#41）之前另行決定是否收斂範圍或比對兩個來源。
- 同步失敗沒有告警通知。

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/016_exchange_rates.sql` |
| 來源與 HTTP | `backend/pkg/exchangerate` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/exchange_rate` |
| 服務與排程 | `backend/cmd/v1-p2p-exchange-service/internal/service/exchange_rate` |
| App handler | `backend/cmd/v1-p2p-exchange-service/internal/server/handlers/exchange_rate.go` |
| 營運後台 | `frontend/service-console/src/screens/SettingsScreen` |
| App | `frontend/app/src/navigation/screens/CryptoDepositScreen` |
