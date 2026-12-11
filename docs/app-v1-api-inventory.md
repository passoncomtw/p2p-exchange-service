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
