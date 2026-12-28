# P2P Exchange v1 啟動與驗收手冊

本手冊說明如何在本機啟動 v1（後端、營運後台、商戶後台、App）並完成基本驗收。

---

## 0. 前置需求

- Node 22 以上（根目錄與 `frontend/app/` 附 `.nvmrc`）
- Go（版本依 `backend/go.mod`）
- Docker（啟動本機 Redis、NATS）
- 可連線的 PostgreSQL（專案使用 Neon）

| 元件 | 本機直接執行的埠 | 映像容器內的埠 |
|------|------------------|----------------|
| 後端（REST 與 WebSocket 同埠） | 8888 | 3000（映像預設，以環境變數 `HTTP_PORT` 覆寫） |
| 營運後台 | 3000 | 3000 |
| 商戶後台 | 3001 | 3000 |

---

## 1. 本機依賴：Redis 與 NATS

```bash
docker compose up -d     # Redis :6379、NATS :4222（JetStream，監控 :8222）
```

NATS 為選用：`NATS_URL` 留空時 NATS 功能關閉，服務仍可啟動，但沒有即時推播。

後端不會自動建立 JetStream stream。啟用 NATS 時須在啟動後端前建立涵蓋 `notify.>`、`order.>`、`notification.>` 的 stream（retention 使用 `limits`），否則訂閱失敗（只記錄錯誤日誌）：

```bash
nats stream add P2P_NOTIFY --subjects "notify.>" --storage file --retention limits --max-age 3d --defaults
nats stream add P2P_ORDERS --subjects "order.>" --storage file --retention limits --max-age 7d --defaults
nats stream add P2P_PUSH --subjects "notification.>" --storage file --retention limits --max-age 3d --defaults
```

---

## 2. 後端：套用 migration

```bash
cd backend && DATABASE_URL='<DSN>' go run ./cmd/migrate
```

依檔名順序套用 `backend/migrations/` 的全部 SQL（目前 `001` 至 `025`），已套用的檔案記錄在 `schema_migrations`，重複執行會略過。

`002_seeds.sql` 的種子帳號，密碼皆為 `a12345678`：

- 營運後台：`admin001`（超級管理員；首次登入須先修改密碼，未改之前其他後台 API 回 403，body `code` 為 `40301`）
- App：`testdemo001`、`testdemo002`、`testdemo003`、`seller001`、`buyer001`

---

## 3. 後端：啟動服務

必要環境變數（未設定會啟動失敗）：`DATABASE_DSN`、`REDIS_ADDR`、`APP_JWT_ACCESS_SECRET`、`BACKEND_JWT_ACCESS_SECRET`（兩個 JWT 密鑰須不同）。

下列變數未設定時服務照常啟動，但對應功能停用：

| 功能 | 變數 |
|------|------|
| 商戶登入與營運開通商家 | `MERCHANT_JWT_ACCESS_SECRET`（至少 32 字元，不得與 App、後台密鑰相同）、`MERCHANT_TOTP_ENCRYPTION_KEY`（base64 編碼的 32 bytes） |
| 實名送審與審核 | `KYC_ENCRYPTION_KEY`（base64 編碼的 32 bytes） |
| NATS、Tron、綠界 | 見 8.3 節與 `backend/cmd/v1-p2p-exchange-service/internal/config/config.go` |

```bash
cd backend/cmd/v1-p2p-exchange-service
go run main.go -f internal/constants/config.yaml     # REST 與 WebSocket 皆為 :8888
```

冒煙測試：

```bash
curl http://localhost:8888/healthz            # 檢查 DB；Redis/NATS 有設定時才納入
curl http://localhost:8888/api/v1/version

curl -X POST http://localhost:8888/app/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"testdemo001","password":"a12345678"}'
```

Swagger UI：`http://localhost:8888/swagger`。各 API 的請求與回應格式以 Swagger UI 為準；API 分為 `/app/*`（App）、`/merchant/*`（商戶後台）、`/backend/*`（營運後台）。

---

## 4. 兩個後台

```bash
cd frontend/service-console && yarn install && yarn dev      # http://localhost:3000
```

```bash
cd frontend/merchant-console && yarn install && yarn dev     # http://localhost:3001
```

兩者皆以 `VITE_API_URL` 指定後端位址（本機為 `http://localhost:8888`）。兩個後台的共用程式放在 `frontend/pkg/console-web`。

| 後台 | 頁面路由 |
|------|----------|
| 營運 | `/login`、強制改密碼頁、`/`、`/orders`、`/listings`、`/wallet`、`/merchants`、`/merchants/new`、`/members`、`/kyc`、`/ledger`、`/admins`、`/settings`、`/me`、`/platform-wallet` |
| 商戶 | `/login`、首次設定頁、`/`（訂單）、`/listings`、`/ledger`、`/profile` |

---

## 5. App

```bash
cd frontend/app && yarn install && npx expo start
```

後端位址由 `EXPO_PUBLIC_API_BASE_URL` 指定，未設定時連到 `https://p2p-exchange-api.passon.tw`。本機驗證時設定（擇一）：

- iOS 模擬器：`http://localhost:8888`
- Android 模擬器：`http://10.0.2.2:8888`

---

## 6. 驗收

主流程：營運開通商家、商家掛賣單、買方通過實名後下單付款、商家放行。App 使用者不能建立掛單（`POST /app/listings` 一律回 403），只有商家的掛單可被吃單。

前置：第 3 節的商戶與實名變數皆已設定。NATS 未啟用只影響即時推播。

### 6.1 開通商家

1. 營運後台以 `admin001` 登入並依提示修改密碼。
2. 在 `/merchants/new` 建立商家，記下畫面顯示的臨時密碼。
3. 商戶後台以商家 Email 與臨時密碼登入，完成首次設定：修改密碼、以驗證器綁定二次驗證。
4. 在商戶後台 `/profile` 新增收款方式（每個商家只能有一筆啟用中的收款方式）。

### 6.2 商家取得 USDT（僅限本機驗證）

商家的 USDT 來源是鏈上充值（需 Tron 設定）；營運手動入金 API 不適用商家帳號。本機未設定 Tron 時，可在本機資料庫直接補額度（禁止用於任何共用或正式環境）：

```bash
psql '<DSN>' <<'SQL'
WITH w AS (
  UPDATE wallets SET available_balance = available_balance + 1000, updated_at = NOW()
  WHERE currency = 'USDT'
    AND user_id = (SELECT app_user_id FROM merchants WHERE login_email = '<商家 Email，小寫>')
  RETURNING id, available_balance
)
INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after)
SELECT id, 'deposit', 1000, available_balance FROM w;
SQL
```

### 6.3 掛單、實名、下單與放行

1. 商戶後台 `/listings` 建立賣單，例如總量 100 USDT、單價 32、單筆 500 至 3200（須落在系統設定的單筆上下限內）。預期商家鎖定額度增加 100。
2. App 以 `testdemo001` 登入，送出實名資料；營運後台 `/kyc` 審核通過。
3. App 市場選擇該掛單，以新台幣金額下單（例如 640，換得 20 USDT）。訂單建立即為待放行，沒有付款步驟。
4. 商戶後台訂單列表放行（需勾選確認）。

預期：訂單狀態依序為 `matched`、`completed`；買方 USDT 可用額度增加 20，商家鎖定額度減少 20。

### 6.4 後台檢視與手動入金

```bash
B=http://localhost:8888
J='Content-Type: application/json'

# 回應的 token 在 data.token；密碼為 6.1 修改後的值
curl -s -X POST $B/backend/auth/login -H "$J" -d '{"username":"admin001","password":"<新密碼>"}'

curl -s "$B/backend/orders" -H "Authorization: Bearer <token>"
curl -s "$B/backend/members?keyword=testdemo001" -H "Authorization: Bearer <token>"   # 取得會員 <memberId>
curl -s -X POST $B/backend/members/<memberId>/deposit -H "$J" -H "Authorization: Bearer <token>" \
  -d '{"currency":"USDT","amount":"50"}'
```

預期：訂單列表含 6.3 的訂單且狀態一致；入金回應的可用額度增加 50。手動入金只有超級管理員可呼叫。

自動化測試與測試網、綠界測試站的驗證見 [`E2E-v1.md`](E2E-v1.md)。

---

## 7. CI/CD 注意事項

三個 workflow 皆僅手動觸發，合併到 main 不會自動部署。

- `db-migrate.yml`：以 `backend/Dockerfile.migrate` 建置 `cmd/migrate`，在 K8s 以 Job 執行（讀取後端同一份 Secret `p2p-backend-secret` 的 `database-dsn`，注入為 `DATABASE_URL`）。
- `002_seeds.sql` 的預設帳號與密碼為刻意保留，migrate 會與其他檔案一起套用，包含正式環境。
- `ci-build-push.yml`：建置 `backend`、`web`（營運後台）、`merchant-console` 三個映像（容器內皆聽 3000），並更新 gitops image tag。
- 有新 migration 時先執行 `gh workflow run db-migrate.yml --ref main`，再執行 `gh workflow run ci-build-push.yml --ref main`。
- `expo-ios-testflight.yml`：iOS 發版。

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
| Demo 啟動檢查 | `Demo` 預設開啟（`DEMO_MODE`） | 開啟時若 `Tron.Network` 不是 `nile`、使用主網 USDT 合約、Tron 啟用且 `TRON_GRID_URL` 為已知主網節點（`api.trongrid.io`、`api.tronstack.io`），或綠界 `BaseURL` 不是 `payment-stage.ecpay.com.tw`，後端啟動失敗；服務能正常啟動即代表上述設定皆為測試環境（自架節點無法由網址判斷，仍須人工確認） |

注意：`k8s/backend/deployment.yaml` 的 Tron 與綠界值皆來自 Secret `p2p-backend-secret`，檔案內看不出實際網址；部署後須由維運人員在叢集上確認 `tron-grid-url` 為測試節點、`ecpay-return-url` 指向本環境，不要把值貼進文件或 issue。

### 8.3 部署必須注入的環境變數

| 變數 | 用途 | 備註 |
|------|------|------|
| `DATABASE_DSN` | PostgreSQL 連線 | Secret |
| `APP_JWT_ACCESS_SECRET`、`BACKEND_JWT_ACCESS_SECRET` | App 與後台 JWT 密鑰 | Secret，兩者須不同 |
| `MERCHANT_JWT_ACCESS_SECRET`、`MERCHANT_TOTP_ENCRYPTION_KEY` | 商戶登入與二次驗證 | Secret；未設定時商戶端點回 503，格式見第 3 節 |
| `KYC_ENCRYPTION_KEY` | 實名資料加密 | Secret；未設定時送審與審核回 503，且未通過實名者仍不可下單、充值、提幣 |
| `HTTP_PORT` | 後端監聽埠 | 映像預設 3000 |
| `REDIS_ADDR`、`REDIS_PASSWORD` | Redis（錢包分散式鎖） | Secret |
| `NATS_URL`、`NATS_CREDS_PATH`、`NATS_USER`、`NATS_PASSWORD` | NATS JetStream | Secret，依 NATS 驗證方式擇一 |
| `TRON_GRID_URL` | 鏈上節點網址 | 須為 Nile 測試節點；啟用 Tron 時必填，pro 模式或設定 API key 時須為 https |
| `TRON_GRID_API_KEY` | 節點 API key | Secret，選填 |
| `TRON_HOT_WALLET_ADDRESS`、`TRON_HOT_WALLET_PRIVATE_KEY` | 熱錢包 | 兩者皆設才啟用鏈上存提；私鑰只放 Secret |
| `TRON_DEPOSIT_XPUB` | 配發使用者專屬充值地址的帳戶擴充公鑰 | 只放 Secret；未設定時地址配發停用，格式錯誤或與既有地址不一致時啟動失敗 |
| `ECPAY_MERCHANT_ID` | 綠界特店編號 | 選填，未設定時使用 `config.yaml` 的測試特店 |
| `ECPAY_HASH_KEY`、`ECPAY_HASH_IV` | 綠界金鑰 | Secret，須與 `MerchantID` 對應；未設定時法幣入金回 503 |
| `ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` | 綠界充值付款通知與返回頁 | `ECPAY_RETURN_URL` 有值時優先於 `ECPAY_PUBLIC_BASE_URL`：留空，或指向本環境可由綠界連入的 `/webhook/ecpay/notify` |
| `ECPAY_PUBLIC_BASE_URL` | 本 API 對外 https 基底網址 | 未設定時充值回 503；購買訂單固定人工匯款，不受此值影響；充值 ATM 的取號通知網址（PaymentInfoURL）一律由此組成 `<基底網址>/webhook/ecpay/deposit-payment-info`，須可由綠界從外部連入 |
| `ECPAY_ALLOW_SIMULATED_PAID` | 是否接受綠界後台模擬付款 | 保持關閉；僅在需要於測試站模擬付款時，由維運人員短暫開啟並於驗證後關閉 |
| `DEMO_MODE` | Demo 啟動檢查 | 選填，預設 `true`；Demo 環境不得設為 `false` |

`k8s/backend/deployment.yaml` 已宣告上表由 Secret 注入的變數；除資料庫、Redis 位址與兩個 JWT 密鑰外皆為 `optional`，Secret 缺少對應的 key 時服務照常啟動但功能停用。部署前須在叢集的 `p2p-backend-secret` 補上實際值，並確認映像不是 `ghcr.io/OWNER/...` 佔位值。`ECPAY_ALLOW_SIMULATED_PAID` 刻意不宣告，維持關閉。

### 8.4 部署注意

- 先套用全部 migration（目前 `001` 至 `029`，已套用者會略過），再部署後端；流程見第 7 節。
- `002_seeds.sql` 的 `admin001` 預設密碼為已知值，Demo 環境上線前須更換，不得沿用。
- `ECPAY_ALLOW_SIMULATED_PAID` 保持關閉；`TRON_DEPOSIT_XPUB` 與熱錢包私鑰只放 Secret，不寫入映像、設定檔、文件或 issue。
- 測試資料只使用測試網資產與綠界測試信用卡，不得輸入真實卡號。

### 8.5 需在測試網與綠界測試站驗證的項目

| Issue | 驗證項目 |
|-------|----------|
| #25 USDT 鏈上充值 | 取得專屬充值地址（`022`）；從 Nile 轉入測試 USDT，掃鏈（`023`）達確認數後入帳、產生充值紀錄與帳務流水、增加可用額度；重複掃描不重複入帳 |
| #27 提領 | App 建立提領、後台審核（`024`）、鎖定後扣除；熱錢包在 Nile 廣播成功與逾時（`021`）情境；駁回時解鎖額度 |
| #29 綠界信用卡充值 | 建單鎖定額度、開啟綠界測試付款頁（`025`）、使用綠界測試卡付款後回調入帳並由鎖定轉可用；付款失敗或逾時的處理；模擬付款通知在關閉設定下被拒絕 |
| 充值 ATM（B4） | 以 `method=atm` 建單、開啟綠界測試付款頁並取號；取號通知送達 `/webhook/ecpay/deposit-payment-info`（App 單筆查詢看到銀行代碼、虛擬帳號與繳費期限，付款期限延長）；以綠界測試站模擬 ATM 繳費後付款通知（`PaymentType` 為 `ATM_` 開頭）入帳。取號通知與 ATM 付款通知的實際欄位值尚未在測試站驗證 |
| 購買訂單（人工匯款） | 設定 `ECPAY_PUBLIC_BASE_URL` 後以新台幣下單，訂單仍顯示商家匯款帳號，商家放行後完成（步驟見 `E2E-v1.md` 第 4.2 節） |

### 8.6 訂單改為待放行（B1）的部署與回復

部署：

1. 套用 migration `027_order_pending_release.sql`（`orders.payment_method_id` 改為可為空、調整放行期限索引），再部署後端。
2. 部署後清查本版之前建立、尚未付款的訂單（放行期限為空，無法放行）：

   ```sql
   SELECT id, order_no FROM orders WHERE status = 'matched' AND release_deadline IS NULL;
   ```

3. 由營運在後台強制取消查到的訂單（使用者也可自行取消），重複執行上列查詢直到回傳 0 筆。

回復（只在測試資料庫）：

1. 回復前先放行或強制取消所有 `matched` 訂單，確認下列查詢為 0：

   ```sql
   SELECT COUNT(*) FROM orders WHERE status = 'matched';
   ```

2. 只 revert B1 的第 2 至第 9 個 commit（`feat(order): 商家可放行待放行的 matched 訂單` 起至本節文件更新），保留第 1 個 commit `build(db): 訂單收款方式可為空並調整放行期限索引` 與 migration 027，不回復資料表。

### 8.7 買幣掛單與出售下單（B2）的部署前清查與回復

B2 開放商家建立買幣掛單、使用者吃買幣掛單出售 USDT，放行改由掛單擁有者執行。本版之前的程式下單買幣掛單時可能未鎖定吃單者的 USDT，因此部署前須在舊版仍運作時清查，查詢結果為 0 筆才可部署。

部署前（舊版運作中）：

1. 清查開放中的買幣掛單，由營運在後台強制下架查到的每一筆：

   ```sql
   SELECT id, user_id, status FROM listings WHERE type = 'buy' AND status IN ('active', 'paused');
   ```

2. 清查進行中的買幣訂單：

   ```sql
   SELECT id, order_no, status FROM orders
   WHERE listing_type = 'buy' AND status NOT IN ('completed', 'cancelled', 'timeout');
   ```

   - `matched`：先確認該訂單有 `type = 'freeze'` 的流水。有流水時由營運強制取消；沒有流水時停止部署，改人工處理（舊版有買幣下單未鎖定的缺陷；強制取消會以訂單數量解除吃單者的鎖定，而這筆數量當初並未鎖定）。

     ```sql
     SELECT COUNT(*) FROM wallet_ledgers WHERE type = 'freeze' AND ref_order_no = '<order_no>';
     ```

   - `paid` 或其他狀態：停止部署，改人工處理（舊版強制取消只接受 `matched`）。

3. 重複執行第 1、2 步的查詢，兩者都回傳 0 筆後才部署 B2。

回復：

- 部署前：以 `git revert` 回復 B2 的 commit。
- 部署後：只修正前進（fix forward），不回復程式；部署後成立的買幣掛單與訂單依賴 B2 的放行與取消規則。

### 8.8 充值 ATM 與重取付款連結（B4）的部署與回復

- migration `028` 只新增欄位與檢查約束：既有充值訂單的 `payment_method` 為 `credit`，其餘新欄位為空，部署前不需清查。
- 綠界商店端：確認 `ECPAY_PUBLIC_BASE_URL` 組出的 `/webhook/ecpay/deposit-payment-info` 可由綠界從外部連入；連不到時 ATM 訂單取號後仍在 30 分鐘後逾期並解除鎖定，之後的繳費記 `late_payment`。
- 已知殘餘風險：取號通知在逾期處理程序把訂單轉為 `expired` 之後才到達或遺失時，虛擬帳號在綠界仍有效；使用者若仍繳費，系統不入帳、記 `late_payment`，由人工退款，不自動救回。於後台付款異常列表追蹤。
- 付款方式與訂單不符（信用卡訂單收到 ATM 付款或相反）不入帳、記 `wrong_payment_type`，由人工退款。
- 回復：部署前以 `git revert` 回復 B4 的 commit（migration `028` 的欄位保留無害）；部署後只修正前進。

### 8.9 提幣網路費（B5）的部署與回復

網路費自使用者輸入的數量內扣：鎖定 `amount`，鏈上送出 `amount - fee - network_fee`，完成時另寫 `network_fee_deduct` 流水。舊版程式的完成扣除只送出並扣除 `amount - fee`，若處理到 `network_fee > 0` 的提幣，會把網路費一併送上鏈。

部署：

1. 套用 migration `029_withdraw_network_fee.sql`（新欄位預設 0，既有提幣的 `network_fee` 為 0，行為不變），再部署後端。
2. 所有後端 Pod 都換成新版之前，`withdraw_network_fee` 保持 0，不在後台調整。確認舊版 Pod 已全數下線後才可設定網路費：

   ```sql
   SELECT withdraw_network_fee FROM system_settings WHERE id = 1;
   ```

3. 新版的建立提幣（App `POST /app/wallets/crypto/withdraw`、商戶 `POST /merchant/wallets/crypto/withdraw`）要求必填 `expectedNetworkFee`，未帶回 400。App 與商戶後台送出時須帶入提幣資訊回傳的 `networkFee`，否則無法建立提幣。
4. 後台儲存系統設定時，`withdrawFee + withdrawNetworkFee` 須小於最低提幣數量 10，否則回 400。

回復：

1. 回退前先把 `withdraw_network_fee` 設為 0，並確認下列查詢為 0 筆（有筆數時等這些提幣完成、失敗或駁回後再回退）：

   ```sql
   SELECT COUNT(*) FROM crypto_withdrawals
   WHERE network_fee > 0 AND status IN ('pending_review', 'approved', 'sending');
   ```

2. 程式回退可保留 migration `029` 的欄位（舊版不讀寫新欄位）。
3. 已有 `network_fee_deduct` 流水時，不得還原 `wallet_ledgers_type_check` 的舊清單，也不得刪除這些流水（帳本只新增不修改）；此時只能往前修正。確認沒有該類流水後，才可依 migration `029` 檔頭的註解還原結構：

   ```sql
   SELECT COUNT(*) FROM wallet_ledgers WHERE type = 'network_fee_deduct';
   ```

### 8.10 轉正式上線前待辦

Demo 轉正式前必須完成，且完成前不得收取真實款項：

1. 法遵確認：收款方式是否合規。
2. 業者登記：依主管機關規定完成登記或取得所需資格。
3. 實名：完成實名驗證的範圍與細節確認。
4. 金流與鏈：綠界改用正式商店與正式站、Tron 改用主網節點與正式熱錢包（金鑰重新產生並輪替，不得沿用測試值）。
5. 營運參數：手續費、門檻、限額由示意值改為正式值。
6. 移除或更換：`admin001` 等種子帳號與預設密碼；移除 Demo 標示。
7. 以上完成後才設定 `DEMO_MODE=false` 關閉 Demo 啟動檢查。
