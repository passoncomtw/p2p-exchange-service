import { call, put, select } from 'redux-saga/effects'
import i18n from 'src/i18n'
import { loginApi, meApi } from 'src/apis/auth'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/index'
import { profileLoaded, signInSuccess, signInError, signOut } from 'src/slices/authSlice'
import { pushNotification } from 'console-web/slices/notificationSlice'

export function* signInSaga({ payload }) {
  try {
    const result = yield call(loginApi, payload)
    yield put(signInSuccess({ ...result, email: payload.email }))
  } catch (error) {
    yield put(signInError())
    yield put(pushNotification({ type: 'error', message: apiErrorMessage(error, i18n.t('login.failed')) }))
  }
}

// 取得目前商家的狀態與設定進度；取不到時無法決定導頁，直接登出
export function* loadProfileSaga() {
  try {
    const profile = yield call(meApi.profile)
    yield put(profileLoaded(profile))
  } catch (error) {
    if (isHandledGlobally(error)) return
    yield put(signOut())
    yield put(pushNotification({ type: 'error', message: i18n.t('login.profileFailed') }))
  }
}

// 可能被觸發多次，已登出時不重複提示
export function* rejectInactiveSaga() {
  const token = yield select((state) => state.auth.token)
  if (!token) return
  yield put(signOut())
  yield put(pushNotification({ type: 'warning', message: i18n.t('login.inactive') }))
}
