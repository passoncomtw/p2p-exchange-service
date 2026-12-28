import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { cryptoWithdrawRequest } from '@/navigation/store/actions/walletActions';
import { toLoaded } from '@/navigation/store/slices/resource';
import { cryptoWithdrawStart, fetchCryptoWithdrawInfoFailure } from '@/navigation/store/slices/walletSlice';
import type { KycStatus } from '@/interfaces/kyc';
import { createWallet, initialState, kycState, withdrawInfo } from '@/test/fixtures';
import { mockAlert, renderScreen } from '@/test/renderScreen';
import CryptoWithdrawScreen from '.';

const ADDRESS = 'TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj';

const renderWithdraw = ({ available = '100', status = 'approved' as KycStatus } = {}) =>
  renderScreen(<CryptoWithdrawScreen />, {
    state: {
      ...kycState(status),
      wallet: {
        ...initialState.wallet,
        walletsLoaded: true,
        wallets: [createWallet(available)],
        withdrawInfo: toLoaded({ ...withdrawInfo, fee: '1', networkFee: '0.5' }),
      },
    },
  });

const fill = async (address: string, amount: string) => {
  await fireEvent.changeText(screen.getByLabelText('提幣地址'), address);
  await fireEvent.changeText(screen.getByLabelText('數量（USDT）'), amount);
};
const submitButton = () => screen.getByRole('button', { name: '送出提幣申請' });

describe('提幣', () => {
  it.each([
    ['地址格式錯誤', '0x1234', '20', '地址格式不正確（TRC20 地址為 T 開頭、34 碼）'],
    ['餘額不足', ADDRESS, '100.000001', '超過可用餘額'],
    ['低於最低數量', ADDRESS, '9.99', '最低提幣數量為 10.00 USDT（含手續費）'],
    ['超過 6 位小數', ADDRESS, '20.0000001', '最多只能輸入 6 位小數'],
  ])('%s時顯示原因且不可送出', async (_case, address, amount, message) => {
    const { alert } = mockAlert();
    await renderWithdraw();
    await fill(address, amount);

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(submitButton()).toBeDisabled();
    await fireEvent.press(submitButton());
    expect(alert).not.toHaveBeenCalled();
  });

  it('顯示平台手續費、網路費與扣除後的預估到帳', async () => {
    await renderWithdraw();
    expect(screen.getByText('1.00 USDT')).toBeOnTheScreen();
    expect(screen.getByText('0.50 USDT')).toBeOnTheScreen();
    expect(screen.getByText('—')).toBeOnTheScreen();

    await fill(ADDRESS, '20');
    expect(screen.getByText('18.50 USDT')).toBeOnTheScreen();
  });

  it('「全部」填入可用餘額並捨去到 6 位小數', async () => {
    await renderWithdraw({ available: '88.123456789' });
    await fireEvent.press(screen.getByRole('button', { name: '全部' }));

    expect(screen.getByLabelText('數量（USDT）')).toHaveDisplayValue('88.123456');
  });

  it('確認後才送出，並帶上畫面顯示的費用', async () => {
    const dialog = mockAlert();
    const { dispatched } = await renderWithdraw();
    await fill(ADDRESS, '20');
    await fireEvent.press(submitButton());
    expect(dialog.alert.mock.lastCall?.[1]).toContain('預估到帳 18.50 USDT');
    dialog.press('返回');
    expect(dispatched(cryptoWithdrawRequest.type)).toEqual([]);

    dialog.press('確認');
    expect(dispatched(cryptoWithdrawRequest.type)).toEqual([
      cryptoWithdrawRequest({ toAddress: ADDRESS, amount: '20', expectedFee: '1', expectedNetworkFee: '0.5' }),
    ]);
  });

  it('載入中不可重複送出', async () => {
    const { alert } = mockAlert();
    const { update } = await renderWithdraw();
    await fill(ADDRESS, '20');
    const submit = submitButton();
    await update(cryptoWithdrawStart());
    await fireEvent.press(submit);

    expect(alert).not.toHaveBeenCalled();
  });

  it('未通過實名時改顯示實名檢查', async () => {
    await renderWithdraw({ status: 'none' });

    expect(screen.getByText('完成實名檢查後才能提幣')).toBeOnTheScreen();
    expect(screen.queryByLabelText('提幣地址')).toBeNull();
  });

  it('費用讀取失敗時顯示無法載入', async () => {
    const { update } = await renderScreen(<CryptoWithdrawScreen />, { state: kycState('approved') });
    expect(screen.queryByText('無法載入')).toBeNull();
    await update(fetchCryptoWithdrawInfoFailure({ code: 'SERVER_ERROR', message: '服務暫停' }));

    expect(screen.getByText('無法載入')).toBeOnTheScreen();
  });
});
