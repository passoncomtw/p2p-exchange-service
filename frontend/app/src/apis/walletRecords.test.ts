import type { AxiosAdapter } from 'axios';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import httpClient, { setStoreRef } from './httpClient';
import { walletApi } from './walletApi';

const BACKEND_MAX_LIMIT = 100;
const BACKEND_DEFAULT_LIMIT = 20;

const lists = [
  { name: '提幣', load: (limit: number) => walletApi.listCryptoWithdrawals(limit) },
  { name: '法幣充值', load: (limit: number) => walletApi.listFiatDeposits(limit) },
  { name: '鏈上充值', load: (limit: number) => walletApi.listCryptoDeposits(limit) },
  { name: '流水', load: (limit: number) => walletApi.listLedgers({ currency: 'USDT', limit }) },
];

describe('資金紀錄分頁（#137）', () => {
  /** 由新到舊 */
  let records: { id: number }[];
  const requestedLimits: number[] = [];
  const beforeReply = vi.fn<(requestCount: number) => void>();

  // 比照後端：limit 超過上限時改回預設筆數
  const backend: AxiosAdapter = async (config) => {
    const { limit, offset } = config.params;
    requestedLimits.push(limit);
    beforeReply(requestedLimits.length);
    const size = limit > BACKEND_MAX_LIMIT ? BACKEND_DEFAULT_LIMIT : limit;
    const data = { list: records.slice(offset, offset + size), total: records.length };
    return { status: 200, statusText: 'OK', headers: {}, config, data: { data } };
  };

  const createRecords = (count: number) => Array.from({ length: count }, (_, index) => ({ id: count - index }));
  const addRecord = () => {
    records = [{ id: records.length + 1 }, ...records];
  };

  beforeEach(() => {
    records = createRecords(130);
    requestedLimits.length = 0;
    httpClient.defaults.adapter = backend;
    setStoreRef({ getState: () => ({ auth: { accessToken: 'token-a' } }), dispatch: vi.fn() });
  });

  test.each(lists)('Q03 $name有 130 筆時，連按載入更多只增不減且看得到最舊一筆', async ({ load }) => {
    const counts: number[] = [];
    for (const limit of [30, 60, 90, 120, 150]) counts.push((await load(limit)).list.length);

    expect(counts).toEqual([30, 60, 90, 120, 130]);
    expect((await load(150)).list).toEqual(records);
    expect(Math.max(...requestedLimits)).toBeLessThanOrEqual(BACKEND_MAX_LIMIT);
  });

  test.each([
    { total: 0, limit: 120, requests: [100] },
    { total: 1, limit: 120, requests: [100] },
    { total: 100, limit: 120, requests: [100] },
    { total: 101, limit: 120, requests: [100, 1] },
    { total: 1_000, limit: 99, requests: [99] },
    { total: 1_000, limit: 100, requests: [100] },
    { total: 1_000, limit: 101, requests: [100, 1] },
    { total: 1_000, limit: 200, requests: [100, 100] },
    { total: 1_000, limit: 201, requests: [100, 100, 1] },
    { total: 1_000, limit: 990, requests: [...Array(9).fill(100), 90] },
  ])('Q02 共 $total 筆、讀取 $limit 筆時分批正確', async ({ total, limit, requests }) => {
    records = createRecords(total);

    const page = await walletApi.listCryptoDeposits(limit);

    expect(page).toEqual({ list: records.slice(0, limit), total });
    expect(requestedLimits).toEqual(requests);
  });

  test('分批期間新增一筆紀錄時重新讀取，沒有重複或遺漏', async () => {
    beforeReply.mockImplementation((requestCount) => {
      if (requestCount === 2) addRecord();
    });

    const { list, total } = await walletApi.listFiatDeposits(150);

    expect(total).toBe(131);
    expect(list).toEqual(records);
  });

  test('紀錄持續新增時最多重讀三次，不會無限重試', async () => {
    beforeReply.mockImplementation(addRecord);

    await walletApi.listFiatDeposits(150);

    expect(requestedLimits).toHaveLength(6);
  });

  test('任一批失敗時整次失敗，不回傳不完整的清單', async () => {
    beforeReply.mockImplementation((requestCount) => {
      if (requestCount === 2) throw new Error('第二批失敗');
    });

    await expect(walletApi.listFiatDeposits(150)).rejects.toThrow('第二批失敗');
  });
});
