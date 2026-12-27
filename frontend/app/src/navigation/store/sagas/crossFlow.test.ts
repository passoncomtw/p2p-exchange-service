import { describe, expect, test, vi } from 'vitest';
import {
  createLedger,
  createWallet,
  credentials,
  initialState,
  loadedState,
  loggedInAuth,
  loginDataA,
  loginDataB,
} from '@/test/fixtures';
import { pending } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { notificationManager } from '@pkg/notifications';
import { loginRequest, logoutRequest } from '../actions/authActions';
import { fetchLedgersRequest, fetchWalletsRequest } from '../actions/walletActions';
import { logout } from '../slices/authSlices';

const LOGIN_URL = '/app/auth/login';
const WALLETS_URL = '/app/wallets';
const LEDGERS_URL = '/app/wallets/USDT/ledgers';

const deactivate = vi.mocked(notificationManager.deactivate);
type TestStore = ReturnType<typeof setupStore>;

async function logoutCompletely({ dispatch, advance }: TestStore) {
  await dispatch(logoutRequest());
  await advance(300);
}

async function loginAs({ dispatch, reply }: TestStore, data: typeof loginDataA) {
  await dispatch(loginRequest(credentials));
  await reply(LOGIN_URL, data);
}

describe('跨流程競態與換帳號', () => {
  test('X01 密碼錯誤後立刻以正確密碼登入，登入狀態維持（#132）', async () => {
    deactivate.mockImplementation(pending);
    const store = setupStore();
    await store.dispatch(loginRequest(credentials));
    await store.replyError(LOGIN_URL, 401, '帳號或密碼錯誤');
    await store.advance(100);

    await loginAs(store, loginDataA);
    await store.advance(3_300);

    expect(store.getState().auth.isAuthenticated).toBe(true);
  });

  test('X02 登出後才回來的餘額不寫回 store（#131）', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchWalletsRequest());
    await logoutCompletely(store);

    await store.reply(WALLETS_URL, { list: [createWallet('100')] });

    expect(store.getState().wallet).toEqual(initialState.wallet);
  });

  test('X03 登出後才回來的流水不寫回 store（#131）', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchLedgersRequest({ currency: 'USDT' }));
    await logoutCompletely(store);

    await store.reply(LEDGERS_URL, { list: [createLedger('100')], total: 1 });

    expect(store.getState().wallet).toEqual(initialState.wallet);
  });

  test('X04 換帳號後錢包載入失敗，不顯示前一帳號的餘額（#131）', async () => {
    const store = setupStore(loadedState(loginDataA));
    await logoutCompletely(store);
    await loginAs(store, loginDataB);
    await store.dispatch(fetchWalletsRequest());

    await store.replyError(WALLETS_URL, 500, '系統忙碌中');

    expect(store.getState().wallet.wallets).toEqual([]);
  });

  test('X05 換帳號後錢包尚未回應，不顯示前一帳號的餘額（#131）', async () => {
    const store = setupStore(loadedState(loginDataA));
    await logoutCompletely(store);
    await loginAs(store, loginDataB);

    await store.dispatch(fetchWalletsRequest());

    expect(store.getState().wallet).toMatchObject({ wallets: [], walletsLoading: true });
  });

  test('X06 登出後以同帳號重新登入，使用新 token 且無殘留 error', async () => {
    const store = setupStore({ auth: { ...loggedInAuth(loginDataA), error: '舊錯誤' } });
    const renewed = { ...loginDataA, access_token: 'token-a-renewed' };
    await logoutCompletely(store);

    await loginAs(store, renewed);

    expect(store.getState().auth).toEqual(loggedInAuth(renewed));
  });

  test('X07 登入未完成時登出，之後不會變成已登入（N2）', async () => {
    const store = setupStore();
    await store.dispatch(loginRequest(credentials));
    await logoutCompletely(store);

    await store.reply(LOGIN_URL, loginDataA);

    expect(store.getState().auth.isAuthenticated).toBe(false);
  });

  test('剛登出後登入又被登出中斷時，不會卡在登入中（N2）', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(logoutRequest());
    await store.dispatch(loginRequest(credentials));

    await store.dispatch(logoutRequest());
    await store.advance(300);

    expect(store.getState().auth).toEqual(initialState.auth);
  });

  test('登出後才回來的 401 不再提示，也不影響新登入（#133）', async () => {
    const store = setupStore(loadedState(loginDataA));
    await store.dispatch(fetchWalletsRequest());
    await store.dispatch(fetchLedgersRequest({ currency: 'USDT' }));
    await store.replyError(WALLETS_URL, 401, 'Unauthorized');
    await store.advance(300);
    await loginAs(store, loginDataB);

    await store.replyError(LEDGERS_URL, 401, 'Unauthorized');
    await store.advance(300);

    expect(store.getState().auth).toEqual(loggedInAuth(loginDataB));
    expect(store.getState().notification.queue.map(({ message }) => message)).toEqual(['登入已過期，請重新登入']);
  });

  test('X08 登出等待推播停用時登入，新 token 不被清除（#133）', async () => {
    deactivate.mockImplementation(pending);
    const store = setupStore(loadedState(loginDataA));
    await store.dispatch(logoutRequest());
    await store.advance(1_000);

    await loginAs(store, loginDataB);
    await store.advance(2_300);

    expect(store.getState().auth.accessToken).toBe(loginDataB.access_token);
  });

  test('X09 餘額與流水同時 401，只登出一次、提示一次（#133）', async () => {
    const store = setupStore(loadedState());
    await store.dispatch(fetchWalletsRequest());
    await store.dispatch(fetchLedgersRequest({ currency: 'USDT' }));

    await store.replyError(WALLETS_URL, 401, '登入已過期');
    await store.replyError(LEDGERS_URL, 401, '登入已過期');
    await store.advance(300);

    expect({
      logouts: store.countOf(logout.type),
      deactivations: deactivate.mock.calls.length,
      notices: store.getState().notification.queue.length,
    }).toEqual({ logouts: 1, deactivations: 1, notices: 1 });
  });

  test('X10 登出後讀取錢包，不發出請求也不改變餘額與流水', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await logoutCompletely(store);

    await store.dispatch(fetchWalletsRequest());
    await store.dispatch(fetchLedgersRequest({ currency: 'USDT' }));

    expect(store.requests).toHaveLength(0);
    expect(store.getState().wallet).toMatchObject({ wallets: [], ledgers: [], ledgersTotal: 0 });
  });

  test.each([
    { label: '登入', url: LOGIN_URL, action: loginRequest(credentials) },
    { label: '餘額', url: WALLETS_URL, action: fetchWalletsRequest() },
    { label: '流水', url: LEDGERS_URL, action: fetchLedgersRequest({ currency: 'USDT' }) },
  ])('X11 $label失敗後其他 flow 仍正常', async ({ url, action }) => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(action);
    await store.replyError(url, 500, '系統忙碌中');

    await loginAs(store, loginDataB);
    await store.dispatch(fetchWalletsRequest());
    await store.reply(WALLETS_URL, { list: [createWallet('7')] });

    expect(store.getState().auth).toEqual(loggedInAuth(loginDataB));
    expect(store.getState().wallet.wallets).toEqual([createWallet('7')]);
  });
});
