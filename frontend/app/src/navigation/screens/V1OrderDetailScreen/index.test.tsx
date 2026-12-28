import { act, fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { Clipboard } from 'react-native';
import type { Order } from '@/interfaces/order';
import { cancelOrderRequest, confirmOrderRequest, fetchOrderRequest } from '@/navigation/store/actions/orderActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { fetchOrderFailure, orderActionStart } from '@/navigation/store/slices/ordersSlice';
import { toLoaded } from '@/navigation/store/slices/resource';
import { createOrder, initialState, loggedInAuth, loginDataA } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { mockAlert, renderScreen } from '@/test/renderScreen';
import V1OrderDetailScreen from '.';

const paymentMethod = { bankName: '測試銀行', accountName: '測試戶名', accountNumber: '0001234567' };
const asSeller = { sellerId: loginDataA.user.id, buyerId: 99, listingType: 'buy' } as const;

const renderOrder = (overrides: Partial<Order> = {}) =>
  renderScreen(<V1OrderDetailScreen />, {
    params: { id: 1 },
    state: {
      auth: loggedInAuth(),
      orders: { ...initialState.orders, byId: { 1: toLoaded(createOrder({ paymentChannel: 'manual', ...overrides })) } },
    },
  });

const button = (name: string) => screen.queryByRole('button', { name });

describe('訂單詳情', () => {
  // 固定在下單後 5 分鐘；期限為下單後 15 分鐘
  beforeEach(() => jest.useFakeTimers({ now: new Date('2026-01-01T00:05:00Z') }));

  it('載入前讀取該筆訂單，讀取失敗時顯示無法取得', async () => {
    const { dispatched, update } = await renderScreen(<V1OrderDetailScreen />, { params: { id: 1 } });
    expect(dispatched(fetchOrderRequest.type)).toEqual([fetchOrderRequest(1)]);

    await update(fetchOrderFailure({ id: 1, code: 'SERVER_ERROR', message: '訂單不存在' }));
    expect(screen.getByText('無法取得訂單')).toBeOnTheScreen();
  });

  describe('買方待放行（人工匯款）', () => {
    it('顯示商家匯款帳號與放行倒數，不可放行', async () => {
      await renderOrder({ paymentMethod });

      expect(screen.getByText('等待商家放行')).toBeOnTheScreen();
      expect(screen.getByText('測試銀行')).toBeOnTheScreen();
      expect(screen.getByText('測試戶名')).toBeOnTheScreen();
      expect(screen.getByText('0001234567')).toBeOnTheScreen();
      expect(screen.getByText('進行中，剩 10:00 達放行時限')).toBeOnTheScreen();
      expect(button('確認放行')).toBeNull();
    });

    it('確認後才取消訂單', async () => {
      const dialog = mockAlert();
      const { dispatched } = await renderOrder({ paymentMethod });
      await fireEvent.press(button('取消訂單')!);
      dialog.press('返回');
      expect(dispatched(cancelOrderRequest.type)).toEqual([]);

      dialog.press('確定');
      expect(dispatched(cancelOrderRequest.type)).toEqual([cancelOrderRequest(1)]);
    });

    it('取消處理中不可再按', async () => {
      const { update } = await renderOrder({ paymentMethod });
      await update(orderActionStart());

      expect(button('取消訂單')).toBeDisabled();
    });

    it('超過放行時限時重新讀取並顯示已超過', async () => {
      const { dispatched } = await renderOrder({ paymentMethod });
      await act(async () => {
        jest.advanceTimersByTime(10 * 60_000);
      });

      expect(screen.getByText('已超過 15 分鐘放行時限')).toBeOnTheScreen();
      expect(dispatched(fetchOrderRequest.type)).toHaveLength(2);
    });
  });

  it('舊的綠界訂單不顯示匯款帳號，買方仍可取消', async () => {
    await renderOrder({ paymentChannel: 'ecpay' });

    expect(screen.queryByText('匯款帳號')).toBeNull();
    expect(button('取消訂單')).toBeEnabled();
  });

  it('買方的已付款訂單沒有取消與放行', async () => {
    await renderOrder({ status: 'paid', paymentMethod });

    expect(screen.queryByText('匯款帳號')).toBeNull();
    expect(button('取消訂單')).toBeNull();
    expect(button('確認放行')).toBeNull();
  });

  it('賣方待放行時可取消，不顯示匯款帳號', async () => {
    await renderOrder({ ...asSeller, paymentMethod });

    expect(screen.getByText('你的 USDT 已鎖定')).toBeOnTheScreen();
    expect(screen.queryByText('匯款帳號')).toBeNull();
    expect(button('取消訂單')).toBeEnabled();
  });

  it('賣方的已付款訂單確認後才放行', async () => {
    const dialog = mockAlert();
    const { dispatched } = await renderOrder({ ...asSeller, status: 'paid' });
    await fireEvent.press(button('確認放行')!);
    expect(dispatched(confirmOrderRequest.type)).toEqual([]);

    dialog.press('確認放行');
    expect(dispatched(confirmOrderRequest.type)).toEqual([confirmOrderRequest(1)]);
  });

  it.each([
    ['買方', {}, 'USDT 已到帳', '+9.96 USDT', '繼續購買', 'buy'],
    ['賣方', asSeller, 'USDT 已轉給商家', '−9.96 USDT', '繼續出售', 'sell'],
  ])('%s完成後顯示實際到帳數量，可繼續交易或查看錢包', async (_case, role, title, amount, again, side) => {
    await renderOrder({ ...role, status: 'completed', releasedAmount: '9.966666' });

    expect(screen.getByText(title)).toBeOnTheScreen();
    expect(screen.getByText(amount)).toBeOnTheScreen();
    await fireEvent.press(button(again)!);
    expect(navigation.popTo).toHaveBeenLastCalledWith('Tabs', { screen: 'Trade', params: { side } });
    await fireEvent.press(button('查看錢包')!);
    expect(navigation.popTo).toHaveBeenLastCalledWith('Tabs', { screen: 'Wallet' });
  });

  it.each(['cancelled', 'timeout'] as const)('%s 的訂單顯示已取消且沒有訂單操作', async (status) => {
    await renderOrder({ status, paymentMethod });

    expect(screen.getByText('已取消')).toBeOnTheScreen();
    expect(screen.getByText('訂單已取消，保留的數量已退回掛單。')).toBeOnTheScreen();
    expect(button('取消訂單')).toBeNull();
    expect(button('回到掛單')).toBeEnabled();
  });

  it('可複製匯款帳號並提示已複製', async () => {
    const copy = jest.spyOn(Clipboard, 'setString').mockImplementation(() => {});
    const { dispatched } = await renderOrder({ paymentMethod });
    await fireEvent.press(button('複製帳號')!);

    expect(copy).toHaveBeenCalledWith(paymentMethod.accountNumber);
    expect(dispatched(pushNotification.type)).toEqual([pushNotification({ type: 'success', message: '帳號已複製' })]);
  });
});
