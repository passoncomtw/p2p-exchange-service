import { expect, test } from 'vitest';
import { walletApi } from '@/apis';
import { apiError, loadedState, networkError, timeoutError } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { notifyApiFailure } from './notifyApiFailure';
import { pushNotification } from '../slices/notificationSlice';

const WITHDRAW_URL = '/app/wallets/crypto/withdraw';

test.each([
  { label: '後端訊息', error: apiError(409, '手續費已變更'), message: '手續費已變更' },
  { label: '後端訊息為空字串', error: apiError(500, ''), message: '提幣失敗，請稍後再試' },
  { label: '逾時', error: timeoutError(), message: '連線逾時，請稍後再試' },
  { label: '無網路', error: networkError(), message: '網路連線失敗，請檢查網路後再試' },
  { label: '程式錯誤', error: new TypeError('Cannot read properties of null'), message: '提幣失敗，請稍後再試' },
])('畫面操作失敗時以中文通知一次：$label', ({ error, message }) => {
  const dispatched: unknown[] = [];

  notifyApiFailure(error, '提幣失敗')((action) => {
    dispatched.push(action);
    return action;
  });

  expect(dispatched).toEqual([pushNotification({ type: 'error', message })]);
});

test('畫面操作遇到登入過期時只顯示一次過期提示（#133）', async () => {
  const { flush, advance, replyError, getState, dispatchThunk } = setupStore(loadedState());
  void walletApi
    .cryptoWithdraw({ toAddress: 'T', amount: '1', expectedNetworkFee: '1' })
    .catch((error: unknown) => dispatchThunk(notifyApiFailure(error, '提幣失敗')));
  await flush();

  await replyError(WITHDRAW_URL, 401, 'Unauthorized');
  await advance(300);

  expect(getState().notification.queue).toEqual([
    { id: '0', type: 'warning', message: '登入已過期，請重新登入' },
  ]);
});
