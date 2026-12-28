import { describe, expect, test, vi } from 'vitest';
import type { SystemSettings } from '@/apis/systemSettingsApi';
import type { MarketListingItem } from '@/interfaces/listing';
import type { Order } from '@/interfaces/order';
import { navigationRef } from '@/navigation/navigationRef';
import { validateOrder, type OrderConditions } from '@/rules/orderRules';
import { createListing, createOrder, loggedInAuth, settings, timeoutError } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import {
  cancelOrderRequest,
  confirmOrderRequest,
  createOrderRequest,
  fetchOrderRequest,
  fetchOrdersRequest,
  fetchOrderUsageRequest,
} from '../actions/orderActions';
import { SUBMIT_COOLDOWN_MS } from './requestHelpers';

const ORDERS_URL = '/app/orders';
const orderUrl = (id: number, action = '') => `/app/orders/${id}${action}`;
const LISTING_ID = 5;

const placeOrder = createOrderRequest({ listingId: LISTING_ID, fiatAmount: '325', userSells: false });
const conditions = (overrides: Partial<OrderConditions> = {}): OrderConditions => ({
  listing: createListing(),
  settings,
  kycStatus: 'approved',
  usage: { activeOrders: 0, cancelledToday: 0 },
  userSells: false,
  available: '0',
  ...overrides,
});
const isAccepted = (amount: string, overrides?: Partial<OrderConditions>) =>
  amount !== '' && validateOrder(conditions(overrides), amount) === '';

/** 使用者停留在掛單詳情 */
const showListingDetail = (id = LISTING_ID) =>
  vi.mocked(navigationRef.getCurrentRoute).mockReturnValue({ key: 'k', name: 'ListingDetail', params: { id } });

const setupLoggedIn = () => setupStore({ auth: loggedInAuth() });
type TestStore = ReturnType<typeof setupStore>;

describe('下單條件', () => {
  test.each(['0', '-1', '', '1.5', 'abc'])('D01 金額「%s」不可送出', (amount) => {
    expect(isAccepted(amount)).toBe(false);
  });

  test.each([
    { amount: '99', accepted: false },
    { amount: '100', accepted: true },
    { amount: '10000', accepted: true },
    { amount: '10001', accepted: false },
  ])('D02 限額 100 至 10,000，金額 $amount 可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted(amount)).toBe(accepted);
  });

  test.each<{ label: string; listing: Partial<MarketListingItem>; platform: Partial<SystemSettings> }>([
    {
      label: '掛單較嚴',
      listing: { minOrderFiat: 200, maxOrderFiat: 5_000 },
      platform: { orderMinFiat: '100', orderMaxFiat: '10000' },
    },
    {
      label: '平台較嚴',
      listing: { minOrderFiat: 100, maxOrderFiat: 10_000 },
      platform: { orderMinFiat: '200', orderMaxFiat: '5000' },
    },
  ])('D03 掛單與平台限額取較嚴格者：$label', ({ listing, platform }) => {
    const limits = { listing: createListing(listing), settings: { ...settings, ...platform } };

    expect(['199', '200', '5000', '5001'].map((amount) => isAccepted(amount, limits))).toEqual([
      false,
      true,
      true,
      false,
    ]);
  });

  test.each([
    { amount: '325', accepted: true },
    { amount: '326', accepted: false },
  ])('D04 剩餘 10 USDT、單價 32.5，金額 $amount 可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted(amount, { listing: createListing({ remainingAmount: 10 }) })).toBe(accepted);
  });

  test('D05 出售且可用 USDT 不足單筆下限時不可送出', () => {
    const selling = { userSells: true, available: '3' };

    expect(isAccepted('100', selling)).toBe(false);
    expect(validateOrder(conditions(selling), '')).toBe('可用 USDT 不足，未達此掛單單筆最低限額 NT$ 100');
  });

  test('出售且可用 USDT 少於掛單剩餘時，以可用餘額為上限', () => {
    const selling = { userSells: true, available: '10' };

    expect(isAccepted('325', selling)).toBe(true);
    expect(validateOrder(conditions(selling), '326')).toBe('可用 USDT 不足，最多可出售 NT$ 325');
  });

  test.each(['none', 'pending', 'rejected'] as const)('K01 實名狀態 %s 不可下單', (kycStatus) => {
    expect(isAccepted('100', { kycStatus })).toBe(false);
  });

  test.each([
    { label: '進行中訂單為上限 - 1', activeOrders: 1, cancelledToday: 0, accepted: true },
    { label: '進行中訂單達上限', activeOrders: 2, cancelledToday: 0, accepted: false },
    { label: '今日取消為上限 - 1', activeOrders: 0, cancelledToday: 2, accepted: true },
    { label: '今日取消達上限', activeOrders: 0, cancelledToday: 3, accepted: false },
  ])('D11 $label，可否送出：$accepted', async ({ activeOrders, cancelledToday, accepted }) => {
    const store = setupLoggedIn();
    await store.dispatch(fetchOrderUsageRequest());
    const active = Array.from({ length: activeOrders }, (_, id) => createOrder({ id, status: 'matched' }));
    await store.reply(ORDERS_URL, { list: [...active, createOrder({ id: 9, status: 'completed' })], cancelledToday });

    const usage = store.getState().orders.usage.data!;

    expect(usage).toEqual({ activeOrders, cancelledToday });
    expect(isAccepted('100', { usage, settings: { ...settings, maxActiveOrders: 2 } })).toBe(accepted);
  });
});

describe('下單', () => {
  test('D06 下單成功後以回傳的 id 導到訂單詳情，並通知一次', async () => {
    showListingDetail();
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);
    expect(JSON.parse(store.requests[0].data)).toEqual({ listingId: LISTING_ID, fiatAmount: '325' });

    await store.reply(ORDERS_URL, { id: 77, orderNo: 'P2P77' });

    expect(navigationRef.dispatch).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ type: 'REPLACE', payload: expect.objectContaining({ name: 'OrderDetail', params: { id: 77 } }) }),
    );
    expect(store.messages()).toEqual(['訂單已建立']);
  });

  test.each([
    { label: '返回其他畫面', leave: () => vi.mocked(navigationRef.getCurrentRoute).mockReturnValue({ key: 'k', name: 'Trade' }) },
    { label: '開啟另一筆掛單', leave: () => showListingDetail(LISTING_ID + 1) },
  ])('等待回應時使用者已$label，下單成功後不導頁', async ({ leave }) => {
    showListingDetail();
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);
    leave();

    await store.reply(ORDERS_URL, { id: 77, orderNo: 'P2P77' });

    expect(navigationRef.dispatch).not.toHaveBeenCalled();
    expect(store.messages()).toEqual(['訂單已建立']);
  });

  const expectOrderFailed = (store: TestStore, message: string) => {
    expect(navigationRef.dispatch).not.toHaveBeenCalled();
    expect(store.messages()).toEqual([message]);
    expect(store.getState().orders.creating).toBe(false);
    expect(store.requestCountOf(ORDERS_URL)).toBe(1);
  };

  test.each([400, 403, 404, 409, 422, 429, 500])('D07 下單回 %i 時不導頁、錯誤一次並可再送出', async (status) => {
    showListingDetail();
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);

    await store.replyError(ORDERS_URL, status, '後端訊息');

    expectOrderFailed(store, '後端訊息');
  });

  test('D07 下單逾時時不導頁、錯誤一次並可再送出', async () => {
    showListingDetail();
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);

    await store.replyConnectionError(ORDERS_URL, timeoutError());

    expectOrderFailed(store, '連線逾時，請稍後再試');
  });

  test('D08 連點下單兩次只送出一次', async () => {
    const store = setupLoggedIn();

    await store.dispatch(placeOrder);
    await store.dispatch(placeOrder);

    expect(store.requestCountOf(ORDERS_URL)).toBe(1);
  });

  test('D08 下單成功到畫面切換完成之間再點一次，不會多下一筆', async () => {
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);
    await store.reply(ORDERS_URL, { id: 77, orderNo: 'P2P77' });

    await store.dispatch(placeOrder);
    expect(store.requestCountOf(ORDERS_URL)).toBe(1);
    expect(store.getState().orders.creating).toBe(true);

    await store.advance(SUBMIT_COOLDOWN_MS);
    expect(store.getState().orders.creating).toBe(false);
  });

  test('D09 下單逾時但後端已建立時不自動重送，重讀列表可看到訂單', async () => {
    const store = setupLoggedIn();
    await store.dispatch(placeOrder);
    await store.replyConnectionError(ORDERS_URL, timeoutError());
    await store.advance(60_000);
    expect(store.requestCountOf(ORDERS_URL)).toBe(1);

    await store.dispatch(fetchOrdersRequest({ limit: 20 }));
    await store.reply(ORDERS_URL, { list: [createOrder({ id: 77 })], cancelledToday: 0 });
    await store.reply(ORDERS_URL, { list: [], cancelledToday: 0 });

    expect(store.getState().orders.list.data?.orders.map(({ id }) => id)).toEqual([77]);
  });
});

describe('取消與放行', () => {
  const operations = [
    { label: '取消', request: cancelOrderRequest, action: '/cancel', status: 'cancelled', done: '訂單已取消' },
    { label: '放行', request: confirmOrderRequest, action: '/confirm', status: 'completed', done: '已確認放行' },
  ] as const;

  test.each(operations)('$label成功後通知一次並重讀訂單，重讀完成才可再操作', async ({ request, action, status, done }) => {
    const store = setupLoggedIn();
    await store.dispatch(request(1));

    await store.reply(orderUrl(1, action), null);
    expect(store.getState().orders.acting).toBe(true);
    await store.reply(orderUrl(1), createOrder({ status }));

    expect(store.getState().orders.byId[1].data?.status).toBe(status);
    expect(store.getState().orders.acting).toBe(false);
    expect(store.messages()).toEqual([done]);
  });

  test.each(operations)('D08 連點$label兩次只送出一次', async ({ request, action }) => {
    const store = setupLoggedIn();

    await store.dispatch(request(1));
    await store.dispatch(request(1));

    expect(store.requestCountOf(orderUrl(1, action))).toBe(1);
  });

  test.each(operations)('D10 $label失敗（狀態已改變）時錯誤一次並重讀該訂單', async ({ request, action }) => {
    const store = setupLoggedIn();
    await store.dispatch(request(1));

    await store.replyError(orderUrl(1, action), 409, '訂單狀態已改變');
    await store.reply(orderUrl(1), createOrder({ status: 'timeout' }));

    expect(store.messages()).toEqual(['訂單狀態已改變']);
    expect(store.getState().orders.byId[1].data?.status).toBe('timeout');
    expect(store.getState().orders.acting).toBe(false);
  });

  test('重讀也失敗時仍可再操作', async () => {
    const store = setupLoggedIn();
    await store.dispatch(cancelOrderRequest(1));

    await store.replyConnectionError(orderUrl(1, '/cancel'), timeoutError());
    await store.replyConnectionError(orderUrl(1), timeoutError());

    expect(store.messages()).toEqual(['連線逾時，請稍後再試']);
    expect(store.getState().orders.acting).toBe(false);
  });

  test('操作前送出的讀取較晚回來時，不覆蓋重讀的結果', async () => {
    const store = setupLoggedIn();
    await store.dispatch(fetchOrderRequest(1));
    await store.dispatch(cancelOrderRequest(1));
    await store.reply(orderUrl(1, '/cancel'), null);

    await store.reply(orderUrl(1), createOrder({ status: 'cancelled' }), 'newest');
    await store.reply(orderUrl(1), createOrder({ status: 'matched' }));

    expect(store.getState().orders.byId[1].data?.status).toBe('cancelled');
  });
});

describe('訂單列表', () => {
  const createOrders = (count: number): Order[] =>
    Array.from({ length: count }, (_, index) => createOrder({ id: count - index }));

  /** 比照後端：每次最多 100 筆；買入 bought 筆、沒有賣出 */
  async function loadOrders(store: TestStore, bought: Order[], limit: number) {
    await store.dispatch(fetchOrdersRequest({ limit }));
    for (let answered = store.requests.length - 2; answered < store.requests.length; answered += 1) {
      const { role, limit: pageLimit, offset } = store.requests[answered].params;
      const stored = role === 'buyer' ? bought : [];
      expect(pageLimit).toBeLessThanOrEqual(100);
      await store.reply(ORDERS_URL, { list: stored.slice(offset, offset + pageLimit), cancelledToday: 0 });
    }
    return store.getState().orders.list.data!;
  }

  test.each([
    { limit: 100, loaded: 100, hasMore: true },
    { limit: 120, loaded: 101, hasMore: false },
  ])('D12 單邊共 101 筆、limit $limit 時取得 $loaded 筆，還有更多：$hasMore', async ({ limit, loaded, hasMore }) => {
    const list = await loadOrders(setupLoggedIn(), createOrders(101), limit);

    expect(list.orders).toHaveLength(loaded);
    expect(new Set(list.orders.map(({ id }) => id)).size).toBe(loaded);
    expect(list.hasMore).toBe(hasMore);
  });

  test('分批期間新增一筆訂單造成位移時，沒有重複', async () => {
    const store = setupLoggedIn();
    const orders = createOrders(150);
    await store.dispatch(fetchOrdersRequest({ limit: 120 }));
    await store.reply(ORDERS_URL, { list: orders.slice(0, 100), cancelledToday: 0 });
    await store.reply(ORDERS_URL, { list: [], cancelledToday: 0 });

    // 位移一筆：第二批的第一筆與第一批最後一筆相同
    await store.reply(ORDERS_URL, { list: orders.slice(99, 119), cancelledToday: 0 });

    const ids = store.getState().orders.list.data!.orders.map(({ id }) => id);
    expect(new Set(ids).size).toBe(ids.length);
  });
});
