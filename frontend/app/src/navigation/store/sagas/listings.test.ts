import { describe, expect, test } from 'vitest';
import type { MarketListingItem } from '@/interfaces/listing';
import { filterOrderableListings } from '@/rules/listingRules';
import { validateOrder } from '@/rules/orderRules';
import { createListing, loggedInAuth, loginDataA, settings } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchListingRequest, fetchListingsRequest } from '../actions/listingActions';

const LISTINGS_URL = '/app/listings';
const detailUrl = (id: number) => `/app/listings/${id}`;

const createListings = (count: number, overrides: Partial<MarketListingItem> = {}) =>
  Array.from({ length: count }, (_, index) => createListing({ id: index + 1, ...overrides }));

describe('掛單列表與詳情', () => {
  test.each([
    { label: '空列表', stored: 0, returned: 0, hasMore: false },
    { label: '1 筆', stored: 1, returned: 1, hasMore: false },
    { label: '剛好 limit', stored: 20, returned: 20, hasMore: true },
    { label: 'limit + 1', stored: 21, returned: 20, hasMore: true },
  ])('M01 $label：取得 $returned 筆，還有更多：$hasMore', async ({ stored, returned, hasMore }) => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchListingsRequest({ side: 'buy', limit: 20 }));

    // 後端最多回 limit 筆
    await store.reply(LISTINGS_URL, { list: createListings(stored).slice(0, store.requests[0].params.limit) });

    const { data, error } = store.getState().listings.market.buy;
    expect(data?.listings).toHaveLength(returned);
    expect(data?.hasMore).toBe(hasMore);
    expect(error).toBeNull();
    expect(store.messages()).toEqual([]);
  });

  test('M02 切換買賣方向後，較晚回來的舊請求不影響目前方向', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchListingsRequest({ side: 'buy', limit: 20 }));
    await store.dispatch(fetchListingsRequest({ side: 'sell', limit: 20 }));
    const [buyRequest, sellRequest] = store.requests;
    expect([buyRequest.params, sellRequest.params]).toEqual([{ limit: 20 }, { type: 'buy', limit: 20 }]);

    await store.reply(LISTINGS_URL, { list: [createListing({ id: 1 })] });
    expect(store.getState().listings.market.sell.data).toBeNull();
    await store.reply(LISTINGS_URL, { list: [createListing({ id: 2, type: 'buy' })] });

    const { buy, sell } = store.getState().listings.market;
    expect(buy.data?.listings.map(({ id }) => id)).toEqual([1]);
    expect(sell.data?.listings.map(({ id }) => id)).toEqual([2]);
  });

  test('M03 掛單詳情 404 時顯示錯誤', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchListingRequest(1));

    await store.replyError(detailUrl(1), 404, '掛單不存在');

    expect(store.getState().listings.byId[1]).toEqual({ data: null, loading: false, error: '掛單不存在' });
    expect(store.messages()).toEqual(['掛單不存在']);
  });

  test('M03 掛單已下架時不可下單', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchListingRequest(1));

    await store.reply(detailUrl(1), createListing({ status: 'cancelled' }));

    const listing = store.getState().listings.byId[1].data!;
    const conditions = {
      listing,
      settings,
      kycStatus: 'approved' as const,
      usage: { activeOrders: 0, cancelledToday: 0 },
      userSells: false,
      available: '0',
    };
    expect(validateOrder(conditions, '100')).toBe('此掛單已無法下單');
  });

  test('M03 A 詳情未回時切到 B，兩筆分開存放不互相覆蓋', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchListingRequest(1));
    await store.dispatch(fetchListingRequest(2));

    await store.reply(detailUrl(2), createListing({ id: 2 }));
    expect(store.getState().listings.byId[1]).toMatchObject({ data: null, loading: true });
    await store.reply(detailUrl(1), createListing({ id: 1 }));

    const { byId } = store.getState().listings;
    expect([byId[1].data?.id, byId[2].data?.id]).toEqual([1, 2]);
  });

  test('M04 出售方向有 21 筆時，載入更多後看得到第 21 筆', async () => {
    const stored = createListings(21, { type: 'buy' });
    const store = setupStore({ auth: loggedInAuth() });
    const load = async (limit: number) => {
      await store.dispatch(fetchListingsRequest({ side: 'sell', limit }));
      await store.reply(LISTINGS_URL, { list: stored.slice(0, store.requests.at(-1)?.params.limit) });
      return store.getState().listings.market.sell.data!;
    };

    expect((await load(20)).hasMore).toBe(true);
    const { listings, hasMore } = await load(40);

    expect(listings.at(-1)?.id).toBe(21);
    expect(hasMore).toBe(false);
  });

  test.each([
    { label: '自己的掛單', overrides: { userId: loginDataA.user.id } },
    // 3 USDT x 32.5 = 97.5 元，低於單筆下限 100 元
    { label: '剩餘換算低於單筆下限', overrides: { remainingAmount: 3 } },
  ])('M05 $label不列入可下單清單', ({ overrides }) => {
    const orderable = createListing({ id: 2 });

    expect(filterOrderableListings([createListing(overrides), orderable], loginDataA.user.id)).toEqual([orderable]);
  });
});
