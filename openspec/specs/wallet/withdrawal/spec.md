# 出金（Wallet Withdrawal）

> v1.0.0 沒有新台幣錢包，出金只做 USDT 鏈上提幣，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文描述現行行為。

## 子領域

| 渠道 | 幣種 | 處理方式 |
|------|------|---------|
| 法幣出金（銀行轉帳）| TWD | 後台人工審核，審核後手動轉帳 |
| 加密貨幣出金（Tron） | TRX / USDT | 自動批次廣播，TronWithdrawJob 執行 |

---

## 法幣出金（FiatWithdrawal）

### 狀態機

| 狀態 | 說明 |
|------|------|
| `pending` | 用戶申請，等待後台審核 |
| `approved` | 後台審核通過，已手動完成銀行轉帳 |
| `rejected` | 後台審核拒絕，TWD 餘額退還用戶 |

```
pending → approved  (後台 review action=approve)
pending → rejected  (後台 review action=reject，退還餘額)
```

### 不變式

1. **申請時扣除可用餘額**：用戶申請出金時即刻從 available_balance 扣除申請金額（凍結）。
2. **approved 不退款**：approved 後不可撤銷。
3. **rejected 退款**：rejected 時系統將申請金額退回 available_balance。
4. **用戶銀行帳號**：出金申請必須包含目標銀行帳號資訊（用戶自填），後台審核時可見。
5. **後台審核者標記**：approved/rejected 需記錄操作的後台帳號 ID（審計用）。
6. **App 不開放申請**：v1.0.0 只有 USDT 錢包，正式路由不註冊 `POST /app/wallets/fiat/withdraw`（帶有效 App JWT 呼叫回 404）。handler（含實名檢查：未通過回 HTTP 403、body `code` 為 `40303`，不鎖定餘額）保留但未掛載；後台審核端點不變。

### 邊界條件

**BC-1：用戶申請金額超過可用餘額**
- 規則：申請前驗證 available_balance >= amount，不足回傳 400 "insufficient balance"。

**BC-2：審核中用戶再次申請出金**
- 情境：第一筆 pending，用戶又發起第二筆。
- 規則：目前未限制（多筆 pending 並行）。可加入風控：每用戶同時最多 1 筆 pending（待討論）。

**BC-3：後台 approve 後銀行轉帳失敗**
- 情境：後台點擊 approve 後，實際銀行轉帳因帳號錯誤退票。
- 規則：目前系統不追蹤銀行轉帳結果，approve 為最終狀態。退票情況需人工處理（待補充流程）。

**BC-4：同一筆 fiat_withdrawal 被雙擊 approve**
- 情境：後台人員快速雙擊確認。
- 規則：review API 先查詢狀態，已非 `pending` 時回傳 400 "already reviewed"。

---

## 加密貨幣出金（CryptoWithdrawal）

### 狀態機

| 狀態 | 對外狀態（App／商戶） | 說明 |
|------|------|------|
| `pending_review` | `reviewing` | 數量超過自動通過門檻，等待後台審核；額度已鎖定 |
| `approved` | `processing` | 自動通過（`approval_mode=auto`）或人工通過（`approval_mode=manual`），等待出金程序處理 |
| `sending` | `processing` | 已認領；簽章後先寫入 tx_hash 與交易到期時間再廣播，等待固化收據 |
| `broadcasting` | `processing` | 僅升級前已認領的提幣（`approval_mode=legacy`），處理方式與 `sending` 相同 |
| `confirmed` | `completed` | 固化收據成功，鎖定額度已扣除 |
| `failed` | `failed` | 簽章前失敗、固化收據失敗，或交易確定過期未上鏈；全額解除鎖定 |
| `rejected` | `rejected` | 後台駁回；全額解除鎖定 |

```
（申請，數量 <= 門檻）直接建立為 approved（approval_mode=auto）
（申請，數量 >  門檻）pending_review
pending_review → approved   (後台通過，approval_mode=manual)
pending_review → rejected   (後台駁回，全額解除鎖定)
approved → sending          (條件式 UPDATE 認領，認領成功才呼叫鏈上 API)
sending|broadcasting → confirmed (固化收據 SUCCESS，扣除鎖定額度)
sending|broadcasting → failed    (簽章前失敗／固化收據失敗／過期且查無交易，全額解除鎖定)
```

### 欄位

| 欄位 | 說明 |
|------|------|
| `order_no` | 提幣訂單編號，`CW` + UTC 日期（YYYYMMDD）+ 12 位亂數，唯一，由資料庫產生 |
| `amount` | 申請數量（自可用額度鎖定的數量），最多 6 位小數 |
| `fee` | 申請當下的提幣手續費，建立後不隨系統設定變動；`fee >= 0` |
| `network_fee` | 申請當下的鏈上網路費，建立後不隨系統設定變動；`network_fee >= 0` 且 `fee + network_fee < amount`；改版前的既有列為 0 |
| `approval_mode` | `auto`、`manual`、`legacy`；`pending_review` 與 `rejected` 為 NULL |
| `reviewed_by`／`reviewed_at` | 人工審核的後台帳號與時間（取自登入身分） |
| `reject_reason` | 駁回原因，1 到 100 字 |

### 不變式

1. **申請時鎖定**：申請時即將 `amount` 自可用額度轉入鎖定額度。鎖定錢包列、讀取系統設定、檢查待審核筆數、建立提幣、鎖定額度在同一事務；任一步失敗則提幣與鎖定都不成立。
2. **數量驗證**：數量須為十進位正數、最多 6 位小數、不低於最低提幣數量 10，且大於手續費加網路費；儲存正規化後的值。
3. **手續費與網路費**：手續費與網路費取自系統設定 `withdraw_fee`、`withdraw_network_fee`，於鎖定錢包列後在同一事務讀取同一份設定，於申請時寫入提幣記錄。網路費自輸入數量內扣，鎖定總額仍為 `amount`。請求可帶 `expectedFee`，與目前手續費不同時回 409；`expectedNetworkFee` 必填，未帶、空白或無效回 400，與目前網路費不同時回 409；皆不建立提幣。
4. **自動通過門檻**：數量小於或等於系統設定 `withdraw_auto_approve_threshold` 時自動通過；超過時待審核。門檻以單筆數量判定。
5. **待審核上限**：每位用戶同時最多 3 筆 `pending_review`；已達上限時需審核的申請回 400，自動通過的申請不受限。並發申請以錢包列鎖序列化。
6. **審核**：通過與駁回以條件式 UPDATE（`WHERE status='pending_review'`）判定，只有一個請求成功，其餘回 409。駁回在同一事務中全額解除鎖定。鎖定順序為先提幣列、後錢包列。審核不發布 `notify.*` 事件。
7. **出金程序只處理已通過的提幣**：`pending_review`、`rejected` 不會被認領、不呼叫鏈上 API。
8. **鏈上送出數量**：鏈上轉出 `amount - fee - network_fee`，須為 0.000001 的正整數倍。
9. **完成時扣除**：固化收據成功時，鎖定額度減少 `amount`，寫入至多三筆流水：`crypto_withdraw`（`amount - fee - network_fee`）、`fee_deduct`（`fee`，為 0 時不寫）與 `network_fee_deduct`（`network_fee`，為 0 時不寫），皆帶 `ref_order_no=order_no` 與 `tx_hash`，`balance_after` 依序為扣除後的鎖定額度。同一事務內須滿足送出數量 + `fee` + `network_fee` = `amount`，不符時整筆回滾。
10. **失敗與駁回**：全額解除鎖定（含手續費與網路費），不寫 `fee_deduct`、`network_fee_deduct`；解除鎖定流水帶 `ref_order_no=order_no`。
11. **私鑰安全**：HotWalletPrivateKey 僅存於環境變數，不 commit 至 git，不寫入日誌。
12. **地址驗證**：目標地址必須是合法的 Tron 地址格式（以 T 開頭的 Base58Check 地址）。
13. **實名認證**：App 申請 USDT 提領（`POST /app/wallets/crypto/withdraw`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`，不鎖定額度（見 [`app/kyc`](../../app/kyc/spec.md)）。商家路由不受影響。
14. **簽章前驗證**：以解碼後的 `raw_data_hex`（實際被簽章的位元組）驗證：恰一個 TriggerSmartContract、轉出方為熱錢包、合約為設定的 USDT 合約、call data 為 `transfer(收款方, amount - fee - network_fee)`、不轉移 TRX 或其他代幣、fee_limit 不超過本機上限、expiration 晚於現在且不超過 10 分鐘、不含其他欄位；JSON `raw_data` 與解碼結果一致；`txID` 等於 sha256(`raw_data_hex`)。任一不符不簽章、不廣播、不寫 tx_hash，轉 `failed` 並全額解除鎖定。
15. **先持久化再廣播**：簽章後先寫入 tx_hash、tx_expiration；寫入失敗不廣播，記錄維持 `sending` 待人工確認。
16. **廣播錯誤**：寫入 tx_hash 後的任何廣播錯誤（逾時、非 2xx、非 JSON、result 為 false）一律維持 `sending`，不解除鎖定，由確認流程依鏈上結果決定。
17. **確認與失敗判定**：只依固化節點的交易收據。收據成功才扣除完成；收據失敗轉 `failed` 並全額解除鎖定；固化節點查無交易時，須同時滿足「現在已超過 expiration 加 5 分鐘」與「最新固化區塊時間晚於 expiration 至少 1 分鐘」（先取固化區塊再查交易）才轉 `failed` 並全額解除鎖定。任何查詢錯誤維持原狀。
18. **原子性與冪等**：扣除、解除鎖定與狀態轉換在同一事務，以條件式 UPDATE（`WHERE status IN ('sending','broadcasting')`）的異動筆數為唯一依據，重複觸發不重複扣除或解除鎖定。
19. **無 tx_hash 的 sending／broadcasting**：不自動扣除或解除鎖定，記錄錯誤待人工確認。
20. **對外欄位**：App 與商戶回應只含 `id`、`orderNo`、`amount`、`fee`、`networkFee`、`receiveAmount`（`amount - fee - networkFee`）、`toAddress`、`status`（對外狀態）、`rejectReason`、`txHash`、`createdAt`、`confirmedAt`；不含審核人、通過方式與交易到期時間。費用資訊不含自動通過門檻。

### 邊界條件

**BC-1：廣播後私鑰輪換**
- 情境：TronWithdrawJob 廣播交易後，熱錢包私鑰被更換。
- 規則：sending／broadcasting 狀態的交易由 TronWithdrawRunner 依 tx_hash 查詢固化收據確認，不依賴私鑰。

**BC-2：熱錢包 USDT 餘額不足**
- 情境：平台熱錢包餘額低於用戶提領金額。
- 規則：TronWithdrawJob 處理前驗證熱錢包餘額，不足時將 status→failed 並通知管理員補充熱錢包。

**BC-3：鏈上費用（TRX）不足**
- 情境：廣播 USDT 交易時需要消耗 TRX 作為手續費，熱錢包 TRX 不足。
- 規則：廣播前驗證 TRX 餘額，不足時暫停出金並告警。

---

## API 摘要

### 法幣出金申請（v1.0.0 未開放）
`POST /app/wallets/fiat/withdraw`

v1.0.0 只有 USDT 錢包，此路由未註冊，呼叫回 404；handler（`handlers/fiat_withdraw.go`）保留但未掛載。

### 加密貨幣出金費用資訊
`GET /app/wallets/crypto/withdraw-info`

回應：`{ currency: "USDT", network: "TRC20", fee: string, networkFee: string, minAmount: "10" }`；預估到帳 = 數量 - `fee` - `networkFee`

### 加密貨幣出金申請
`POST /app/wallets/crypto/withdraw`（商家：`POST /merchant/wallets/crypto/withdraw`，另需 TOTP）

請求：`{ amount: string, toAddress: string, expectedFee?: string, expectedNetworkFee: string }`
回應：提幣項目（`status` 為 `reviewing` 或 `processing`，含 `fee`、`networkFee`、`receiveAmount`）
錯誤：400（格式、小數位數、最低數量、數量不大於手續費加網路費、`expectedNetworkFee` 未帶或無效、待審核已達上限、可用額度不足）、403（未實名）、409（手續費或網路費已變更）

### 加密貨幣出金記錄
`GET /app/wallets/crypto/withdrawals?limit=&offset=`

回應：`{ list: 提幣項目[], total }`，新到舊

### 後台加密貨幣出金審核
`GET /backend/crypto-withdrawals?tab=&limit=&offset=`（錢包模組檢視權限）

- `tab`：`pending_review`（待審核）、`auto`（自動通過）、`processed`（已人工審核）、`all`（預設）
- `limit` 1 到 100（預設 20）
- 回應：`{ list, total }`，項目含 `networkFee`，另含 `userId`、`username`、內部 `status`、`approvalMode`、`reviewerName`、`reviewedAt`

`POST /backend/crypto-withdrawals/:id/approve`（錢包模組完整權限）
`POST /backend/crypto-withdrawals/:id/reject`（錢包模組完整權限），請求：`{ reason: string }`（1 到 100 字）

- 非 `pending_review` 回 409；不存在回 404

### 後台法幣出金審核
`PUT /backend/fiat-withdrawals/:id/review`

請求：`{ action: "approve" | "reject", reason: string }`
- approve：更新 status→approved
- reject：更新 status→rejected，退還 available_balance

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| App Logic | `backend/internal/logic/appwalletlogic.go` |
| Backend Logic | `backend/internal/logic/backendwithdrawlogic.go` |
| Tron Withdraw Runner | `backend/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw/withdraw_runner.go` |
| Model | `backend/internal/model/fiatwithdrawal.go`, `cryptowithdrawal.go` |
| Handler | `backend/internal/handler/backendwithdrawhandler.go` |
