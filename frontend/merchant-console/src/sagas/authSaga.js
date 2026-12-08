import { call, put } from 'redux-saga/effects'
import i18n from 'src/i18n'
import { loginApi } from 'src/apis/auth'
import { signInSuccess, signInError } from 'src/slices/authSlice'
import { pushNotification } from 'src/slices/notificationSlice'

export function* signInSaga({ payload }) {
  try {
    const response = yield call(loginApi, payload)
    const { access_token: token } = response.data.data
    yield put(signInSuccess({ token, username: payload.username }))
  } catch (error) {
    yield put(signInError())
    yield put(pushNotification({ type: 'error', message: error.response?.data?.message ?? i18n.t('login.failed') }))
  }
}
