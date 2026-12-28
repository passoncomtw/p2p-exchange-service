import { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from 'axios';
import { describe, expect, test } from 'vitest';
import { walletApi } from '@/apis';
import { httpError, loadedState } from '@/test/fixtures';
import { messagesOf, mockApi, runSaga } from '@/test/runSaga';
import { handleSagaError, SESSION_EXPIRED_CODE } from '@pkg/utils/sagaHelpers';
import { watchErrorSaga } from './errorSaga';
import { AUTH_SAGA_ACTIONS } from '../actions/authActions';
import { fetchWalletsRequest } from '../actions/walletActions';
import { pushNotification } from '../slices/notificationSlice';

const failure = (payload?: unknown, type = 'test/loadFailure') => ({ type, payload });
const runErrorSaga = (...actions: ReturnType<typeof failure>[]) => runSaga(actions, { saga: watchErrorSaga });

describe('錯誤統一處理 *Failure', () => {
  test.each([400, 403, 404, 409, 422, 429, 500])('E01 statusCode %i 推送一則錯誤且不登出', async (statusCode) => {
    const { state, dispatchedTypes } = await runErrorSaga(failure({ code: 'ERROR', message: '後端訊息', statusCode }));

    expect(state.notification.queue).toEqual([{ id: '0', type: 'error', message: '後端訊息' }]);
    expect(dispatchedTypes).not.toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test('E02 非登入的 401 只推送通知，不由 errorSaga 觸發登出（#132）', async () => {
    const { dispatchedTypes } = await runErrorSaga(failure({ code: 'ERROR', message: '未授權', statusCode: 401 }));

    expect(dispatchedTypes).not.toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test('E03 statusCode 為 undefined 時推送一則通知且不登出', async () => {
    const { state, dispatchedTypes } = await runErrorSaga(
      failure({ code: 'ECONNABORTED', message: '連線逾時', statusCode: undefined }),
    );

    expect(messagesOf(state)).toEqual(['連線逾時']);
    expect(dispatchedTypes).not.toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test.each([
    { label: '字串', thrown: 'boom' },
    { label: '一般物件', thrown: { reason: 'boom' } },
  ])('E04 API 拋出的不是 Error 時仍推送「發生未知錯誤」：$label（N5）', async ({ thrown }) => {
    const { state } = await runSaga([fetchWalletsRequest()], {
      state: loadedState(),
      providers: [mockApi(walletApi.listWallets, () => Promise.reject(thrown))],
    });

    expect(messagesOf(state)).toEqual(['發生未知錯誤']);
  });

  test.each([
    { label: 'undefined', payload: undefined },
    { label: 'null', payload: null },
    { label: '字串', payload: '錯誤' },
    { label: '空物件', payload: {} },
    { label: 'message 為空字串', payload: { code: 'ERROR', message: '', statusCode: 500 } },
  ])('E05 payload 無法顯示時不拋錯也不推送：$label', async ({ payload }) => {
    // 後面再送一個正常的失敗，確認 saga 沒有因前一個而終止
    const { state } = await runErrorSaga(
      failure(payload),
      failure({ code: 'ERROR', message: '下一個錯誤', statusCode: 500 }),
    );

    expect(messagesOf(state)).toEqual(['下一個錯誤']);
  });

  test.each([
    { type: 'Failure', handled: true },
    { type: 'x/loadFailure', handled: true },
    { type: 'x/failure', handled: false },
    { type: 'x/FailureReset', handled: false },
  ])('E06 只處理以 Failure 結尾的 action：$type', async ({ type, handled }) => {
    const { state } = await runErrorSaga(failure({ code: 'ERROR', message: '錯誤', statusCode: 500 }, type));

    expect(messagesOf(state)).toEqual(handled ? ['錯誤'] : []);
  });

  test('登入過期的錯誤由登出流程提示，不重複推送（#133）', async () => {
    const { state } = await runErrorSaga(
      failure({ code: SESSION_EXPIRED_CODE, message: 'Unauthorized', statusCode: 401 }),
    );

    expect(state.notification.queue).toEqual([]);
  });

  test('相同的錯誤尚未確認時不重複推送，斷線時多份資料同時失敗只提示一次', async () => {
    const offline = failure({ code: 'ERR_NETWORK', message: '網路連線失敗', statusCode: undefined });

    const { state } = await runErrorSaga(offline, offline, failure({ code: 'ERROR', message: '其他錯誤' }));

    expect(messagesOf(state)).toEqual(['網路連線失敗', '其他錯誤']);
  });

  test('E07 100 個錯誤依序推送 100 則，id 不重複', async () => {
    const messages = Array.from({ length: 100 }, (_, index) => `錯誤 ${index}`);

    const { state, dispatchedTypes } = await runErrorSaga(
      ...messages.map((message) => failure({ code: 'ERROR', message, statusCode: 500 })),
    );

    expect(messagesOf(state)).toEqual(messages);
    expect(new Set(state.notification.queue.map(({ id }) => id)).size).toBe(100);
    expect(dispatchedTypes.filter((type) => type === pushNotification.type)).toHaveLength(100);
  });
});

describe('handleSagaError', () => {
  const config = { headers: new AxiosHeaders() } as InternalAxiosRequestConfig;

  test.each([
    {
      label: '優先使用後端 code 與 message',
      error: httpError(400, { code: 'INVALID', message: '後端訊息' }),
      expected: { code: 'INVALID', message: '後端訊息', statusCode: 400 },
    },
    {
      label: '沒有後端訊息時依 error 的 code 顯示中文提示',
      error: new AxiosError('Network Error', AxiosError.ERR_NETWORK, config),
      expected: { code: 'ERR_NETWORK', message: '網路連線失敗，請檢查網路後再試', statusCode: undefined },
    },
    {
      label: '後端訊息為空字串時使用預設值',
      error: httpError(500, { message: '' }),
      expected: { code: 'ERR_BAD_RESPONSE', message: '發生未知錯誤', statusCode: 500 },
    },
    {
      label: '兩者皆無時使用預設值',
      error: new Error(''),
      expected: { code: 'UNKNOWN', message: '發生未知錯誤', statusCode: undefined },
    },
  ])('E08 $label', ({ error, expected }) => {
    expect(handleSagaError(error)).toEqual(expected);
  });

  test('有動作名稱時，程式錯誤顯示動作失敗而不露出技術訊息', () => {
    expect(handleSagaError(new TypeError('Cannot read properties of null'), '提幣失敗').message).toBe(
      '提幣失敗，請稍後再試',
    );
  });
});
