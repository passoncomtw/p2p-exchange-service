# 後台管理員帳號與角色權限（Backend Admin Access）

後台（營運管理後台，`/backend/*` 與 `/ws/backend`）的管理員帳號、角色權限、首次改密碼與登入紀錄。

## 角色與權限表

角色：`super`（超級管理員）、`cs`（客服）、`finance`（財務）。權限等級：`full`（可操作）、`view`（僅檢視）、`none`。

| 模組 | super | cs | finance |
|------|-------|----|---------|
| dashboard | full | view | view |
| orders | full | full | none |
| listings | full | none | none |
| wallet | full | none | full |
| merchants | full | none | none |
| members | full | full | none |
| kyc | full | full | none |
| ledger | full | none | view |
| admins | full | none | none |
| settings | full | none | none |
| manual_deposit（手動入金，後端獨立權限） | full | none | none |
| listing_force_cancel（強制下架掛單，後端獨立權限） | full | none | none |
| order_force_cancel（強制取消訂單，後端獨立權限） | full | none | none |

- 前端權限表：`frontend/service-console/src/screens/AdminListScreen/roles.js`；後端：`service/backend_permission`。兩者須一致（`go test` 逐格比對）。
- 後端路由：查詢需 `view` 以上，寫入需 `full`。

| 路由 | 權限 |
|------|------|
| `POST /backend/auth/login` | 公開 |
| `GET /backend/dashboard` | dashboard view（回應含 `pendingKycCount`、`overdueReleaseCount`） |
| `GET /backend/listings` | listings view |
| `POST /backend/listings/:id/force-cancel` | listing_force_cancel（見 [`trade-lifecycle`](../../core/trade-lifecycle/spec.md)） |
| `GET /backend/orders`、`GET /backend/orders/:id` | orders view（見 [`order-lifecycle`](../../core/order-lifecycle/spec.md)） |
| `POST /backend/orders/:id/remind` | orders full |
| `POST /backend/orders/:id/force-cancel` | order_force_cancel |
| `GET /backend/members` | members view |
| `POST /backend/members/:id/deposit` | manual_deposit |
| `POST /backend/members/:id/suspend`、`POST /backend/members/:id/resume` | members full（見 [`member-order-suspension`](../member-order-suspension/spec.md)） |
| `GET /backend/kyc` | kyc view（見 [`app/kyc`](../../app/kyc/spec.md)） |
| `GET /backend/kyc/:id`、`GET /backend/kyc/:id/photos/:side`、`POST /backend/kyc/:id/approve`、`POST /backend/kyc/:id/reject` | kyc full |
| `GET /backend/platform/wallet-info` | wallet view |
| `GET /backend/fiat-withdrawals` | wallet view |
| `PUT /backend/fiat-withdrawals/:id/review` | wallet full |
| `GET /backend/crypto-withdrawals` | wallet view（見 [`wallet/withdrawal`](../../wallet/withdrawal/spec.md)） |
| `GET /backend/crypto-deposits`、`GET /backend/fiat-deposits` | wallet view（見 [`wallet/deposit`](../../wallet/deposit/spec.md)） |
| `POST /backend/crypto-withdrawals/:id/approve`、`POST /backend/crypto-withdrawals/:id/reject` | wallet full |
| `GET /backend/settings` | settings view（見 [`system-settings`](../system-settings/spec.md)） |
| `PUT /backend/settings` | settings full |
| `GET /backend/me`、`PUT /backend/me/password` | 任何有效管理員（含須改密碼） |
| `GET /backend/admins` | admins view |
| `POST /backend/admins`、`PUT /backend/admins/:id`、`POST /backend/admins/:id/reset-password` | admins full |
| `GET /backend/merchants`、`GET /backend/merchants/:id` | merchants view（見 [`merchant-access`](../merchant-access/spec.md)） |
| `POST /backend/merchants`、`POST /backend/merchants/:id/suspend`、`/resume`、`/reset-password`、`/reset-totp` | merchants full |
| `GET /ws/backend`（8888 與 8889） | 任何有效管理員且不須改密碼 |

## 狀態機

### 帳號狀態（status）

| 狀態 | 說明 |
|------|------|
| `active` | 可登入、可呼叫權限內 API |
| `disabled` | 無法登入；既有 token 與 WebSocket 連線失效 |

```
active   → disabled  (超級管理員停用，不可停用自己)
disabled → active    (超級管理員啟用)
```

### 須改密碼（must_change_password）

```
false → true   (新增帳號、超級管理員重設密碼；migration 009 對仍使用預設密碼的 admin001)
true  → false  (本人以 PUT /backend/me/password 改密碼)
```

`true` 時只能呼叫 `GET /backend/me` 與 `PUT /backend/me/password`，其餘後台 API 回 HTTP 403、body `code = 40301`；`/ws/backend` 拒絕連線。

### Token 版本（token_version）

JWT 帶 `tv`。變更角色、停用、啟用、改密碼、重設密碼時 `token_version + 1`，舊 token 立即失效（401）。

## 不變式

1. **角色以 DB 為準**：每次請求以 JWT `uid` 查 DB；token 不帶角色，帶了也不採用。
2. **授權失敗分類**：帳號不存在、已停用、`tv` 不符、`platform != backend`、`uid` 缺漏或為 0 → 401；路由未宣告權限或角色不足 → 403。
3. **至少一位啟用中的超級管理員**：變更角色或狀態在單一交易內先依 ID 順序 `FOR UPDATE` 鎖定所有啟用中的超級管理員，確認操作人仍在其中，再鎖目標列；不可停用或降級自己。
4. **密碼政策**：bcrypt DefaultCost；8 字元以上且不超過 72 bytes；不得與目前密碼或系統預設密碼相同。
5. **臨時密碼**：crypto/rand 產生 16 字元，只在新增或重設的回應中出現一次，伺服器只存雜湊，不寫入 log。
6. **登入紀錄**：成功與失敗皆寫入 `backend_login_logs`；IP 取連線來源位址，`X-Forwarded-For` 另存且僅供參考；不記錄密碼。
7. **App 與後台 JWT 密鑰必須不同**：相同時服務啟動失敗。商家 JWT 密鑰與兩者相同時，商家功能停用（見 [`merchant-access`](../merchant-access/spec.md)）。
8. **操作人**：管理操作的操作人一律取自已驗證的 token，以 log 記錄操作人與目標。

## 邊界條件

**BC-1：兩位超級管理員同時互相停用或降級**
- 規則：鎖定順序固定，後到的交易看到操作人已不是啟用中的超級管理員而回 403；恰好一個請求成功，至少保留一位。

**BC-2：帳號不存在的登入**
- 規則：仍執行一次 bcrypt 比對，回應與密碼錯誤相同（401「帳號或密碼錯誤」），並計入失敗節流。

**BC-3：連續登入失敗**
- 規則：同一帳號 + 來源 IP 失敗 5 次後鎖定 15 分鐘（429），成功登入清除計數。Redis 不可用時放行並記錄錯誤。
- 已知限制：經由反向代理時來源 IP 可能都是代理位址，節流實際上變成以帳號為單位。

**BC-4：已建立的 WebSocket 連線在帳號被停用或改密碼後**
- 規則：每個 ping 週期（50 秒）以 DB 重查一次，失效即以 1008 關閉連線。跨 pod 不另外通知，各 pod 各自重查。

**BC-7：多副本時的後台廣播**
- 規則：`notify.admin.*` 以 core NATS 一般訂閱（非 durable），每個 pod 都收到每一則事件並廣播給本 pod 上的 `/ws/backend` 連線；斷線期間的事件不補送。

**BC-5：停用帳號以正確密碼登入**
- 規則：401「帳號已停用」，寫入失敗紀錄（reason = disabled），不計入失敗節流。

**BC-6：須改密碼時呼叫其他 API**
- 規則：403、`code = 40301`；前端據此導向改密碼頁。

## API 摘要

| Method | Path | 說明 |
|--------|------|------|
| POST | `/backend/auth/login` | 登入，回 `token`、`expiresIn`、`mustChangePassword`；停用 401、節流 429 |
| GET | `/backend/me` | 本人帳號、姓名、角色、`mustChangePassword`、最近 10 筆登入紀錄 |
| PUT | `/backend/me/password` | `currentPassword`、`newPassword`；成功回新 token，舊 token 失效 |
| GET | `/backend/admins` | 管理員列表（含最近成功登入時間） |
| POST | `/backend/admins` | `username`、`name`、`role`；回臨時密碼（一次） |
| PUT | `/backend/admins/:id` | `role` 與/或 `status` |
| POST | `/backend/admins/:id/reset-password` | 回臨時密碼（一次），不可重設自己 |

不在本版範圍：二次驗證、依角色過濾 WebSocket 廣播、稽核資料表。
