# 商家身分與營運開通（Merchant Access）

營運後台開通商家，商家以獨立的登入流程（`/merchant/*`）完成首次設定：改密碼、綁定二次驗證後轉為正常。本規格涵蓋 issue #37 第一階段（身分、開通與管理）、第二階段（商家業務路由、停權對掛單的處理、後台詳情統計）與 issue #40（商家掛單管理、單一收款方式、停權下架掛單）。

## 身分模型

- 每個商家對應一筆專屬的 `app_users` 列（`merchants.app_user_id`，唯一且必填），開通時新建，不連結任何既有帳號（即使已有相同 email 的一般使用者）。該列的密碼雜湊為不可用值，且 App 登入（`POST /app/auth/login`）會明確拒絕商家帳號，商家無法取得 App token。
- 商家的密碼、狀態、`token_version`、須改密碼、二次驗證資料只存在 `merchants` 表。
- 開通交易內同時建立該 `app_users` 列的 USDT 錢包（餘額為零）；`013_merchant_wallets.sql` 為既有商家補建，重複執行結果相同。
- 商家專屬的 `app_users` 列不屬於會員：營運的會員列表（`GET /backend/members`）不列出；會員的暫停下單、恢復下單、手動入金對其回 404。商家一律由商家管理端點處理。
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

## 即時通知（WebSocket）

商家後台以 WebSocket 接收本商家為買方或賣方的訂單狀態事件（含本人掛單的賣幣與買幣訂單），取代輪詢；商家 token 不放進 WebSocket 網址。

- **票券**：`POST /merchant/ws-ticket`（經商家授權中介層，只開放 `active`）回傳一次性票券（32 位元組隨機值，base64url）。Redis 只存票券的 SHA-256 對應 `merchantId`、`tokenVersion` 與商家 JWT 的 `exp`，TTL 30 秒；簽發時重新驗證 JWT 簽章，`mid`、`tv`、`platform` 須與授權結果相同。Redis 未設定或失敗時回 503。回應帶 `Cache-Control: no-store`。
- **連線**：`GET /ws/merchant?ticket=<ticket>`。商家設定停用回 503。票券以 `GETDEL` 取出（單次使用），缺少、格式錯誤、偽造、已使用或已過期回 401（格式錯誤不查 Redis）；兌換後以 DB 現況確認商家存在、未停權、`token_version` 與票券相同、狀態為 `active`、JWT 未過期，任一不符回 401；查詢失敗回 500。通過後才升級為 WebSocket。
- **連線身分**：連線一律以 DB 的 `merchants.app_user_id` 登記在 Hub 的商家分區（與 App 連線分開），不使用 `merchants.id`。
- **連線期間**：每個 ping 週期（50 秒）重查上述 DB 條件與 JWT 到期時間，不符或查詢失敗即以 1008 關閉。停權、重設密碼、重設二次驗證、商家改密碼等使 `token_version + 1` 的操作，最遲在下一個週期斷線（最多約 50 秒）；跨副本不另外通知，各副本各自重查。
- **事件**：建單（`matched`）、付款（含綠界，`paid`）、取消（`cancelled`）、逾時（`timeout`）、放行（`completed`）都發布到 `notify.seller.<賣方 app_users.id>` 與 `notify.buyer.<買方 app_users.id>`；消費者把兩者都同時推給該使用者的 App 連線與商家後台連線（買幣掛單的訂單中商家為買方）。訊息格式為 `{"type":"order.status.changed","data":{"order_id","status","buyer_id","seller_id"}}`。
- **多副本**：`notify.*` 以 core NATS 一般訂閱（非 durable、非 queue group），每個副本都收到每一則事件並推給本副本上的連線。斷線期間的事件不補送，前端每次連線成功（`onopen`）、收到訂單事件、分頁回到可見時重讀訂單彙總與畫面上的訂單資料（列表本頁、開啟中的詳情、掛單列表）。
- **前端**：取票券後連線；斷線以指數退避重連（不限次數，上限 30 秒，連線成功後歸零）；取票券回 401 走既有登出；token 更換時重連；卸載時關閉；不使用定時輪詢。WebSocket 網址由 `VITE_API_URL` 推導（`http` → `ws`、`https` → `wss`）。
- **本版不做**：Origin 白名單、連線數上限、payload 縮小、營運提醒推播。

## 二次驗證（TOTP）

- RFC 6238：HMAC-SHA1、6 位數、30 秒一步，驗證時接受前後各一步；以 Go 標準函式庫實作，測試以 RFC 4226 / RFC 6238 附錄向量驗證。
- 秘密 160 位元，以 AES-256-GCM 加密後存入 `merchants.totp_secret_enc`（附加資料綁定商家 ID）；明文秘密與 otpauth URI 只在產生的回應出現一次，不寫入 log，營運端看不到。
- 記錄最後接受的時間步（`totp_last_step`），同一或更早時間步的驗證碼不可再用。
- 須先改密碼才能產生秘密；尚未確認前可重新產生（換成新秘密）；已綁定時回 409。

## 商家業務

正常（`active`）商家以本人的商家專屬使用者身分使用下列業務；處理邏輯沿用 App 的錢包、掛單、訂單與 USDT 提領服務（同一套交易、餘額鎖定與守衛），商家路由只負責身分與以下額外規則。

- **身分**：使用者身分只取自授權中介層放入 context 的 `app_user_id`，不接受 path、query 或 body 指定；查詢只回本人資料，對他人的掛單或訂單操作由既有服務拒絕（403）。
- **收款方式**：每個商家最多一筆啟用中的收款方式。新增時先 `FOR UPDATE` 鎖定商家列並確認仍為 `active` 且 token 版本相符，已有啟用中的收款方式回 409；新增的收款方式記錄所屬商家（`payment_methods.merchant_id`），部分唯一索引 `payment_methods_merchant_active_key` 為資料庫層的最後防線。
- **更換收款方式**：`PUT /merchant/payment-methods/:id` 以新帳戶取代本人啟用中的收款方式，不提供單純停用。
  - 欄位：`bankName`、`accountName`、`accountNumber` 去除前後空白後必填，長度上限 100 / 100 / 50 字，帳號只允許數字與連字號，否則 400；`type` 由伺服器固定為 `bank_transfer`。
  - 二次驗證：須帶 `totpCode`，與提領相同，先以獨立交易鎖定商家列驗證（共用 `totp_last_step` 與失敗計數、鎖定），通過後才讀取路徑 `id` 並開始業務交易。缺碼、錯碼或已使用過的驗證碼回 400 且不異動，鎖定期間回 429。
  - 業務交易（單一交易）：`FOR UPDATE` 鎖定商家列並確認仍為 `active` 且 token 版本相符（否則 401）→ 依 id 升冪以 `FOR UPDATE` 鎖定本人全部 `active` / `paused` 掛單 → 以條件式 `UPDATE ... RETURNING id` 停用本人（`user_id`，不只比對 `merchant_id`，舊資料可能為 NULL）全部啟用中的收款方式 → 回傳的 id 不含路徑 `id` 時回 404 並回滾（他人、已停用或不存在的 id；此時驗證碼已使用）→ 新增新帳戶（記錄 `merchant_id`）→ 把剛鎖定的掛單的 `payment_method_id` 改為新帳戶。停用收款方式刻意不先 `SELECT ... FOR UPDATE`：只改 `is_active` 的 `UPDATE` 與建單外鍵檢查的 `KEY SHARE` 相容。
  - 既有訂單不改寫，仍使用成立時的收款帳戶；有進行中訂單時仍允許更換。回應為新帳戶 `id` 與本人為賣方的進行中訂單（`matched`、`paid`、`releasing`）筆數 `activeOrderCount`。
  - 本版之前有兩筆以上啟用中收款方式（`merchant_id` 為 NULL）而無法建立掛單的商家，可以更換其中任一筆，更換後只剩新帳戶。
  - 成功時記錄一行結構化 log（`merchant`、`action=change_payment_method`、`old`、`new`），只記 id，不記帳號；不另設稽核表。
- **掛單**：可建立賣幣掛單（`type` 省略或為 `sell`）與買幣掛單（`type` 為 `buy`），其他值 400；賣幣掛單的收款方式固定為本人唯一啟用中的收款方式（請求中的 `paymentMethodId`、`paymentTimeLimit` 不採用），沒有時 400；買幣掛單不需要收款方式、不鎖定額度。可修改單價與單筆上下限、暫停、恢復、下架本人掛單。建立、修改、暫停、恢復、下架的交易開頭都以 `FOR SHARE` 讀取商家列，要求仍為 `active` 且 token 版本相符，否則 401 且不異動掛單與額度。規則詳見 [`order/posting`](../../order/posting/spec.md) 與 [`core/trade-lifecycle`](../../core/trade-lifecycle/spec.md)。
- **訂單**：列表固定為本人作為掛單擁有者的訂單（賣幣訂單的賣方、買幣訂單的買方，可依 `status` 篩選）；可查詢本人為掛單擁有者的訂單詳情與處理紀錄；可放行本人掛單的待放行訂單（與 App 放行同一流程）。
- **訂單詳情與處理紀錄**：只認訂單的掛單擁有者為本人的 `app_user_id`（吃單者不算）；不是本人的訂單與不存在的訂單回相同的 404。詳情為訂單欄位加上付款方式（`paymentMethod`：已確認付款的付款嘗試，沒有時為最新一筆；`manual` 訂單或尚未選擇為 null）與綠界交易編號（`gatewayTradeNo`：只有已確認付款時有值）；`manual` 訂單另含收款帳戶（`receivingAccount`：`bankName`、`accountName`、`accountNumber`，取自 `orders.payment_method_id`，不論是否仍啟用，更換收款帳戶後仍為原帳戶；其他付款管道為 null）；不回虛擬帳號、銀行代碼與付款連結。處理紀錄為狀態轉換（`fromStatus`、`toStatus`、`operatorType`、`remark`、`createdAt`），依時間舊到新，不含操作人 ID。
- **提領（下發）**：USDT 提領申請須帶 `totpCode`。先以獨立交易鎖定商家列驗證驗證碼（與登入共用 `totp_last_step` 與失敗計數、鎖定），通過後才建立提領申請並凍結餘額；驗證未通過時不建立申請、不凍結。缺碼、錯碼或已使用過的驗證碼回 400（不使 token 失效），鎖定期間回 429。
- **不開放**：付款、吃單、取消訂單、公開掛單列表、法幣入出金。

## 停權與進行中的掛單、訂單

- 停權交易先 `FOR UPDATE` 鎖定商家列，再依 id 一次以 `FOR UPDATE` 鎖定該商家全部 `active` / `paused` 掛單，逐張改為 `cancelled` 並解除剩餘量的鎖定（流水 ref `L{listingID}`）；任一張失敗整筆回滾。商家掛單操作的交易以 `FOR SHARE` 讀取同一商家列，因此兩者互斥：停權後不會留下 `active` 或 `paused` 掛單。
- 停權期間所有商家路由回 401；商家的掛單已下架，且停權商家的掛單不符合可成交條件。
- 停權前已成立的訂單不受停權影響，付款、放行與逾時規則照常：訂單取消或逾時時以訂單編號解除該訂單保留的鎖定（已下架掛單的剩餘量不還原），放行時由鎖定轉出。
- 復權不恢復掛單，商家需重新建立。
- 營運程序：停權期間的進行中訂單於復權後由商家處理（放行或依規則逾時）；若停權原因涉及帳號安全，先重設密碼與二次驗證再復權。

## 不變式

1. **權限**：營運端點需 `merchants` 模組權限（只有 `super`）：查詢需 `view`，寫入需 `full`。
2. **操作人**：一律取自已驗證的後台 token，不接受 request body 指定。
3. **操作紀錄**：開通、停權、復權、重設密碼、重設二次驗證，各與其變更在同一交易內寫入一筆 `merchant_operation_logs`（`action`、`status_before`、`status_after`、`operator_id`），只新增不修改。
4. **列鎖**：營運寫入、登入、改密碼、二次驗證產生與確認，皆先 `SELECT ... FOR UPDATE` 鎖定商家列，再以鎖定後的現況判斷。
5. **臨時密碼**：crypto/rand 產生 16 字元，只在開通或重設的回應中出現一次，伺服器只存 bcrypt 雜湊，不寫入 log。目前沒有寄信功能，由營運轉交商家。
6. **禁止快取**：含臨時密碼、二次驗證秘密或 token 的回應帶 `Cache-Control: no-store`。
7. **密碼政策**：與後台管理員相同（8 字元以上、不超過 72 bytes、不得與目前密碼或系統預設密碼相同）。
8. **失敗鎖定**：以帳號計數，存於 `merchants.failed_attempts` / `locked_until`（不依賴 Redis）。登入的密碼或驗證碼錯誤、二次驗證確認失敗、提領與更換收款方式的驗證碼錯誤（含重複使用）共用計數，連續 5 次鎖定 15 分鐘（429，鎖定期間正確密碼也拒絕）；成功清除計數；營運重設密碼或二次驗證解除鎖定。
9. **帳號不存在的登入**：仍執行一次 bcrypt 比對，回應與密碼錯誤相同（401）。

## 邊界條件

**BC-1：正常商家登入未帶驗證碼**
- 規則：密碼正確時回 401、body `code = 40111`，不計入失敗次數；密碼錯誤時與一般錯誤相同。

**BC-2：停權商家以正確密碼登入**
- 規則：401「帳號已停權」，不計入失敗次數。

**BC-3：同一驗證碼並發登入**
- 規則：列鎖使請求依序執行，只有一個成功，其餘因時間步已使用而失敗。

**BC-4：停權時的進行中訂單與掛單**
- 規則：見「停權與進行中的掛單、訂單」。掛單於停權交易內下架（`cancelled`），復權不恢復；進行中訂單照常付款、放行或逾時。

**BC-5：停權與商家建立掛單並發**
- 規則：商家列鎖使兩者依序執行；停權先完成時建立掛單回 401，建立先完成時新掛單於停權交易內一併下架。

**BC-7：停權與訂單取消、逾時、放行並發**
- 規則：停權的鎖序為商家列 → 掛單列（依 id）→ 錢包列，訂單路徑為訂單列 → 掛單列 → 錢包列，不形成相反鎖序；每筆數量只解除或轉出一次。

**BC-8：並發新增收款方式**
- 規則：商家列鎖使請求依序執行，只有一筆成功，其餘 409。

**BC-9：即時通知連線期間被停權或 token 失效**
- 規則：見「即時通知（WebSocket）」；已建立的連線最遲在下一個重查週期以 1008 關閉，重連時取票券回 401 而登出。

**BC-10：商家 `merchants.id` 恰好等於另一個使用者的 `app_users.id`**
- 規則：連線以 `app_user_id` 登記，事件依買方或賣方的 `app_users.id` 推送，因此不會送到 `merchants.id` 相同的其他商家。

**BC-6：提領驗證碼重複使用**
- 規則：已被登入、綁定、前一次提領或更換收款方式接受的時間步不可再用，回 400 並計入失敗次數；同一驗證碼並發送出兩次更換時只有一次成功。

## API 摘要

| Method | Path | 權限 | 說明 |
|--------|------|------|------|
| POST | `/backend/merchants` | merchants full | `name`、`legalEntity`、`taxId`（8 位數字）、`contactName`、`contactPhone`、`loginEmail`；回臨時密碼（一次）；名稱或 Email 重複 409 |
| GET | `/backend/merchants` | merchants view | `status`（選填）、`limit`（上限 100）、`offset`；回 `list`、`total`。每筆另含 `activeListings`、`lockedAmount`，定義與詳情 `stats` 的同名欄位相同，整頁以一次查詢批次取得 |
| GET | `/backend/merchants/:id` | merchants view | 基本資料、狀態、`statusBeforeSuspend`、`mustChangePassword`、`totpBound`；`stats`（`activeListings`、`pausedListings`、`lockedAmount`（USDT 鎖定額度）、`matchedOrders`、`paidOrders`（該商家為買方或賣方的進行中訂單數））；`recentDeposits`、`recentWithdrawals`（各最近 20 筆，以 DB 中的 `app_user_id` 查詢） |
| POST | `/backend/merchants/:id/suspend` | merchants full | 已停權 409；同一交易下架 `active` / `paused` 掛單並解除剩餘量的鎖定 |
| POST | `/backend/merchants/:id/resume` | merchants full | 未停權 409；不恢復掛單 |
| POST | `/backend/merchants/:id/reset-password` | merchants full | 回臨時密碼（一次） |
| POST | `/backend/merchants/:id/reset-totp` | merchants full | 清除二次驗證綁定 |
| POST | `/merchant/auth/login` | 公開 | `email`、`password`、`code`（已綁定時必填）；回 `token`、`expiresIn`、`status`、`mustChangePassword`、`totpBound` |
| GET | `/merchant/me` | 商家（含待啟用） | 本人資料與設定進度 |
| PUT | `/merchant/me/password` | 商家（含待啟用） | `currentPassword`、`newPassword`；回新 token |
| POST | `/merchant/me/totp` | 商家（含待啟用） | 回 `secret`、`otpauthUri`（一次） |
| POST | `/merchant/me/totp/confirm` | 商家（含待啟用） | `code`；成功轉正常並回新 token |
| GET | `/merchant/wallets` | 正常商家 | 本人錢包列表（同 App） |
| GET | `/merchant/wallets/USDT/ledgers` | 正常商家 | `limit`、`offset`；本人 USDT 流水 |
| GET | `/merchant/wallets/crypto/deposit-info` | 正常商家 | 充值地址資訊（同 App） |
| GET | `/merchant/wallets/crypto/deposits` | 正常商家 | `limit`、`offset`；本人充值紀錄 |
| GET | `/merchant/wallets/crypto/withdrawals` | 正常商家 | `limit`、`offset`；本人提領紀錄 |
| POST | `/merchant/wallets/crypto/withdraw` | 正常商家 | `toAddress`、`amount`、`totpCode`；回提領申請 |
| GET | `/merchant/payment-methods` | 正常商家 | 本人收款方式 |
| POST | `/merchant/payment-methods` | 正常商家 | 欄位同 App 新增收款方式；已有啟用中的收款方式 409 |
| PUT | `/merchant/payment-methods/:id` | 正常商家 | `bankName`、`accountName`、`accountNumber`、`totpCode`；以新帳戶取代本人啟用中的收款方式，active / paused 掛單改用新帳戶，既有訂單不變；回 `id`、`activeOrderCount`；驗證碼缺漏或錯誤 400、非本人或已停用 404 |
| GET | `/merchant/listings` | 正常商家 | `status`、`limit`、`offset`；本人掛單 |
| POST | `/merchant/listings` | 正常商家 | `type`（`sell` 可省略，或 `buy`）、`cryptoCurrency`、`fiatCurrency`、`totalAmount`、`price`、`minOrderFiat`、`maxOrderFiat`；賣幣掛單沒有收款方式 400，買幣掛單不需要 |
| PUT | `/merchant/listings/:id` | 正常商家 | `price`、`minOrderFiat`、`maxOrderFiat`；只限 `active` / `paused` 的本人掛單，既有訂單不受影響 |
| PUT | `/merchant/listings/:id/pause` | 正常商家 | 暫停本人 `active` 掛單 |
| PUT | `/merchant/listings/:id/resume` | 正常商家 | 恢復本人 `paused` 掛單 |
| PUT | `/merchant/listings/:id/cancel` | 正常商家 | 下架本人掛單（有進行中訂單也可下架，只解除剩餘量） |
| GET | `/merchant/orders` | 正常商家 | `status`、`limit`、`offset`；本人為掛單擁有者的訂單，建立時間新到舊（同時間依 id） |
| GET | `/merchant/orders/summary` | 正常商家 | 本人為掛單擁有者的各狀態訂單筆數，以及各掛單已完成的放行數量（`soldAmount`）與進行中保留數量（`reservedAmount`） |
| GET | `/merchant/orders/:id` | 正常商家 | 本人為掛單擁有者的訂單詳情（含 `paidAmount`、`releasableAmount`、`releasedAmount`、`paymentMethod`、`gatewayTradeNo`，`manual` 訂單另含 `receivingAccount`）；非本人與不存在回相同 404 |
| GET | `/merchant/orders/:id/logs` | 正常商家 | 本人為掛單擁有者的訂單處理紀錄；非本人與不存在回相同 404 |
| PUT | `/merchant/orders/:id/confirm` | 正常商家 | 放行本人掛單的待放行訂單（依實付金額，未放行數量退回）；非掛單擁有者 403 |
| POST | `/merchant/ws-ticket` | 正常商家 | 回一次性 WebSocket 票券 `ticket`、`expiresIn`（30）；Redis 不可用 503 |
| GET | `/ws/merchant` | 票券（`?ticket=`） | 商家後台 WebSocket；票券無效或商家不符合條件 401、商家功能停用 503；推送本人為買方或賣方的 `order.status.changed` |

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Migration | `backend/migrations/012_merchants.sql`、`backend/migrations/013_merchant_wallets.sql`、`backend/migrations/015_merchant_listings.sql` |
| 設定 | `backend/cmd/v1-p2p-exchange-service/internal/config/merchant.go` |
| Repository | `backend/cmd/v1-p2p-exchange-service/internal/repository/merchant` |
| Service | `backend/cmd/v1-p2p-exchange-service/internal/service/merchant_auth`（含 `ws_ticket.go`）、`service/merchant_admin`、`service/merchant_trade`、`service/notification/ws_event_consumer.go` |
| 授權中介層 | `backend/cmd/v1-p2p-exchange-service/internal/server/middleware/merchant_authz.go` |
| Handler | `backend/cmd/v1-p2p-exchange-service/internal/server/handlers/merchant.go`、`handlers/merchant_business.go`、`handlers/merchant_ws.go`、`handlers/backend_merchant.go` |
| WebSocket / 訊息 | `backend/pkg/ws/hub.go`、`backend/pkg/mq/consumer.go`（`SubscribeBroadcast`） |
| 前端 | `frontend/merchant-console/src/apis/ws.js`、`src/hooks/useOrderPush.js`、`src/layout/MainLayout/index.jsx` |
| 路由 | `backend/cmd/v1-p2p-exchange-service/internal/server/merchant_routes.go`、`server/backend_routes.go` |
| 整合測試 | `backend/cmd/v1-p2p-exchange-service/internal/server/merchant_business_integration_test.go`、`server/merchant_payment_method_change_integration_test.go`、`server/merchant_ws_integration_test.go`、`server/e2e_journey_integration_test.go`、`service/merchant_admin/integration_test.go`、`service/walletflow/merchant_listing_integration_test.go` |
