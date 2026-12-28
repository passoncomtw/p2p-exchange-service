@AGENTS.md

# 通知系統架構

## 設計原則

統一使用 Redux 通知佇列管理所有 API 成功/失敗訊息，不在 component 層直接呼叫 `Alert.alert`。

## 核心元件

- **`notificationSlice`** (`src/navigation/store/slices/notificationSlice.ts`)
  - 維護 `queue: Notification[]`，FIFO 佇列
  - `pushNotification({ type, message, title? })` — 加入通知
  - `popNotification()` — 消耗第一則通知
  - 不持久化（不在 redux-persist whitelist）

- **`NotificationHandler`** (`src/components/NotificationHandler.tsx`)
  - 掛載於 `AppInner`（Provider 內、PersistGate 內）
  - 監聽 `queue[0]`，出現新通知時呼叫 `Alert.alert`
  - 使用者點擊確認後 dispatch `popNotification()`

## Saga 整合

| 觸發來源 | 處理方式 |
|---------|---------|
| 所有 `*Failure` action | `errorSaga` 統一 dispatch `pushNotification({ type: 'error', message })`，不處理登出 |
| 各 saga 成功路徑 | 各自 dispatch `pushNotification({ type: 'success', message })` |
| 相同錯誤尚未確認 | `errorSaga` 不重複推送，斷線時多份資料同時失敗只顯示一次 |
| 登入過期（非登入、註冊請求的 401） | `httpClient` 攔截器 dispatch `logoutRequest({ sessionExpired: true })`，由 `logoutSaga` 提示一次；上述兩者不重複通知 |

## 使用規範

1. **不要在 component 呼叫 `Alert.alert` 顯示 API 回應**
2. 保留以下情況使用 `Alert.alert`：
   - 需要使用者確認的操作（如：取消掛單確認）
   - 帶有導航按鈕的提示（如：尚未新增收款帳戶）
   - input validation（如：金額格式錯誤）
3. API 成功/失敗訊息一律透過 `pushNotification` 進入佇列

```ts
// 正確：在 saga 的成功路徑裡
yield put(pushNotification({ type: 'success', message: '掛單建立成功' }))
// 正確：失敗只 dispatch *Failure，由 errorSaga 通知
yield put(createOrderFailure(handleSagaError(error, '下單失敗')))
```

# 資料流

所有 API 一律走「畫面 -> action -> saga -> API -> reducer」，`screens`、`hooks`、`components` 不得直接呼叫 `*Api`。

- 畫面以 `useFocusReload` 在取得焦點時 dispatch `*Request`，以 `useRealtimeReload` 接即時更新，資料從 store 讀取。
- 讀取用 `sagas/requestHelpers.ts` 的 `fetchResource`，狀態用 `slices/resource.ts` 的 `Resource`；詳情類以 id 為 key 存放，並以 `takeLatestBy` 監聽。
- 會變更資料的操作用 `takeLeading` 防止重複送出；`takeLatest` 只取消 saga，已送出的請求不會收回。逾時不自動重送。
- 成功後的導頁放 `src/navigation/navigationActions.ts`，只有使用者仍停留在送出操作的畫面才導頁。
- 限額、費用與格式檢查放 `src/rules/` 的純函式，畫面與測試共用。
- 實名送審的身分證字號與照片不得寫入 state 或 log；DevTools 由 `devToolsSanitizer.ts` 過濾。

# 登入狀態保存

- token 只存 SecureStore（`src/pkg/secureStorage`，web 版只存記憶體），不得寫入 AsyncStorage；redux-persist 只保存 `auth.user` 與 `auth.expireIn`。
- 啟動時由 `src/navigation/store/session.ts` 還原，SecureStore 的 token 綁定 userId，與已保存的 user 不符即視為未登入。
- 登出時 `rootReducer` 會重置通知以外的所有 slice；存放使用者資料的 watcher 須在 `sagas/index.ts` 以 `restartOnLogout` 執行。
