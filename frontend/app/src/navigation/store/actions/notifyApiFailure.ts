import type { Dispatch } from '@reduxjs/toolkit';
import { handleSagaError, SESSION_EXPIRED_CODE } from '@pkg/utils/sagaHelpers';
import { pushNotification } from '../slices/notificationSlice';

/** 畫面直接呼叫 API 失敗時的通知；action 為失敗的動作，例如「下單失敗」。登入過期已由 logoutSaga 提示，不重複 */
export const notifyApiFailure = (error: unknown, action: string) => (dispatch: Dispatch) => {
  const { code, message } = handleSagaError(error, action);
  if (code === SESSION_EXPIRED_CODE) return;
  dispatch(pushNotification({ type: 'error', message }));
};
