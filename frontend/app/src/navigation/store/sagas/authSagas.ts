import { call, put, take, takeLatest, takeLeading, delay, race } from 'redux-saga/effects';
import { PayloadAction } from '@reduxjs/toolkit';
import { AUTH_SAGA_ACTIONS, type LogoutRequest } from '../actions/authActions';
import { clearPersistedState, clearSession, saveSession } from '../session';
import { loginCancelled, loginStart, loginSuccess, loginFailure, logout, registerSuccess } from '../slices/authSlices';
import { pushNotification } from '../slices/notificationSlice';
import logger from '@pkg/logger';
import { handleSagaError } from '@pkg/utils/sagaHelpers';
import { authApi } from '@/apis';
import type { LoginCredentials, RegisterCredentials, LoginData } from '@/interfaces/store';
import { maskPhone } from '@/shared/validation/phone';
import { notificationManager, invalidatePushSetupRuns } from '@pkg/notifications';

/** 登出時停用推播的等待上限：逾時不阻擋登出，停用動作仍會在背景完成。 */
const PUSH_DEACTIVATE_TIMEOUT_MS = 3000;
const LOGOUT_COOLDOWN_MS = 300;
const SESSION_EXPIRED_MESSAGE = '登入已過期，請重新登入';

/** 後端回應缺少必要欄位時視為登入失敗，避免進入「已登入但沒有 token」的狀態 */
function assertLoginData(data: LoginData | null) {
  const isValid = data?.access_token && data.user?.id && data.user.account && data.user.name;
  if (!isValid) throw new Error('登入回應缺少必要欄位');
}

/** 保存失敗只影響重開 App 後的還原，不影響本次登入 */
function* persistSession({ user, access_token: accessToken }: LoginData) {
  try {
    yield call(saveSession, { userId: user.id, accessToken });
  } catch (error) {
    logger.warn('保存登入狀態失敗，重開 App 後須重新登入', error);
  }
}

function* authenticate(credentials: LoginCredentials) {
  try {
    const data: LoginData = yield call(authApi.login, credentials);
    assertLoginData(data);

    // 帳號名可能是手機號碼，log 一律遮罩
    logger.info('登入成功', {
      userId: data.user.id,
      userName: maskPhone(data.user.name),
      account: maskPhone(data.user.account),
    });

    yield call(persistSession, data);
    yield put(loginSuccess({
      user: data.user,
      accessToken: data.access_token,
      expireIn: data.expireIn,
    }));
  } catch (error) {
    yield put(loginFailure(handleSagaError(error, '登入失敗')));
  }
}

/** 登入途中要求登出時放棄這次登入，避免登出後又變成已登入 */
function* loginSaga(action: PayloadAction<LoginCredentials>) {
  yield put(loginStart());
  const { logoutRequested } = yield race({
    authenticated: call(authenticate, action.payload),
    logoutRequested: take(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST),
  });
  if (logoutRequested) yield put(loginCancelled());
}

/**
 * Register Saga
 * 使用 httpClient 處理註冊流程
 * 註冊成功後返回登入頁面
 */
function* registerSaga(action: PayloadAction<RegisterCredentials>) {
  // 開始註冊（設置 loading 狀態）
  yield put(loginStart());

  try {
    // 使用 httpClient 呼叫註冊 API
    const data: LoginData = yield call(authApi.register, action.payload);

      logger.info('註冊成功', {
        userId: data.user.id,
        account: maskPhone(data.user.account),
      });

      // 清除 loading 狀態並標記註冊成功
      yield put(registerSuccess());
  } catch (error: any) {
    const errorResult = handleSagaError(error, '註冊失敗');
    yield put(loginFailure(errorResult));
  }
}

/** 登出的每個步驟各自接住例外：記錄後繼續，也不 dispatch *Failure，確保一定執行到 logout() */
function* runLogoutStep(name: string, step: () => unknown) {
  try {
    yield call(step);
  } catch (error) {
    logger.warn(`${name}失敗，繼續登出`, error);
  }
}

/**
 * 停用本裝置推播，避免登出後（含冷啟動）仍收到前一個帳號的通知。
 * 等待期間若使用者已重新登入，立即結束等待，讓登出在新登入完成前清除舊資料。
 */
function* deactivatePushNotifications() {
  const { timeout } = yield race({
    done: call([notificationManager, notificationManager.deactivate]),
    timeout: delay(PUSH_DEACTIVATE_TIMEOUT_MS),
    loginRequested: take(AUTH_SAGA_ACTIONS.LOGIN_REQUEST),
  });
  if (timeout) logger.warn('停用推播逾時，繼續登出');
}

function* logoutSaga(action: PayloadAction<LogoutRequest>) {
  logger.info('開始登出流程');
  if (action.payload.sessionExpired) {
    yield put(pushNotification({ type: 'warning', message: SESSION_EXPIRED_MESSAGE }));
  }

  // 先同步作廢進行中的推播啟用，避免其在停用之後、logout() 之前完成而綁定前一帳號
  yield call(invalidatePushSetupRuns);
  yield call(runLogoutStep, '停用推播', deactivatePushNotifications);
  yield call(runLogoutStep, '登出 API', authApi.logout);
  yield call(runLogoutStep, '清除 token', clearSession);
  yield call(runLogoutStep, '清除本機資料', clearPersistedState);

  yield put(logout());
  logger.info('登出完成');

  // takeLeading 在此期間忽略重複的登出要求
  yield delay(LOGOUT_COOLDOWN_MS);
}

export function* watchAuthSagas() {
  yield takeLatest(AUTH_SAGA_ACTIONS.LOGIN_REQUEST, loginSaga);
  yield takeLatest(AUTH_SAGA_ACTIONS.REGISTER_REQUEST, registerSaga);
  // 多個請求同時 401 時只登出一次
  yield takeLeading(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST, logoutSaga);
}
