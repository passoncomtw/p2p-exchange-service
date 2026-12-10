import { call, put, takeLatest, delay, race } from 'redux-saga/effects';
import { PayloadAction } from '@reduxjs/toolkit';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { loginStart, loginSuccess, loginFailure, logout, registerSuccess } from '../slices/authSlices';
import logger from '@pkg/logger';
import { handleSagaError } from '@pkg/utils/sagaHelpers';
import { authApi } from '@/apis';
import type { LoginCredentials, RegisterCredentials, LoginData } from '@/interfaces/store';
import { maskPhone } from '@/shared/validation/phone';
import { notificationManager, invalidatePushSetupRuns } from '@pkg/notifications';

/** 登出時停用推播的等待上限：逾時不阻擋登出，停用動作仍會在背景完成。 */
const PUSH_DEACTIVATE_TIMEOUT_MS = 3000;

/**
 * Action Types for Saga
 * 定義 Saga 專用的 action types
 */
export const AUTH_SAGA_ACTIONS = {
  LOGIN_REQUEST: 'auth/loginRequest',
  REGISTER_REQUEST: 'auth/registerRequest',
  LOGOUT_REQUEST: 'auth/logoutRequest',
} as const;

/**
 * Login Saga
 * 使用 httpClient 處理登入流程
 */
function* loginSaga(action: PayloadAction<LoginCredentials>) {
  // 開始登入（設置 loading 狀態）
  yield put(loginStart());

  try {
    // 使用 httpClient 呼叫登入 API
    const data: LoginData = yield call(authApi.login, action.payload);

      // 帳號名可能是手機號碼，log 一律遮罩
      logger.info('登入成功', {
        userId: data.user.id,
        userName: maskPhone(data.user.name),
        account: maskPhone(data.user.account),
      });

    // 儲存 token 到 AsyncStorage
      if (data.access_token) {
      yield call([AsyncStorage, 'setItem'], 'authToken', data.access_token);
      yield call([AsyncStorage, 'setItem'], 'expireIn', data.expireIn.toString());
      yield call([AsyncStorage, 'setItem'], 'user', JSON.stringify(data.user));
      }

      // Dispatch loginSuccess（更新 Redux State）
      yield put(loginSuccess({
        user: data.user,
        accessToken: data.access_token,
        expireIn: data.expireIn,
      }));
  } catch (error: any) {
    const errorResult = handleSagaError(error, '登入失敗');
    yield put(loginFailure(errorResult));
  }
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

/**
 * 停用本裝置推播，避免登出後（含冷啟動）仍收到前一個帳號的通知。
 * 失敗或逾時只記錄 log，不阻擋登出，也不 dispatch *Failure（errorSaga 收到 401 會再觸發登出而形成迴圈）。
 */
function* deactivatePushNotifications() {
  try {
    const { timeout } = yield race({
      done: call([notificationManager, notificationManager.deactivate]),
      timeout: delay(PUSH_DEACTIVATE_TIMEOUT_MS),
    });
    if (timeout) {
      logger.warn('停用推播逾時，繼續登出');
    }
  } catch (error) {
    logger.warn('停用推播失敗，繼續登出', error);
  }
}

/**
 * Logout Saga
 * 使用 httpClient 處理登出流程
 */
function* logoutSaga() {
  logger.info('開始登出流程');

  // 先同步作廢進行中的推播啟用，避免其在停用之後、logout() 之前完成而綁定前一帳號
  yield call(invalidatePushSetupRuns);
  yield call(deactivatePushNotifications);

  try {
    // 使用 httpClient 呼叫登出 API
    yield call(authApi.logout);
      logger.info('登出 API 呼叫成功');
  } catch (error: any) {
    logger.warn('登出 API 呼叫失敗', error);
    // 即使 API 失敗，也要清除本地數據並登出
  } finally {
    // 清除 AsyncStorage（包括 Redux Persist 緩存）
    yield call([AsyncStorage, 'multiRemove'], ['authToken', 'expireIn', 'user', 'persist:root']);

    logger.info('🧹 清除所有本地資料和 Store 狀態');

    // 重置所有 Store 的資料為初始狀態
    yield put(logout()); // 重置 auth state

    logger.info('✅ 登出完成 - 所有資料已重置為初始狀態', {
      auth: '已重置',
      orders: '已重置',
      asyncStorage: '已清除',
      persistCache: '已清除',
    });

      // 延遲一下讓使用者看到登出動畫
      yield delay(300);
  }
}

/**
 * Watcher Saga
 * 監聽特定的 action 並觸發對應的 saga
 */
export function* watchAuthSagas() {
  // takeLatest: 如果有多個請求，只處理最新的一個
  yield takeLatest(AUTH_SAGA_ACTIONS.LOGIN_REQUEST, loginSaga);
  yield takeLatest(AUTH_SAGA_ACTIONS.REGISTER_REQUEST, registerSaga);
  yield takeLatest(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST, logoutSaga);
}
