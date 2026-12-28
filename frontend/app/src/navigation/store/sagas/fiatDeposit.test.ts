import { describe, expect, test, vi } from 'vitest';
import { navigationRef } from '@/navigation/navigationRef';
import { validateFiatDepositAmount } from '@/rules/fiatDepositRules';
import { createFiatDeposit, createKyc, kycState, timeoutError } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import {
  cancelFiatDepositRequest,
  createFiatDepositRequest,
  fetchFiatPaymentUrlRequest,
} from '../actions/walletActions';
import { persistConfig } from '../persistConfig';
import { clearFiatPaymentUrl } from '../slices/walletSlice';

const KYC_URL = '/app/kyc';
const CREATE_URL = '/app/wallets/fiat/deposit';
const DEPOSIT_URL = '/app/wallets/fiat/deposits/8';
const PAYMENT_URL = `${DEPOSIT_URL}/payment-url`;
const DEPOSIT_ID = 8;

const create = createFiatDepositRequest({ amount: '100', method: 'credit' });
const isAccepted = (amount: string) =>
  amount !== '' && validateFiatDepositAmount(amount, { min: 100, max: 50_000 }) === '';

const setupAt = (name: string, id?: number) => {
  vi.mocked(navigationRef.getCurrentRoute).mockReturnValue({ key: 'k', name, params: { id } });
  return setupStore(kycState('approved'));
};

describe('法幣充值金額', () => {
  test.each([
    { amount: '99', accepted: false },
    { amount: '100', accepted: true },
    { amount: '50000', accepted: true },
    { amount: '50001', accepted: false },
  ])('F01 限額 100 至 50,000，金額 $amount 可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted(amount)).toBe(accepted);
  });

  test.each(['', '0', '-1', '1.5'])('F02 金額「%s」不可送出', (amount) => {
    expect(isAccepted(amount)).toBe(false);
  });

  test('F02 金額 0100 可送出，且原樣傳給後端', async () => {
    expect(isAccepted('0100')).toBe(true);
    const store = setupAt('CryptoDeposit');

    await store.dispatch(createFiatDepositRequest({ amount: '0100', method: 'credit' }));

    expect(JSON.parse(store.requests[0].data).amount).toBe('0100');
  });
});

describe('建立法幣充值', () => {
  test.each([
    { method: 'credit' as const, message: '充值訂單已建立，請於 30 分鐘內完成付款' },
    { method: 'atm' as const, message: '充值訂單已建立，請依畫面指示匯款' },
  ])('F03 以 $method 建立成功後導到該筆訂單並通知一次', async ({ method, message }) => {
    const store = setupAt('CryptoDeposit');
    await store.dispatch(createFiatDepositRequest({ amount: '100', method }));
    expect(JSON.parse(store.requests[0].data)).toEqual({ amount: '100', method });

    await store.reply(CREATE_URL, { id: DEPOSIT_ID });

    expect(navigationRef.navigate).toHaveBeenCalledExactlyOnceWith('FiatDeposit', { id: DEPOSIT_ID });
    expect(store.messages()).toEqual([message]);
  });

  test.each([400, 409, 500])('F04 建立回 %i 時不導頁，錯誤一次', async (status) => {
    const store = setupAt('CryptoDeposit');
    await store.dispatch(create);

    await store.replyError(CREATE_URL, status, '後端訊息');

    expect(store.messages()).toEqual(['後端訊息']);
    expect(store.getState().wallet.creatingFiatDeposit).toBe(false);
    expect(store.requests).toHaveLength(1);
    expect(navigationRef.navigate).not.toHaveBeenCalled();
  });

  test('F04 建立逾時時不自動重送，錯誤一次', async () => {
    const store = setupAt('CryptoDeposit');
    await store.dispatch(create);

    await store.replyConnectionError(CREATE_URL, timeoutError());
    await store.advance(60_000);

    expect(store.messages()).toEqual(['連線逾時，請稍後再試']);
    expect(store.requests).toHaveLength(1);
  });

  test('F04 建立回 403 時錯誤一次並重讀實名狀態', async () => {
    const store = setupAt('CryptoDeposit');
    await store.dispatch(create);

    await store.replyError(CREATE_URL, 403, '尚未通過實名');
    await store.reply(KYC_URL, createKyc('rejected'));

    expect(store.messages()).toEqual(['尚未通過實名']);
    expect(store.getState().kyc.status.data?.status).toBe('rejected');
  });

  test('F07 連續建立兩次只呼叫一次 API', async () => {
    const store = setupAt('CryptoDeposit');

    await store.dispatch(create);
    await store.dispatch(create);

    expect(store.requestCountOf(CREATE_URL)).toBe(1);
  });
});

describe('付款連結', () => {
  test('F05 取得的連結開啟後即清除，且不持久化', async () => {
    const store = setupAt('FiatDeposit', DEPOSIT_ID);
    const payment = { id: DEPOSIT_ID, paymentUrl: 'https://pay.test/once' };
    await store.dispatch(fetchFiatPaymentUrlRequest(DEPOSIT_ID));
    await store.reply(PAYMENT_URL, payment);
    expect(store.getState().wallet.fiatPayment).toEqual(payment);

    await store.dispatch(clearFiatPaymentUrl());

    expect(store.getState().wallet.fiatPayment).toBeNull();
    expect(persistConfig.whitelist).toEqual(['auth']);
  });

  test('F05 取得失敗時錯誤一次，可再次取得', async () => {
    const store = setupAt('FiatDeposit', DEPOSIT_ID);
    await store.dispatch(fetchFiatPaymentUrlRequest(DEPOSIT_ID));

    await store.replyError(PAYMENT_URL, 409, '訂單已逾期');

    expect(store.getState().wallet).toMatchObject({ fiatPayment: null, fiatPaymentLoading: false });
    expect(store.messages()).toEqual(['訂單已逾期']);
  });
});

describe('取消法幣充值', () => {
  test('F06 取消成功後通知一次並返回錢包', async () => {
    const store = setupAt('FiatDeposit', DEPOSIT_ID);
    await store.dispatch(cancelFiatDepositRequest(DEPOSIT_ID));

    await store.reply(DEPOSIT_URL, null);

    expect(store.messages()).toEqual(['充值訂單已取消']);
    expect(navigationRef.dispatch).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({
        type: 'POP_TO',
        payload: expect.objectContaining({ name: 'Tabs', params: { screen: 'Wallet' } }),
      }),
    );
  });

  test('F06 取消失敗（已付款）時錯誤一次並重讀，不顯示為已取消', async () => {
    const store = setupAt('FiatDeposit', DEPOSIT_ID);
    await store.dispatch(cancelFiatDepositRequest(DEPOSIT_ID));

    await store.replyError(DEPOSIT_URL, 409, '訂單已付款');
    await store.reply(DEPOSIT_URL, createFiatDeposit({ id: DEPOSIT_ID, status: 'paid' }));

    expect(store.messages()).toEqual(['訂單已付款']);
    expect(store.getState().wallet.fiatDepositById[DEPOSIT_ID].data?.status).toBe('paid');
    expect(store.getState().wallet.cancellingFiatDeposit).toBe(false);
    expect(navigationRef.dispatch).not.toHaveBeenCalled();
  });

  test('F07 連續取消兩次只呼叫一次 API', async () => {
    const store = setupAt('FiatDeposit', DEPOSIT_ID);

    await store.dispatch(cancelFiatDepositRequest(DEPOSIT_ID));
    await store.dispatch(cancelFiatDepositRequest(DEPOSIT_ID));

    expect(store.requestCountOf(DEPOSIT_URL)).toBe(1);
  });
});
