import { describe, expect, test, vi } from 'vitest';
import { loggedInAuth, loginDataA, loginDataB, timeoutError } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { notificationManager } from '@pkg/notifications';
import { logoutRequest } from '../actions/authActions';
import { setupPushRequest } from '../actions/pushActions';
import { loginSuccess } from '../slices/authSlices';

const PUSH_TOKEN_URL = '/app/profile/push-token';
const setup = vi.mocked(notificationManager.setup);
const deactivate = vi.mocked(notificationManager.deactivate);

/** 由測試決定何時取得 token */
function deferToken() {
  let resolve: (token: string | null) => void = () => {};
  setup.mockImplementationOnce(() => new Promise((done) => (resolve = done)));
  return (token: string | null) => resolve(token);
}

describe('推播 token 註冊', () => {
  test('U01 取得 token 後註冊到後端', async () => {
    setup.mockResolvedValue('push-token');
    const store = setupStore({ auth: loggedInAuth() });

    await store.dispatch(setupPushRequest());

    expect(store.requests.map(({ url, data }) => ({ url, data: JSON.parse(data) }))).toEqual([
      { url: PUSH_TOKEN_URL, data: { token: 'push-token' } },
    ]);
  });

  test('U01 token 為 null（例如未授權）時不呼叫 API', async () => {
    setup.mockResolvedValue(null);
    const store = setupStore({ auth: loggedInAuth() });

    await store.dispatch(setupPushRequest());

    expect(store.requests).toHaveLength(0);
  });

  test('U01 取得 token 失敗時不呼叫 API，也不影響其他 saga', async () => {
    setup.mockRejectedValueOnce(new Error('權限檢查失敗')).mockResolvedValueOnce('push-token');
    const store = setupStore({ auth: loggedInAuth() });

    await store.dispatch(setupPushRequest());
    expect(store.requests).toHaveLength(0);

    await store.dispatch(setupPushRequest());
    expect(store.requests).toHaveLength(1);
  });

  const expectUnaffected = (store: ReturnType<typeof setupStore>) => {
    expect(store.messages()).toEqual([]);
    expect(store.getState().auth).toEqual(loggedInAuth());
  };

  test.each([400, 500])('U02 註冊回 %i 時不通知使用者，不影響登入', async (status) => {
    setup.mockResolvedValue('push-token');
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(setupPushRequest());

    await store.replyError(PUSH_TOKEN_URL, status, '後端訊息');

    expectUnaffected(store);
  });

  test('U02 註冊逾時時不通知使用者，不影響登入', async () => {
    setup.mockResolvedValue('push-token');
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(setupPushRequest());

    await store.replyConnectionError(PUSH_TOKEN_URL, timeoutError());

    expectUnaffected(store);
  });

  test('U03 取得 token 前登出，不註冊並再停用一次推播', async () => {
    const resolveToken = deferToken();
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(setupPushRequest());
    await store.dispatch(logoutRequest());
    await store.advance(300);
    expect(deactivate).toHaveBeenCalledTimes(1);

    resolveToken('push-token');
    await store.flush();

    expect(store.requests).toHaveLength(0);
    expect(deactivate).toHaveBeenCalledTimes(2);
  });

  test('U03 登出後立刻重新登入，舊的一輪不註冊，新的一輪照常註冊', async () => {
    const resolveOldToken = deferToken();
    const store = setupStore({ auth: loggedInAuth(loginDataA) });
    await store.dispatch(setupPushRequest());
    await store.dispatch(logoutRequest());
    await store.advance(300);

    const { user, access_token: accessToken, expireIn } = loginDataB;
    await store.dispatch(loginSuccess({ user, accessToken, expireIn }));
    setup.mockResolvedValueOnce('new-token');
    await store.dispatch(setupPushRequest());
    resolveOldToken('old-token');
    await store.flush();

    expect(store.requests.map(({ data }) => JSON.parse(data).token)).toEqual(['new-token']);
    expect(deactivate).toHaveBeenCalledTimes(1);
  });
});
