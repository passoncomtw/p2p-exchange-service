import { takeEvery, put } from 'redux-saga/effects';
import { PayloadAction } from '@reduxjs/toolkit';
import { SagaIterator } from 'redux-saga';
import { SESSION_EXPIRED_CODE, type SagaErrorResult } from '@pkg/utils/sagaHelpers';
import { pushNotification } from '../slices/notificationSlice';

/**
 * 所有以 Failure 結尾的 action 統一在此顯示錯誤訊息，各 saga 不需自行通知。
 * 登出不在此處理：token 過期由 httpClient 攔截器觸發 logoutSaga，並由其提示一次。
 */
function* handleErrorAction({ payload }: PayloadAction<SagaErrorResult | undefined>): SagaIterator {
  if (!payload?.message || payload.code === SESSION_EXPIRED_CODE) return;
  yield put(pushNotification({ type: 'error', message: payload.message }));
}

export function* watchErrorSaga(): SagaIterator {
  yield takeEvery(
    ((action: PayloadAction<any>) => action.type.endsWith('Failure')) as any,
    handleErrorAction
  );
}
