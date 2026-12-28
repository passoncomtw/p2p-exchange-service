import type { UnknownAction } from '@reduxjs/toolkit';
import { describe, expect, test } from 'vitest';
import {
  createFiatDeposit,
  createKyc,
  createListing,
  createOrder,
  depositInfo,
  initialState,
  kycState,
  settings,
  withdrawInfo,
} from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { logoutRequest } from '../actions/authActions';
import { fetchKycRequest, submitKycRequest } from '../actions/kycActions';
import { fetchListingRequest, fetchListingsRequest } from '../actions/listingActions';
import {
  cancelOrderRequest,
  confirmOrderRequest,
  createOrderRequest,
  fetchOrderRequest,
  fetchOrdersRequest,
  fetchOrderUsageRequest,
} from '../actions/orderActions';
import { fetchExchangeRateRequest, fetchSettingsRequest } from '../actions/settingsActions';
import {
  cancelFiatDepositRequest,
  createFiatDepositRequest,
  cryptoWithdrawRequest,
  fetchCryptoDepositInfoRequest,
  fetchCryptoWithdrawInfoRequest,
  fetchFiatDepositRequest,
  fetchFiatPaymentUrlRequest,
  fetchFundRecordsRequest,
} from '../actions/walletActions';
import { logout } from '../slices/authSlices';

interface Flow {
  label: string;
  action: UnknownAction;
  url: string;
  data: unknown;
}

const emptyPage = { list: [], total: 0 };

const flows: Flow[] = [
  { label: '系統設定', action: fetchSettingsRequest(), url: '/app/system-settings', data: settings },
  {
    label: '匯率',
    action: fetchExchangeRateRequest(),
    url: '/app/exchange-rate',
    data: { available: false, source: 'binance_currency' },
  },
  { label: '實名狀態', action: fetchKycRequest(), url: '/app/kyc', data: createKyc('approved') },
  {
    label: '實名送審',
    action: submitKycRequest({ name: '王', idNumber: 'A123456789', frontPhoto: 'f', backPhoto: 'b' }),
    url: '/app/kyc',
    data: createKyc('pending'),
  },
  {
    label: '掛單列表',
    action: fetchListingsRequest({ side: 'buy', limit: 20 }),
    url: '/app/listings',
    data: { list: [createListing()] },
  },
  { label: '掛單詳情', action: fetchListingRequest(1), url: '/app/listings/1', data: createListing() },
  {
    label: '訂單列表',
    action: fetchOrdersRequest({ limit: 20 }),
    url: '/app/orders',
    data: { list: [createOrder()], cancelledToday: 0 },
  },
  {
    label: '下單限制',
    action: fetchOrderUsageRequest(),
    url: '/app/orders',
    data: { list: [createOrder()], cancelledToday: 0 },
  },
  { label: '訂單詳情', action: fetchOrderRequest(1), url: '/app/orders/1', data: createOrder() },
  {
    label: '下單',
    action: createOrderRequest({ listingId: 1, fiatAmount: '325', userSells: false }),
    url: '/app/orders',
    data: { id: 1, orderNo: 'P2P1' },
  },
  { label: '取消訂單', action: cancelOrderRequest(1), url: '/app/orders/1/cancel', data: null },
  { label: '放行', action: confirmOrderRequest(1), url: '/app/orders/1/confirm', data: null },
  {
    label: '資金紀錄',
    action: fetchFundRecordsRequest({ limit: 30 }),
    url: '/app/wallets/fiat/deposits',
    data: emptyPage,
  },
  {
    label: '充值地址',
    action: fetchCryptoDepositInfoRequest(),
    url: '/app/wallets/crypto/deposit-info',
    data: depositInfo,
  },
  {
    label: '提幣費用',
    action: fetchCryptoWithdrawInfoRequest(),
    url: '/app/wallets/crypto/withdraw-info',
    data: withdrawInfo,
  },
  {
    label: '提幣',
    action: cryptoWithdrawRequest({ toAddress: 'T', amount: '10', expectedNetworkFee: '1' }),
    url: '/app/wallets/crypto/withdraw',
    data: { id: 1, status: 'reviewing' },
  },
  {
    label: '充值訂單',
    action: fetchFiatDepositRequest(1),
    url: '/app/wallets/fiat/deposits/1',
    data: createFiatDeposit(),
  },
  {
    label: '建立充值',
    action: createFiatDepositRequest({ amount: '100', method: 'atm' }),
    url: '/app/wallets/fiat/deposit',
    data: { id: 1 },
  },
  { label: '取消充值', action: cancelFiatDepositRequest(1), url: '/app/wallets/fiat/deposits/1', data: null },
  {
    label: '付款連結',
    action: fetchFiatPaymentUrlRequest(1),
    url: '/app/wallets/fiat/deposits/1/payment-url',
    data: { id: 1, paymentUrl: 'https://pay.test' },
  },
];

describe('各領域共同的登出行為', () => {
  test.each(flows)('$label遇到 401 只登出一次、提示一次', async ({ action, url }) => {
    const store = setupStore(kycState('approved'));
    await store.dispatch(action);

    await store.replyError(url, 401, 'Unauthorized');
    await store.advance(300);

    expect(store.countOf(logout.type)).toBe(1);
    expect(store.messages()).toEqual(['登入已過期，請重新登入']);
    expect(store.getState()).toEqual({ ...initialState, notification: store.getState().notification });
  });

  test.each(flows)('$label的資料在登出後清空', async ({ action, url, data }) => {
    const store = setupStore(kycState('approved'));
    await store.dispatch(action);
    await store.reply(url, data);

    await store.dispatch(logoutRequest());
    await store.advance(300);

    expect(store.getState()).toEqual({ ...initialState, notification: store.getState().notification });
  });

  test.each(flows)('登出後才回來的$label不寫入', async ({ action, url, data }) => {
    const store = setupStore(kycState('approved'));
    await store.dispatch(action);
    await store.dispatch(logoutRequest());
    await store.advance(300);

    await store.reply(url, data);
    await store.advance(1_000);

    expect(store.getState()).toEqual(initialState);
  });
});
