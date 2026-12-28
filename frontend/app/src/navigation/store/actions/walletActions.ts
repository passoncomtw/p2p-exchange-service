import { createAction } from '@reduxjs/toolkit';
import type { CryptoWithdrawRequest, FiatDepositRequest, ListWalletLedgersParams } from '@/interfaces/wallet';

export const fetchWalletsRequest = createAction('wallet/fetchWalletsRequest');
export const fetchLedgersRequest = createAction<ListWalletLedgersParams>('wallet/fetchLedgersRequest');
/** 提幣、法幣充值與鏈上充值三種紀錄 */
export const fetchFundRecordsRequest = createAction<{ limit: number }>('wallet/fetchFundRecordsRequest');

export const fetchCryptoDepositInfoRequest = createAction('wallet/fetchCryptoDepositInfoRequest');
export const fetchCryptoWithdrawInfoRequest = createAction('wallet/fetchCryptoWithdrawInfoRequest');
export const cryptoWithdrawRequest = createAction<CryptoWithdrawRequest>('wallet/cryptoWithdrawRequest');

export const fetchFiatDepositRequest = createAction<number>('wallet/fetchFiatDepositRequest');
export const createFiatDepositRequest = createAction<Required<FiatDepositRequest>>('wallet/createFiatDepositRequest');
export const cancelFiatDepositRequest = createAction<number>('wallet/cancelFiatDepositRequest');
export const fetchFiatPaymentUrlRequest = createAction<number>('wallet/fetchFiatPaymentUrlRequest');
