# Redux DevTools（Expo 專案）導入說明

供 RN 骨架專案同步使用。內容來自 p2p-exchange-service 的 `frontend/app`，2026-12-10 驗證。

## 結論

- 使用 `redux-devtools-expo-dev-plugin`，介面開在瀏覽器，不需要重新建置原生 App。
- App 內的 Expo dev menu **不會**出現「Open Redux DevTools」。從終端機 Shift+M 或直接開網址進入。
- 正式版 bundle 不掛載 devtools。

## 驗證環境

| 項目 | 版本 |
|------|------|
| Expo SDK | 56 |
| React Native | 0.85.3 |
| @reduxjs/toolkit | 2.10 以上 |
| redux-devtools-expo-dev-plugin | 2.0.0 |

套件宣告的相依條件為 `expo >= 53`。

## 導入步驟

### 1. 安裝

```bash
yarn add redux-devtools-expo-dev-plugin@2.0.0
```

非 Expo 的 bare React Native 專案需先安裝並設定 `expo` 套件。

### 2. 掛到 store

#### Redux Toolkit（`configureStore`，本專案採用）

```ts
import { configureStore } from '@reduxjs/toolkit';
import devToolsEnhancer from 'redux-devtools-expo-dev-plugin';

export const store = configureStore({
  reducer: rootReducer,
  middleware: (getDefaultMiddleware) => getDefaultMiddleware().concat(sagaMiddleware),
  devTools: false,
  enhancers: (getDefaultEnhancers) =>
    __DEV__
      ? getDefaultEnhancers().concat(devToolsEnhancer())
      : getDefaultEnhancers(),
});
```

- `devTools: false` 關閉 RTK 內建的串接。
- `devToolsEnhancer()` 放在 enhancers 清單最後。
- 使用 redux-persist 時，`serializableCheck` 的忽略清單維持原本設定即可。

#### 舊版 `createStore`（本專案未實測）

骨架專案若使用 `createStore`，套件另外匯出 `composeWithDevTools`：

```ts
import { applyMiddleware, compose, createStore } from 'redux';
import { composeWithDevTools } from 'redux-devtools-expo-dev-plugin';

const composeEnhancers = __DEV__ ? composeWithDevTools : compose;

export const store = createStore(rootReducer, composeEnhancers(applyMiddleware(sagaMiddleware)));
```

使用 `configureStore` 的專案不需要改用 `composeWithDevTools`。

### 3. 開啟

1. `yarn ios` 或 `yarn android`
2. 在 dev server 終端機按 **Shift+M**，選 **Open redux-devtools-expo-dev-plugin**
3. 或直接開 `http://localhost:8081/_expo/plugins/redux-devtools-expo-dev-plugin/`（port 以 dev server 實際值為準）

## 驗收方式

1. 開啟 devtools 頁面，左側應出現 `@@INIT`，右側可展開 state tree。
2. 在 App 做一個會 dispatch 的操作（例如登入），左側即時出現對應 action。
3. 正式版檢查：

```bash
npx expo export -p ios --no-minify --no-bytecode --output-dir /tmp/prod-export
```

在產出的 JS 中，store 的 `enhancers` 應只剩 `getDefaultEnhancers()`。

## 本專案驗證結果

| 項目 | 結果 |
|------|------|
| iOS 模擬器（重新建置後） | 登入的 `auth/loginRequest`、`loginStart`、`loginSuccess` 出現在 devtools |
| Android 模擬器 | 同上 |
| Shift+M 清單 | 有 `Open redux-devtools-expo-dev-plugin` |
| iOS Expo dev menu | 沒有 Redux DevTools 選項 |
| production bundle（iOS） | `enhancers` 只剩 `getDefaultEnhancers()` |

## 常見誤解

| 說法 | 實際情況 |
|------|----------|
| dev menu 沒有選項代表沒裝好，需重建原生 App | 套件的 `expo-module.config.json` 只宣告 `platforms: ["devtools"]`，沒有原生程式碼；重建後 dev menu 一樣沒有選項 |
| dev menu 的 Open DevTools 就是 Redux DevTools | 那是 React Native DevTools |
| 需要自行處理正式版停用 | 套件在 `NODE_ENV === 'production'` 時回傳不做事的 enhancer；本專案另外以 `__DEV__` 判斷 |

## 注意事項

devtools 會顯示完整 state。本專案的 `auth` 內含 `accessToken`，開發時請使用測試帳號，分享畫面或匯出 action 紀錄前先確認內容。

## 啟用 CocoaPods 建置時的問題

非 UTF-8 語系的終端環境執行 `expo run:ios`，CocoaPods 會以 `Unicode Normalization not appropriate for ASCII-8BIT` 失敗。設定語系後即可：

```bash
LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 yarn ios
```
