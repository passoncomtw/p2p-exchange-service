# P2P Exchange v1 啟動與驗收手冊

本手冊說明如何在本機啟動 v1(後端 + 後台 Web + App)並完成基本驗收。

---

## 0. 前置需求

- Node 22 LTS(`shared/`、`frontend/app/` 已附 `.nvmrc`,可用 `nvm use`)
- Go >= 1.25(見 `backend/go.mod`)
- Docker(啟動本機 Redis、NATS)
- 可連線的 PostgreSQL(專案使用 Neon)

---

## 1. 本機依賴:Redis 與 NATS

```bash
docker compose up -d     # Redis :6379、NATS :4222(JetStream,監控 :8222)
```

NATS 為選用:`NATS_URL` 留空時 NATS 功能關閉,服務仍可啟動。

---

## 2. 後端:套用 migration

目前 migration 共 4 支,位於 `backend/migrations/`,需依序套用:

```bash
cd backend
psql "<DATABASE_DSN>" -f migrations/001_init.sql
psql "<DATABASE_DSN>" -f migrations/002_seeds.sql
psql "<DATABASE_DSN>" -f migrations/003_push_token.sql
psql "<DATABASE_DSN>" -f migrations/004_deposits_withdrawals.sql
```

| 檔案 | 內容 |
|------|------|
| `001_init.sql` | 核心資料表(app_users、backend_users、currencies、payment_methods、listings、orders、escrow_records、wallets、wallet_ledgers、order_status_logs) |
| `002_seeds.sql` | 開發/測試種子資料,冪等可重複執行 |
| `003_push_token.sql` | `app_users.expo_push_token` |
| `004_deposits_withdrawals.sql` | crypto_deposits、crypto_withdrawals、fiat_deposits、fiat_withdrawals |

種子帳號(註解所寫密碼為 `a12345678`,但 `admin001` 的雜湊不符,見 6.1):

- 後台:`admin001`
- App:`testdemo001`、`testdemo002`、`testdemo003`、`seller001`、`buyer001`

---

## 3. 後端:啟動服務

必要環境變數(未設定會啟動失敗):`APP_JWT_ACCESS_SECRET`、`BACKEND_JWT_ACCESS_SECRET`、`DATABASE_DSN`、`REDIS_ADDR`。
其他選用變數(Redis 密碼、NATS、Tron、ECPay)見 `backend/cmd/v1-p2p-exchange-service/internal/config/config.go`。

```bash
cd backend
go mod tidy
cd cmd/v1-p2p-exchange-service
go run main.go -f internal/constants/config.yaml     # REST :8888、WebSocket :8889
```

冒煙測試:

```bash
# 健康檢查(檢查 DB;Redis/NATS 有設定時才納入)
curl http://localhost:8888/healthz

# 版本
curl http://localhost:8888/api/v1/version

# App 登入,取得 token
curl -X POST http://localhost:8888/app/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"testdemo001","password":"a12345678"}'

# 後台登入
curl -X POST http://localhost:8888/backend/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin001","password":"a12345678"}'
```

Swagger UI:`http://localhost:8888/swagger`。

各 API 的完整路由與請求格式以 Swagger UI（由 handler 註解與 `interfaces/` 的 struct tag 產生）為準。API 分為 `/app/*`(App)與 `/backend/*`(後台),`/v1/*` legacy 路由已移除。

---

## 4. 後台 Web

```bash
cd frontend/service-console
yarn install
yarn dev          # http://localhost:3000
```

`frontend/service-console/.env` 已設 `VITE_API_URL=http://localhost:8888`;`.env.production` 指向 `https://p2p-exchange-api.passon.tw`。

頁面路由:`/login`、`/`(Dashboard)、`/members`、`/orders`、`/fiat-withdrawals`、`/platform-wallet`。

---

## 5. App

```bash
cd frontend/app
yarn install
yarn start        # 等同 expo start
```

設定後端位址:複製 `frontend/app/.env.example` 為 `.env`,修改 `EXPO_PUBLIC_API_BASE_URL`(擇一):

- iOS 模擬器:`http://localhost:8888`
- Android 模擬器:`http://10.0.2.2:8888`
- 實體裝置/正式:`https://p2p-exchange-api.passon.tw`

---

## 6. 驗收

以下以 curl 驗證主流程,路由與欄位以 Swagger UI 為準。`<...>` 為前一步回應中的值。

```bash
B=http://localhost:8888
J='Content-Type: application/json'
```

### 6.1 登入

```bash
# 後台:回應的 token 在 data.token
curl -s -X POST $B/backend/auth/login -H "$J" -d '{"username":"admin001","password":"a12345678"}'

# App:回應的 token 在 data.access_token
curl -s -X POST $B/app/auth/login -H "$J" -d '{"username":"seller001","password":"a12345678"}'
curl -s -X POST $B/app/auth/login -H "$J" -d '{"username":"buyer001","password":"a12345678"}'
```

之後的請求帶 `-H "Authorization: Bearer <token>"`,分別記為 `ADMIN`、`SELLER`、`BUYER`。

注意:`002_seeds.sql` 內 `admin001` 的雜湊與註解所寫的 `a12345678` 不符,後台登入會回 401(App 種子帳號正常)。本機驗證時可先重設:

```bash
psql "<DATABASE_DSN>" -c "create extension if not exists pgcrypto; update backend_users set password_hash=crypt('a12345678',gen_salt('bf',10)) where username='admin001';"
```

### 6.2 賣方建立收款方式與掛單

```bash
curl -s -X POST $B/app/payment-methods -H "$J" -H "Authorization: Bearer $SELLER" \
  -d '{"type":"bank_transfer","bankName":"Test Bank","accountName":"seller","accountNumber":"1234567890"}'
# 取得 data.id 為 <paymentMethodId>

curl -s -X POST $B/app/listings -H "$J" -H "Authorization: Bearer $SELLER" \
  -d '{"type":"sell","cryptoCurrency":"USDT","fiatCurrency":"TWD","totalAmount":100,"price":32,"minOrderFiat":100,"maxOrderFiat":3200,"paymentTimeLimit":15,"paymentMethodId":<paymentMethodId>}'
# 取得 data.id 為 <listingId>
```

預期:`code` 為 0;`GET /app/wallets` 顯示賣方 USDT 的凍結餘額增加 100。

### 6.3 買方下單、付款,賣方確認放行

```bash
curl -s -X POST $B/app/orders -H "$J" -H "Authorization: Bearer $BUYER" -d '{"listingId":<listingId>,"cryptoAmount":10}'
# 取得 data.id 為 <orderId>

curl -s -X PUT $B/app/orders/<orderId>/pay     -H "Authorization: Bearer $BUYER"
curl -s -X PUT $B/app/orders/<orderId>/confirm -H "Authorization: Bearer $SELLER"
curl -s $B/app/orders/<orderId> -H "Authorization: Bearer $BUYER"
```

預期:訂單 `status` 為 `completed`;買方 USDT 可用餘額增加 10,賣方凍結餘額減少 10。

### 6.4 後台檢視與入金

```bash
curl -s "$B/backend/orders" -H "Authorization: Bearer $ADMIN"                 # 看得到上述訂單
curl -s "$B/backend/members?keyword=buyer001" -H "Authorization: Bearer $ADMIN"   # 取得會員 <memberId>
curl -s -X POST $B/backend/members/<memberId>/deposit -H "$J" -H "Authorization: Bearer $ADMIN" \
  -d '{"currency":"USDT","amount":"50"}'
```

預期:訂單列表含該筆訂單且狀態一致;入金回應的 `available_balance` 增加 50。

### 6.5 介面對照

- 後台 Web(`http://localhost:3000`)以 `admin001` 登入後,Dashboard、`/members`、`/orders` 可看到上述資料。
- App 以 `seller001` / `buyer001` 登入後,可看到相同的掛單、訂單與錢包餘額。

---

## 7. CI/CD 注意事項

- `db-migrate.yml` 手動觸發時,以 `backend/Dockerfile.migrate` 建置 `cmd/migrate`,並在 K8s 以 Job 執行(讀取 Secret `p2p-exchange-db` 的 `DATABASE_URL`)。已套用的檔案記錄在 `schema_migrations`,重複執行會略過。
- `002_seeds.sql` 的預設帳號與密碼為刻意保留,migrate 會與其他檔案一起套用,包含正式環境。
- 後端與 Web 映像由 `ci-build-push.yml` 建置並更新 gitops image tag。
- 營運後台 `https://p2p-service-console.passon.tw`（映像 `web`）、商戶後台 `https://p2p-merchant-console.passon.tw`（映像 `merchant-console`）。
- 部署僅手動觸發，合併到 main 不會自動部署：有新 migration 時先執行 `gh workflow run db-migrate.yml --ref main`，再執行 `gh workflow run ci-build-push.yml --ref main`。
- iOS 發版由 `expo-ios-testflight.yml` 觸發,流程見根目錄 `README.md`。

---

## 8. Demo 環境與轉正式前待辦（#49）

### 8.1 本版定位

- 本版為 Demo：鏈上使用 Tron Nile 測試網、法幣金流使用綠界測試環境，不收真實款項。
- 手續費、門檻、限額皆為示意值，不代表正式營運條件。
- 畫面標示：App 登入後每個畫面頂端有提示列；營運後台與商戶後台登入後的頁面標題旁有 `Demo` 標籤；三個登入畫面不標示。

### 8.2 測試鏈與測試站的判斷依據（只看網址與網路，不看金鑰內容）

| 項目 | 程式預設 | 判斷方式 |
|------|----------|----------|
| Tron 網路 | `Tron.Network` 預設 `nile`；USDT 合約預設為 Nile 測試合約 | `Network` 只回傳給前端顯示，不會決定節點；實際連哪條鏈由 `TRON_GRID_URL` 決定，主機名稱須為 Nile 測試節點，不得為主網節點 |
| 熱錢包 | 無預設，由 `TRON_HOT_WALLET_ADDRESS` / `TRON_HOT_WALLET_PRIVATE_KEY` 注入 | 須為 Nile 測試網專用地址，且不得與任何主網資產共用金鑰 |
| 綠界 | `ECPay.BaseURL` 預設 `https://payment-stage.ecpay.com.tw`，`MerchantID` 預設為綠界公開測試商店代號 | `BaseURL` 主機名稱含 `payment-stage` 即為測試站；若改成 `payment.ecpay.com.tw` 即為正式站 |
| 模擬付款 | `ECPAY_ALLOW_SIMULATED_PAID` 預設關閉；服務 `Mode=pro` 時一律不接受 | 保持未設定或 `false` |
| 服務模式 | `config.yaml` 的 `Mode` 預設 `dev` | 部署時確認實際值 |

注意：`k8s/backend/deployment.yaml` 的 Tron 與綠界值皆來自 Secret `p2p-backend-secret`，檔案內看不出實際網址；部署後須由維運人員在叢集上確認 `tron-grid-url` 為測試節點、`ecpay-return-url` 指向本環境，不要把值貼進文件或 issue。

### 8.3 部署必須注入的環境變數

| 變數 | 用途 | 備註 |
|------|------|------|
| `DATABASE_DSN` | PostgreSQL 連線 | Secret |
| `APP_JWT_ACCESS_SECRET`、`BACKEND_JWT_ACCESS_SECRET` | App 與後台 JWT 密鑰 | Secret，兩者須不同 |
| `REDIS_ADDR`、`REDIS_PASSWORD` | Redis（錢包分散式鎖） | Secret |
| `NATS_URL`、`NATS_CREDS_PATH`、`NATS_USER`、`NATS_PASSWORD` | NATS JetStream | Secret，依 NATS 驗證方式擇一 |
| `TRON_GRID_URL` | 鏈上節點網址 | 須為 Nile 測試節點；啟用 Tron 時必填，pro 模式或設定 API key 時須為 https |
| `TRON_GRID_API_KEY` | 節點 API key | Secret，選填 |
| `TRON_HOT_WALLET_ADDRESS`、`TRON_HOT_WALLET_PRIVATE_KEY` | 熱錢包 | 兩者皆設才啟用鏈上存提；私鑰只放 Secret |
| `TRON_DEPOSIT_XPUB` | 配發使用者專屬充值地址的帳戶擴充公鑰 | 只放 Secret；未設定時地址配發停用，格式錯誤或與既有地址不一致時啟動失敗 |
| `ECPAY_HASH_KEY`、`ECPAY_HASH_IV` | 綠界金鑰 | Secret，須與 `MerchantID` 對應；未設定時法幣入金回 503 |
| `ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` | 綠界付款通知與返回頁 | 須為本環境可由綠界連入的網址 |
| `ECPAY_PUBLIC_BASE_URL` | 本 API 對外 https 基底網址 | 未設定時新建購買訂單不走綠界付款 |
| `ECPAY_ALLOW_SIMULATED_PAID` | 是否接受綠界後台模擬付款 | 保持關閉；僅在需要於測試站模擬付款時，由維運人員短暫開啟並於驗證後關閉 |

現況落差（只讀檢查）：`k8s/backend/deployment.yaml` 目前只宣告 Tron 與 ECPay 的下列變數（`TRON_GRID_URL`、`TRON_GRID_API_KEY`、`TRON_HOT_WALLET_*`、`ECPAY_HASH_*`、`ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL`），沒有 `TRON_DEPOSIT_XPUB`、`ECPAY_PUBLIC_BASE_URL`、`ECPAY_ALLOW_SIMULATED_PAID`，映像為 `ghcr.io/OWNER/...` 佔位值。部署前須補齊（k8s 目錄不在本次異動範圍）。

### 8.4 部署注意

- 先執行 migration `008` 至 `025`（目前共 25 支，見 `backend/migrations/`），再部署後端；流程見第 7 節。
- `002_seeds.sql` 的 `admin001` 預設密碼為已知值，Demo 環境上線前須更換，不得沿用。
- `ECPAY_ALLOW_SIMULATED_PAID` 保持關閉；`TRON_DEPOSIT_XPUB` 與熱錢包私鑰只放 Secret，不寫入映像、設定檔、文件或 issue。
- 測試資料只使用測試網資產與綠界測試信用卡，不得輸入真實卡號。

### 8.5 需在測試網與綠界測試站驗證的項目

| Issue | 驗證項目 |
|-------|----------|
| #25 USDT 鏈上充值 | 取得專屬充值地址（`022`）；從 Nile 轉入測試 USDT，掃鏈（`023`）達確認數後入帳、產生充值紀錄與帳務流水、增加可用額度；重複掃描不重複入帳 |
| #27 提領 | App 建立提領、後台審核（`024`）、鎖定後扣除；熱錢包在 Nile 廣播成功與逾時（`021`）情境；駁回時解鎖額度 |
| #29 綠界信用卡充值 | 建單鎖定額度、開啟綠界測試付款頁（`025`）、使用綠界測試卡付款後回調入帳並由鎖定轉可用；付款失敗或逾時的處理；模擬付款通知在關閉設定下被拒絕 |
| #41 新台幣下單與綠界付款 | 以新台幣下單、綠界付款通知更新訂單已付金額（`018`、`019`）與放行期限（`020`）；回調網址由 `ECPAY_PUBLIC_BASE_URL` 組成且可由綠界連入 |

### 8.6 轉正式上線前待辦

Demo 轉正式前必須完成，且完成前不得收取真實款項：

1. 法遵確認：收款方式是否合規。
2. 業者登記：依主管機關規定完成登記或取得所需資格。
3. 實名：完成實名驗證的範圍與細節確認並實作。
4. 金流與鏈：綠界改用正式商店與正式站、Tron 改用主網節點與正式熱錢包（金鑰重新產生並輪替，不得沿用測試值）。
5. 營運參數：手續費、門檻、限額由示意值改為正式值。
6. 移除或更換：`admin001` 等種子帳號與預設密碼；移除 Demo 標示。
