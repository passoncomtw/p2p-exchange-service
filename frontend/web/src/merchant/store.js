import { configureStore, combineReducers } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { call, put, takeLatest } from 'redux-saga/effects'
import { persistStore, persistReducer, createTransform, FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER } from 'redux-persist'
import notificationReducer, { pushNotification } from 'src/slices/notificationSlice'
import storage from 'src/store/storage'
import authReducer, { signIn, signInSuccess, signInError } from 'src/merchant/authSlice'
import { merchantApi } from 'src/merchant/apis/merchant'

function* signInSaga({ payload }) {
  try {
    const data = yield call(merchantApi.login, payload)
    yield put(signInSuccess({ token: data.access_token, username: payload.username }))
  } catch (error) {
    yield put(signInError())
    yield put(pushNotification({ type: 'error', message: error.response?.data?.message ?? '登入失敗' }))
  }
}

function* rootSaga() {
  yield takeLatest(signIn.type, signInSaga)
}

const sagaMiddleware = createSagaMiddleware()

const rootReducer = combineReducers({
  auth: authReducer,
  notification: notificationReducer,
})

// 送出中狀態不保存，避免登入途中重新整理後按鈕永遠停用
const dropSubmitting = createTransform(
  (auth) => ({ ...auth, submitting: false }),
  (auth) => ({ ...auth, submitting: false }),
  { whitelist: ['auth'] },
)

// 與營運後台使用不同的儲存鍵
const persistedReducer = persistReducer(
  { key: 'p2p-exchange-merchant', storage, whitelist: ['auth'], transforms: [dropSubmitting] },
  rootReducer,
)

const store = configureStore({
  reducer: persistedReducer,
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware({
      serializableCheck: { ignoredActions: [FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER] },
    }).concat(sagaMiddleware),
})

sagaMiddleware.run(rootSaga)

export const persistor = persistStore(store)
export default store
