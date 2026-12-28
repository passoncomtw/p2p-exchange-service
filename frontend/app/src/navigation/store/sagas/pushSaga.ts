import { call, takeEvery } from 'redux-saga/effects';
import logger from '@pkg/logger';
import {
  beginPushSetupRun,
  isLatestPushSetupRun,
  isPushSetupRunInvalidated,
  notificationManager,
} from '@pkg/notifications';
import { profileApi } from '@/apis/profileApi';
import { setupPushRequest } from '../actions/pushActions';

/** setup 期間已登出：setup 會重新啟用自動註冊，需再停用一次；已有新一輪登入時交由新一輪處理 */
function* abandonPushSetup(run: number) {
  if (isLatestPushSetupRun(run)) {
    yield call([notificationManager, notificationManager.deactivate]);
  }
}

/** 推播失敗只記 log，不通知使用者，也不影響登入 */
function* setupPushSaga() {
  const run = beginPushSetupRun();
  try {
    const token: string | null = yield call([notificationManager, notificationManager.setup]);
    if (!token) return;
    if (isPushSetupRunInvalidated(run)) {
      yield* abandonPushSetup(run);
      return;
    }
    yield call(profileApi.registerPushToken, token);
    logger.info('Push token 已註冊', { token });
  } catch (error) {
    logger.warn('啟用推播失敗', error);
  }
}

/** 不隨登出取消：登出時仍在進行的啟用須執行到停用為止 */
export function* watchPushSagas() {
  yield takeEvery(setupPushRequest.type, setupPushSaga);
}
