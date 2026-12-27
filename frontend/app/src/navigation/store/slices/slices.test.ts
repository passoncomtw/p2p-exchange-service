import { describe, expect, test } from 'vitest';
import { createWallet, initialState, loadedState, loggedInAuth, loginDataA, loginDataB } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchWalletsRequest } from '../actions/walletActions';
import rootReducer from '../rootReducer';
import authReducer, { clearError, logout, registerSuccess, resetTransient, updateUser } from './authSlices';
import notificationReducer, { popNotification, pushNotification } from './notificationSlice';
import walletReducer, { resetWallet, setSelectedCurrency } from './walletSlice';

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
        walletsLoading: false,
        walletsError: null,
        ledgers: [],
        ledgersTotal: 0,
        ledgersLoading: false,
        ledgersError: null,
        selectedCurrency: 'USDT',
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
    { action: resetTransient(), expected: { ...busy, loading: false, error: null } },
    { action: registerSuccess(), expected: { ...busy, loading: false, error: null } },
    { action: updateUser(loginDataB.user), expected: { ...busy, user: loginDataB.user } },
    { action: logout(), expected: initialState.auth },
  ])('S02 $action.type 只改變對應欄位', ({ action, expected }) => {
    expect(authReducer(busy, action)).toEqual(expected);
  });
});

describe('啟動還原', () => {
  test('S03 還原後清除暫態旗標，保留登入狀態與 token', () => {
    const restored = { ...initialState, auth: { ...loggedInAuth(), loading: true, error: '上次的錯誤' } };

    expect(rootReducer(restored, resetTransient()).auth).toEqual(loggedInAuth());
  });

  test.fails('S04 還原出已登入但沒有 token 時視為未登入（#130）', () => {
    const restored = { ...initialState, auth: { ...loggedInAuth(), accessToken: null } };

    expect(rootReducer(restored, resetTransient()).auth.isAuthenticated).toBe(false);
  });

  test('S05 還原出已過期 token 時先維持登入，第一個請求 401 後登出', async () => {
    const { dispatch, replyError, getState } = setupStore({ auth: loggedInAuth({ ...loginDataA, expireIn: 1 }) });
    await dispatch(resetTransient());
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

  test('S06 resetWallet 回到初始狀態', () => {
    const changed = { ...wallet, wallets: [createWallet('1')], selectedCurrency: 'TWD' };

    expect(walletReducer(changed, resetWallet())).toEqual(initialState.wallet);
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
