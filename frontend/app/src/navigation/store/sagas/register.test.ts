import AsyncStorage from '@react-native-async-storage/async-storage';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { authApi } from '@/apis';
import type { LoginData, RegisterCredentials } from '@/interfaces/store';
import {
  apiError,
  CHINESE_TEXT,
  credentials,
  initialState,
  loggedInAuth,
  loginDataA,
  networkError,
  registration,
  timeoutError,
} from '@/test/fixtures';
import { messagesOf, mockApi, pending, runSaga } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { AUTH_SAGA_ACTIONS } from './authSagas';
import { loginRequest, registerRequest } from '../actions/authActions';
import { loginFailure, logout, registerSuccess } from '../slices/authSlices';

const LOGIN_URL = '/app/auth/login';
const REGISTER_URL = '/app/auth/register';

describe('註冊 auth/registerRequest', () => {
  const register = vi.fn<(payload: RegisterCredentials) => Promise<LoginData>>();
  const runRegister = (payload = registration) =>
    runSaga([registerRequest(payload)], { providers: [mockApi(authApi.register, register)] });

  beforeEach(() => {
    register.mockResolvedValue(loginDataA);
  });

  test('R01 成功後不自動登入，也不寫入 storage', async () => {
    const { state, dispatchedTypes } = await runRegister();

    expect(dispatchedTypes).toContain(registerSuccess.type);
    expect(state.auth).toEqual(initialState.auth);
    expect(AsyncStorage.setItem).not.toHaveBeenCalled();
  });

  test('R02 API 尚未回應時 loading 為 true', async () => {
    register.mockImplementation(pending);

    const { state } = await runRegister();

    expect(state.auth.loading).toBe(true);
  });

  test('R03 號碼已註冊的 409 只顯示一次訊息且不登出', async () => {
    register.mockRejectedValue(apiError(409, '此手機號碼已註冊'));

    const { state, dispatchedTypes } = await runRegister();

    expect(state.auth.error).toBe('此手機號碼已註冊');
    expect(messagesOf(state)).toEqual(['此手機號碼已註冊']);
    expect(dispatchedTypes).not.toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test.each(['手機號碼格式錯誤', '密碼需含英文與數字', '密碼長度超過上限', '請先同意條款'])(
    'R04 後端回 400 時顯示後端訊息：%s',
    async (message) => {
      register.mockRejectedValue(apiError(400, message));

      const { state } = await runRegister();

      expect(state.auth.error).toBe(message);
      expect(messagesOf(state)).toEqual([message]);
    },
  );

  test.each([403, 404, 422, 429, 500])('R05 後端回 %i 時復原 loading 並通知一次', async (status) => {
    register.mockRejectedValue(apiError(status, '後端訊息'));

    const { state } = await runRegister();

    expect(state.auth).toEqual({ ...initialState.auth, error: '後端訊息' });
    expect(messagesOf(state)).toEqual(['後端訊息']);
  });

  test.fails('R06 後端回 401 時只顯示錯誤，不登出（#132）', async () => {
    const { dispatch, replyError, getState, countOf } = setupStore();
    await dispatch(registerRequest(registration));

    await replyError(REGISTER_URL, 401, '未授權');

    expect({
      error: getState().auth.error,
      logoutRequests: countOf(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST),
      logouts: countOf(logout.type),
    }).toEqual({ error: '未授權', logoutRequests: 0, logouts: 0 });
  });

  test.fails.each([
    { label: '逾時', error: timeoutError() },
    { label: '無網路', error: networkError() },
  ])('R07 連線失敗時顯示中文提示：$label（N3）', async ({ error }) => {
    register.mockRejectedValue(error);

    const { state } = await runRegister();

    expect(state.auth.error).toMatch(CHINESE_TEXT);
  });

  test.each([
    { label: '空號碼', payload: { ...registration, phone: '' } },
    { label: '空密碼', payload: { ...registration, password: '' } },
    { label: '密碼 10,000 字元', payload: { ...registration, password: 'a'.repeat(10_000) } },
    { label: '未同意條款', payload: { ...registration, agreedTerms: false } },
  ])('R08 不驗證輸入，payload 原樣送出：$label', async ({ payload }) => {
    await runRegister(payload);

    expect(register).toHaveBeenCalledExactlyOnceWith(payload);
  });

  test('R09 連續註冊兩次時只有最後一次的結果生效', async () => {
    const { dispatch, reply, replyError, requests, countOf, getState } = setupStore();
    await dispatch(registerRequest(registration));
    await dispatch(registerRequest(registration));

    await reply(REGISTER_URL, loginDataA);
    await replyError(REGISTER_URL, 409, '此手機號碼已註冊');

    expect(requests).toHaveLength(2);
    expect(countOf(registerSuccess.type)).toBe(0);
    expect(countOf(loginFailure.type)).toBe(1);
    expect(getState().auth.error).toBe('此手機號碼已註冊');
  });

  test('R10 註冊未完成時登入，兩者互不取消，loading 由先完成者復原', async () => {
    const { dispatch, reply, getState, countOf } = setupStore();
    await dispatch(registerRequest(registration));
    await dispatch(loginRequest(credentials));

    await reply(REGISTER_URL, loginDataA);
    expect(getState().auth).toMatchObject({ loading: false, isAuthenticated: false });

    await reply(LOGIN_URL, loginDataA);
    expect(countOf(registerSuccess.type)).toBe(1);
    expect(getState().auth).toEqual(loggedInAuth(loginDataA));
  });

  test.each([429, 500])('R11 註冊成功後的自動登入回 %i 時停在未登入並顯示登入錯誤', async (status) => {
    const { dispatch, reply, replyError, getState } = setupStore();
    await dispatch(registerRequest(registration));
    await reply(REGISTER_URL, loginDataA);
    await dispatch(loginRequest(credentials));

    await replyError(LOGIN_URL, status, '登入失敗');

    expect(getState().auth).toEqual({ ...initialState.auth, error: '登入失敗' });
  });
});
