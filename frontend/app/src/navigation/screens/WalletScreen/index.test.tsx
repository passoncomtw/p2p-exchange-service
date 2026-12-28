import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import {
  fetchFundRecordsRequest,
  fetchLedgersRequest,
  fetchWalletsRequest,
} from '@/navigation/store/actions/walletActions';
import { fetchWalletsSuccess } from '@/navigation/store/slices/walletSlice';
import { toLoaded } from '@/navigation/store/slices/resource';
import { createFiatDeposit, createLedger, initialState, loadedState } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import WalletScreen from '.';

const available = () => screen.getByTestId('wallet-available-usdt');
const loadMore = () => screen.queryByRole('button', { name: '載入更多' });

describe('錢包', () => {
  it('餘額載入前顯示「—」，載入後顯示可用餘額與鎖定明細', async () => {
    const { update } = await renderScreen(<WalletScreen />);
    expect(available()).toHaveTextContent('—');

    await update(
      fetchWalletsSuccess([
        {
          currency: 'USDT',
          availableBalance: '1234.569',
          frozenBalance: '60',
          withdrawLocked: '10',
          orderLocked: '20',
          depositLocked: '30',
        },
      ]),
    );
    expect(available()).toHaveTextContent('1,234.56');
    ['60.00', '10.00', '20.00', '30.00'].forEach((amount) => expect(screen.getByText(amount)).toBeOnTheScreen());
  });

  it('沒有紀錄時顯示提示，且沒有載入更多', async () => {
    await renderScreen(<WalletScreen />);

    expect(screen.getByText('尚無紀錄')).toBeOnTheScreen();
    expect(loadMore()).toBeNull();
  });

  it('列出入帳與扣款紀錄', async () => {
    const state = loadedState();
    await renderScreen(<WalletScreen />, {
      state: {
        ...state,
        wallet: {
          ...state.wallet,
          ledgers: [
            { ...createLedger('100'), type: 'crypto_deposit' },
            { ...createLedger('-20'), type: 'withdraw' },
          ],
        },
      },
    });

    expect(screen.getByText('充值（TRC20）')).toBeOnTheScreen();
    expect(screen.getByText('+100.00')).toBeOnTheScreen();
    expect(screen.getByText('提幣扣款')).toBeOnTheScreen();
    expect(screen.getByText('−20.00')).toBeOnTheScreen();
    expect(screen.queryByText('尚無紀錄')).toBeNull();
  });

  it('還有較舊的紀錄時，載入更多會多讀一頁', async () => {
    const state = loadedState();
    const { dispatched } = await renderScreen(<WalletScreen />, {
      state: { ...state, wallet: { ...state.wallet, ledgersTotal: 31 } },
    });
    expect(dispatched(fetchWalletsRequest.type)).toHaveLength(1);
    expect(dispatched(fetchLedgersRequest.type)).toEqual([fetchLedgersRequest({ currency: 'USDT', limit: 30 })]);

    await fireEvent.press(loadMore()!);
    expect(dispatched(fetchLedgersRequest.type).at(-1)).toEqual(fetchLedgersRequest({ currency: 'USDT', limit: 60 }));
    expect(dispatched(fetchFundRecordsRequest.type).at(-1)).toEqual(fetchFundRecordsRequest({ limit: 60 }));
    expect(loadMore()).toBeNull();
  });

  it('有待付款的充值時可前往該筆訂單', async () => {
    await renderScreen(<WalletScreen />, {
      state: {
        wallet: {
          ...initialState.wallet,
          fiatDeposits: toLoaded({ list: [createFiatDeposit({ id: 7 }), createFiatDeposit({ id: 6, status: 'paid' })], total: 2 }),
        },
      },
    });
    await fireEvent.press(screen.getByRole('button', { name: '有 1 筆充值尚未入帳，點此查看' }));

    expect(navigation.navigate).toHaveBeenCalledWith('FiatDeposit', { id: 7 });
  });

  it.each([
    ['充值', 'CryptoDeposit'],
    ['提幣', 'CryptoWithdraw'],
  ])('可前往%s', async (name, target) => {
    await renderScreen(<WalletScreen />);
    await fireEvent.press(screen.getByRole('button', { name }));

    expect(navigation.navigate).toHaveBeenCalledWith(target);
  });
});
