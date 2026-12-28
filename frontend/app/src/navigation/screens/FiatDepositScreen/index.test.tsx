import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { Linking } from 'react-native';
import type { FiatDepositItem } from '@/interfaces/wallet';
import {
  cancelFiatDepositRequest,
  fetchFiatDepositRequest,
  fetchFiatPaymentUrlRequest,
} from '@/navigation/store/actions/walletActions';
import { toLoaded } from '@/navigation/store/slices/resource';
import { fetchFiatDepositFailure, fetchFiatPaymentUrlSuccess } from '@/navigation/store/slices/walletSlice';
import { createFiatDeposit, initialState } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { mockAlert, renderScreen } from '@/test/renderScreen';
import FiatDepositScreen from '.';

const PAYMENT_URL = 'https://pay.test/pay/ecpay/token';
const screenElement = <FiatDepositScreen route={{ params: { id: 1 } }} />;

const renderDeposit = (overrides: Partial<FiatDepositItem> = {}) =>
  renderScreen(screenElement, {
    state: { wallet: { ...initialState.wallet, fiatDepositById: { 1: toLoaded(createFiatDeposit(overrides)) } } },
  });

const button = (name: string) => screen.queryByRole('button', { name });

describe('法幣充值訂單', () => {
  it('載入前讀取該筆訂單，讀取失敗時顯示提示', async () => {
    const { dispatched, update } = await renderScreen(screenElement);
    expect(dispatched(fetchFiatDepositRequest.type)).toEqual([fetchFiatDepositRequest(1)]);
    await update(fetchFiatDepositFailure({ id: 1, code: 'SERVER_ERROR', message: '訂單不存在' }));

    expect(screen.getByText('無法取得充值訂單')).toBeOnTheScreen();
  });

  it('信用卡取得付款連結後開啟一次，連結隨即清除', async () => {
    const open = jest.spyOn(Linking, 'openURL').mockResolvedValue(true);
    const { dispatched, update } = await renderDeposit();
    expect(button('前往綠界付款')).toBeNull();
    await fireEvent.press(button('取得付款連結')!);
    expect(dispatched(fetchFiatPaymentUrlRequest.type)).toEqual([fetchFiatPaymentUrlRequest(1)]);

    await update(fetchFiatPaymentUrlSuccess({ id: 1, paymentUrl: PAYMENT_URL }));
    await fireEvent.press(button('前往綠界付款')!);
    expect(open).toHaveBeenCalledWith(PAYMENT_URL);
    expect(button('前往綠界付款')).toBeNull();
  });

  it('ATM 顯示銀行代碼、虛擬帳號與繳費期限', async () => {
    await renderDeposit({
      paymentMethod: 'atm',
      bankCode: '812',
      virtualAccount: '9103522175887271',
      paymentExpireAt: '2026/01/02 00:00:00',
    });

    expect(screen.getByText('812')).toBeOnTheScreen();
    expect(screen.getByText('9103522175887271')).toBeOnTheScreen();
    expect(screen.getByText('2026/01/02 00:00:00')).toBeOnTheScreen();
    expect(button('取得付款連結')).toBeNull();
  });

  it('確認後才取消訂單', async () => {
    const dialog = mockAlert();
    const { dispatched } = await renderDeposit();
    await fireEvent.press(button('取消訂單')!);
    dialog.press('繼續等待');
    expect(dispatched(cancelFiatDepositRequest.type)).toEqual([]);

    dialog.press('取消訂單');
    expect(dispatched(cancelFiatDepositRequest.type)).toEqual([cancelFiatDepositRequest(1)]);
  });

  it.each([
    ['paid', '充值成功'],
    ['failed', '充值未完成'],
    ['expired', '充值未完成'],
    ['cancelled', '充值未完成'],
  ] as const)('%s 的訂單顯示「%s」且不可付款或取消', async (status, label) => {
    await renderDeposit({ status });

    expect(screen.getByText(label)).toBeOnTheScreen();
    expect(button('取得付款連結')).toBeNull();
    expect(button('取消訂單')).toBeNull();
    await fireEvent.press(button('返回錢包')!);
    expect(navigation.popTo).toHaveBeenCalledWith('Tabs', { screen: 'Wallet' });
  });
});
