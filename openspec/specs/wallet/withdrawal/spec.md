# 出金（Wallet Withdrawal）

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
6. **實名認證**：App 申請法幣提領（`POST /app/wallets/fiat/withdraw`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`，不鎖定餘額（見 [`app/kyc`](../../app/kyc/spec.md)）。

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

| 狀態 | 說明 |
|------|------|
| `pending` | 用戶申請，等待 TronWithdrawRunner 處理 |
| `broadcasting` | 已認領；簽章後先寫入 tx_hash 與交易到期時間再廣播，等待固化收據 |
| `confirmed` | 固化收據成功，凍結餘額已扣除 |
| `failed` | 簽章前失敗、固化收據失敗，或交易確定過期未上鏈；凍結餘額已解凍 |

```
pending → broadcasting   (條件式 UPDATE 認領，認領成功才呼叫鏈上 API)
broadcasting → confirmed (固化收據 SUCCESS，扣除凍結餘額)
broadcasting → failed    (簽章前失敗／固化收據失敗／過期且查無交易，解凍)
```

### 不變式

1. **申請時凍結**：用戶申請時即刻將金額自 available_balance 轉入 frozen_balance（預防雙重提領）。
2. **私鑰安全**：HotWalletPrivateKey 僅存於環境變數，不 commit 至 git，不寫入日誌。
3. **手續費預留**：出金金額需包含鏈上手續費或系統另外收取手續費（待確認）。
4. **地址驗證**：目標地址必須是合法的 Tron 地址格式（以 T 開頭的 Base58 地址）。
5. **實名認證**：App 申請 USDT 提領（`POST /app/wallets/crypto/withdraw`）須已通過實名，否則回 HTTP 403、body `code` 為 `40303`，不鎖定餘額（見 [`app/kyc`](../../app/kyc/spec.md)）。商家路由不受影響。
6. **簽章前驗證**：以解碼後的 `raw_data_hex`（實際被簽章的位元組）驗證：恰一個 TriggerSmartContract、轉出方為熱錢包、合約為設定的 USDT 合約、call data 為 `transfer(收款方, 金額)`、不轉移 TRX 或其他代幣、fee_limit 不超過本機上限、expiration 晚於現在且不超過 10 分鐘、不含其他欄位；JSON `raw_data` 與解碼結果一致；`txID` 等於 sha256(`raw_data_hex`)。任一不符不簽章、不廣播、不寫 tx_hash，轉 `failed` 並解凍。
7. **先持久化再廣播**：簽章後先寫入 tx_hash、tx_expiration；寫入失敗不廣播，記錄維持 `broadcasting` 待人工確認。
8. **廣播錯誤**：寫入 tx_hash 後的任何廣播錯誤（逾時、非 2xx、非 JSON、result 為 false）一律維持 `broadcasting`，不解凍，由確認流程依鏈上結果決定。
9. **確認與失敗判定**：只依固化節點的交易收據。收據成功才扣款完成；收據失敗轉 `failed` 並解凍；固化節點查無交易時，須同時滿足「現在已超過 expiration 加 5 分鐘」與「最新固化區塊時間晚於 expiration 至少 1 分鐘」（先取固化區塊再查交易）才轉 `failed` 並解凍。任何查詢錯誤維持原狀。
10. **原子性與冪等**：扣款、解凍與狀態轉換在同一事務，以條件式 UPDATE（`WHERE status='broadcasting'`）的異動筆數為唯一依據，重複觸發不重複扣款或解凍。
11. **無 tx_hash 的 broadcasting**：不自動扣款或解凍，記錄錯誤待人工確認。

### 邊界條件

**BC-1：廣播後私鑰輪換**
- 情境：TronWithdrawJob 廣播交易後，熱錢包私鑰被更換。
- 規則：broadcasting 狀態的交易由 TronWithdrawRunner 依 tx_hash 查詢固化收據確認，不依賴私鑰。

**BC-2：熱錢包 USDT 餘額不足**
- 情境：平台熱錢包餘額低於用戶提領金額。
- 規則：TronWithdrawJob 處理前驗證熱錢包餘額，不足時將 status→failed 並通知管理員補充熱錢包。

**BC-3：鏈上費用（TRX）不足**
- 情境：廣播 USDT 交易時需要消耗 TRX 作為手續費，熱錢包 TRX 不足。
- 規則：廣播前驗證 TRX 餘額，不足時暫停出金並告警。

---

## API 摘要

### 法幣出金申請
`POST /app/wallets/fiat/withdraw`

請求：`{ amount: string, currency: "TWD", bankCode: string, bankAccount: string, accountName: string }`
回應：FiatWithdrawal 記錄（status=pending）

### 加密貨幣出金申請
`POST /app/wallets/crypto/withdraw`

請求：`{ currency: "USDT", amount: string, toAddress: string }`
回應：CryptoWithdrawal 記錄（status=pending）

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
