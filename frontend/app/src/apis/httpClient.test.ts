import { AxiosError, type AxiosAdapter } from 'axios';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import type { SubmitKycRequest } from '@/interfaces/kyc';
import { AUTH_SAGA_ACTIONS } from '@/navigation/store/sagas/authSagas';
import { loginSuccess, logout } from '@/navigation/store/slices/authSlices';
import {
  credentials,
  loggedInAuth,
  loginDataB,
  networkError,
  timeoutError,
} from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import httpClient, { httpClientWithAuth, setStoreRef } from './httpClient';
import { kycApi } from './kycApi';

const ORDERS_URL = '/app/orders';

describe('token', () => {
  const adapter = vi.fn<AxiosAdapter>();
  const useToken = (accessToken: string | null) =>
    setStoreRef({ getState: () => ({ auth: { accessToken } }), dispatch: vi.fn() });
  const sentAuthorization = () => adapter.mock.calls[0][0].headers.Authorization;

  beforeEach(() => {
    adapter.mockImplementation(async (config) => ({ status: 200, statusText: 'OK', headers: {}, config, data: {} }));
    httpClient.defaults.adapter = adapter;
  });

  test('H01 請求帶上目前的 token', async () => {
    useToken('token-a');

    await httpClientWithAuth.getWithToken(ORDERS_URL);

    expect(sentAuthorization()).toBe('Bearer token-a');
  });

  const methods = Object.keys(httpClientWithAuth) as (keyof typeof httpClientWithAuth)[];
  test.each(methods.flatMap((method) => [{ method, token: null }, { method, token: '' }]))(
    'H02 沒有 token 時不送出：$method、token 為 $token',
    async ({ method, token }) => {
      useToken(token);

      expect(() => httpClientWithAuth[method](ORDERS_URL)).toThrow('No authentication token available');
      expect(adapter).not.toHaveBeenCalled();
    },
  );

  test('H03 尚未設定 store 時拋錯', () => {
    setStoreRef(null);

    expect(() => httpClientWithAuth.getWithToken(ORDERS_URL)).toThrow('Store reference not set');
  });

  const EXPIRED_JWT = `header.${btoa(JSON.stringify({ exp: 1 }))}.signature`;
  test.each([
    { label: '不是 JWT', token: 'not-a-jwt' },
    { label: '已過期', token: EXPIRED_JWT },
  ])('H04 不檢查 token 格式與效期，照常送出：$label', async ({ token }) => {
    useToken(token);

    await httpClientWithAuth.getWithToken(ORDERS_URL);

    expect(sentAuthorization()).toBe(`Bearer ${token}`);
  });

  test('H11 一般請求逾時為 10,000 ms', async () => {
    useToken('token-a');

    await httpClientWithAuth.getWithToken(ORDERS_URL);

    expect(adapter.mock.calls[0][0].timeout).toBe(10_000);
  });

  test('H11 實名送審逾時為 30,000 ms', async () => {
    useToken('token-a');

    await kycApi.submit({} as SubmitKycRequest);

    expect(adapter.mock.calls[0][0].timeout).toBe(30_000);
  });
});

describe('錯誤回應', () => {
  /** 送出請求並收集結果，避免 reject 在斷言前成為未處理的例外 */
  const sendOrdersRequest = () =>
    httpClientWithAuth.getWithToken(ORDERS_URL).then(
      () => 'resolved',
      (error: unknown) => error,
    );

  test('H05 登入請求的 401 不登出，錯誤往外拋', async () => {
    const { flush, replyError, dispatchedTypes } = setupStore();
    const result = httpClient.post('/app/auth/login', credentials).catch((error: AxiosError) => error);
    await flush();

    await replyError('/app/auth/login', 401, '帳號或密碼錯誤');

    expect(await result).toMatchObject({ response: { status: 401, data: { message: '帳號或密碼錯誤' } } });
    expect(dispatchedTypes).toEqual([]);
  });

  test.fails('H06 其他請求的 401 觸發完整登出流程（#133）', async () => {
    const { flush, replyError, dispatchedTypes } = setupStore({ auth: loggedInAuth() });
    void sendOrdersRequest();
    await flush();

    await replyError(ORDERS_URL, 401, '登入已過期');

    expect(dispatchedTypes).toContain(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST);
  });

  test.fails('H07 5 個請求同時 401，只登出一次、提示一次（#133）', async () => {
    const { flush, advance, replyError, countOf, getState } = setupStore({ auth: loggedInAuth() });
    for (let i = 0; i < 5; i += 1) void sendOrdersRequest();
    await flush();

    for (let i = 0; i < 5; i += 1) await replyError(ORDERS_URL, 401, '登入已過期');
    await advance(300);

    expect({ logouts: countOf(logout.type), notices: getState().notification.queue.length }).toEqual({
      logouts: 1,
      notices: 1,
    });
  });

  test.fails('H08 舊 token 的 401 在重新登入後才回來，不影響新登入（#133）', async () => {
    const { flush, dispatch, advance, replyError, getState } = setupStore({ auth: loggedInAuth() });
    void sendOrdersRequest();
    await flush();
    await dispatch(
      loginSuccess({ user: loginDataB.user, accessToken: loginDataB.access_token, expireIn: loginDataB.expireIn }),
    );

    await replyError(ORDERS_URL, 401, '登入已過期');
    await advance(300);

    expect(getState().auth).toEqual(loggedInAuth(loginDataB));
  });

  test.each([403, 404, 409, 422, 429, 500])('H09 %i 不登出，錯誤原樣拋出', async (status) => {
    const { flush, replyError, dispatchedTypes } = setupStore({ auth: loggedInAuth() });
    const result = sendOrdersRequest();
    await flush();

    await replyError(ORDERS_URL, status, '後端訊息');

    expect(await result).toMatchObject({ response: { status, data: { message: '後端訊息' } } });
    expect(dispatchedTypes).toEqual([]);
  });

  test.each([
    { label: '逾時', error: timeoutError() },
    { label: '無網路', error: networkError() },
    { label: '主動取消', error: new AxiosError('canceled', AxiosError.ERR_CANCELED) },
  ])('H10 沒有 response 時不登出，也不拋出別的錯誤：$label', async ({ error }) => {
    const { dispatchedTypes } = setupStore({ auth: loggedInAuth() });
    httpClient.defaults.adapter = () => Promise.reject(error);

    expect(await sendOrdersRequest()).toBe(error);
    expect(dispatchedTypes).toEqual([]);
  });
});

describe('API 位址設定', () => {
  const loadConfig = (baseUrl: string | undefined) => {
    vi.resetModules();
    vi.stubEnv('EXPO_PUBLIC_API_BASE_URL', baseUrl);
    return import('@/constants/apiConfig');
  };

  test('H12 未設定時載入即拋錯', async () => {
    await expect(loadConfig(undefined)).rejects.toThrow('未設定 EXPO_PUBLIC_API_BASE_URL');
  });

  test('H12 移除結尾所有斜線', async () => {
    expect((await loadConfig('http://api.test/')).API_BASE_URL).toBe('http://api.test');
    expect((await loadConfig('http://api.test///')).API_BASE_URL).toBe('http://api.test');
  });

  test('H12 WebSocket 位址由 https 轉為 wss', async () => {
    expect((await loadConfig('https://api.test')).WS_BASE_URL).toBe('wss://api.test');
  });
});
