# 實名認證（KYC）

App 使用者送出姓名、身分證字號與身分證正反面照片，由營運後台人工審核。未通過實名者不可吃單、查詢 USDT 充值地址、建立法幣充值、申請法幣提領與 USDT 提領。

本版為 Demo，只可使用測試資料，不要上傳真實證件。

## 狀態機

```
none     → pending   (POST /app/kyc)
rejected → pending   (POST /app/kyc，重新送出)
pending  → approved  (POST /backend/kyc/:id/approve)
pending  → rejected  (POST /backend/kyc/:id/reject，必填原因)
```

- `none` 代表 `user_kyc` 沒有該使用者的列，不寫入資料庫。
- `approved` 本版不可撤銷。若日後開放撤銷，受限功能的實名檢查須改為與撤銷互斥的列鎖讀取（吃單交易內目前以一般讀取判斷）。
- 商家專屬帳號（`merchants.app_user_id`）一律視為 `approved`，不可送審，不出現在後台列表與待審數。

## 不變式

1. **個資只存密文**：姓名、身分證字號、正反面照片以 AES-256-GCM 加密後存入 `user_kyc`（`nonce || 密文`），附加資料綁定使用者 ID 與欄位名稱，密文搬到其他使用者或欄位即無法解密。資料庫不存任何明文個資。
2. **金鑰**：`KYC_ENCRYPTION_KEY` 為 base64 編碼的 32 bytes，不得與 `MERCHANT_TOTP_ENCRYPTION_KEY` 相同，只由環境變數注入。未設定或不合法時服務照常啟動，但：
   - 送審、後台詳情、照片、通過、駁回回 503（送審在讀取請求內容之前判斷）。
   - 受限功能的實名檢查照常生效（未通過者仍被擋下）。
   - App 狀態查詢、後台列表與待審數照常可用（狀態查詢不回遮罩身分證字號，後台列表的 `maskedName` 為空字串）。
3. **個資不進日誌**：讀寫個資的查詢不經會記錄 SQL 參數的資料存取層；送審路由不經一般請求日誌與一般 JWT 驗證，任何錯誤（含逾時、panic、未登入）都不記錄請求內容。日誌只記錄使用者 ID、操作人 ID 與錯誤。
4. **送審條件式寫入**：只有 `none`、`rejected` 可送出；`pending`、`approved`（含商家）回 409。並發送審只有一筆生效，其餘回 409。
5. **審核條件式更新**：通過與駁回以條件式 UPDATE（只有 `pending`）變更狀態，並在同一交易寫入 `user_kyc_review_logs`（`action`、`reason`、`operator_id`、`created_at`）。並發審核只有一筆生效，其餘回 409，審核紀錄只多一筆。操作人一律取自已驗證的後台 token。
6. **查看紀錄**：後台詳情與每張照片在回傳前於同一交易寫入 `user_kyc_access_logs`（`resource` = `detail` / `photo_front` / `photo_back`、`operator_id`、`created_at`）；紀錄寫入失敗回 500 且不回資料。查無資料回 404，不寫紀錄。
7. **不快取**：送審、App 狀態、後台詳情與照片回應帶 `Cache-Control: no-store`。
8. **受限功能**：
   - 吃單（`POST /app/orders`）：建單交易內，在暫停下單檢查之後以一般讀取判斷吃單者（見 [`order/matching`](../../order/matching/spec.md)）。
   - `GET /app/wallets/crypto/deposit-info`、`POST /app/wallets/fiat/deposit`、`POST /app/wallets/fiat/deposits/:id/payment-url`（重取充值付款頁連結，與建立充值相同）、`POST /app/wallets/crypto/withdraw`：App handler 進入服務前判斷；商家路由（`/merchant/*`）不受影響。`POST /app/wallets/fiat/withdraw` 在 v1.0.0 未註冊（見 [`wallet/withdrawal`](../../wallet/withdrawal/spec.md)）。
   - 未通過、查無使用者、使用者 ID 不合法或查詢失敗一律拒絕：未通過回 HTTP 403、body `code` 為 `40303`；查詢失敗回 500。被拒絕時不留下訂單、鎖定、流水或申請紀錄。
   - 列表與紀錄查詢（充值紀錄、提領紀錄、訂單列表）不受影響。

## 驗證規則

| 欄位 | 規則 | 錯誤 |
|------|------|------|
| `name` | 去除前後空白後 1-50 字，不含控制字元 | 400 |
| `idNumber` | 中華民國國民身分證字號（1 英文字母 + `1`/`2` + 8 位數字），檢查碼正確；不分大小寫，儲存大寫 | 400 |
| `frontPhoto`、`backPhoto` | 標準 base64；解碼後每張不超過 2 MiB；內容判型與圖片解析皆須為 JPEG 或 PNG | 400 |
| 整個請求 | 不超過 6 MiB；可用 `Content-Encoding: gzip`，解壓後同樣不超過 6 MiB；只接受單一 JSON 物件、不允許未知欄位 | 413 過大、415 其他編碼、400 格式錯誤 |
| 駁回 `reason` | 去除前後空白後 1-100 字 | 400 |

遮罩身分證字號格式：首字母 + 6 個 `*` + 末 3 碼，例如 `A******789`。

## 權限

後台 `kyc` 模組：`super`、`cs` 為 `full`，`finance` 為 `none`（見 [`backend/admin-access`](../../backend/admin-access/spec.md)）。列表需 `view`，詳情、照片、通過、駁回需 `full`。

## 邊界條件

**BC-1：通過與駁回同時發生**
- 規則：只有一筆條件式 UPDATE 生效，另一筆回 409；審核紀錄只有一筆。

**BC-2：審核中重複送出**
- 規則：回 409，不覆寫審核中的資料。

**BC-3：駁回後重新送出**
- 規則：覆寫個資密文並回到 `pending`，清除審核人、審核時間與駁回原因；先前的審核紀錄保留。

**BC-4：送審後才開通為商家**
- 規則：該帳號視為 `approved`，不出現在後台列表與待審數；後台詳情、審核回 404。

## API 摘要

### App（App JWT）

| Method | Path | 說明 |
|--------|------|------|
| GET | `/app/kyc` | 回 `status`（`none` / `pending` / `approved` / `rejected`）、`rejectReason`（僅 `rejected`，其餘空字串）、`maskedIdNumber`（未送出或金鑰未設定為空字串）、`submittedAt`、`reviewedAt`（RFC 3339 UTC，沒有為 null） |
| POST | `/app/kyc` | body `name`、`idNumber`、`frontPhoto`、`backPhoto`；成功回與 GET 相同結構（`status` = `pending`）；409 審核中或已通過、413、415、503 |

### 後台（Backend JWT）

| Method | Path | 說明 |
|--------|------|------|
| GET | `/backend/kyc` | query `status`（空字串為全部，或 `pending` / `approved` / `rejected`）、`limit`（預設 20、上限 100）、`offset`；回 `list`、`total`。每筆 `userId`、`username`、`phone`、`status`、`submittedAt`、`reviewedAt`、`reviewerUsername`、`rejectReason`、`maskedName`（解密後遮罩：保留首字與末字，中間每字以 `*` 取代；兩字保留首字；單字回 `*`；金鑰未設定或該筆解密失敗為空字串，日誌只記使用者 ID）；不含完整姓名、身分證字號與照片，不寫查看紀錄 |
| GET | `/backend/kyc/:id` | 列表欄位加 `name`、`idNumber`（明文）、`frontPhotoMime`、`backPhotoMime`、`reviews`（`action`、`reason`、`operatorId`、`operatorUsername`、`createdAt`）；`:id` 為 App 使用者 ID |
| GET | `/backend/kyc/:id/photos/:side` | `side` 為 `front` / `back`；回 `mime`、`base64` |
| POST | `/backend/kyc/:id/approve` | 409 非審核中、404 查無 |
| POST | `/backend/kyc/:id/reject` | body `reason`；409 非審核中、404 查無 |
| GET | `/backend/dashboard` | 新增 `pendingKycCount`（審核中筆數，不含商家專屬帳號） |

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/017_user_kyc.sql` |
| 設定 | `backend/cmd/v1-p2p-exchange-service/internal/config/kyc.go` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/kyc` |
| Service | `backend/cmd/v1-p2p-exchange-service/internal/service/kyc` |
| 送審路由 | `backend/cmd/v1-p2p-exchange-service/internal/server/kyc_submit_route.go` |
| Handler | `backend/cmd/v1-p2p-exchange-service/internal/server/handlers/kyc.go`、`backend_kyc.go` |
