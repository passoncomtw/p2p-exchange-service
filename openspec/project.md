# P2P C2C 加密貨幣交易所 — 專案概覽

## 專案目標

一個 P2P（Peer-to-Peer）C2C 加密貨幣交易平台，讓用戶之間直接撮合買賣加密貨幣與法幣，平台擔任擔保方。現行只有商家可以掛賣出單，買方在 App 吃單（v1.0.0 的目標見下方範圍決定）。

## v1.0.0 範圍決定（2026-12-10，尚未實作）

以下各規格描述的是現行行為；與本節衝突處以本節為 v1.0.0 的目標。

掛單與訂單：

- 掛單與訂單只做錢包額度的轉移，不包含新台幣收付，訂單流程不經綠界。
- 錢包額度使用 USDT；資料模型保留多幣別的彈性。
- 掛單分賣幣與買幣兩種類型（以商家角度）。
  - 賣幣：建立掛單時鎖定商家 USDT，使用者下單後保留該數量，完成時轉入使用者錢包。
  - 買幣：建立掛單時不鎖定；使用者下單時鎖定自己的 USDT，可用不足不可下單，完成時轉入商家錢包。
- 兩種訂單都由商家放行後才轉移額度。訂單狀態為待放行、已完成、已取消，沒有待付款與付款時限。
- 放行前使用者可取消，營運可強制取消；額度退回原處（賣幣回掛單、買幣回使用者可用）。

入金與出金：

- v1.0.0 不提供新台幣錢包，只有 USDT 錢包。
- 綠界只處理入金與出金；入金支援信用卡購買與帳戶匯款。
- 信用卡入金直接換成 USDT（沿用 [`wallet/deposit`](specs/wallet/deposit/spec.md)），帳戶匯款入金比照處理。
- 本版出金只做 USDT 鏈上提幣。

商家沒有新台幣結算。

設計稿的做法：放行時限與逾時提示保留，改自下單時起算；掛單仍顯示 NT$ 單價與金額作為報價。

待決定：

- 帳戶匯款入金的繳費期限。
- 商家是否也能以信用卡或帳戶匯款入金（設計稿的商戶後台只有鏈上充值）。

## 技術棧

| 層級 | 技術 |
|------|------|
| Backend | Go 1.27（見 `backend/go.mod`）, go-zero v1.10.1 (REST framework), uber-fx |
| Database | PostgreSQL (Neon cloud), go-zero sqlx, pgx v5 |
| Cache | Redis (分散式鎖、付款頁一次性連結等) |
| Message Queue | NATS JetStream |
| WebSocket | gorilla/websocket v1.5.3 |
| App (Mobile) | React Native 0.85, Expo SDK 56, React 19, TypeScript 6, Redux/Saga |
| Web（營運後台、商戶後台） | React 19, MUI 9, Vite 8, JSX, Redux Toolkit/Saga；共用程式在 `frontend/pkg/console-web` |
| Auth | JWT（App、Backend、Merchant 各自獨立 secret）；商戶另有 TOTP 二次驗證 |
| 金流 | ECPay（充值：信用卡或 ATM 虛擬帳號；訂單付款通知） |
| 加密貨幣 | Tron（TRX/USDT），鏈上掃描 + 熱錢包出金 |

## 領域表

| Domain | 說明 | 主要 Spec 位置 |
|--------|------|---------------|
| core/order-lifecycle | 訂單狀態機（matched→paid→releasing→completed，以及 cancelled/timeout） | `specs/core/order-lifecycle/` |
| core/trade-lifecycle | 掛單（Listing）生命週期（active⇌paused→completed/cancelled） | `specs/core/trade-lifecycle/` |
| core/wallet | 錢包可用與鎖定額度、轉帳原子性 | `specs/core/wallet/` |
| order/posting | 掛單發布規則 | `specs/order/posting/` |
| order/matching | 訂單撮合邏輯 | `specs/order/matching/` |
| order/payment | 訂單綠界付款 | `specs/order/payment/` |
| wallet/deposit | 入金（綠界信用卡或 ATM / 加密貨幣鏈上） | `specs/wallet/deposit/` |
| wallet/withdrawal | 出金（法幣銀行轉帳 / 加密貨幣鏈上） | `specs/wallet/withdrawal/` |
| app/auth | App 手機號碼註冊與登入 | `specs/app/auth/` |
| app/kyc | 實名認證 | `specs/app/kyc/` |
| backend/admin-access | 後台管理員帳號與角色權限 | `specs/backend/admin-access/` |
| backend/merchant-access | 商家身分與營運開通 | `specs/backend/merchant-access/` |
| backend/member-order-suspension | 暫停與恢復使用者下單 | `specs/backend/member-order-suspension/` |
| backend/system-settings | 系統設定 | `specs/backend/system-settings/` |
| backend/exchange-rate | USDT／新台幣匯率同步 | `specs/backend/exchange-rate/` |
| backend/ops-overview-ledger | 營運總覽指標與帳務流水 | `specs/backend/ops-overview-ledger/` |

## 核心狀態機

### 訂單（Order）狀態
```
matched → paid → releasing → completed
matched → cancelled (取消或營運強制取消)
matched → timeout   (付款期限超過)
```

### 掛單（Listing）狀態
```
active ⇌ paused
active → completed (剩餘量為 0 且沒有進行中訂單)
active | paused → cancelled (下架)
```

### 法幣提領（FiatWithdrawal）狀態
```
pending → approved
        → rejected
```

### 加密貨幣出入金與法幣充值狀態
```
CryptoDeposit:  pending → confirmed / failed
CryptoWithdraw: pending_review → approved → sending → confirmed / failed
                pending_review → rejected
                (門檻內直接建立為 approved；broadcasting 僅限升級前資料)
FiatDeposit:    pending → paid / failed / expired
```

FiatDeposit 付款期限：建立後 30 分鐘。ATM 繳費期限 1 天（建立表單時送 `ExpireDate=1`），取號成功後付款期限延長為繳費期限加 60 分鐘（最長為取號當下加 3 天）；未取號或取號結果無效者 30 分鐘後逾期並移除鎖定。

## 架構約定

- **Clean Architecture**：handler（HTTP 層）→ service（商業邏輯）→ repository（資料存取）
- **Response 格式**：`{ code, message, data }`
- **分散式鎖**：Redis `AcquireLock`，操作錢包前必須持鎖
- **事務**：跨表操作使用 `sqlx.TransactCtx`
- **NATS subjects**：
  - `notify.admin.*`、`notify.buyer.*`、`notify.seller.*`（WebSocket 推播；core NATS 一般訂閱，每個副本都收到，推給本副本的連線；`notify.seller.*` 同時推 App 與商家後台）
  - `notify.user.*`（推送給單一 App 使用者，事件 `wallet.balance.changed`）
  - `order.timeout.check`（付款逾時檢查）
  - `notification.push`（App 推播；訂單狀態、充值入帳與提幣結果）
- **WebSocket**（與 REST 同埠）：
  - `/ws/app`：App 用戶端，per-userID 連線
  - `/ws/backend`：後台廣播，所有管理員共享
  - `/ws/merchant`：商家後台，以 `POST /merchant/ws-ticket` 取得的一次性票券連線，per-商家（`app_user_id`）連線

## 讀者指南

Spec 採用「現狀描述 + 不變式 + 邊界條件」格式。每份 spec 包含：
1. **狀態機** — 合法狀態與轉換觸發條件
2. **不變式** — 任何時刻必須成立的業務規則
3. **邊界條件** — 容易遺漏的角落案例
4. **API 摘要** — 相關 endpoint（非完整 OpenAPI，聚焦行為）

## Q&A 追蹤

| # | 問題 | 狀態 | 答案/決策 |
|---|------|------|-----------|
| 1 | 訂單付款期限超時後，由 job 自動取消還是用戶觸發？ | 已解答 | NATS `order.timeout.check` consumer 自動轉為 `timeout`，釋放鎖定資產 |
| 2 | 平台費用在哪個時間點扣除？ | 已解答 | 本版訂單不收手續費；提幣手續費由系統設定，於出金完成時扣除 |
| 3 | KYC 是否影響掛單或交易額度？ | 已解答 | 未通過實名者不可下單、充值、提幣（見 `specs/app/kyc/`） |
