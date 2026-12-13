import { call, put } from 'redux-saga/effects'
import i18n from 'src/i18n'
import { loginApi } from 'src/apis/auth'
import { meApi } from 'src/apis/me'
import { isHandledGlobally } from 'src/apis/errors'
import { profileLoaded, signInSuccess, signInError, signOut } from 'src/slices/authSlice'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { holdPassword } from 'src/utils/pendingPassword'

export function* signInSaga({ payload }) {
  try {
    const response = yield call(loginApi, payload)
    const { token, mustChangePassword } = response.data.data
    if (mustChangePassword) yield call(holdPassword, payload.password)
    yield put(signInSuccess({ token, username: payload.username, mustChangePassword }))
  } catch (error) {
    const message = error.response?.data?.message ?? 'Login failed'
    yield put(signInError(message))
    yield put(pushNotification({ type: 'error', message }))
  }
}

// 取得目前管理員的角色與狀態；取不到時無法決定可見範圍，直接登出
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
