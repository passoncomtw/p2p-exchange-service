import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import type { MarketListingItem } from '@/interfaces/listing';
import { createOrderRequest, fetchOrderUsageRequest } from '@/navigation/store/actions/orderActions';
import { fetchListingRequest } from '@/navigation/store/actions/listingActions';
import { fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { fetchListingFailure } from '@/navigation/store/slices/listingsSlice';
import { createOrderStart } from '@/navigation/store/slices/ordersSlice';
import { toLoaded } from '@/navigation/store/slices/resource';
import { createListing, createWallet, initialState, kycState, settings, type RootState } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import V1ListingDetailScreen from '.';

interface Scenario {
  listing?: Partial<MarketListingItem>;
  usage?: { activeOrders: number; cancelledToday: number };
  state?: Partial<RootState>;
  side?: 'buy' | 'sell';
}

// 單價 32.5、剩餘 100 USDT：可下單 100 至 3,250 元
const renderDetail = ({ listing, usage, state, side = 'buy' }: Scenario = {}) =>
  renderScreen(<V1ListingDetailScreen />, {
    params: { id: 1, side },
    state: {
      ...kycState('approved'),
      settings: { ...initialState.settings, system: toLoaded(settings) },
      listings: { ...initialState.listings, byId: { 1: toLoaded(createListing({ remainingAmount: 100, ...listing })) } },
      orders: { ...initialState.orders, usage: toLoaded(usage ?? { activeOrders: 0, cancelledToday: 0 }) },
      ...state,
    },
  });

const enterAmount = (value: string) => fireEvent.changeText(screen.getByLabelText('訂單金額'), value);
const buyButton = () => screen.getByRole('button', { name: '下單購買' });
const sellButton = () => screen.getByRole('button', { name: '下單出售' });

describe('掛單詳情', () => {
  it('載入前送出讀取要求並等待，讀取失敗時顯示無法取得', async () => {
    const { dispatched, update } = await renderScreen(<V1ListingDetailScreen />, { params: { id: 1 } });
    expect(dispatched(fetchListingRequest.type)).toEqual([fetchListingRequest(1)]);
    expect(dispatched(fetchOrderUsageRequest.type)).toHaveLength(1);
    expect(screen.queryByLabelText('訂單金額')).toBeNull();
    expect(screen.queryByText('無法取得掛單')).toBeNull();

    await update(fetchListingFailure({ id: 1, code: 'SERVER_ERROR', message: '掛單不存在' }));
    expect(screen.getByText('無法取得掛單')).toBeOnTheScreen();
  });

  it.each([
    ['低於下限', '99', '低於單筆最低限額 NT$ 100'],
    ['超過可售數量', '3251', '超過可下單上限 NT$ 3,250（受掛單剩餘數量限制）'],
    ['不是整數', '100.5', '請輸入整數金額（新台幣元）'],
  ])('金額%s時顯示原因且不可下單', async (_case, amount, message) => {
    const { dispatched } = await renderDetail();
    await enterAmount(amount);

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(buyButton()).toBeDisabled();
    await fireEvent.press(buyButton());
    expect(dispatched(createOrderRequest.type)).toEqual([]);
  });

  it('金額高於掛單單筆上限時不可下單', async () => {
    await renderDetail({ listing: { remainingAmount: 1_000, maxOrderFiat: 5_000 } });
    await enterAmount('5001');

    expect(screen.getByRole('alert')).toHaveTextContent(/NT\$ 5,000/);
    expect(buyButton()).toBeDisabled();
  });

  it('依單價預覽可得數量，金額無效時為 0', async () => {
    await renderDetail();
    expect(screen.getByText('0.00 USDT')).toBeOnTheScreen();
    await enterAmount('325');
    expect(screen.getByText('10.00 USDT')).toBeOnTheScreen();
    await enterAmount('99');
    expect(screen.getByText('0.00 USDT')).toBeOnTheScreen();
  });

  it('送出掛單編號與去除千分位的整數金額', async () => {
    const { dispatched } = await renderDetail();
    expect(buyButton()).toBeDisabled();
    await enterAmount('3,250');
    await fireEvent.press(buyButton());

    expect(dispatched(createOrderRequest.type)).toEqual([
      createOrderRequest({ listingId: 1, fiatAmount: '3250', userSells: false }),
    ]);
  });

  it('「最大」填入可下單上限', async () => {
    await renderDetail();
    await fireEvent.press(screen.getByRole('button', { name: '最大' }));

    expect(screen.getByLabelText('訂單金額')).toHaveDisplayValue('3250');
    expect(buyButton()).toBeEnabled();
  });

  it('下單處理中不可重複送出', async () => {
    const { dispatched, update } = await renderDetail();
    await enterAmount('100');
    // 處理中按鈕文字換成轉圈，先取得按鈕
    const submit = buyButton();
    await update(createOrderStart());
    await fireEvent.press(submit);

    expect(screen.queryByText('下單購買')).toBeNull();
    expect(dispatched(createOrderRequest.type)).toEqual([]);
  });

  it('未完成實名時不可下單，可前往實名檢查', async () => {
    await renderDetail({ state: kycState('pending') });
    await enterAmount('100');

    expect(screen.getByRole('alert')).toHaveTextContent('完成實名檢查後才能下單');
    expect(buyButton()).toBeDisabled();
    await fireEvent.press(screen.getByRole('button', { name: '前往實名檢查' }));
    expect(navigation.navigate).toHaveBeenCalledWith('Kyc', { note: '完成實名檢查後才能下單' });
  });

  it.each([
    ['已有進行中訂單', { activeOrders: 1, cancelledToday: 0 }, '你有一筆進行中的訂單，完成或取消後才能再下單'],
    ['今日取消次數已滿', { activeOrders: 0, cancelledToday: 3 }, '今日已取消 3 次，暫停下單至明日'],
  ])('%s時不可下單', async (_case, usage, message) => {
    await renderDetail({ usage });

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(buyButton()).toBeDisabled();
  });

  it('出售時受可用餘額限制，送出出售訂單', async () => {
    const { dispatched } = await renderDetail({
      side: 'sell',
      state: { wallet: { ...initialState.wallet, walletsLoaded: true, wallets: [createWallet('10')] } },
    });
    expect(dispatched(fetchWalletsRequest.type)).toHaveLength(1);

    await enterAmount('326');
    expect(screen.getByRole('alert')).toHaveTextContent('可用 USDT 不足，最多可出售 NT$ 325');
    expect(sellButton()).toBeDisabled();

    await enterAmount('325');
    await fireEvent.press(sellButton());
    expect(dispatched(createOrderRequest.type)).toEqual([
      createOrderRequest({ listingId: 1, fiatAmount: '325', userSells: true }),
    ]);
  });
});
