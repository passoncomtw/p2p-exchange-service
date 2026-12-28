# P2P Exchange v1 端對端測試（#50）

本文件說明 v1 的端對端驗證：哪些範圍由自動化測試涵蓋、如何在本機執行，以及必須在 Tron Nile 測試網與綠界測試站手動驗證的步驟與結果紀錄。

原則：

- 一般自動化測試（`go test`）使用真實的 PostgreSQL 與 Redis，Tron 與綠界由 repo 內的假伺服器取代，不連任何外部服務；連線外部測試環境的測試另以手動或排程的工作流程執行。
- 手動驗證只使用 Tron Nile 測試網、綠界測試站與測試資料，不使用真實款項、真實卡號或主網資產。
- 文件與紀錄不寫入任何金鑰、密碼、私鑰、完整卡號或個資；環境值以 `<...>` 佔位。

---

## 1. 自動化對照表

跨層旅程為 `backend/cmd/v1-p2p-exchange-service/internal/server/e2e_journey_integration_test.go` 的 `TestE2EJourney`：在同一個暫存資料庫上依序執行 12 個步驟，每個步驟後檢查資金守恆（見 1.2）。各範圍既有的單元與整合測試保留，下表一併列出。

### 1.1 範圍對照

| 範圍 | 既有測試（深入情境、並發、邊界） | 旅程步驟（跨層串接） |
|------|-----------------------------------|----------------------|
| 註冊登入 | `service/auth`：`TestIntegrationPhoneRegisterAndLogin`、`TestIntegrationRegisterRejectsInvalidInput`、`TestIntegrationConcurrentRegisterSamePhone`、`TestIntegrationLoginThrottle` | 01：註冊、重複號碼 409、未同意條款 400、錯誤密碼 401、登入取得同一帳號 |
| 實名：送審、後台通過與駁回、未通過時下單與充值與提幣被拒絕 | `server`：`TestKYCIntegrationRestrictionsAndReview`、`TestKYCIntegrationKeyUnset`、`TestDepositInfoIntegration`、`TestCryptoWithdrawAppRoutes` | 03：未送審、待審、被駁回三種狀態下，下單、充值地址、信用卡充值、法幣提領、USDT 提幣全部 403 且無任何資料與餘額異動；通過後狀態為 approved |
| 商家開通與掛單 | `server`：`TestMerchantBusinessIsolation`、`TestMerchantListingLifecycleRoutes`、`TestMerchantSinglePaymentMethod`；`service/walletflow`：`TestCreateSellListing`、merchant listing 系列 | 02：後台開通、首次登入改密碼與二次驗證、建立收款方式與掛單，掛單額度鎖定在商家錢包 |
| 使用者下單 | `service/walletflow`：`TestPlaceOrder`、`TestFiatOrderConversion`、`TestFiatOrderRejections`；`server`：`TestOrderPaymentAccessAndChannel` | 04、05、06、07、08：以註冊的帳號下單，掛單剩餘量與商家鎖定同步變動 |
| 綠界付款回調（含重複回調） | `server`：`TestOrderNotifyRequiresVerifiedConfirmedPayment`、`TestOrderNotifyRacesWithTimeoutAndCancel`、`TestOrderPaymentAnomalies`、`TestPaymentPage*` | 04：足額付款，同一通知重送 3 次只轉換一次、無異常；05：少付 299 元；07：逾時後付款只記一筆異常 |
| 商家放行 | `server`：`TestAppAndMerchantConfirmReleaseOnce`、`TestConcurrentConfirmReleasesOnce`、`TestManualPayReleaseDeadlineAndMerchantFields` | 04、05、08：商家端放行，重複放行被拒絕且只放行一次 |
| 取消與付款逾時 | `server`：`TestForceCancelMatchedOrder`、`TestForceCancelRaces`；`service/walletflow`：`TestCancelAndTimeoutActiveListing`、`TestRepeatConfirmAndCancel` | 06：買方取消，額度退回掛單；07：付款逾時轉 timeout，額度退回掛單 |
| 放行逾時催辦 | `server`：`TestReleaseDeadlineFromECPayPayment`、`TestRemindAndOverdueRelease` | 08：放行期限已過進入逾時分頁與總覽計數，客服催辦、冷卻期內再催辦 409、財務角色 403，放行後離開逾時 |
| 金額：訂單金額、實付金額、依實付換算、少付退回掛單 | `server`：`TestUnderpaidOrderPartialRelease`、`TestFullOverAndManualRelease`、`TestSecondPaymentAfterUnderpaymentIsLate`、`TestLastUnderpaidOrderKeepsListingOpen`、`TestUnreleasableAmountStaysMatched`；`service/walletflow`：`TestFiatOrderReleaseConserves` | 04：300 元足額，放行 10 USDT；05：實付 299 元，放行 9.966666666666666666、退回 0.033333333333333334 到掛單 |
| 信用卡充值：建單鎖定、回調轉可用、重複回調不重複入帳 | `server`：`TestFiatDepositCreate`、`TestFiatDepositSettlement`、`TestFiatDepositConcurrentCallbacks`、`TestFiatDepositExpiry`、`TestFiatDepositRejectsUnverifiedCallbacks`、`TestFiatDepositLockedNotSpendable` | 09：建單鎖定 31.25 USDT，付款通知重送 3 次只入帳一次，鎖定轉為可用，流水為鎖定、入帳、解除各一筆 |
| 鏈上充值 | `service/crypto_deposit`：scanner 與 address scan 系列、`TestDepositAddress*`；`server`：`TestBackendCryptoDepositList` | 10：取得專屬地址，假 Tron 節點出現轉入，掃描程序入帳；連續多輪掃描不重複入帳；帳本帶有鏈上交易雜湊並可由充值紀錄追溯；後台充值列表可見 |
| 提幣：審核、鏈上確認、帳本追溯 | `service/crypto_withdraw`：`TestWithdrawDB*`、review 系列；`server`：`TestCryptoWithdrawAppRoutes`、`TestCryptoWithdrawBackendReview` | 11：超過自動通過門檻的提幣進入待審，客服無權限、財務通過、另一筆駁回並全額退回；出金程序認領、廣播一次、取得確認後扣除；送出數量為申請額減手續費，兩筆流水（送出、手續費）都帶同一個鏈上交易雜湊，後台提幣列表與帳務流水可查到 |
| 即時推播 | `service/notification`、`pkg/ws`、`server/handlers`：事件轉送與連線管理的單元測試 | 12：訂單狀態變更經真實 NATS JetStream 與正式的事件消費者，送達買方與賣方的 `/ws/app` 與後台的 `/ws/backend`（見 1.3） |

### 1.2 資金守恆檢查

旅程在每個步驟之後執行 `assertConserved`，涵蓋整個暫存資料庫的 USDT：

- 每個錢包的可用額度等於加項流水的合計，鎖定額度等於鎖定類流水的合計，且皆不為負。
- 全站可用加鎖定加已扣除（提幣與手續費離開平台的合計），等於入帳類流水合計（手動入金、鏈上充值、信用卡入帳與鎖定）。
- 內部轉帳的轉出與轉入互相抵銷。
- 已扣除的合計等於已確認提幣的申請額合計。

另外對商家與買方的錢包呼叫 `assertFrozenAccounted`：鎖定額度必須等於進行中掛單剩餘量、進行中訂單、未結案提幣與待付款充值鎖定的合計。

### 1.3 即時推播步驟的執行條件

步驟 12 需要啟用 JetStream 的 NATS，位址由環境變數 `TEST_NATS_URL` 提供。未設定時只有步驟 12 明確略過（測試輸出為 `SKIP`，訊息為 `TEST_NATS_URL not set`），其餘步驟照常執行。

有設定時，測試會：

- 若 NATS 已有涵蓋 `notify.admin.order` 的 stream（正式名稱 `P2P_NOTIFY`）就沿用；沒有就建立一個臨時 stream，測試結束時刪除。
- 使用本次測試專屬名稱的 durable consumer，結束時刪除，不影響其他訂閱者。
- 驗證三張訂單：足額訂單與少付訂單的買方、賣方與後台皆收到 `matched`、`paid`、`completed`；取消的訂單皆收到 `matched`、`cancelled`。

### 1.4 自動化不涵蓋的部分

| 項目 | 原因 | 處理 |
|------|------|------|
| 真實 Tron Nile 節點的行為（出塊延遲、確認數、手續費資源、節點限流） | `go test` 使用假節點，只驗證本服務對節點回應的處理 | 讀鏈與入帳由 `nile-deposit-test` 工作流程驗證（見 2.5），其餘見第 3 節 |
| 綠界測試站的付款頁、3D 驗證與實際回調 | 自動化使用假綠界，只驗證簽章、查詢與入帳邏輯 | 見第 4 節 |
| App、營運後台、商戶後台的畫面 | 範圍僅限後端與 API；`e2e/` 目前只有登入相關的 Playwright 與 Maestro 腳本，不涵蓋下列畫面 | 見第 5 節 |

---

## 2. 如何執行自動化測試

### 2.1 依賴

| 依賴 | 用途 | 備註 |
|------|------|------|
| PostgreSQL | 暫存資料庫 | 測試會用 `TEST_DATABASE_DSN` 連線另建暫存資料庫並在結束時刪除；該連線的帳號須有建立資料庫的權限 |
| Redis | 付款頁連結、登入節流 | 拋棄式即可 |
| NATS（含 JetStream） | 步驟 12 | 選用；不要使用其他專案或正式環境的 NATS |

三者都請使用拋棄式的本機容器，不要指向 Neon 或任何共用環境。

### 2.2 準備資料庫

部分既有測試（商家整合測試、auth 整合測試）直接使用 `TEST_DATABASE_DSN` 指向的資料庫，因此該資料庫須先套用全部 migration：

```bash
# 先建立一個空的資料庫（名稱自訂），再套用 migration
cd backend
DATABASE_URL='postgres://<user>:<password>@127.0.0.1:<port>/<db>?sslmode=disable' go run ./cmd/migrate
```

### 2.3 執行

```bash
cd backend

export TEST_DATABASE_DSN='postgres://<user>:<password>@127.0.0.1:<port>/<db>?sslmode=disable'
export BACKEND_ADMIN_IT_DSN="$TEST_DATABASE_DSN"
export TEST_REDIS_ADDR='127.0.0.1:<port>'
export TEST_NATS_URL='nats://127.0.0.1:<port>'   # 選用：不設定時只略過旅程的步驟 12

# 全部測試（序列執行，避免共用資料庫互相干擾）
go test -p 1 -count=1 -v ./...

# 只跑端對端旅程
go test -count=1 -v -run TestE2EJourney ./cmd/v1-p2p-exchange-service/internal/server/
```

環境變數：

| 變數 | 必填 | 說明 |
|------|------|------|
| `TEST_DATABASE_DSN` | 是 | PostgreSQL 連線字串（URL 格式）；未設定時整個旅程略過 |
| `BACKEND_ADMIN_IT_DSN` | 執行全部測試時需要 | 後台帳號整合測試使用，可與上者相同 |
| `TEST_REDIS_ADDR` | 是 | Redis 位址；未設定時旅程略過 |
| `TEST_NATS_URL` | 否 | 啟用 JetStream 的 NATS；設定後執行步驟 12 |

### 2.4 預期結果

- 旅程 12 個步驟全部 `PASS`；未設定 `TEST_NATS_URL` 時，步驟 12 為 `SKIP`，其餘 `PASS`。
- 全部測試設定齊全時，不應有任何 `SKIP` 與 `FAIL`。
- 任何一步失敗會停止旅程（後續步驟依賴前一步的資料），輸出會指出失敗的步驟與斷言。

### 2.5 Nile 真實節點的充值測試

`.github/workflows/nile-deposit-test.yml` 每週與手動觸發，不需要錢包或私鑰：從 Nile 上最近的 USDT 轉帳挑一個收款地址，以正式程式查詢轉入、驗證固化收據並入帳，再重跑一次確認不重複入帳。本機可連線 Nile 時也能執行：

```bash
cd backend
TEST_DATABASE_DSN=<dsn> go test -tags nile -count=1 -v -run '^TestNile' ./cmd/v1-p2p-exchange-service/internal/service/crypto_deposit/
```

它不涵蓋由錢包轉入本系統配發的地址，也不涵蓋 App 畫面，這兩項仍依 N-1 至 N-5 手動驗證。

---

## 3. 手動驗證：Tron Nile 測試網

前置條件：

- 測試環境已部署，後端的 `TRON_GRID_URL` 指向 Nile 測試節點（確認方式見 `RUNBOOK-v1.md` 第 8.2 節），熱錢包與充值擴充公鑰已由維運人員以 Secret 注入。
- 準備一個只用於測試網的錢包，持有 Nile 測試 TRX（支付手續費）與測試 USDT；取得方式依 Nile 測試網公告，不使用主網資產。
- 準備一個已通過實名的測試使用者（App）、一個財務角色與一個客服角色的後台帳號。

記錄欄位：日期、執行人、環境、鏈上交易雜湊（可貼測試網交易雜湊）；請勿記錄私鑰或助記詞。

| 編號 | 步驟 | 預期結果 | 結果（通過/失敗） | 備註 |
|------|------|----------|-------------------|------|
| N-1 | 測試使用者在 App 開啟充值頁，取得專屬充值地址並記下 | 回傳 Nile 測試網格式地址；再次開啟為同一個地址；未通過實名的使用者看不到地址（403） |  |  |
| N-2 | 從測試錢包轉入 10 USDT 到該地址 | 交易在測試網上成功；轉入前後使用者的可用額度未變 |  |  |
| N-3 | 等待掃描與確認（依 `ScanIntervalSeconds` 與確認數） | 達確認數後可用額度增加 10 USDT；App 充值紀錄出現一筆，狀態為已入帳 |  |  |
| N-4 | 開啟後台充值列表與帳務流水 | 充值列表有該筆，交易雜湊與 N-2 相同；帳務流水有一筆鏈上充值，關聯單號為該筆充值單號，交易雜湊相同 |  |  |
| N-5 | 等待至少兩輪掃描 | 可用額度不再增加；同一交易雜湊在充值列表與流水都只有一筆 |  |  |
| N-7 | 測試使用者在 App 申請提幣（金額小於自動通過門檻），收款地址為測試錢包 | 建立成功；可用額度減少申請額，鎖定額度增加同額；狀態為已通過或處理中 |  |  |
| N-8 | 等待出金程序廣播與確認 | 測試錢包收到申請額減手續費的 USDT；App 提幣紀錄顯示已完成並帶交易雜湊；鎖定額度歸零 |  |  |
| N-9 | 開啟後台帳務流水，以該提幣單號搜尋 | 兩筆流水（鏈上提幣、手續費）金額合計為申請額，交易雜湊相同並與測試網交易一致 |  |  |
| N-10 | 申請一筆超過自動通過門檻的提幣 | 狀態為待審核；額度已鎖定；出金程序不會廣播 |  |  |
| N-11 | 客服角色開啟後台提幣審核頁嘗試通過 | 被拒絕（權限不足） |  |  |
| N-12 | 財務角色通過該筆提幣，等待廣播與確認 | 流程同 N-8；後台提幣列表顯示通過人與交易雜湊 |  |  |
| N-13 | 再申請一筆超過門檻的提幣，由財務駁回並填寫原因 | 狀態為已駁回；鎖定額度全額退回可用；App 顯示駁回原因；沒有任何鏈上交易 |  |  |
| N-14 | 申請的金額大於可用額度 | 申請被拒絕，額度不變 |  |  |

---

## 4. 手動驗證：綠界測試站

前置條件：

- 測試環境的 `ECPAY_*` 設定指向綠界測試站（`payment-stage`），`ECPAY_PUBLIC_BASE_URL` 與回調網址可由綠界連入；`ECPAY_ALLOW_SIMULATED_PAID` 保持關閉（確認方式見 `RUNBOOK-v1.md` 第 8.2、8.3 節）。
- 使用綠界測試站公布的測試信用卡與測試 ATM 流程，不輸入任何真實卡號。
- 準備：已通過實名的買方帳號、已開通且有掛單的商家帳號、客服與財務後台帳號。

記錄欄位：日期、執行人、環境、訂單編號或充值單號（特店交易編號）。

### 4.1 信用卡充值

| 編號 | 步驟 | 預期結果 | 結果（通過/失敗） | 備註 |
|------|------|----------|-------------------|------|
| E-1 | 買方在 App 建立信用卡充值，金額 1,000 | 建單成功；可用額度不變，鎖定額度增加（依當時匯率換算）；顯示預估入帳數量與匯率 |  |  |
| E-2 | 開啟綠界測試付款頁，以測試信用卡付款成功 | 付款頁開啟的是綠界測試站網址；付款完成後返回 App |  |  |
| E-3 | 等待付款通知回調 | 充值狀態為已入帳；鎖定轉為可用，可用額度增加預估入帳數量；流水有鎖定、入帳、解除各一筆 |  |  |
| E-4 | 在綠界測試站後台重送同一筆付款通知（或等待綠界重送） | 額度不再增加；流水筆數不變 |  |  |
| E-5 | 建立一筆充值後不付款，等待付款期限 | 狀態轉為逾期或失敗；鎖定額度解除；可用額度不變 |  |  |
| E-6 | 建立一筆充值，在付款頁使用測試站的付款失敗情境 | 狀態為失敗；鎖定解除；沒有入帳 |  |  |
| E-7 | 後台開啟法幣充值列表 | 上列各筆狀態、金額、匯率、入帳數量與 App 顯示一致 |  |  |
| E-8 | 檢查模擬付款：在綠界測試站後台對一筆未付款訂單使用「模擬付款」 | 因 `ECPAY_ALLOW_SIMULATED_PAID` 關閉而不入帳，充值狀態與額度不變 |  |  |

### 4.2 訂單付款與放行

| 編號 | 步驟 | 預期結果 | 結果（通過/失敗） | 備註 |
|------|------|----------|-------------------|------|
| E-9 | 買方對商家掛單以 300 元下單，選擇信用卡或 ATM 並完成付款 | 訂單狀態轉為已付款；訂單詳情顯示實付 300 元與可放行數量；商家端看到待放行訂單 |  |  |
| E-10 | 綠界重送同一筆付款通知 | 訂單狀態與紀錄不變；沒有新增付款異常 |  |  |
| E-11 | 商家在商戶後台放行 | 訂單完成；買方可用額度增加放行數量；商家鎖定額度同步減少；重複點擊放行不會重複放行 |  |  |
| E-12 | 另開一筆訂單，付款金額少於訂單金額（綠界測試站若無法模擬部分金額，記錄為未驗證，不要改程式或資料來湊） | 訂單轉為已付款，實付金額與依實付換算的可放行數量正確；商家放行後，未放行的數量退回掛單 |  |  |
| E-13 | 另開一筆訂單，買方在 App 取消 | 訂單為已取消；額度退回掛單 |  |  |
| E-14 | 另開一筆訂單，不付款，等到付款期限 | 訂單為逾時；額度退回掛單 |  |  |
| E-15 | 逾時後才在綠界測試站完成該筆付款 | 訂單維持逾時；後台付款異常出現一筆逾時付款 |  |  |
| E-16 | 另開一筆訂單並付款，不放行，等到放行期限過後 | 後台訂單「放行逾時」分頁與總覽出現該筆 |  |  |
| E-17 | 客服在後台對該筆催辦；5 分鐘內再次催辦；財務角色嘗試催辦 | 第一次成功並記錄；冷卻期內被拒絕；財務角色被拒絕 |  |  |
| E-18 | 商家放行該筆逾時訂單 | 訂單完成並離開「放行逾時」 |  |  |

---

## 5. 手動驗證：畫面檢查（App 與兩個後台）

以第 3、4 節產生的資料檢查畫面與資料一致。每個畫面確認標示為 Demo、沒有未翻譯的文案、金額與狀態與資料庫或後台列表相同。

| 編號 | 畫面 | 檢查內容 | 結果（通過/失敗） | 備註 |
|------|------|----------|-------------------|------|
| U-1 | App：註冊與登入 | 手機號碼註冊、重複號碼的提示、未同意條款無法送出、錯誤密碼的提示 |  |  |
| U-2 | App：實名 | 送審、待審、被駁回（顯示原因）、通過四種狀態；未通過時下單、充值、提幣被拒絕並提示需要實名 |  |  |
| U-3 | App：充值 | 專屬地址與複製、掃碼；鏈上充值紀錄與狀態；信用卡充值的建單、鎖定顯示、付款頁開啟、結果提示 |  |  |
| U-4 | App：提幣 | 手續費與預估到帳、各狀態（待審核、處理中、已完成、已駁回）與駁回原因、交易雜湊 |  |  |
| U-5 | App：訂單 | 下單、付款、已付款、完成、取消、逾時的狀態與金額；少付時顯示實付與可放行數量 |  |  |
| U-6 | App：即時通知 | 另一端（商家放行、超級管理員強制取消）造成狀態變更時，App 不需重新整理即更新 |  |  |
| U-7 | 營運後台：實名審核 | 列表、詳情與證件照（查看會留下紀錄）、通過與駁回（原因必填） |  |  |
| U-8 | 營運後台：總覽 | 待審實名、待審提幣、放行逾時、異常付款等指標與列表一致 |  |  |
| U-9 | 營運後台：訂單 | 分頁（含放行逾時）、詳情不含敏感資料、催辦與強制取消的權限 |  |  |
| U-10 | 營運後台：提幣審核、充值列表、帳務流水 | 與第 3 節的資料一致；依角色顯示與可操作的項目 |  |  |
| U-11 | 營運後台：付款異常 | 逾時付款、金額不符、付款方式錯誤的列表 |  |  |
| U-12 | 營運後台：即時通知 | 訂單狀態變更時後台不需重新整理即更新 |  |  |
| U-13 | 商戶後台：開通與登入 | 首次登入改密碼與二次驗證、之後的登入 |  |  |
| U-14 | 商戶後台：掛單與訂單 | 建立與下架掛單、訂單列表、放行（需勾選確認）、放行逾時標示與催辦時間 |  |  |
| U-15 | 商戶後台：錢包 | 充值地址、提幣手續費與預估到帳、駁回原因、帳務流水分類篩選 |  |  |

---

## 6. 結果紀錄

| 項目 | 內容 |
|------|------|
| 執行日期 |  |
| 執行人 |  |
| 環境（網址與版本，不含金鑰） |  |
| 自動化結果（`go test` 的 PASS、SKIP、FAIL 數） |  |
| 第 3 節通過數 / 總數 |  |
| 第 4 節通過數 / 總數 |  |
| 第 5 節通過數 / 總數 |  |
| 失敗項目與處理（對應 issue 編號） |  |
