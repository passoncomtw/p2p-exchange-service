# 商家身分與營運開通（Merchant Access）

營運後台開通商家，商家以獨立的登入流程（`/merchant/*`）完成首次設定：改密碼、綁定二次驗證後轉為正常。本規格為 issue #37 第一階段，只含身分、開通與管理；商家業務路由與後台詳情統計不在本階段範圍。

## 身分模型

- 每個商家對應一筆專屬的 `app_users` 列（`merchants.app_user_id`，唯一且必填），開通時新建，不連結任何既有帳號（即使已有相同 email 的一般使用者）。該列的密碼雜湊為不可用值，且 App 登入（`POST /app/auth/login`）會明確拒絕商家帳號，商家無法取得 App token。
- 商家的密碼、狀態、`token_version`、須改密碼、二次驗證資料只存在 `merchants` 表。
- 登入 Email 以 `lower(btrim())` 正規化後儲存且唯一；商戶名稱以 `lower(btrim())` 唯一。

## 設定

| 設定 | 環境變數 | 規則 |
|------|----------|------|
| `Merchant.AccessSecret` | `MERCHANT_JWT_ACCESS_SECRET` | 至少 32 字元，不得與 App、後台 JWT 密鑰相同 |
| `Merchant.TOTPEncryptionKey` | `MERCHANT_TOTP_ENCRYPTION_KEY` | base64 編碼的 32 bytes（AES-256） |
| `Merchant.AccessExpire` | - | 秒數，預設 86400 |

任一未設定或不合法時服務照常啟動並於啟動 log 說明原因；此時所有 `/merchant/*` 路由（含登入）與營運的開通、重設密碼、重設二次驗證端點回 503，且不以任何密鑰建立商家 JWT 的驗證或簽發。營運的列表、詳情、停權、復權不受影響。`config.yaml` 只放空字串佔位。

## 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 待啟用：須改密碼或尚未完成二次驗證綁定 |
| `active` | 正常：已改密碼且已綁定二次驗證 |
| `suspended` | 停權：無法登入，既有 token 失效；`status_before_suspend` 記錄停權前狀態 |

```
（開通）              → pending
pending  → active     (商家完成改密碼與二次驗證綁定；最後完成的那一步轉換狀態)
pending  → suspended  (營運停權，status_before_suspend = pending)
active   → suspended  (營運停權，status_before_suspend = active)
suspended → pending | active  (營運復權，回到 status_before_suspend)
active   → pending    (營運重設密碼或重設二次驗證)
suspended → suspended (營運重設密碼或重設二次驗證：狀態不變，status_before_suspend 改為 pending)
```

- 重設密碼：產生臨時密碼、須改密碼；已綁定的二次驗證保留，登入仍須驗證碼，改密碼後即轉正常。
- 重設二次驗證：清除綁定；密碼不變，重新綁定後即轉正常。
- 資料庫約束：`active`（含停權前為 `active`）必須已改密碼且已綁定二次驗證；`suspended` 時 `status_before_suspend` 必填，其他狀態必為 NULL。

## 商家 token 與授權

- JWT 以 `Merchant.AccessSecret` 簽發（僅 HS256），claims：`mid`（商家 ID）、`platform = merchant`、`tv`（token_version）、`iat`、`exp`；不帶 `uid`。
- 授權中介層每次請求自行驗證簽章與效期，再以 DB 現況驗證：商家存在、未停權、`tv` 相符、`platform = merchant`；任一不符回 401。Token 只接受 `Authorization` header（可帶或不帶 `Bearer` 前綴）。
- 通過後把商家專屬 `app_users.id`（`app_user_id`）放入 request context，後續商家業務只能以此作為使用者身分。
- App、後台、商家三組密鑰不同，三種 token 互打另外兩組路由皆回 401。
- `pending` 商家只能呼叫 `GET /merchant/me`、`PUT /merchant/me/password`、`POST /merchant/me/totp`、`POST /merchant/me/totp/confirm`；其他商家路由回 403、body `code = 40302`。
- `token_version + 1` 的時機：停權、復權、重設密碼、重設二次驗證、商家改密碼、完成二次驗證綁定。

## 二次驗證（TOTP）

- RFC 6238：HMAC-SHA1、6 位數、30 秒一步，驗證時接受前後各一步；以 Go 標準函式庫實作，測試以 RFC 4226 / RFC 6238 附錄向量驗證。
- 秘密 160 位元，以 AES-256-GCM 加密後存入 `merchants.totp_secret_enc`（附加資料綁定商家 ID）；明文秘密與 otpauth URI 只在產生的回應出現一次，不寫入 log，營運端看不到。
- 記錄最後接受的時間步（`totp_last_step`），同一或更早時間步的驗證碼不可再用。
- 須先改密碼才能產生秘密；尚未確認前可重新產生（換成新秘密）；已綁定時回 409。

## 不變式

1. **權限**：營運端點需 `merchants` 模組權限（只有 `super`）：查詢需 `view`，寫入需 `full`。
2. **操作人**：一律取自已驗證的後台 token，不接受 request body 指定。
3. **操作紀錄**：開通、停權、復權、重設密碼、重設二次驗證，各與其變更在同一交易內寫入一筆 `merchant_operation_logs`（`action`、`status_before`、`status_after`、`operator_id`），只新增不修改。
4. **列鎖**：營運寫入、登入、改密碼、二次驗證產生與確認，皆先 `SELECT ... FOR UPDATE` 鎖定商家列，再以鎖定後的現況判斷。
5. **臨時密碼**：crypto/rand 產生 16 字元，只在開通或重設的回應中出現一次，伺服器只存 bcrypt 雜湊，不寫入 log。目前沒有寄信功能，由營運轉交商家。
6. **禁止快取**：含臨時密碼、二次驗證秘密或 token 的回應帶 `Cache-Control: no-store`。
7. **密碼政策**：與後台管理員相同（8 字元以上、不超過 72 bytes、不得與目前密碼或系統預設密碼相同）。
8. **失敗鎖定**：以帳號計數，存於 `merchants.failed_attempts` / `locked_until`（不依賴 Redis）。登入的密碼或驗證碼錯誤、二次驗證確認失敗共用計數，連續 5 次鎖定 15 分鐘（429，鎖定期間正確密碼也拒絕）；成功清除計數；營運重設密碼或二次驗證解除鎖定。
9. **帳號不存在的登入**：仍執行一次 bcrypt 比對，回應與密碼錯誤相同（401）。

## 邊界條件

**BC-1：正常商家登入未帶驗證碼**
- 規則：密碼正確時回 401、body `code = 40111`，不計入失敗次數；密碼錯誤時與一般錯誤相同。

**BC-2：停權商家以正確密碼登入**
- 規則：401「帳號已停權」，不計入失敗次數。

**BC-3：同一驗證碼並發登入**
- 規則：列鎖使請求依序執行，只有一個成功，其餘因時間步已使用而失敗。

**BC-4：停權時的進行中訂單與掛單**
- 規則：不在本階段範圍（掛單下架見 #40，進行中訂單的處理於第二階段定義）。本階段停權即讓商家 token 失效。

## API 摘要

| Method | Path | 權限 | 說明 |
|--------|------|------|------|
| POST | `/backend/merchants` | merchants full | `name`、`legalEntity`、`taxId`（8 位數字）、`contactName`、`contactPhone`、`loginEmail`；回臨時密碼（一次）；名稱或 Email 重複 409 |
| GET | `/backend/merchants` | merchants view | `status`（選填）、`limit`（上限 100）、`offset`；回 `list`、`total` |
| GET | `/backend/merchants/:id` | merchants view | 基本資料、狀態、`statusBeforeSuspend`、`mustChangePassword`、`totpBound` |
| POST | `/backend/merchants/:id/suspend` | merchants full | 已停權 409 |
| POST | `/backend/merchants/:id/resume` | merchants full | 未停權 409 |
| POST | `/backend/merchants/:id/reset-password` | merchants full | 回臨時密碼（一次） |
| POST | `/backend/merchants/:id/reset-totp` | merchants full | 清除二次驗證綁定 |
| POST | `/merchant/auth/login` | 公開 | `email`、`password`、`code`（已綁定時必填）；回 `token`、`expiresIn`、`status`、`mustChangePassword`、`totpBound` |
| GET | `/merchant/me` | 商家（含待啟用） | 本人資料與設定進度 |
| PUT | `/merchant/me/password` | 商家（含待啟用） | `currentPassword`、`newPassword`；回新 token |
| POST | `/merchant/me/totp` | 商家（含待啟用） | 回 `secret`、`otpauthUri`（一次） |
| POST | `/merchant/me/totp/confirm` | 商家（含待啟用） | `code`；成功轉正常並回新 token |

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/012_merchants.sql` |
| 設定 | `backend/cmd/v1-p2p-exchange-service/internal/config/merchant.go` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/merchant` |
| Service | `backend/cmd/v1-p2p-exchange-service/internal/service/merchant_auth`、`service/merchant_admin` |
| 授權中介層 | `backend/cmd/v1-p2p-exchange-service/internal/server/middleware/merchant_authz.go` |
| 路由 | `backend/cmd/v1-p2p-exchange-service/internal/server/merchant_routes.go`、`server/backend_routes.go` |
