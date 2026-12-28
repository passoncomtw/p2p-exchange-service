import { isKycApproved } from '@/constants/kyc';
import type rootReducer from './rootReducer';

type RootState = ReturnType<typeof rootReducer>;

export const selectKycApproved = (state: RootState) => isKycApproved(state.kyc.status.data?.status);

export const selectUsdtWallet = (state: RootState) =>
  state.wallet.wallets.find(({ currency }) => currency === 'USDT');

/** 流水與三種資金紀錄任一種的總數超過 limit，代表還有較舊的紀錄 */
export const selectHasMoreRecords = ({ wallet }: RootState, limit: number) =>
  [
    wallet.ledgersTotal,
    wallet.withdrawals.data?.total ?? 0,
    wallet.fiatDeposits.data?.total ?? 0,
    wallet.cryptoDeposits.data?.total ?? 0,
  ].some((total) => total > limit);
