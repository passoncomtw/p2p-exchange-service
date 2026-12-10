import { call, put } from 'redux-saga/effects'
import i18n from 'src/i18n'
import { loginApi, meApi } from 'src/apis/auth'
import { apiErrorMessage, isHandledGlobally, TOTP_REQUIRED_CODE } from 'src/apis/index'
import { profileLoaded, signInSuccess, signInError, signOut } from 'src/slices/authSlice'
import { pushNotification } from 'console-web/slices/notificationSlice'

export function* signInSaga({ payload }) {
  try {
    const result = yield call(loginApi, payload)
    yield put(signInSuccess({ ...result, email: payload.email }))
  } catch (error) {
    const totpRequired = error.response?.data?.code === TOTP_REQUIRED_CODE
    yield put(signInError({ totpRequired }))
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
