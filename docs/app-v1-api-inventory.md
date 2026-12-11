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
