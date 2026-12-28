import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { Clipboard } from 'react-native';
import type { ExchangeRate } from '@/interfaces/exchangeRate';
import type { CryptoDepositInfo } from '@/interfaces/wallet';
import { createFiatDepositRequest, fetchCryptoDepositInfoRequest } from '@/navigation/store/actions/walletActions';
import { toLoaded } from '@/navigation/store/slices/resource';
import { createFiatDepositStart, fetchCryptoDepositInfoFailure } from '@/navigation/store/slices/walletSlice';
import { depositInfo, initialState, kycState, settings } from '@/test/fixtures';
import { renderScreen } from '@/test/renderScreen';
import CryptoDepositScreen from '.';

const exchangeRate = { available: true, rate: '32.5', updatedAt: '2026-01-01T00:00:00Z' } as ExchangeRate;

const renderDeposit = ({ info, rate = exchangeRate }: { info?: Partial<CryptoDepositInfo>; rate?: ExchangeRate } = {}) =>
  renderScreen(<CryptoDepositScreen />, {
    state: {
      ...kycState('approved'),
      settings: { ...initialState.settings, system: toLoaded(settings), exchangeRate: toLoaded(rate) },
      wallet: { ...initialState.wallet, depositInfo: toLoaded({ ...depositInfo, ...info }) },
    },
  });

const openTab = (name: string) => fireEvent.press(screen.getByRole('tab', { name }));
const enterAmount = (value: string) => fireEvent.changeText(screen.getByLabelText('支付金額（NT$）'), value);
const createButton = () => screen.getByRole('button', { name: '建立充值訂單' });

describe('鏈上充值', () => {
  it('未通過實名時顯示實名檢查，且不讀取充值地址', async () => {
    const { dispatched } = await renderScreen(<CryptoDepositScreen />, { state: kycState('none') });

    expect(screen.getByText('完成實名檢查後才能充值')).toBeOnTheScreen();
    expect(dispatched(fetchCryptoDepositInfoRequest.type)).toEqual([]);
  });

  it('專屬地址顯示地址與 QR Code，不顯示 Memo，可複製', async () => {
    const copy = jest.spyOn(Clipboard, 'setString').mockImplementation(() => {});
    await renderDeposit({ info: { memoRequired: false, memo: '' } });

    expect(screen.getByText(depositInfo.address)).toBeOnTheScreen();
    expect(screen.getByLabelText('充值地址 QR Code')).toBeOnTheScreen();
    expect(screen.queryByText('備註 Memo（必填）')).toBeNull();
    await fireEvent.press(screen.getByRole('button', { name: '複製地址' }));
    expect(copy).toHaveBeenCalledWith(depositInfo.address);
    expect(screen.getByRole('button', { name: '已複製地址' })).toBeOnTheScreen();
  });

  it('共用地址顯示 Memo 與必填提醒', async () => {
    await renderDeposit();

    expect(screen.getByText(depositInfo.memo)).toBeOnTheScreen();
    expect(screen.getByText('轉帳時務必填寫備註 Memo，否則無法入帳')).toBeOnTheScreen();
  });

  it('地址讀取失敗時顯示提示', async () => {
    const { update } = await renderScreen(<CryptoDepositScreen />, { state: kycState('approved') });
    await update(fetchCryptoDepositInfoFailure({ code: 'SERVER_ERROR', message: '服務暫停' }));

    expect(screen.getByText('無法取得充值地址')).toBeOnTheScreen();
  });
});

describe('建立法幣充值', () => {
  it.each([
    ['信用卡', 'credit'],
    ['帳戶匯款', 'atm'],
  ] as const)('%s送出金額與付款方式', async (tab, method) => {
    const { dispatched } = await renderDeposit();
    await openTab(tab);
    await enterAmount('325');
    expect(screen.getByText('10.00 USDT')).toBeOnTheScreen();
    await fireEvent.press(createButton());

    expect(dispatched(createFiatDepositRequest.type)).toEqual([createFiatDepositRequest({ amount: '325', method })]);
  });

  it.each(['99', '50001'])('金額 %s 超出範圍時不可建立', async (amount) => {
    await renderDeposit();
    await openTab('信用卡');
    await enterAmount(amount);

    expect(screen.getByRole('alert')).toHaveTextContent('金額須介於 NT$ 100 – 50,000');
    expect(createButton()).toBeDisabled();
  });

  it('匯率過期時暫停建立', async () => {
    await renderDeposit({ rate: { ...exchangeRate, available: false } });
    await openTab('信用卡');
    await enterAmount('325');

    expect(screen.getByText('超過 3 小時未更新，暫停充值')).toBeOnTheScreen();
    expect(createButton()).toBeDisabled();
  });

  it('建立中不可重複送出', async () => {
    const { dispatched, update } = await renderDeposit();
    await openTab('信用卡');
    await enterAmount('325');
    const button = createButton();
    await update(createFiatDepositStart());
    await fireEvent.press(button);

    expect(dispatched(createFiatDepositRequest.type)).toEqual([]);
  });
});
