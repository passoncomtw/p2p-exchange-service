import { describe, expect, test } from 'vitest';
import { loggedInAuth } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchFundRecordsRequest } from '../actions/walletActions';
import { selectHasMoreRecords } from '../selectors';

const lists = [
  { label: '提幣', key: 'withdrawals', url: '/app/wallets/crypto/withdrawals' },
  { label: '法幣充值', key: 'fiatDeposits', url: '/app/wallets/fiat/deposits' },
  { label: '鏈上充值', key: 'cryptoDeposits', url: '/app/wallets/crypto/deposits' },
] as const;

const createRecords = (count: number) => Array.from({ length: count }, (_, id) => ({ id }));

/** 三個列表各有 total 筆，後端依 limit 與 offset 回傳 */
async function loadRecords(total: number, limit: number) {
  const store = setupStore({ auth: loggedInAuth() });
  const records = createRecords(total);
  await store.dispatch(fetchFundRecordsRequest({ limit }));
  for (let answered = 0; answered < store.requests.length; answered += 1) {
    const { url, params } = store.requests[answered];
    await store.reply(url!, { list: records.slice(params.offset, params.offset + params.limit), total });
  }
  return store;
}

const loadedCounts = ({ getState }: ReturnType<typeof setupStore>) =>
  lists.map(({ key }) => getState().wallet[key].data?.list.length);

describe('資金紀錄分頁', () => {
  test.each([
    { total: 0, loaded: 0, hasMore: false },
    { total: 1, loaded: 1, hasMore: false },
    { total: 30, loaded: 30, hasMore: false },
    { total: 31, loaded: 30, hasMore: true },
  ])('Q01 limit 30、三個列表各 $total 筆，顯示載入更多：$hasMore', async ({ total, loaded, hasMore }) => {
    const store = await loadRecords(total, 30);

    expect(loadedCounts(store)).toEqual([loaded, loaded, loaded]);
    expect(selectHasMoreRecords(store.getState(), 30)).toBe(hasMore);
    expect(store.messages()).toEqual([]);
  });

  test.each([90, 100])('Q02 limit %i 時三個列表都取得足夠筆數', async (limit) => {
    expect(loadedCounts(await loadRecords(130, limit))).toEqual([limit, limit, limit]);
  });

  test('Q03 limit 120 時三個列表都增加到 120 筆，不會縮回 20 筆', async () => {
    expect(loadedCounts(await loadRecords(130, 120))).toEqual([120, 120, 120]);
  });

  test.each(lists)('Q04 $label失敗時其他兩個照常顯示，錯誤一次', async ({ key: failedKey }) => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchFundRecordsRequest({ limit: 30 }));

    for (const { key, url } of lists) {
      if (key === failedKey) await store.replyError(url, 500, '系統忙碌中');
      else await store.reply(url, { list: createRecords(1), total: 1 });
    }

    const { wallet } = store.getState();
    lists.forEach(({ key }) => expect(wallet[key].data?.list.length).toBe(key === failedKey ? undefined : 1));
    expect(wallet[failedKey].error).toBe('系統忙碌中');
    expect(store.messages()).toEqual(['系統忙碌中']);
  });
});
