import { describe, expect, test } from 'vitest';
import { initialState, loadedState, loggedInAuth, loginDataA, loginDataB } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchWalletsRequest } from '../actions/walletActions';
import rootReducer from '../rootReducer';
import authReducer, { clearError, loginCancelled, logout, registerSuccess, sessionRestored, updateUser } from './authSlices';
import notificationReducer, { popNotification, pushNotification } from './notificationSlice';
import { emptyResource } from './resource';
import walletReducer, { setSelectedCurrency } from './walletSlice';

const unknownAction = { type: 'test/unknown' };

describe('未知 action', () => {
  test.each([
    {
      name: 'auth',
      state: authReducer(undefined, unknownAction),
      expected: {
        isAuthenticated: false,
        user: null,
        accessToken: null,
        expireIn: null,
        loading: false,
        error: null,
      },
    },
    {
      name: 'wallet',
      state: walletReducer(undefined, unknownAction),
      expected: {
        wallets: [],
        walletsLoaded: false,
        walletsLoading: false,
        walletsError: null,
        ledgers: [],
        ledgersTotal: 0,
        ledgersLoading: false,
        ledgersError: null,
        selectedCurrency: 'USDT',
        withdrawals: emptyResource(),
        fiatDeposits: emptyResource(),
        cryptoDeposits: emptyResource(),
        depositInfo: emptyResource(),
        withdrawInfo: emptyResource(),
        withdrawing: false,
        fiatDepositById: {},
        creatingFiatDeposit: false,
        cancellingFiatDeposit: false,
        fiatPayment: null,
        fiatPaymentLoading: false,
      },
    },
    {
      name: 'notification',
      state: notificationReducer(undefined, unknownAction),
      expected: { queue: [], nextId: 0 },
    },
  ])('S01 $name 回傳初始狀態', ({ state, expected }) => {
    expect(state).toEqual(expected);
  });
});

describe('auth slice', () => {
  const busy = { ...loggedInAuth(), loading: true, error: '錯誤' };

  test.each([
    { action: clearError(), expected: { ...busy, error: null } },
    { action: loginCancelled(), expected: { ...busy, loading: false } },
    { action: sessionRestored('token-new'), expected: { ...loggedInAuth(), accessToken: 'token-new' } },
    { action: sessionRestored(null), expected: initialState.auth },
    { action: registerSuccess(), expected: { ...busy, loading: false, error: null } },
    { action: updateUser(loginDataB.user), expected: { ...busy, user: loginDataB.user } },
    { action: logout(), expected: initialState.auth },
  ])('S02 $action.type 只改變對應欄位', ({ action, expected }) => {
    expect(authReducer(busy, action)).toEqual(expected);
  });
});

describe('啟動還原', () => {
  const persisted = { ...initialState.auth, user: loginDataA.user, expireIn: loginDataA.expireIn };

  test('S03 讀到 token 時還原登入，並清除暫態旗標', () => {
    const state = { ...initialState, auth: { ...persisted, loading: true, error: '上次的錯誤' } };

    expect(rootReducer(state, sessionRestored(loginDataA.access_token)).auth).toEqual(loggedInAuth());
  });

  test('S04 沒有讀到 token 時視為未登入，不保留使用者資料（#130）', () => {
    expect(rootReducer({ ...initialState, auth: persisted }, sessionRestored(null)).auth).toEqual(initialState.auth);
  });

  test('S05 還原出已過期 token 時先維持登入，第一個請求 401 後登出', async () => {
    const { dispatch, replyError, getState } = setupStore({ auth: { ...persisted, expireIn: 1 } });
    await dispatch(sessionRestored(loginDataA.access_token));
    expect(getState().auth.isAuthenticated).toBe(true);

    await dispatch(fetchWalletsRequest());
    await replyError('/app/wallets', 401, '登入已過期');

    expect(getState().auth).toEqual(initialState.auth);
  });
});

describe('wallet slice', () => {
  const { wallet } = loadedState();

  test('S06 setSelectedCurrency 只改變幣別', () => {
    expect(walletReducer(wallet, setSelectedCurrency('TWD'))).toEqual({ ...wallet, selectedCurrency: 'TWD' });
  });

  test('登出時除了通知以外的所有資料都回到初始狀態（#131）', () => {
    const notification = { queue: [{ id: '0', type: 'info' as const, message: '未讀' }], nextId: 1 };
    const state = { ...loadedState(), wallet: { ...wallet, selectedCurrency: 'TWD' }, notification };

    expect(rootReducer(state, logout())).toEqual({ ...initialState, notification });
  });
});

describe('notification slice', () => {
  const push = (state: typeof initialState.notification, message: string) =>
    notificationReducer(state, pushNotification({ type: 'info', message }));
  const empty = initialState.notification;

  test('S07 push 加入佇列尾端', () => {
    expect(push(push(empty, '一'), '二')).toEqual({
      queue: [
        { id: '0', type: 'info', message: '一' },
        { id: '1', type: 'info', message: '二' },
      ],
      nextId: 2,
    });
  });

  test('S07 pop 移除第一則，之後的 id 不重用', () => {
    const popped = notificationReducer(push(push(empty, '一'), '二'), popNotification());

    expect(push(popped, '三').queue.map(({ id, message }) => [id, message])).toEqual([
      ['1', '二'],
      ['2', '三'],
    ]);
  });

  test('S07 空佇列 pop 不拋錯', () => {
    expect(notificationReducer(empty, popNotification())).toEqual(empty);
  });

  test('S07 連續 push 1,000 則，順序與 id 遞增', () => {
    const messages = Array.from({ length: 1_000 }, (_, index) => `訊息 ${index}`);

    const { queue } = messages.reduce(push, empty);

    expect(queue.map(({ message }) => message)).toEqual(messages);
    expect(queue.map(({ id }) => Number(id))).toEqual(messages.map((_, index) => index));
  });

  test.each([
    { label: '空字串', payload: { type: 'error' as const, message: '', title: '標題' } },
    { label: '10,000 字元', payload: { type: 'error' as const, message: 'a'.repeat(10_000), title: '標題' } },
    { label: '含換行', payload: { type: 'error' as const, message: '第一行\n第二行', title: '標題' } },
    { label: '省略 title', payload: { type: 'error' as const, message: '訊息' } },
  ])('S08 通知內容原樣保存：$label', ({ payload }) => {
    expect(notificationReducer(empty, pushNotification(payload)).queue).toStrictEqual([{ id: '0', ...payload }]);
  });
});
