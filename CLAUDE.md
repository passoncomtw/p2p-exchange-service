# P2P Exchange Service

P2P C2C 加密貨幣交易平台：商家掛單賣出 USDT，買方以新台幣購買，平台擔任擔保方（escrow）。

## 系統組成

| 元件 | 路徑 | 使用者 | API 前綴 | WebSocket |
|------|------|--------|----------|-----------|
| 營運管理後台（Web） | `frontend/service-console` | 客服人員 | `/backend/*` | `/ws/backend` |
| 商戶後台（Web） | `frontend/merchant-console` | 商家 | `/merchant/*` | 未使用 |
| 交易 App | `frontend/app` | 買賣雙方 | `/app/*` | `/ws/app` |
| 後端服務 | `backend` | 供後台與 App 呼叫 | 上述兩組 API | 內含 WS 模組 |

App、營運後台與商戶後台使用各自的 JWT 密鑰（`App.AccessSecret`、`Backend.AccessSecret`、`Merchant.AccessSecret`）。

### WebSocket 模組

- 前端實際連線的實作與 REST 同埠（8888）：路由在 `server/server.go`，handler 在 `server/handlers/ws_handler.go`，連線管理在 `backend/pkg/ws`。
- 事件流向：service 發布至 NATS `notify.*` -> `service/notification/ws_event_consumer.go` -> `pkg/ws` Hub -> 後台全體廣播，或推送給指定的 App 用戶。
- 後端不會自動建立 NATS stream，環境中需先有涵蓋 `notify.>`、`order.>`、`notification.>` 的 stream（retention 用 `limits`）。

## Agent 角色與工作範圍

- 角色：本專案的全端開發協作者，負責 Go 後端、React Native App、React 營運管理後台與商戶後台與共用 TypeScript 套件。
- 涉及資金的邏輯（錢包凍結/解凍、託管、出入金、訂單狀態機）一律視為高風險，須對照 `openspec/specs/` 與既有程式，不憑印象修改。
- 所有結論以實際程式碼與指令輸出為準；文件與程式碼不一致時以程式碼為準，並回報差異。
- 範圍外不主動動作：不 commit/push、不部署、不改 `k8s/` 與 `.github/workflows/`、不碰 `backend/*.creds`、`frontend/app/credentials*` 等機敏檔，除非使用者明確要求。
- 規格驅動：新需求先對照 `openspec/specs/`，流程為 `/opsx:propose` -> `/opsx:apply`。

## 技術棧（依實際 manifest）

| 層級 | 技術 |
|------|------|
| Backend | Go 1.27、go-zero v1.10.1、uber-fx（依賴注入）、gorilla/websocket |
| 資料 | PostgreSQL（pgx v5，Neon）、Redis（go-redis v9）、NATS JetStream |
| 外部整合 | ECPay（法幣入金 webhook）、Tron（鏈上掃描、熱錢包出金；tron-go-sdk 管端點與地址驗證） |
| App | React Native 0.85、Expo SDK 56、React 19、TypeScript 6、Redux + Redux-Saga |
| Web（兩個後台） | React 19、MUI 9、Vite、JSX、Redux Toolkit + Saga、i18next、Vitest |
| 共用 | App：`frontend/app/src/shared`（驗證、i18n）；兩個後台：`frontend/pkg/console-web`；Node >= 22 |
| 部署 | Docker（三個映像容器內聽 3000）、`k8s/` manifest、GitHub Actions（`app-test`、`ci-build-push`、`db-migrate`、`expo-ios-testflight`、`release-please`） |

版本以各 manifest 為準。

## 目錄結構

```text
backend/
  cmd/v1-p2p-exchange-service/   唯一服務入口（legacy 已移除）
    internal/
      config/ constants/config.yaml   設定
      model/entity/                   資料表 entity
      repository/                     資料存取層（依領域分資料夾）
      service/                        商業邏輯層
      interfaces/{app,backend,v1}/    Request / Response 結構
      server/handlers/                HTTP 與 WebSocket handler
      swagger/                        產生的 spec
    Makefile                          swagger 產生（swaggo/swag）
  internal/{errors,response,infra}    共用基礎
  pkg/                                ecpay、tron、mq、ws、notification、schedule 等
  cmd/migrate/                        獨立 migration 執行檔（Dockerfile.migrate、db-migrate.yml 使用）
  migrations/                         001-025 SQL + migrations.go
frontend/app/    買賣雙方使用的 Expo App（有自己的 CLAUDE.md / AGENTS.md）
frontend/service-console/   客服使用的營運管理後台
frontend/merchant-console/  商家使用的商戶後台
frontend/pkg/    notifications（App 用）、console-web（兩個後台共用）
openspec/        規格（specs/）與專案概覽
docs/            RUNBOOK-v1、E2E-v1、product_spec
k8s/             backend 與 local（nats、redis）
```

## 常用指令

```bash
# 本機依賴（Redis 6379、NATS 4222/8222，含 JetStream）
docker compose up -d

# 產生 Swagger（需 swag：go install github.com/swaggo/swag/cmd/swag@latest）
cd backend/cmd/v1-p2p-exchange-service && make swagger

# 後端測試（整合測試需 TEST_DATABASE_DSN、TEST_REDIS_ADDR、TEST_NATS_URL，未設定時略過）
cd backend && go test ./...

# Web
cd frontend/service-console && yarn dev    # port 3000，另有 yarn build、yarn test
cd frontend/merchant-console && yarn dev   # port 3001，另有 yarn build、yarn test

# App
cd frontend/app && yarn start      # android / ios / web 同名 script
cd frontend/app && yarn test       # Vitest 單元測試，報告與覆蓋率輸出至 reports/；開發時用 yarn test:watch
cd frontend/app && yarn test:screens   # 畫面元件測試（*.test.tsx，Jest + React Native Testing Library），報告輸出至 reports/screens/
```

後端與 App 沒有 lint script，App 有 `eslint.config.js` 但 package.json 未定義。兩個後台用 Vitest 測試，沒有 lint 設定。

App 的已知缺陷以 `test.fails` 標記，斷言寫修好後的正確行為；修復缺陷時須一併移除標記，否則測試會失敗。清單見 `reports/known-defects.md`。

## 後端慣例

- 分層：handler -> service -> repository，依賴由 uber-fx 的 `module.go` 組裝；新增元件須在對應 `module.go` 註冊。
- 錯誤處理使用 `backend/internal/errors`，回應格式使用 `backend/internal/response`（`{ code, message, data }`）。
- 資料表異動只新增 `backend/migrations/` 的編號 SQL，不修改已套用的檔案。
- 設定範本在 `internal/constants/config.yaml`，機敏欄位由環境變數注入，不寫入程式碼。
- 錢包餘額變動須維持原子性並使用 Redis 分散式鎖，修改前先讀 `openspec/specs/core/wallet/` 與 `wallet/freeze/`。

## Tron 模組

- `backend/pkg/tron`：TronGrid HTTP 用戶端、地址編碼、BIP32 充值地址派生、交易收據解析、簽章，以及簽章前驗證（`VerifyUnsignedTRC20Transfer`、`VerifyUnsignedTRXTransfer`）。既有的充值掃描、提幣 runner、平台錢包查詢直接使用此層。
- `backend/pkg/tron/chain`：處理 Tron 事務的模組，提供端點設定、`ValidateAddress`、`TRXBalance`、`USDTBalance`、`TransferTRX`、`TransferUSDT`、`TransactionStatus`。新功能（例如資金歸集）優先使用此模組。
- tron-go-sdk（`github.com/mehdi124/tron-go-sdk`，無正式 release，以 pseudo-version 鎖定 commit）只用於端點設定（`sdk.NewConfigWithCustomEndpoint`、`sdk.DefaultConfig`）與地址驗證（`wallet.ValidateAddress`）。不要改用它的轉帳或合約呼叫 API：請求型別在 SDK 的 `internal/` 套件，外部無法帶入動態地址與金額，且會直接簽署節點回傳的交易、不吃 context、沒有逾時。
- 轉帳一律走「節點建立未簽章交易 -> 驗證轉出方、收款方、金額、expiration -> 簽章 -> 廣播」；廣播錯誤不代表未上鏈，以回傳的 txID 查 `TransactionStatus`，不可直接重送。
- 端點：Nile 測試網 `https://nile.trongrid.io`（預設）或 `https://api.nileex.io`；主網 `https://api.trongrid.io`（必須有 API key）。`chain.New` 會拒絕 Nile 設定連主網節點、主網連 Nile 節點、Nile 搭配主網 USDT 合約。
- Nile USDT 合約 `TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj`，主網 USDT 合約 `TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t`。
- 環境變數：`TRON_GRID_URL`（節點網址）、`TRON_GRID_API_KEY`（TronGrid API key，Nile 可留空）、`TRON_HOT_WALLET_ADDRESS`、`TRON_HOT_WALLET_PRIVATE_KEY`、`TRON_DEPOSIT_XPUB`；對應 `config.TronConf`。
- 單元測試以 `pkg/tron/trontest` 的假節點 mock 所有網路呼叫，不連外部服務。

### 熱錢包掃鏈規則

掃描器（`service/crypto_deposit/scanner_runner.go`）的入帳驗證邏輯：

1. **清單取得**：`GetIncomingTRC20Transfers` 查帳號所有入帳 TRC20（不帶合約過濾），只用來取得 `transaction_id`。
2. **收據驗證**：`solidCredit` 以固化節點（`GetSolidTransactionInfo`）取交易收據，逐一嘗試 `TrustedDepositContracts` 清單中的每個合約，找到第一個有 Transfer 事件且收款方為熱錢包的即採用。
3. **Memo 解析**：從固化交易本體（`GetSolidTransaction`）取 Memo，轉為 8 位十六進位 userID（例如 `00000001` = userID 1）。

`TrustedDepositContracts` 設定於 `config.yaml`，未設定時自動 fallback 到 `USDTContractAddress`：
- 測試鏈可列入多個合約（不同來源的測試 USDT）。
- 正式鏈只填主網 USDT 合約一個（`TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t`）。

修改掃描邏輯前注意：清單欄位（`value`、`from`）不可信，所有入帳金額與轉出方只能以固化收據為準。

## 前端慣例

- App：API 成功/失敗訊息統一透過 Redux `pushNotification`，不在 component 直接呼叫 `Alert.alert`（需使用者確認、帶導航、input validation 除外）。細節見 `frontend/app/CLAUDE.md`。
- App 的型別、驗證、i18n 放 `frontend/app/src/shared`（EAS Build 只打包 App 目錄內的檔案）；兩個後台的共用元件與工具放 `frontend/pkg/console-web`。
- 視覺依 `DESIGN.md` 設計系統；token 由各平台的 `theme/` 各自維護。

## 核心領域狀態機

- Order：`matched -> paid -> releasing -> completed`，另有 `cancelled`、`timeout`。
- Listing：`active <-> paused`，`active -> completed | cancelled`。
- 完整定義見 `openspec/project.md` 與 `openspec/specs/`。

## 充值地址策略

- 本版（B 方案）：所有使用者共用同一個熱錢包地址（`TRON_HOT_WALLET_ADDRESS`），以 8 位十六進位 userID 作為 Memo 區分收款方；掃描 job 以 Memo 比對入帳。
- 下一版（A 方案）：每位商戶在開戶時自動派生專屬充值地址（BIP32 HD 錢包，需設定 `TRON_DEPOSIT_XPUB`），不再依賴 Memo。A 方案尚未實作，`DepositAddressAllocator` 在 XPUB 未設定時自動停用。

### 信任合約設定

熱錢包掃描接受的 TRC20 合約清單設定於 `config.yaml`：

```yaml
Tron:
  TrustedDepositContracts:
    - TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj   # Nile 測試網官方 USDT
    - TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf   # 其他測試 USDT（視需要移除）
```

正式上線前將清單改為只含主網 USDT：`TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t`，或清空讓它 fallback 到 `USDTContractAddress`。

## 已知事項

- `backend/migrations/002_seeds.sql` 的預設帳號密碼（`a12345678`）為刻意保留，由 `cmd/migrate` 與其他 migration 一併套用，不要排除。

## Commit 規範

每次 commit 都依 Conventional Commits 撰寫，`release-please` 依此產生 `CHANGELOG.md` 與版本號。PR 標題套用相同格式（squash 合併時可能成為 commit 標題）。

```text
<type>(<scope>)!: <繁體中文敘述> (#<issue id>)

<選填內文>

<選填 footer>
```

- `scope` 選填，使用受影響的範圍，例如 `app`、`backend`、`wallet`、`order`、`console`。
- 破壞性變更在 `:` 前加 `!`，或在 footer 寫 `BREAKING CHANGE: <說明>`。
- 有對應的 GitHub issue 才在標題結尾加 `(#<issue id>)`；沒有就不加，不要猜測或捏造編號。需要合併時自動關閉 issue，另加 footer `Closes #<issue id>`。

| type | 用途 | 版本與 changelog |
|------|------|------------------|
| `feat` | 新增功能 | 列入，升 minor |
| `fix` | 修復缺陷 | 列入，升 patch |
| `perf` | 效能改善 | 列入 |
| `revert` | 還原先前的 commit | 列入 |
| `refactor` | 不改變外部行為的重構 | 不列入 |
| `docs` | 文件 | 不列入 |
| `style` | 排版，不影響行為 | 不列入 |
| `test` | 測試 | 不列入 |
| `build` | 建置系統與相依套件 | 不列入 |
| `ci` | CI/CD 設定 | 不列入 |
| `chore` | 其他雜項 | 不列入 |

版本尚未到 1.0.0 前，破壞性變更升 minor。

有 issue：

```text
feat(app): 待付款頁新增複製虛擬帳號按鈕 (#41)
```

沒有 issue：

```text
fix(order): 付款逾時轉為 timeout 時發布即時推播
```

## 語言與風格

- 回覆、文件、註解使用繁體中文；程式碼命名使用英文。
- 遵循 Clean Code，避免過度工程化；程式碼以自我說明為主。
- 未被要求就不建立文件；不使用 emoji。
