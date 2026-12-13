import { configureStore, combineReducers } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { persistStore, persistReducer, FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER } from 'redux-persist'
import i18n from 'src/i18n'
import { setForbiddenHandler, setUnauthorizedHandler } from 'src/apis/index'
import authReducer, { passwordChangeRequired, signOut } from 'src/slices/authSlice'
import notificationReducer, { pushNotification } from 'console-web/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import storage from 'console-web/store/storage'

const sagaMiddleware = createSagaMiddleware()

const persistConfig = {
  key: 'p2p-exchange-admin',
  storage,
  whitelist: ['auth'],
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

// 後端以 401 拒絕目前 token 時登出；並行多個 401 只處理第一個，其餘因 isAuth 已為 false 而略過
const handleUnauthorized = () => {
  if (!store.getState().auth.isAuth) return
  store.dispatch(signOut())
  store.dispatch(pushNotification({ type: 'warning', message: i18n.t('login.sessionExpired') }))
}

setUnauthorizedHandler(handleUnauthorized)

// 403：須改密碼時切換到改密碼頁（由 ProtectedRoute 導頁），其餘顯示無權限
const handleForbidden = ({ passwordChangeRequired: mustChange }) => {
  if (!store.getState().auth.isAuth) return
  if (mustChange) {
    store.dispatch(passwordChangeRequired())
    return
  }
  store.dispatch(pushNotification({ type: 'warning', message: i18n.t('common.forbidden') }))
}

setForbiddenHandler(handleForbidden)

export const persistor = persistStore(store)
export default store
