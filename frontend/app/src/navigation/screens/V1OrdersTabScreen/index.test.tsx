import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import type { Order } from '@/interfaces/order';
import { fetchOrdersRequest } from '@/navigation/store/actions/orderActions';
import { fetchOrdersFailure, fetchOrdersSuccess } from '@/navigation/store/slices/ordersSlice';
import { createOrder, loggedInAuth } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import V1OrdersTabScreen from '.';

const renderOrders = async (orders?: Order[], hasMore = false) => {
  const view = await renderScreen(<V1OrdersTabScreen />, { state: { auth: loggedInAuth() } });
  if (orders) await view.update(fetchOrdersSuccess({ orders, hasMore }));
  return view;
};
const openTab = (name: string) => fireEvent.press(screen.getByRole('tab', { name }));

describe('訂單列表', () => {
  it('載入前讀取訂單，不先顯示沒有訂單', async () => {
    const { dispatched } = await renderOrders();

    expect(dispatched(fetchOrdersRequest.type)).toEqual([fetchOrdersRequest({ limit: 20 })]);
    expect(screen.queryByText('沒有這類訂單')).toBeNull();
  });

  it('讀取失敗時不顯示為沒有訂單', async () => {
    const { update } = await renderOrders();
    await update(fetchOrdersFailure({ code: 'SERVER_ERROR', message: '連線失敗' }));

    expect(screen.queryByText('沒有這類訂單')).toBeNull();
  });

  it('依分頁顯示進行中、已完成與已取消的訂單', async () => {
    await renderOrders([
      createOrder({ id: 1, status: 'matched', merchantName: '進行商家' }),
      createOrder({ id: 2, status: 'completed', releasedAmount: '9.99', merchantName: '完成商家' }),
      createOrder({ id: 3, status: 'timeout', merchantName: '逾時商家' }),
    ]);
    const visible = () => ['進行商家', '完成商家', '逾時商家'].filter((name) => screen.queryByText(new RegExp(name)));

    expect(visible()).toEqual(['進行商家']);
    await openTab('已完成');
    expect(visible()).toEqual(['完成商家']);
    await openTab('已取消');
    expect(visible()).toEqual(['逾時商家']);
    expect(screen.getByText('保留數量已退回掛單')).toBeOnTheScreen();
  });

  it('該分頁沒有訂單時顯示提示', async () => {
    await renderOrders([createOrder({ status: 'matched' })]);
    await openTab('已完成');

    expect(screen.getByText('沒有這類訂單')).toBeOnTheScreen();
  });

  it('點選訂單前往詳情', async () => {
    await renderOrders([createOrder({ id: 8 })]);
    await fireEvent.press(screen.getByRole('button', { name: /待商家放行/ }));

    expect(navigation.navigate).toHaveBeenCalledWith('OrderDetail', { id: 8 });
  });

  it('載入更多會多讀一頁', async () => {
    const { dispatched } = await renderOrders([createOrder()], true);
    await fireEvent.press(screen.getByRole('button', { name: '載入更多' }));

    expect(dispatched(fetchOrdersRequest.type).at(-1)).toEqual(fetchOrdersRequest({ limit: 40 }));
  });
});
