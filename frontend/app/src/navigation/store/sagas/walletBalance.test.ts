import { beforeEach, describe, expect, test, vi } from 'vitest';
import { walletApi } from '@/apis';
import type { AppListWalletsResponse } from '@/interfaces/wallet';
import {
  apiError,
  CHINESE_TEXT,
  createWallet,
  initialState,
  loadedState,
  networkError,
  timeoutError,
} from '@/test/fixtures';
import { messagesOf, mockApi, pending, runSaga } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { fetchWalletsRequest } from '../actions/walletActions';
import { logout } from '../slices/authSlices';

const WALLETS_URL = '/app/wallets';

describe('錢包餘額 wallet/fetchWalletsRequest', () => {
  const listWallets = vi.fn<() => Promise<AppListWalletsResponse>>();
  const previous = loadedState();
  const runFetch = () =>
    runSaga([fetchWalletsRequest()], {
      state: previous,
      providers: [mockApi(walletApi.listWallets, listWallets)],
    });

  beforeEach(() => {
    listWallets.mockResolvedValue({ list: [createWallet('250')] });
  });

  test('W01 成功後以回應覆寫餘額', async () => {
    const { state } = await runFetch();

    expect(state.wallet).toEqual({ ...previous.wallet, wallets: [createWallet('250')] });
  });

  test('W02 重新載入期間保留舊餘額', async () => {
    listWallets.mockImplementation(pending);

    const { state } = await runFetch();

    expect(state.wallet).toEqual({ ...previous.wallet, walletsLoading: true });
  });

  test.each([
    { label: '空陣列', data: { list: [] } },
    { label: 'null', data: { list: null } },
    { label: '缺欄位', data: {} },
  ])('W03 list 為空值時餘額為空且不視為錯誤：$label', async ({ data }) => {
    listWallets.mockResolvedValue(data as unknown as AppListWalletsResponse);

    const { state } = await runFetch();

    expect(state.wallet).toMatchObject({ wallets: [], walletsLoading: false, walletsError: null });
    expect(state.notification.queue).toEqual([]);
  });

  test.fails('W04 data 為 null 時顯示中文提示（N3）', async () => {
    listWallets.mockResolvedValue(null as unknown as AppListWalletsResponse);

    const { state } = await runFetch();

    expect(state.wallet.walletsError).toMatch(CHINESE_TEXT);
  });

  test.each(['0', '0.000000000000000001', '-1', '999999999999999999.999999999999999999'])(
    'W05 餘額以字串原樣保存：%s',
    async (balance) => {
      listWallets.mockResolvedValue({ list: [createWallet(balance)] });

      const { state } = await runFetch();

      expect(state.wallet.wallets[0].availableBalance).toBe(balance);
    },
  );

  test.each([400, 403, 404, 409, 422, 429, 500])('W06 後端回 %i 時保留舊餘額並通知一次', async (status) => {
    listWallets.mockRejectedValue(apiError(status, '後端訊息'));

    const { state } = await runFetch();

    expect(state.wallet).toEqual({ ...previous.wallet, walletsError: '後端訊息' });
    expect(messagesOf(state)).toEqual(['後端訊息']);
  });

  test.fails.each([
    { label: '逾時', error: timeoutError() },
    { label: '無網路', error: networkError() },
  ])('W07 連線失敗時顯示中文提示：$label（N3）', async ({ error }) => {
    listWallets.mockRejectedValue(error);

    const { state } = await runFetch();

    expect(state.wallet.walletsError).toMatch(CHINESE_TEXT);
  });

  test.fails('W08 token 過期的 401 只登出一次、提示一次（#133）', async () => {
    const { dispatch, advance, replyError, getState, countOf } = setupStore(loadedState());
    await dispatch(fetchWalletsRequest());

    await replyError(WALLETS_URL, 401, '登入已過期');
    await advance(300);

    expect({ logouts: countOf(logout.type), notices: getState().notification.queue.length }).toEqual({
      logouts: 1,
      notices: 1,
    });
  });

  test('W09 連續載入兩次時不被較舊的回應覆蓋', async () => {
    const { dispatch, reply, getState } = setupStore(loadedState());
    await dispatch(fetchWalletsRequest());
    await dispatch(fetchWalletsRequest());

    await reply(WALLETS_URL, { list: [createWallet('1')] });
    await reply(WALLETS_URL, { list: [createWallet('2')] });

    expect(getState().wallet.wallets).toEqual([createWallet('2')]);
  });

  test('W10 沒有 token 時不發出網路請求', async () => {
    const { dispatch, requests } = setupStore(initialState);

    await dispatch(fetchWalletsRequest());

    expect(requests).toHaveLength(0);
  });

  test.fails('W10 沒有 token 時不向使用者顯示內部錯誤（N3）', async () => {
    const { dispatch, getState } = setupStore(initialState);

    await dispatch(fetchWalletsRequest());

    expect(messagesOf(getState()).join()).not.toContain('[HTTP]');
  });
});
