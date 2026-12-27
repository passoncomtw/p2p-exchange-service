import AsyncStorage from '@react-native-async-storage/async-storage';
import * as SecureStore from 'expo-secure-store';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { authApi } from '@/apis';
import type { LoginCredentials, LoginData } from '@/interfaces/store';
import {
  apiError,
  CHINESE_TEXT,
  credentials,
  httpError,
  initialState,
  loadedState,
  loggedInAuth,
  loginDataA,
  loginDataB,
  networkError,
  timeoutError,
} from '@/test/fixtures';
import { messagesOf, mockApi, pending, runSaga } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { AUTH_SAGA_ACTIONS, loginRequest } from '../actions/authActions';
import { loginSuccess } from '../slices/authSlices';

const LOGIN_URL = '/app/auth/login';

describe('登入 auth/loginRequest', () => {
  const login = vi.fn<(payload: LoginCredentials) => Promise<LoginData>>();
  const runLogin = (state = initialState, payload = credentials) =>
    runSaga([loginRequest(payload)], { state, providers: [mockApi(authApi.login, login)] });

  beforeEach(() => {
    login.mockResolvedValue(loginDataA);
  });

  test('L01 成功後寫入 user、token、expireIn 並清除 loading', async () => {
    const { state } = await runLogin();

    expect(state.auth).toEqual(loggedInAuth(loginDataA));
    expect(state.notification.queue).toEqual([]);
    expect(login).toHaveBeenCalledExactlyOnceWith(credentials);
  });

  test('L02 API 尚未回應時 loading 為 true', async () => {
    login.mockImplementation(pending);

    const { state } = await runLogin();

    expect(state.auth).toEqual({ ...initialState.auth, loading: true });
  });

  test('L03 再次登入時立即清除上次的 error', async () => {
    login.mockImplementation(pending);

    const { state } = await runLogin({
      ...initialState,
      auth: { ...initialState.auth, error: '帳號或密碼錯誤' },
    });

    expect(state.auth.error).toBeNull();
  });

  const LONG_TEXT = 'a'.repeat(10_000);
  test.each([
    { label: '帳號為空字串', payload: { ...credentials, account: '' } },
    { label: '帳號只有空白', payload: { ...credentials, account: '   ' } },
    { label: '帳號 1 字元', payload: { ...credentials, account: 'a' } },
    { label: '帳號 10,000 字元', payload: { ...credentials, account: LONG_TEXT } },
    { label: '密碼為空字串', payload: { ...credentials, password: '' } },
    { label: '密碼只有空白', payload: { ...credentials, password: '   ' } },
    { label: '密碼 1 字元', payload: { ...credentials, password: 'a' } },
    { label: '密碼 10,000 字元', payload: { ...credentials, password: LONG_TEXT } },
  ])('L04 不驗證輸入，payload 原樣送出：$label', async ({ payload }) => {
    await runLogin(initialState, payload);

    expect(login).toHaveBeenCalledExactlyOnceWith(payload);
  });

  test.each(['0912-345-678', '+886912345678', '王小明', '😀😀'])(
    'L05 帳號不在 App 端正規化：%s',
    async (account) => {
      await runLogin(initialState, { ...credentials, account });

      expect(login).toHaveBeenCalledExactlyOnceWith({ ...credentials, account });
    },
  );

  test('L06 密碼錯誤的 401 只顯示一次錯誤，不觸發登出（#132）', async () => {
    login.mockRejectedValue(apiError(401, '帳號或密碼錯誤'));

    const { state, dispatchedTypes } = await runLogin();

    expect({
      error: state.auth.error,
      messages: messagesOf(state),
      logoutRequested: dispatchedTypes.includes(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST),
    }).toEqual({ error: '帳號或密碼錯誤', messages: ['帳號或密碼錯誤'], logoutRequested: false });
  });

  test.each([400, 403, 404, 409, 422, 500])('L07 後端回 %i 時顯示後端訊息且不登出', async (status) => {
    login.mockRejectedValue(apiError(status, '後端訊息'));

    const { state, dispatchedTypes } = await runLogin();

    expect(state.auth).toEqual({ ...initialState.auth, error: '後端訊息' });
    expect(messagesOf(state)).toEqual(['後端訊息']);
    expect(dispatchedTypes).not.toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test('L08 後端回 429 時顯示訊息且不自動重試', async () => {
    const message = '登入失敗次數過多，請 15 分鐘後再試';
    login.mockRejectedValue(apiError(429, message));

    const { state } = await runLogin();

    expect(state.auth.error).toBe(message);
    expect(messagesOf(state)).toEqual([message]);
    expect(login).toHaveBeenCalledTimes(1);
  });

  test.each([
    { label: '逾時', error: timeoutError() },
    { label: '無網路', error: networkError() },
  ])('L09 連線失敗時顯示中文提示：$label（N3）', async ({ error }) => {
    login.mockRejectedValue(error);

    const { state } = await runLogin();

    expect(state.auth.error).toMatch(CHINESE_TEXT);
  });

  test.each([
    { label: '502 回 HTML', error: httpError(502, '<html>Bad Gateway</html>') },
    { label: '500 的 message 為空字串', error: apiError(500, '') },
  ])('L10 沒有後端訊息時顯示中文提示：$label（N3）', async ({ error }) => {
    login.mockRejectedValue(error);

    const { state } = await runLogin();

    expect(state.auth.error).toMatch(CHINESE_TEXT);
  });

  test.each([
    { label: 'data 為 null', data: null },
    { label: '缺 user', data: { ...loginDataA, user: undefined } },
    { label: '缺 user.name', data: { ...loginDataA, user: { ...loginDataA.user, name: undefined } } },
  ])('L11 回應格式錯誤時顯示中文提示：$label（N3）', async ({ data }) => {
    login.mockResolvedValue(data as unknown as LoginData);

    const { state } = await runLogin();

    expect(state.auth.error).toMatch(CHINESE_TEXT);
  });

  test('L12 access_token 為空字串時視為登入失敗（N4）', async () => {
    login.mockResolvedValue({ ...loginDataA, access_token: '' });

    const { state } = await runLogin();

    expect(state.auth.isAuthenticated).toBe(false);
  });

  test('L13 缺 expireIn 時不留下部分寫入的資料（#130）', async () => {
    login.mockResolvedValue({ ...loginDataA, expireIn: undefined } as unknown as LoginData);

    await runLogin();

    expect(AsyncStorage.setItem).not.toHaveBeenCalled();
  });

  test('L14 expireIn 為 0 仍視為登入成功', async () => {
    login.mockResolvedValue({ ...loginDataA, expireIn: 0 });

    const { state } = await runLogin();

    expect(state.auth).toEqual({ ...loggedInAuth(loginDataA), expireIn: 0 });
  });

  test('L15 AsyncStorage 寫入失敗不影響登入（#130）', async () => {
    vi.mocked(AsyncStorage.setItem).mockRejectedValue(new Error('disk full'));

    const { state } = await runLogin();

    expect(state.auth.isAuthenticated).toBe(true);
  });

  test('L16 登入後 AsyncStorage 沒有任何一次寫入含 token（#130）', async () => {
    await runLogin();

    expect(JSON.stringify(vi.mocked(AsyncStorage.setItem).mock.calls)).not.toContain(loginDataA.access_token);
  });

  test('token 只存入 SecureStore，並綁定使用者（#130）', async () => {
    await runLogin();

    expect(vi.mocked(SecureStore.setItemAsync).mock.calls.map(([, value]) => JSON.parse(value))).toEqual([
      { userId: loginDataA.user.id, accessToken: loginDataA.access_token },
    ]);
  });

  test('SecureStore 寫入失敗不影響本次登入，也不顯示錯誤（#130）', async () => {
    vi.mocked(SecureStore.setItemAsync).mockRejectedValue(new Error('keychain error'));

    const { state } = await runLogin();

    expect(state.auth).toEqual(loggedInAuth(loginDataA));
    expect(state.notification.queue).toEqual([]);
  });

  test('L17 連續登入兩次且第一次較慢時，只有第二次的結果生效', async () => {
    const { dispatch, reply, requests, countOf, getState } = setupStore();
    await dispatch(loginRequest(credentials));
    await dispatch(loginRequest({ ...credentials, account: '0987654321' }));

    await reply(LOGIN_URL, loginDataA);
    await reply(LOGIN_URL, loginDataB);

    expect(requests).toHaveLength(2);
    expect(getState().auth).toEqual(loggedInAuth(loginDataB));
    expect(countOf(loginSuccess.type)).toBe(1);
    expect(JSON.stringify(vi.mocked(AsyncStorage.setItem).mock.calls)).not.toContain(loginDataA.access_token);
  });

  test('L18 已登入時再登入失敗，isAuthenticated 為 false 但保留 user 與 token', async () => {
    login.mockRejectedValue(apiError(400, '格式錯誤'));

    const { state } = await runLogin(loadedState());

    expect(state.auth).toEqual({ ...loggedInAuth(loginDataA), isAuthenticated: false, error: '格式錯誤' });
  });
});
