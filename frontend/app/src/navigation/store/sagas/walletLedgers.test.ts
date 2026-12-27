import { beforeEach, describe, expect, test, vi } from 'vitest';
import { walletApi } from '@/apis';
import type { ListWalletLedgersParams, ListWalletLedgersResponse } from '@/interfaces/wallet';
import {
  apiError,
  CHINESE_TEXT,
  createLedger,
  createWallet,
  loadedState,
  networkError,
  timeoutError,
} from '@/test/fixtures';
import { messagesOf, mockApi, runSaga } from '@/test/runSaga';
import { setupStore } from '@/test/setupStore';
import { fetchLedgersRequest, fetchWalletsRequest } from '../actions/walletActions';

const ledgersUrl = (currency: string) => `/app/wallets/${currency}/ledgers`;

describe('錢包流水 wallet/fetchLedgersRequest', () => {
  const listLedgers = vi.fn<(params: ListWalletLedgersParams) => Promise<ListWalletLedgersResponse>>();
  const previous = loadedState();
  const runFetch = (params: ListWalletLedgersParams = { currency: 'USDT', limit: 30 }) =>
    runSaga([fetchLedgersRequest(params)], {
      state: previous,
      providers: [mockApi(walletApi.listLedgers, listLedgers)],
    });

  beforeEach(() => {
    listLedgers.mockResolvedValue({ list: [createLedger('5')], total: 1 });
  });

  test('G01 成功後以回應覆寫流水與總數', async () => {
    listLedgers.mockResolvedValue({ list: [createLedger('5'), createLedger('6')], total: 42 });

    const { state } = await runFetch();

    expect(listLedgers).toHaveBeenCalledExactlyOnceWith({ currency: 'USDT', limit: 30 });
    expect(state.wallet).toEqual({
      ...previous.wallet,
      ledgers: [createLedger('5'), createLedger('6')],
      ledgersTotal: 42,
    });
  });

  test('G02 只給 currency 時使用預設 limit 20、offset 0', async () => {
    const { dispatch, requests } = setupStore(loadedState());

    await dispatch(fetchLedgersRequest({ currency: 'USDT' }));

    expect(requests[0].params).toEqual({ limit: 20, offset: 0 });
  });

  test.each([
    { limit: 0, offset: 0 },
    { limit: -1, offset: 0 },
    { limit: 1, offset: 0 },
    { limit: 100, offset: 0 },
    { limit: 101, offset: 0 },
    { limit: 20, offset: 0 },
    { limit: 20, offset: -1 },
    { limit: 20, offset: Number.MAX_SAFE_INTEGER },
  ])('G03 分頁參數原樣送出：limit $limit、offset $offset', async (page) => {
    const { dispatch, requests } = setupStore(loadedState());

    await dispatch(fetchLedgersRequest({ currency: 'USDT', ...page }));

    expect(requests[0].params).toEqual(page);
  });

  test.each([
    { currency: '', url: '/app/wallets//ledgers' },
    { currency: 'USDT/..', url: '/app/wallets/USDT/../ledgers' },
    { currency: 'NOPE', url: '/app/wallets/NOPE/ledgers' },
  ])('G04 幣別未編碼直接放入路徑，後端錯誤時顯示訊息：「$currency」', async ({ currency, url }) => {
    const { dispatch, replyError, requests, getState } = setupStore(loadedState());
    await dispatch(fetchLedgersRequest({ currency }));
    expect(requests[0].url).toBe(url);

    await replyError(url, 404, '找不到幣別');

    expect(getState().wallet.ledgersError).toBe('找不到幣別');
  });

  test.each([
    { label: 'list 為空陣列', data: { list: [], total: 0 } },
    { label: 'list 為 null', data: { list: null, total: 0 } },
    { label: 'total 為 0', data: { total: 0 } },
    { label: 'total 為 null', data: { list: [], total: null } },
  ])('G05 沒有流水時不視為錯誤：$label', async ({ data }) => {
    listLedgers.mockResolvedValue(data as unknown as ListWalletLedgersResponse);

    const { state } = await runFetch();

    expect(state.wallet).toEqual({ ...previous.wallet, ledgers: [], ledgersTotal: 0 });
  });

  test.fails('G06 data 為 null 時顯示中文提示（N3）', async () => {
    listLedgers.mockResolvedValue(null as unknown as ListWalletLedgersResponse);

    const { state } = await runFetch();

    expect(state.wallet.ledgersError).toMatch(CHINESE_TEXT);
  });

  test.each([
    { label: '等於 limit', total: 30 },
    { label: '為 limit + 1', total: 31 },
    { label: '小於 list 長度', total: 0 },
  ])('G07 total 原樣保存：$label', async ({ total }) => {
    listLedgers.mockResolvedValue({ list: [createLedger('5')], total });

    const { state } = await runFetch();

    expect(state.wallet.ledgersTotal).toBe(total);
  });

  test.each([400, 403, 404, 409, 422, 429, 500])('G08 後端回 %i 時保留舊流水並通知一次', async (status) => {
    listLedgers.mockRejectedValue(apiError(status, '後端訊息'));

    const { state } = await runFetch();

    expect(state.wallet).toEqual({ ...previous.wallet, ledgersError: '後端訊息' });
    expect(messagesOf(state)).toEqual(['後端訊息']);
  });

  test.fails.each([
    { label: '逾時', error: timeoutError() },
    { label: '無網路', error: networkError() },
  ])('G09 連線失敗時顯示中文提示：$label（N3）', async ({ error }) => {
    listLedgers.mockRejectedValue(error);

    const { state } = await runFetch();

    expect(state.wallet.ledgersError).toMatch(CHINESE_TEXT);
  });

  test('G10 limit 30 未完成時改載 limit 60，只寫入後者', async () => {
    const { dispatch, reply, requests, getState } = setupStore(loadedState());
    await dispatch(fetchLedgersRequest({ currency: 'USDT', limit: 30 }));
    await dispatch(fetchLedgersRequest({ currency: 'USDT', limit: 60 }));

    await reply(ledgersUrl('USDT'), { list: [createLedger('30')], total: 30 });
    await reply(ledgersUrl('USDT'), { list: [createLedger('60')], total: 60 });

    expect(requests.map(({ params }) => params.limit)).toEqual([30, 60]);
    expect(getState().wallet).toMatchObject({ ledgers: [createLedger('60')], ledgersTotal: 60 });
  });

  test('G11 切換幣別後，不被較晚回來的前一幣別覆蓋', async () => {
    const { dispatch, reply, getState } = setupStore(loadedState());
    await dispatch(fetchLedgersRequest({ currency: 'AAA' }));
    await dispatch(fetchLedgersRequest({ currency: 'BBB' }));

    await reply(ledgersUrl('BBB'), { list: [createLedger('2')], total: 2 });
    await reply(ledgersUrl('AAA'), { list: [createLedger('1')], total: 1 });

    expect(getState().wallet).toMatchObject({ ledgers: [createLedger('2')], ledgersTotal: 2 });
  });

  test('G12 流水失敗不影響餘額的載入狀態', async () => {
    const { dispatch, reply, replyError, getState } = setupStore(loadedState());
    await dispatch(fetchWalletsRequest());
    await dispatch(fetchLedgersRequest({ currency: 'USDT' }));

    await replyError(ledgersUrl('USDT'), 500, '流水錯誤');
    expect(getState().wallet).toMatchObject({
      walletsLoading: true,
      walletsError: null,
      ledgersLoading: false,
      ledgersError: '流水錯誤',
    });

    await reply('/app/wallets', { list: [createWallet('9')] });
    expect(getState().wallet).toMatchObject({
      wallets: [createWallet('9')],
      walletsLoading: false,
      walletsError: null,
      ledgersError: '流水錯誤',
    });
  });
});
