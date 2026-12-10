import { configureStore, combineReducers } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { persistStore, persistReducer, createTransform, FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER } from 'redux-persist'
import i18n from 'src/i18n'
import { setSetupRequiredHandler, setUnauthorizedHandler } from 'src/apis/index'
import authReducer, { setupRequired, signOut } from 'src/slices/authSlice'
import notificationReducer, { pushNotification } from 'console-web/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import storage from 'console-web/store/storage'

const sagaMiddleware = createSagaMiddleware()

// 送出中與「須輸入驗證碼」只屬於當次登入畫面，不保存，避免重新整理後按鈕永遠停用
const dropTransientAuth = createTransform(
  (auth) => ({ ...auth, submitting: false, totpRequired: false }),
  (auth) => ({ ...auth, submitting: false, totpRequired: false }),
  { whitelist: ['auth'] },
)

const persistConfig = {
  key: 'p2p-exchange-merchant',
  storage,
  whitelist: ['auth'],
  transforms: [dropTransientAuth],
}

const rootReducer = combineReducers({
  auth: authReducer,
  notification: notificationReducer,
})

const persistedReducer = persistReducer(persistConfig, rootReducer)

const store = configureStore({
  reducer: persistedReducer,
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware({
      serializableCheck: {
        ignoredActions: [FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER],
      },
    }).concat(sagaMiddleware),
})

sagaMiddleware.run(rootSaga)

// 後端以 401 拒絕目前 token（逾期、停權、被重設）時登出；並行多個 401 只處理第一個
const handleUnauthorized = () => {
  if (!store.getState().auth.isAuth) return
  store.dispatch(signOut())
  store.dispatch(pushNotification({ type: 'warning', message: i18n.t('login.sessionExpired') }))
}

setUnauthorizedHandler(handleUnauthorized)

// 403 code 40302：尚未完成首次設定，由 ProtectedRoute 導向設定頁
const handleSetupRequired = () => {
  if (!store.getState().auth.isAuth) return
  store.dispatch(setupRequired())
}

setSetupRequiredHandler(handleSetupRequired)

export const persistor = persistStore(store)
export default store
