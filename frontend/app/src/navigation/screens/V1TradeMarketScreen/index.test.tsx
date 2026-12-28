import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import type { MarketListingItem } from '@/interfaces/listing';
import { fetchListingsRequest } from '@/navigation/store/actions/listingActions';
import { fetchListingsFailure, fetchListingsSuccess } from '@/navigation/store/slices/listingsSlice';
import { createListing, loggedInAuth, loginDataA } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import V1TradeMarketScreen from '.';

const renderMarket = async (listings?: MarketListingItem[], hasMore = false) => {
  const view = await renderScreen(<V1TradeMarketScreen />, { state: { auth: loggedInAuth() } });
  if (listings) await view.update(fetchListingsSuccess({ side: 'buy', listings, hasMore }));
  return view;
};

describe('交易市場', () => {
  it('載入前讀取購買方向的掛單，不先顯示沒有掛單', async () => {
    const { dispatched } = await renderMarket();

    expect(dispatched(fetchListingsRequest.type)).toEqual([fetchListingsRequest({ side: 'buy', limit: 20 })]);
    expect(screen.queryByText('目前沒有可購買的掛單')).toBeNull();
  });

  it('沒有掛單時顯示提示', async () => {
    await renderMarket([]);

    expect(screen.getByText('目前沒有可購買的掛單')).toBeOnTheScreen();
  });

  it('讀取失敗時不顯示為沒有掛單', async () => {
    const { update } = await renderMarket();
    await update(fetchListingsFailure({ side: 'buy', code: 'SERVER_ERROR', message: '連線失敗' }));

    expect(screen.queryByText('目前沒有可購買的掛單')).toBeNull();
  });

  it('列出可下單的掛單並可前往詳情，不列出自己的掛單', async () => {
    await renderMarket([
      createListing({ id: 5, merchantName: '甲商家', remainingAmount: 100 }),
      createListing({ id: 6, merchantName: '自己', userId: loginDataA.user.id }),
    ]);
    expect(screen.getByText('甲商家')).toBeOnTheScreen();
    expect(screen.getByText('100.00 USDT')).toBeOnTheScreen();
    expect(screen.queryByText('自己')).toBeNull();

    await fireEvent.press(screen.getByRole('button', { name: '購買' }));
    expect(navigation.navigate).toHaveBeenCalledWith('ListingDetail', { id: 5, side: 'buy' });
  });

  it('可切換到出售', async () => {
    await renderMarket([]);
    await fireEvent.press(screen.getByRole('tab', { name: '出售 USDT' }));

    expect(navigation.setParams).toHaveBeenCalledWith({ side: 'sell' });
  });

  it('載入更多會多讀一頁', async () => {
    const { dispatched } = await renderMarket([createListing()], true);
    await fireEvent.press(screen.getByRole('button', { name: '載入更多' }));

    expect(dispatched(fetchListingsRequest.type).at(-1)).toEqual(fetchListingsRequest({ side: 'buy', limit: 40 }));
  });
});
