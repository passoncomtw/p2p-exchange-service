import AsyncStorage from '@react-native-async-storage/async-storage';
import * as SecureStore from 'expo-secure-store';
import { describe, expect, test, vi } from 'vitest';
import { authApi } from '@/apis';
import { credentials, initialState, loadedState } from '@/test/fixtures';
import { messagesOf, mockApi, pending, runSaga } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { invalidatePushSetupRuns, notificationManager } from '@pkg/notifications';
import { loginRequest, logoutRequest } from '../actions/authActions';
import { logout } from '../slices/authSlices';

const deactivate = vi.mocked(notificationManager.deactivate);
const multiRemove = vi.mocked(AsyncStorage.multiRemove);
const deleteToken = vi.mocked(SecureStore.deleteItemAsync);
const resolveAfter = (ms: number) => () => new Promise<void>((resolve) => setTimeout(resolve, ms));

describe('登出 auth/logoutRequest', () => {
  test('O01 依序作廢推播啟用、停用推播、刪除 token、清除本機資料、重置 auth', async () => {
    const { dispatch, getState } = setupStore(loadedState());
    const steps: string[] = [];
    vi.mocked(invalidatePushSetupRuns).mockImplementation(() => void steps.push('invalidate'));
    deactivate.mockImplementation(async () => void steps.push('deactivate'));
    deleteToken.mockImplementation(async () => void steps.push('delete token'));
    multiRemove.mockImplementation(async () => {
      steps.push(getState().auth.isAuthenticated ? 'clear storage' : 'clear storage after logout');
    });

    await dispatch(logoutRequest());

    expect(steps).toEqual(['invalidate', 'deactivate', 'delete token', 'clear storage']);
    expect(multiRemove).toHaveBeenCalledExactlyOnceWith(['authToken', 'expireIn', 'user', 'persist:root']);
    expect(getState().auth).toEqual(initialState.auth);
  });

  test('O02 未登入時登出不拋錯，auth 維持初始狀態', async () => {
    const { state, dispatchedTypes } = await runSaga([logoutRequest()]);

    expect(dispatchedTypes).toContain(logout.type);
    expect(multiRemove).toHaveBeenCalledTimes(1);
    expect(state).toEqual(initialState);
  });

  test('O03 停用推播失敗仍完成登出，不產生通知', async () => {
    deactivate.mockRejectedValue(new Error('push error'));

    const { state } = await runSaga([logoutRequest()], { state: loadedState() });

    expect(multiRemove).toHaveBeenCalledTimes(1);
    expect(state.auth).toEqual(initialState.auth);
    expect(state.notification.queue).toEqual([]);
  });

  test.each([
    { label: '2,999 ms 完成', deactivateImpl: resolveAfter(2_999), stillWaitingAt: 2_998 },
    { label: '剛好 3,000 ms 完成', deactivateImpl: resolveAfter(3_000), stillWaitingAt: 2_999 },
    { label: '永不回應', deactivateImpl: pending, stillWaitingAt: 2_999 },
  ])('O04 停用推播最多等待 3 秒：$label', async ({ deactivateImpl, stillWaitingAt }) => {
    deactivate.mockImplementation(deactivateImpl);
    const { dispatch, advance, getState } = setupStore(loadedState());

    await dispatch(logoutRequest());
    await advance(stillWaitingAt);
    expect(getState().auth.isAuthenticated).toBe(true);

    await advance(1);
    expect(getState().auth).toEqual(initialState.auth);
  });

  test('O05 authApi.logout 失敗仍清除 storage 並重置 auth', async () => {
    const failingLogout = vi.fn().mockRejectedValue(new Error('api error'));

    const { state } = await runSaga([logoutRequest()], {
      state: loadedState(),
      providers: [mockApi(authApi.logout, failingLogout)],
    });

    expect(failingLogout).toHaveBeenCalledTimes(1);
    expect(multiRemove).toHaveBeenCalledTimes(1);
    expect(state.auth).toEqual(initialState.auth);
  });

  test('O06 清除 storage 失敗仍重置 auth，之後可再登入（N1，#136）', async () => {
    multiRemove.mockRejectedValue(new Error('storage error'));
    const { dispatch, advance, requests, getState } = setupStore(loadedState());

    await dispatch(logoutRequest());
    await advance(300);
    const isAuthenticatedAfterLogout = getState().auth.isAuthenticated;
    await dispatch(loginRequest(credentials));

    expect({ isAuthenticatedAfterLogout, loginRequests: requests.length }).toEqual({
      isAuthenticatedAfterLogout: false,
      loginRequests: 1,
    });
  });

  test('推播、token、本機資料的清除全部失敗時，仍完成登出且不產生通知（#136）', async () => {
    deactivate.mockRejectedValue(new Error('push error'));
    deleteToken.mockRejectedValue(new Error('keychain error'));
    multiRemove.mockRejectedValue(new Error('storage error'));

    const { state } = await runSaga([logoutRequest()], { state: loadedState() });

    expect(state).toEqual(initialState);
  });

  test('O07 停用推播等待中再次登出，只執行一次並在 3 秒完成（#133）', async () => {
    deactivate.mockImplementation(pending);
    const { dispatch, advance, getState } = setupStore(loadedState());

    await dispatch(logoutRequest());
    await advance(2_000);
    await dispatch(logoutRequest());
    await advance(1_000);

    expect({
      deactivations: deactivate.mock.calls.length,
      isAuthenticated: getState().auth.isAuthenticated,
    }).toEqual({ deactivations: 1, isAuthenticated: false });
  });

  test('O08 登出完成後 300 ms 內再次登出，不重複執行（#133）', async () => {
    const { dispatch, advance, countOf } = setupStore(loadedState());

    await dispatch(logoutRequest());
    await advance(100);
    await dispatch(logoutRequest());
    await advance(300);

    expect(countOf(logout.type)).toBe(1);
  });

  test('O09 登出後 wallet 回到初始狀態（#131）', async () => {
    const { state } = await runSaga([logoutRequest()], { state: loadedState() });

    expect(state.wallet).toEqual(initialState.wallet);
  });

  test('登入過期的登出立即提示一次，手動登出不提示（#133）', async () => {
    deactivate.mockImplementation(pending);
    const { dispatch, getState } = setupStore(loadedState());

    await dispatch(logoutRequest({ sessionExpired: true }));
    await dispatch(logoutRequest({ sessionExpired: true }));

    expect(messagesOf(getState())).toEqual(['登入已過期，請重新登入']);
  });

  test('O10 登出保留未讀通知', async () => {
    const notification = { queue: [{ id: '0', type: 'info' as const, message: '未讀' }], nextId: 1 };

    const { state } = await runSaga([logoutRequest()], { state: { ...loadedState(), notification } });

    expect(state.auth).toEqual(initialState.auth);
    expect(state.notification).toEqual(notification);
  });
});
