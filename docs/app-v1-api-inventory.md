# App 各頁面 API 盤點

比對基準：設計稿 `Main.dc.html`、`AppLogin.dc.html`。後端路徑省略前綴 `backend/cmd/v1-p2p-exchange-service/internal/`。

比對方式：iOS 模擬器（iPhone 17 Pro，402 x 874）搭配本機假伺服器，設計稿以相同尺寸渲染。未連接真實後端。設計稿固定 390 x 844 且沒有系統狀態列，寬度差與安全區域不列為差異。

## 登入（login）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `POST /app/auth/login` | 存在 `server/server.go:95-99`，handler `server/handlers/login.go:36` | 足夠。request `username`、`password`（`interfaces/app/auth_request.go:6`）；response `access_token`、`expireIn`、`user{id,account,name}`（`interfaces/app/auth_response.go:3-15`） |

缺少的 API：無。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 手機欄位可輸入非手機格式的帳號名，使用一般鍵盤；設計稿只收 10 碼數字、電話鍵盤 | 既有帳號（帳號名）仍須能登入，後端以格式判斷比對方式（`interfaces/app/auth_request.go:3-5`）。驗證行為不變更 |
| 登入失敗以系統提示框顯示後端訊息，按鈕有載入中狀態；設計稿沒有這兩個狀態 | 沿用既有 API 錯誤處理（通知佇列） |
| 佔位字顏色為 `#9AA1A9`，設計稿渲染為瀏覽器預設灰 | 設計稿未指定佔位字顏色 |

模擬器實看：預設畫面、手機號碼錯誤訊息。未實看：載入中。

## 註冊（register）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `POST /app/auth/register` | 存在 `server/server.go:101-105`，handler `server/handlers/register.go:37` | 足夠。request `phone`、`password`、`agreedTerms`（`interfaces/app/auth_request.go:12`） |
| `POST /app/auth/login`（註冊成功後自動登入） | 存在 `server/server.go:95-99` | 足夠 |

缺少的 API：無服務條款、隱私權政策內容的 API 或頁面；`server/app_routes.go` 沒有相關路由。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 「服務條款」「隱私權政策」只有連結樣式，點了不開啟 | 條款內容尚未提供；設計稿的 `href="#"` 也沒有目的頁 |
| 手機欄位不會濾掉非數字與截斷 10 碼 | 現行驗證接受 `+886` 與空白、連字號格式，輸入處理不變更 |
| 核取方塊為自繪（圓角 6、邊框 `#9AA1A9`）；設計稿是瀏覽器原生核取方塊 | 原生外觀依平台而異 |

模擬器實看：預設畫面、手機號碼錯誤訊息。未實看：密碼與條款的錯誤訊息、載入中、後端錯誤提示框、註冊成功流程。

## 共用：Demo 標示列、子頁頂列、底部導覽

不呼叫 API。尺寸、顏色、字級、圖示與設計稿一致，本輪未改程式。

| 差異 | 原因 |
|------|------|
| 第一個分頁名稱為「掛單」，結果頁按鈕為「回到掛單」；設計稿為「市場」「回到市場」 | commit `340ac1e`（市場分頁名稱改為掛單）刻意修改，與設計稿衝突，待使用者決定 |
| 底部導覽下方留白為裝置安全區域 34，設計稿為 22 | 避開 Home 指示條 |
| 文字行高依 iOS 字型度量，區塊高度與瀏覽器渲染有 1 至 3 的累積差 | 字型度量差異 |

## 市場：購買分頁（market）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/listings?limit=` | 存在 `server/app_routes.go:31`，`service/listing/service.go:305` | 足夠。使用 `id`、`userId`、`price`、`remainingAmount`、`minOrderFiat`、`maxOrderFiat`、`merchantName`、`completedOrders`（`interfaces/app/listing_response.go:36`） |
| `GET /ws/app`（訂單狀態變更時重新載入） | 存在 `server/server.go:134-138` | 足夠 |

缺少的 API：無。回應不排除本人掛單，App 以 `userId` 自行過濾。

本輪未改程式。與設計稿仍不同之處（另見共用差異）：

| 差異 | 原因 |
|------|------|
| App 另有載入中、無掛單文字、下拉更新、滿 20 筆時的「載入更多」 | 實際串接所需狀態，設計稿未繪 |

模擬器實看：有掛單的列表第一屏。未實看：捲動到底、載入中、空清單、載入更多。

## 市場：出售分頁（market-sell）

畫面全部使用示意資料（`frontend/app/src/apis/sellListingsApi.ts`），不呼叫後端掛單 API。

| 需要的 API | 後端 | 缺什麼 |
|------------|------|--------|
| 商家買幣掛單列表（回應欄位同 `MarketListingItem`） | 不存在 | `GET /app/listings` 忽略 `type`，只回 `type='sell'`（`repository/listing/repository.go:115-118`、`server/handlers/listing.go` 的 List 說明）；下單交易也只接受 sell（`service/order/service.go:242-245`） |

本輪未改程式。與設計稿仍不同之處：同「共用」與購買分頁。

模擬器實看：列表第一屏。未實看：捲動到底。

## 下單：購買（detail）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/listings/:id` | 存在 `server/app_routes.go:33`，`service/listing/service.go:329` | 足夠（`interfaces/app/listing_response.go:36`） |
| `GET /app/orders?role=buyer&limit=100`（判斷進行中訂單與今日取消次數） | 存在 `server/app_routes.go:36` | 不足：沒有取消人欄位。後端只計本人取消或付款逾時（`service/order/service.go:256-275`），App 會把對方取消的訂單也算入 |
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |
| `GET /app/system-settings` | 存在 `server/app_routes.go:21` | 不足：沒有放行時限欄位。畫面「放行時限」目前顯示的是 `paymentTimeLimitMinutes`（買家付款時限，`interfaces/app/system_settings.go`） |
| `POST /app/orders` `{listingId, fiatAmount}` | 存在 `server/app_routes.go:35`，`interfaces/app/order_request.go:5` | 足夠建立訂單。後續付款見「等待放行」 |

缺少的 API／欄位：放行時限分鐘數、訂單取消人（或後端直接回今日取消次數）。

另記：`system-settings` 已回 `maxDailyCancellations`、`maxActiveOrders`，App 仍寫死 3 次與 1 筆。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 金額鍵盤為整數數字鍵盤；非整數時顯示「請輸入整數金額（新台幣元）」，設計稿為小數鍵盤與「請輸入有效金額」 | 後端只收正整數（`interfaces/app/order_request.go:7`），驗證不變更 |
| 掛單已下架時另顯示「此掛單已無法下單」 | 實際狀態，設計稿未繪 |
| 送出後有載入中狀態、成功與失敗提示框 | 實際 API 呼叫 |

模擬器實看：初始、低於下限、最大金額、未通過實名。未實看：進行中訂單、取消達 3 次、超過上限、掛單下架、載入失敗。

## 下單：出售（detail-sell）

掛單為示意資料；「下單出售」只開啟示意訂單畫面並顯示提示框，不呼叫 `POST /app/orders`、不鎖定餘額。

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/wallets`（可用 USDT） | 存在 `server/app_routes.go:18` | 足夠，使用 `availableBalance`（`interfaces/app/wallet.go:13`） |
| `GET /app/orders`、`GET /app/kyc`、`GET /app/system-settings` | 同購買下單 | 同購買下單 |
| 取得單一商家買幣掛單 | 不存在 | 同「市場：出售分頁」 |
| 以買幣掛單建立出售訂單（鎖定賣方 USDT） | 路由 `POST /app/orders` 存在，但不接受 buy 掛單 | `service/order/service.go:242-245` 只接受 `type='sell'` |

本輪未改程式（版面修改與購買下單共用，見上一節）。與設計稿仍不同之處：下單後多一個「出售功能尚未開放」提示框（示意用，刻意保留）；其餘同購買下單。

模擬器實看：初始畫面。未實看：可用餘額不足、超過可出售上限。

## 訂單列表：進行中（orders）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/orders?role=buyer&limit=`、`GET /app/orders?role=seller&limit=` | 存在 `server/app_routes.go:36`，`service/order/service.go:371` | 大致足夠（`interfaces/app/order_response.go` 的 `OrderItem`）。缺商家名稱；`status` 只能帶單一值（`order_request.go:16`），分頁籤由 App 端過濾已取回的資料 |
| `GET /app/listings/:id`（補商家名稱，每個不同掛單一次） | 存在 `server/app_routes.go:33`，`service/listing/service.go:329`，不限掛單狀態 | 足夠但需逐筆呼叫 |
| `GET /ws/app` | 存在 `server/server.go:134-138` | 足夠 |

缺少的欄位：`OrderItem.merchantName`；可依狀態群組（進行中、已完成、已取消）分頁查詢。

本輪未改程式。與設計稿仍不同之處（另見共用差異）：

| 差異 | 原因 |
|------|------|
| App 另有載入中、下拉更新、「載入更多」 | 實際串接所需狀態，設計稿未繪 |

模擬器實看：一筆待商家放行訂單、空清單。未實看：載入更多、載入中、出售方進行中訂單。

## 訂單列表：已完成（orders-done）

API 同「進行中」。已完成訂單的數量使用 `releasedAmount`，欄位足夠。畫面時間顯示 `createdAt`。

缺少的 API／欄位：同「進行中」。

本輪未改程式。與設計稿仍不同之處：同「進行中」。

模擬器實看：購買與出售各一筆。未實看：`releasedAmount` 為 null。

## 訂單列表：已取消（orders-closed）

API 同「進行中」。`cancelled` 與 `timeout` 併在此分頁。

缺少的 API／欄位：同「進行中」。

本輪未改程式。與設計稿仍不同之處：同「進行中」。

模擬器實看：購買與出售各一筆已取消。未實看：`timeout` 訂單。

## 等待放行：購買（waiting）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/orders/:id` | 存在 `server/app_routes.go:37`，回傳 `OrderItem` | 缺商家名稱。`releaseDeadline` 只在訂單轉為 `paid` 後有值 |
| `GET /app/listings/:id`（商家名稱） | 存在 `server/app_routes.go:33` | 足夠 |
| `PUT /app/orders/:id/cancel` `{reason}` | 存在 `server/app_routes.go:40`，`service/order/service.go:578` | 足夠，App 送空字串 |
| `GET /ws/app` | 存在 `server/server.go:134-138` | 足夠 |
| `PUT /app/orders/:id/pay`、`POST /app/orders/:id/payment` | 存在 `server/app_routes.go:38`、`41-42` | App 沒有呼叫（設計稿沒有付款步驟） |

流程缺口：App 建立的訂單停在 `matched`。商家放行 `PUT /merchant/orders/:id/confirm`（`server/merchant_routes.go:52`）要求訂單為 `paid`（`service/order/service.go` 的 Confirm），因此依目前 App 流程商家無法放行。需決定：App 加入付款步驟，或後端讓錢包交易訂單可由 `matched` 直接放行。本輪只改前端畫面，未變更行為。

缺少的欄位：`OrderItem.merchantName`、放行時限分鐘數（App 目前以付款時限推算顯示分鐘數）。

本輪未改程式。與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 沒有「原型操作」兩顆按鈕 | 設計稿原型控制項，非產品功能 |
| 取消前多一個確認框，取消後多一個成功提示 | 真實寫入，保留既有行為 |
| 狀態非 `matched` 時不顯示取消按鈕 | 後端只允許 `matched` 取消 |
| 倒數以 `releaseDeadline`，沒有時用 `paymentDeadline` | 後端欄位限制 |

模擬器實看：倒數中、已超過時限、取消確認框、取消成功。未實看：`paid`／`releasing` 狀態、取消失敗、載入失敗。

## 等待放行：出售（waiting-sell）

示意訂單，不呼叫任何訂單 API；「取消訂單」只改變畫面狀態。訂單編號顯示「示意訂單」。

缺少的 API：商家買幣掛單、出售訂單建立與鎖定賣方 USDT（見「下單：出售」）。後端的出售方訂單放行是由賣方執行（`service/order/service.go` 的 Confirm 以 `order.SellerID` 檢查），使用者出售給商家時「商家確認並放行」沒有對應端點。

本輪未改程式。與設計稿仍不同之處：沒有「原型操作」按鈕；取消前有確認框；訂單編號為示意文字。

模擬器實看：倒數中。未實看：已超過時限。

## 訂單完成（done）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/orders/:id` | 存在 `server/app_routes.go:37` | `releasedAmount`、`totalAmount`、`totalFee`、`orderNo` 足夠；缺商家名稱 |
| `GET /app/listings/:id`（商家名稱） | 存在 `server/app_routes.go:33` | 足夠 |

缺少的 API／欄位：`OrderItem.merchantName`。依「等待放行」所述流程缺口，App 建立的訂單目前走不到此畫面。

本輪未改程式。與設計稿仍不同之處：無版面差異（另見共用差異的行高與安全區域）。

模擬器實看：購買完成、出售完成（資料為假伺服器的歷史訂單）。未實看：由等待放行即時轉為完成。

## 訂單取消結果（closed）

API 同「訂單完成」，另有 `PUT /app/orders/:id/cancel`（`server/app_routes.go:40`）。欄位足夠，缺商家名稱。

本輪未改程式。與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 按鈕文字「回到掛單」，設計稿為「回到市場」 | 見共用差異，待使用者決定 |

`timeout` 訂單與已取消顯示相同標題（`constants/orderStatus.ts`）。

模擬器實看：購買取消、出售取消。未實看：`timeout`。

## 錢包（wallet）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/wallets` | 存在 `server/app_routes.go:18` | 可用與鎖定總額足夠（`interfaces/app/wallet.go` 的 `WalletItem`）；沒有鎖定明細 |
| `GET /app/wallets/USDT/ledgers?limit=&offset=` | 存在 `server/app_routes.go:19` | 缺商家名稱，App 以訂單編號對應 |
| `GET /app/wallets/crypto/withdrawals`、`/crypto/deposits`、`/fiat/deposits` | 存在 `server/app_routes.go:29`、`26`、`24` | 足夠組出各筆紀錄 |
| `GET /app/orders`、`GET /app/listings/:id` | 存在 `server/app_routes.go:36`、`33` | 用於商家名稱與出售訂單鎖定 |

缺少的欄位：錢包鎖定明細（提幣審核中、出售訂單鎖定、充值待入帳）。目前由 App 加總各清單已取回的前 30 筆（可載入更多），筆數超過時小計會少算。

程式修改：幣別選單寬度改為 140。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 幣別選單為自製展開清單，設計稿為瀏覽器原生選單 | React Native 沒有原生下拉元件 |
| 提幣紀錄標題顯示地址首尾各 4 碼，設計稿為佔位文字 | 實際資料 |
| App 另有下拉更新、「尚無紀錄」、「載入更多」 | 實際串接所需狀態 |

模擬器實看：一般狀態、有未入帳充值、幣別選單展開。未實看：尚無紀錄、載入更多。

## 提幣（withdraw）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |
| `GET /app/wallets` | 存在 `server/app_routes.go:18` | 足夠 |
| `GET /app/wallets/crypto/withdraw-info` | 存在 `server/app_routes.go:27` | 缺自動通過門檻（後端有 `WithdrawAutoApproveThreshold`，`service/crypto_withdraw/service.go:142`，回應未帶） |
| `POST /app/wallets/crypto/withdraw` `{toAddress, amount, expectedFee, expectedNetworkFee}` | 存在 `server/app_routes.go:28` | 足夠（`interfaces/app/crypto_withdraw.go`）；`expectedNetworkFee` 必填（B5），App 尚未送出 |

缺少的欄位：自動通過門檻金額。

程式修改：地址與數量輸入框高度改為 50。送出請求未變更。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 平台手續費顯示後端回傳的固定金額；鏈上網路費顯示「平台負擔」；預估到帳為數量減手續費。設計稿為費率與依實際扣網路費 | App 畫面尚未依 B5 更新。後端自 B5 起：到帳 = 數量 − 平台手續費 − 網路費，網路費為系統設定的固定金額，由 `withdraw-info` 的 `networkFee` 提供（`interfaces/app/crypto_withdraw.go` 註解與 `service/crypto_withdraw/service.go`） |
| 門檻說明為「小額」，設計稿有門檻金額 | 回應沒有門檻欄位 |
| 送出前多一個確認框 | 真實寫入，保留既有行為 |
| 地址、數量的檢查訊息較多（小數位、最低數量、須大於手續費） | 對應後端驗證 |

模擬器實看：初始、超過可用餘額、地址格式錯誤、可送出、確認框、送出成功。未實看：手續費變更（409）、未通過實名、載入失敗。

## 充值：鏈上轉入（deposit）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |
| `GET /app/wallets/crypto/deposit-info` | 存在 `server/app_routes.go:25` | 足夠（`interfaces/app/crypto_deposit.go`） |

缺少的 API：無。

程式修改：地址標籤固定為「TRC20 充值地址」。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 顯示實際 QR Code 與地址，設計稿為佔位框與佔位文字 | 實際資料 |
| 沒有「原型操作：模擬入帳」按鈕 | 設計稿原型控制項 |
| 後端回覆需要 memo 時，多顯示 Memo、複製 Memo 與提醒 | 缺少 memo 會無法入帳，以後端為準 |

模擬器實看：專屬地址、複製後文字。未實看：需要 memo、載入中、取得地址失敗、未通過實名。

## 充值：信用卡（deposit-card）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |
| `GET /app/exchange-rate` | 存在 `server/app_routes.go:20` | 足夠（`interfaces/app/exchange_rate.go`） |
| `POST /app/wallets/fiat/deposit` `{amount}` | 存在 `server/app_routes.go:23` | 足夠（`interfaces/app/fiat_deposit.go`） |

缺少的 API：無。

另記：`GET /app/system-settings` 已回信用卡充值上下限，App 仍寫死 100 與 50,000。

程式修改：金額輸入框高度改為 50。建立訂單請求未變更。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 標籤為「匯率」，設計稿為「匯率（示意）」 | 顯示的是後端實際匯率 |
| 匯率不可用時顯示暫停訊息並停用按鈕 | 後端狀態，設計稿未繪 |

模擬器實看：空白、輸入 3250。未實看：金額超出範圍、匯率不可用、建立失敗。

## 充值：帳戶匯款（deposit-bank）

示意流程：「建立充值訂單」只顯示提示並開啟示意訂單畫面，不呼叫建立 API。匯率仍取自 `GET /app/exchange-rate`。

| 需要的 API | 後端 | 缺什麼 |
|------------|------|--------|
| 建立 ATM 虛擬帳號充值訂單 | 不存在 | `POST /app/wallets/fiat/deposit` 只建立信用卡訂單（`service/fiat_deposit/service.go` 的 `checkoutFields` 固定 `ChoosePaymentCredit`） |

本輪未改程式（金額框高度修改與信用卡共用，見上一節）。與設計稿仍不同之處：同信用卡充值；送出後多一個示意提示框。

模擬器實看：已輸入金額的畫面。未實看：其他狀態。

## 充值訂單（topup）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/wallets/fiat/deposits?limit=100` | 存在 `server/app_routes.go:24` | 欄位足夠（`interfaces/app/fiat_deposit.go`）；沒有單筆查詢，App 取最近 100 筆後以 id 比對 |
| `GET /pay/ecpay/deposit/:token`（付款頁） | 存在 `server/handlers/payment_page.go:89` | 由建立訂單回應的 `paymentUrl` 提供，一次性、5 分鐘內有效 |

缺少的 API：單筆充值訂單查詢；重新取得付款頁連結。

本輪未改程式。與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 付款頁開啟過一次後，隱藏「前往綠界付款」並顯示說明 | 後端付款頁連結只能開啟一次 |
| 沒有「等待付款結果」狀態 | 後端狀態只有 pending、paid、failed、expired |
| 沒有單筆查詢時顯示載入或「無法取得充值訂單」 | 實際串接所需狀態 |

模擬器實看：待付款、開啟付款頁（本機假頁面）、關閉後狀態。未實看：充值未完成（failed、expired）、查詢失敗。

## 綠界信用卡付款頁（topup-ecpay）

第三方頁面，App 不繪製。App 以 `expo-web-browser` 的 `openBrowserAsync(paymentUrl)` 開啟後端付款頁（`GET /pay/ecpay/deposit/:token`，`server/handlers/payment_page.go:89`），該頁自動以 POST 表單送往綠界（`ChoosePayment=Credit`，`service/fiat_deposit/service.go:298`）。

缺少的 API：無。

與設計稿不同：設計稿的付款頁（商店、商品、卡號欄位、確認付款）為示意，實際畫面由綠界提供；App 端是系統的應用程式內瀏覽器，關閉鈕與工具列由 iOS 提供。付款結果以綠界通知後端為準。

模擬器實看：開啟本機假付款頁與關閉返回。未實看：真實綠界頁面。

## 綠界 3D 驗證頁（topup-otp）

第三方頁面（綠界與發卡銀行提供），App 不繪製，也沒有可控制的部分。

缺少的 API：無。未實看：真實 3D 驗證頁。

## 綠界 ATM 取號頁（topup-atm）

第三方頁面，App 不繪製。目前後端的充值付款頁只送信用卡（`service/fiat_deposit/service.go:298`），帳戶匯款不會開啟綠界，App 直接進示意訂單畫面（下一節）。

缺少的 API：以 ATM 建立充值訂單並開啟綠界取號頁。未實看：真實 ATM 取號頁。

## ATM 虛擬帳號訂單（topup-bank）

示意畫面，不呼叫任何寫入 API；虛擬帳號欄位為佔位文字。

| 需要的 API | 後端 | 缺什麼 |
|------------|------|--------|
| 查詢 ATM 充值訂單 | `GET /app/wallets/fiat/deposits` 存在 `server/app_routes.go:24` | `FiatDepositItem` 沒有銀行代碼、虛擬帳號欄位（`interfaces/app/fiat_deposit.go`）；繳費期限只有訂單的 `expiresAt` |

本輪未改程式。與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 訂單編號顯示「示意訂單」 | 沒有真的建立訂單 |
| 沒有「模擬綠界回調」兩個按鈕 | 設計稿原型控制項 |

模擬器實看：示意提示框、全頁捲動、「返回錢包」按鈕。未實看：複製按鈕按下後文字。

## 充值成功（topup-done）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/wallets/fiat/deposits?limit=100` | 存在 `server/app_routes.go:24` | 足夠（`status`、`paidAmount`、`creditedUsdt`） |

缺少的 API：單筆充值訂單查詢（同「充值訂單」）。

本輪未改程式，畫面與設計稿一致。另記：從資金紀錄的已完成充值無法點入此頁。

模擬器實看：待付款下拉更新後轉為充值成功。未實看：其他狀態。

## 我的（me）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |
| 手機號碼 | 取自登入回應保存的帳號，未另呼叫 API | 足夠 |

缺少的 API：無。登出只清除 App 端 token。

本輪未改程式。與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 沒有「原型：重設為未實名」按鈕 | 設計稿原型控制項 |
| 登出前有確認框 | 保留既有行為 |

模擬器實看：已通過實名的畫面。未實看：其他實名狀態的標籤、登出確認框。

## 實名檢查（kyc）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠（`status`、`rejectReason`） |
| `POST /app/kyc` `{name, idNumber, frontPhoto, backPhoto}` | 存在，另行註冊 `server/kyc_submit_route.go:22`、`server/server.go:78` | 足夠（`interfaces/app/kyc.go`） |

缺少的 API：無。

程式修改：姓名與身分證字號改為標籤與輸入框間距 10、輸入框高 52；身分證字號不用等寬字型。送審請求與驗證未變更。

與設計稿仍不同之處：

| 差異 | 原因 |
|------|------|
| 選擇照片會先開選單（測試圖片、拍照、相簿、取消） | 保留既有行為 |
| 身分證字號驗證為首位數字 1 或 2 且檢查碼正確，設計稿只檢查格式 | 與後端規則相同 |
| 已通過時按鈕為「回到掛單」，設計稿為「回到市場」 | 沿用 App 分頁名稱「掛單」 |

模擬器實看：未送出、格式錯誤訊息、照片選單、已選照片、可送出、送出成功、已通過（按鈕「回到掛單」）。未實看：拍照與相簿、送出失敗。

## 實名審核中（kyc-review）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠 |

缺少的 API：無。本輪未改程式。與設計稿不同：沒有「模擬後台審核」兩個按鈕（設計稿原型控制項）。

模擬器實看：送審後的審核中畫面。

## 實名已駁回（kyc-rejected）

| API | 後端 | 欄位是否足夠 |
|-----|------|--------------|
| `GET /app/kyc` | 存在 `server/app_routes.go:22` | 足夠（`rejectReason`） |
| `POST /app/kyc` | 同「實名檢查」 | 足夠 |

缺少的 API：無。本輪未另改程式（表單修改見「實名檢查」）。畫面與設計稿一致，駁回原因為後端回傳文字。

模擬器實看：已駁回的初始畫面。未實看：重新送出。

## 畫面以外的呼叫

| API | 後端 | 欄位是否足夠 | 使用處 |
|-----|------|--------------|--------|
| `PUT /app/profile/push-token` | 存在 `server/app_routes.go:14`，handler `server/handlers/profile.go:22` | 足夠。request `token`（`interfaces/app/profile_request.go:5`） | 登入後註冊推播（`src/hooks/usePushNotifications.ts:43`） |
| `GET /app/wallets/crypto/deposits` | 存在 `server/app_routes.go:26`，handler `server/handlers/crypto_deposit.go:56` | App 帶 `limit`、`offset` | 錢包（`src/navigation/screens/WalletScreen/index.tsx:36`） |

## API 缺口總表

### 缺少的路由或能力

| 缺口 | 現況 | 使用頁面 |
|------|------|----------|
| 商家買幣掛單列表與單筆查詢 | `GET /app/listings` 只回 `type='sell'`（`repository/listing/repository.go:115-118`） | market-sell、detail-sell |
| 以買幣掛單建立出售訂單並鎖定賣方 USDT | `POST /app/orders` 只接受 sell 掛單（`service/order/service.go:242-245`） | detail-sell、waiting-sell |
| 使用者出售給商家時由商家放行 | Confirm 以 `order.SellerID` 檢查（`service/order/service.go`），此情境賣方是使用者 | waiting-sell |
| 服務條款、隱私權政策內容 | `server/app_routes.go` 無相關路由 | register |

### 現有路由缺的欄位

| 路由 | 缺的欄位 | 使用頁面 |
|------|----------|----------|
| `GET /app/wallets/crypto/withdraw-info`（response） | 自動通過門檻金額 | withdraw |

### 已補的欄位（B3）

| 路由 | 補上的欄位 | 使用頁面 |
|------|------------|----------|
| `GET /app/orders`、`GET /app/orders/:id`（response） | 每筆 `merchantName`：掛單擁有者的商家名稱，非商家為空字串 | orders、orders-done、orders-closed、waiting、done、closed |
| `GET /app/orders`（response） | 頂層 `cancelledToday`：本人今日取消次數，與下單每日取消上限的計算相同 | detail、detail-sell |
| `GET /app/orders`（request） | `status` 接受逗號分隔多值（matched、paid、releasing、completed、cancelled、timeout），其他值回 400 | orders、orders-done、orders-closed |
| `GET /app/system-settings`（response） | `releaseTimeoutMinutes` | detail、detail-sell、waiting |
| `GET /app/wallets`（response） | 每筆 `withdrawLocked`、`orderLocked`、`depositLocked`，USDT 三者合計等於 `frozenBalance`，其他幣別為 `"0"` | wallet |
| `GET /app/wallets/:currency/ledgers`（response） | 每筆 `merchantName`：訂單流水的掛單擁有者商家名稱，其他流水為空字串 | wallet |

### 已補的路由與欄位（B4）

| 路由 | 補上的能力或欄位 | 使用頁面 |
|------|------------------|----------|
| `GET /app/wallets/fiat/deposits/:id` | 單筆充值訂單查詢，只回本人；不存在與非本人同為 404 | topup、topup-done、topup-bank |
| `POST /app/wallets/fiat/deposits/:id/payment-url` | 重取付款頁連結：只限付款頁從未開啟過、待付款且未逾期的訂單（開啟過回 409）；實名檢查同建單；每人 10 分鐘最多 5 次 | topup |
| `POST /app/wallets/fiat/deposit`（request、response） | request `method`（空值或 `credit` 為信用卡、`atm` 為 ATM）；response `paymentMethod`。ATM 繳費期限 1 天，取號後付款期限延長 | deposit-bank、topup-atm |
| `GET /app/wallets/fiat/deposits`、`GET /app/wallets/fiat/deposits/:id`（response） | 每筆 `paymentMethod`、`bankCode`、`virtualAccount`、`paymentExpireAt`（ATM 取號後才有值） | topup-bank |

### 已補的欄位（B5 提幣網路費）

網路費自使用者輸入的數量內扣：鎖定總額 = 輸入數量，鏈上送出 = 數量 − 平台手續費 − 網路費；駁回、出金失敗或逾時全額退回。

| 路由 | 補上的欄位 | 使用頁面 |
|------|------------|----------|
| `GET /app/wallets/crypto/withdraw-info`（response） | `networkFee`：目前的鏈上網路費（固定金額）；`minAmount` 含手續費與網路費；仍不含自動通過門檻 | withdraw |
| `POST /app/wallets/crypto/withdraw`（request） | `expectedNetworkFee` 必填：未帶、空白或無效回 400，與目前網路費不同回 409，不建立提幣 | withdraw |
| `POST /app/wallets/crypto/withdraw`、`GET /app/wallets/crypto/withdrawals`（response） | 每筆 `networkFee`（建立時保存在單上）；`receiveAmount` = `amount` − `fee` − `networkFee` | withdraw、wallet |
| `GET /app/wallets/:currency/ledgers`（response） | 流水類型新增 `network_fee_deduct`（提幣完成時自鎖定扣除網路費，與 `crypto_withdraw`、`fee_deduct` 同一提幣單號） | wallet |

### 流程缺口（路由存在）

App 建立的訂單停在 `matched`，商家放行 `PUT /merchant/orders/:id/confirm`（`server/merchant_routes.go:52`）要求 `paid`，而 App 沒有呼叫 `PUT /app/orders/:id/pay` 或 `POST /app/orders/:id/payment`。需決定 App 加付款步驟，或後端允許錢包交易訂單由 `matched` 直接放行。影響 waiting、done。

### 後端已提供、App 尚未使用

| 欄位 | App 現況 | 使用頁面 |
|------|----------|----------|
| `maxDailyCancellations`、`maxActiveOrders` | 寫死 3 次與 1 筆 | detail、detail-sell |
| `cardDepositMinFiat`、`cardDepositMaxFiat` | 寫死 100 與 50,000 | deposit-card、deposit-bank |
