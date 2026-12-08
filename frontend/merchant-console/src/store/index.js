import { configureStore, combineReducers } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { persistStore, persistReducer, createTransform, FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER } from 'redux-persist'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'src/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import storage from 'src/store/storage'

const sagaMiddleware = createSagaMiddleware()

// 送出中狀態不保存，避免登入途中重新整理後按鈕永遠停用
const dropSubmitting = createTransform(
  (auth) => ({ ...auth, submitting: false }),
  (auth) => ({ ...auth, submitting: false }),
  { whitelist: ['auth'] },
)

const persistConfig = {
  key: 'p2p-exchange-merchant',
  storage,
  whitelist: ['auth'],
  transforms: [dropSubmitting],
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

export const persistor = persistStore(store)
export default store
