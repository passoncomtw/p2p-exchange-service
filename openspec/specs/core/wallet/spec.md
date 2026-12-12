# 錢包核心（Wallet Core）

> v1.0.0 只有 USDT 錢包，不提供新台幣錢包，見 [`project.md`](../../../project.md)「v1.0.0 範圍決定」。本文提到新台幣錢包之處為現行行為。

## 狀態機

錢包無「狀態」欄位，但餘額在任意時刻分為兩個部分：

```
total_balance = available_balance + frozen_balance
```

本版只有「可用額度」與「鎖定額度」兩類：`available_balance` 為可用，`frozen_balance` 為鎖定（沿用欄位名，不另設凍結額度）。

### 餘額操作類型

| 操作 | available | frozen | 說明 |
|------|-----------|--------|------|
| Freeze（鎖定） | - amount | + amount | 建立賣幣掛單（掛單總量）、吃買幣掛單（訂單數量）、提領申請 |
| Unfreeze（解除鎖定） | + amount | - amount | 下架賣幣掛單（剩餘可購）、已下架掛單的訂單取消或逾時、買幣掛單的訂單取消或逾時、提領駁回 |
| TransferIn（轉入） | + amount | 0 | 買方收到加密貨幣 |
| TransferOut（轉出） | - amount | 0 | 直接扣除可用餘額（平台出金） |
| FreezeAndTransfer（凍結→轉移） | seller: 0, buyer: +amount | seller: -amount | Escrow release：凍結直接轉至買方 |
| Deposit（入金） | + amount | 0 | 鏈上確認後增加可用餘額 |
| Withdraw（出金） | - amount | 0 | 提領請求凍結可用餘額（待確認） |

---

## 不變式

1. **非負約束**：任何時刻 `available_balance >= 0` 且 `frozen_balance >= 0`。
   應用層以條件式 UPDATE（`available_balance >= amount` / `frozen_balance >= amount`）加影響列數檢查守住每一次扣減，
   資料庫另以 migration 008 的 `wallets_balances_non_negative` CHECK 約束兜底。所有異動金額必須為正數且不超過 18 位小數。
2. **凍結不超過可用**：Freeze 操作前必須驗證 `available_balance >= amount`。
3. **原子性**：跨用戶的 Freeze/Transfer 操作必須在同一 TransactCtx 內完成，防止部分成功。
4. **分散式鎖**：任何修改 wallet 的操作（Freeze/Unfreeze/Transfer）必須先 AcquireLock（per user per currency）。多用戶操作按固定順序鎖定（小 ID 先鎖）防止死鎖。
5. **帳本一致性**：每次 wallet 變動必須同步寫入 wallet_ledger 表，ledger 總和應等於 wallet 當前餘額（審計用）。
6. **幣種隔離**：不同幣種的錢包完全獨立，不共享餘額或鎖。
7. **流水來源**：鎖定相關流水以「type + ref_order_no」分辨來源；充值（信用卡或 ATM）另有專用流水類型（不使用 freeze / unfreeze，
   也不經 Freeze／Unfreeze 方法，因為充值鎖定不從可用額度轉入、移除時也不退回可用）：

   | 來源 | type | ref_order_no |
   |------|------|--------------|
   | 賣幣掛單建立、下架 | freeze / unfreeze | `L{listingID}` |
   | 訂單（吃買幣掛單的鎖定、取消或逾時的解除鎖定、放行） | freeze / unfreeze / transfer_out / transfer_in | 訂單編號 orderNo |
   | 法幣提領申請、駁回 | freeze / unfreeze | NULL |
   | USDT 提幣申請、駁回或失敗 | freeze / unfreeze | 提幣訂單編號 `CW...` |
   | USDT 提幣完成 | crypto_withdraw（`amount - fee - network_fee`）／fee_deduct（`fee`，為 0 時不寫）／network_fee_deduct（`network_fee`，為 0 時不寫） | 提幣訂單編號 `CW...`，另帶 `tx_hash` |
   | 充值建立（鎖定 +L，只增加 frozen_balance） | fiat_dep_lock | 充值訂單編號 merchant_trade_no |
   | 充值結案或逾期（移除鎖定 −L，只減少 frozen_balance，不退回可用） | fiat_dep_release | 充值訂單編號 merchant_trade_no |
   | 充值入帳（可用 +min(C, L)） | fiat_dep_credit | 充值訂單編號 merchant_trade_no |

   ATM 取號通知只延長付款期限，不產生流水、不異動錢包。充值的 USDT 沒有鏈上支撐：鎖定與入帳皆為增發（與手動入金相同），平台須自行確保鏈上準備足以支應提幣。
   完整規則見 [`wallet/deposit`](../../wallet/deposit/spec.md)。

---

## 邊界條件

### BC-1：Freeze 時 available_balance 不足
- 情境：賣方 USDT 餘額為 100，嘗試吃單 150 USDT。
- 規則：Freeze 前 SELECT wallet FOR UPDATE 確認餘額，不足則回傳 `insufficient balance` 錯誤，拒絕建立訂單。

### BC-2：同時兩筆訂單鎖定同一用戶錢包（死鎖風險）
- 情境：用戶 A 與用戶 B 互相吃對方的掛單，兩個 goroutine 同時嘗試以相反順序鎖定錢包。
- 規則：當需要同時持有兩個用戶的鎖時，一律以 userID 升序獲取（小 ID 先）。目前 confirm 邏輯：先鎖 sellerID 再鎖 buyerID（若有此需求需補充保證順序）。

### BC-3：鏈上入金金額精度（Tron USDT）
- 情境：Tron USDT 以 6 位小數計算，後端以 Decimal string 儲存。
- 規則：`amount` 欄位統一以 `NUMERIC(30,8)` 儲存，禁止使用 float64 進行金額計算。

### BC-4：AcquireLock 逾時後資料庫已完成更新
- 情境：lock 等待 10 秒超時，但 goroutine A 已完成 DB 更新卻尚未釋放鎖。
- 規則：AcquireLock 使用 Redis SET NX 加 TTL，鎖本身有過期機制；lock 釋放後由 defer unlock() 執行。逾時回傳錯誤讓呼叫方重試。

### BC-5：TransferInTx 中賣方 frozen 不足（資料不一致）
- 情境：frozen_balance 已在先前操作中異常扣除，confirm 時 frozen 不足以轉移。
- 規則：TransferInTx 以條件式 UPDATE（`frozen_balance >= amount`）先扣賣方鎖定額度，成功後才入帳買方；
  不足時回傳 400 `insufficient frozen balance`，呼叫端整筆交易回滾（訂單維持原狀態）。UnfreezeInTx 採相同守衛。

### BC-6：法幣出金申請後加密貨幣出金同時提出
- 情境：用戶同時申請 TWD 提領與 USDT 提領。
- 規則：兩者操作不同幣種的餘額，各自加鎖互不干擾。但 available_balance 需各自足夠。

---

## API 摘要

### 查詢錢包列表
`GET /app/wallets`

- 回傳用戶所有幣種的錢包（available + frozen）

### 查詢帳本
`GET /app/wallets/:currency/ledgers`

- 回傳指定幣種的交易明細（入金/出金/凍結/解凍/轉帳）

### 加密貨幣入金資訊
`GET /app/wallets/crypto/deposit-info`

- 回傳用戶的鏈上收款地址（Tron TRX/USDT）

### 加密貨幣出金
`POST /app/wallets/crypto/withdraw`

- 前置條件：available_balance >= amount（手續費與網路費內含於 amount，鏈上送出 `amount - fee - network_fee`）
- 副作用：鎖定 amount 並建立 CryptoWithdrawal 記錄；自動通過或審核通過後由 TronWithdrawRunner 處理（見 [`wallet/withdrawal`](../../wallet/withdrawal/spec.md)）

### 法幣入金（ECPay）
`POST /app/wallets/fiat/deposit`

- 建立 FiatDeposit 記錄，回傳 ECPay 付款連結；Webhook 確認後增加餘額

### 法幣出金（銀行轉帳，v1.0.0 未開放）
`POST /app/wallets/fiat/withdraw`

- v1.0.0 只有 USDT 錢包，此路由未註冊，呼叫回 404（見 [`wallet/withdrawal`](../../wallet/withdrawal/spec.md)）

---

## 相關檔案

| 層級 | 路徑 |
|------|------|
| Model | `backend/internal/model/wallet.go` |
| Ledger Model | `backend/internal/model/walletledger.go` |
| Freeze/Unfreeze/Transfer | `backend/cmd/v1-p2p-exchange-service/internal/repository/wallet/repository.go: FreezeInTx / UnfreezeInTx / TransferInTx` |
| 非負約束 | `backend/migrations/008_wallet_non_negative.sql` |
| Lock Key | `backend/internal/model/model.go: WalletLockKey` |
| Tron Scanner | `backend/internal/job/tron_scanner_job.go` |
| Tron Withdraw | `backend/internal/job/tron_withdraw_job.go` |
| ECPay Webhook | `backend/internal/handler/webhookhandler.go` |
