import { describe, expect, test, vi } from 'vitest';
import { navigationRef } from '@/navigation/navigationRef';
import { toWithdrawableAmount, validateWithdraw } from '@/rules/withdrawRules';
import { createWallet, depositInfo, kycState, loadedState, timeoutError, withdrawInfo } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { cryptoWithdrawRequest, fetchCryptoDepositInfoRequest } from '../actions/walletActions';
import { toLoaded } from '../slices/resource';
import { SUBMIT_COOLDOWN_MS } from './requestHelpers';

const WALLETS_URL = '/app/wallets';
const DEPOSIT_INFO_URL = '/app/wallets/crypto/deposit-info';
const WITHDRAW_INFO_URL = '/app/wallets/crypto/withdraw-info';
const WITHDRAW_URL = '/app/wallets/crypto/withdraw';

const ADDRESS = 'TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj';
const withdraw = cryptoWithdrawRequest({
  toAddress: ADDRESS,
  amount: '50',
  expectedFee: withdrawInfo.fee,
  expectedNetworkFee: withdrawInfo.networkFee,
});

const isAccepted = ({ address = ADDRESS, amount = '50', info = withdrawInfo, available = '100' }) =>
  address !== '' && amount !== '' && validateWithdraw({ address, amount }, info, available) === '';

/** 停留在提幣頁，費用已載入 */
function setupWithdraw() {
  vi.mocked(navigationRef.getCurrentRoute).mockReturnValue({ key: 'k', name: 'CryptoWithdraw' });
  const state = loadedState();
  return setupStore({ ...state, wallet: { ...state.wallet, withdrawInfo: toLoaded(withdrawInfo) } });
}

describe('鏈上充值地址', () => {
  test('C01 未通過實名時不呼叫 API', async () => {
    const store = setupStore(kycState('pending'));

    await store.dispatch(fetchCryptoDepositInfoRequest());

    expect(store.requests).toHaveLength(0);
    expect(store.getState().wallet.depositInfo.data).toBeNull();
  });

  test('C01 通過實名後取得充值地址', async () => {
    const store = setupStore(kycState('approved'));
    await store.dispatch(fetchCryptoDepositInfoRequest());

    await store.reply(DEPOSIT_INFO_URL, depositInfo);

    expect(store.getState().wallet.depositInfo).toEqual(toLoaded(depositInfo));
  });
});

describe('提幣條件', () => {
  test.each([
    { label: '33 碼', address: ADDRESS.slice(0, 33), accepted: false },
    { label: '34 碼', address: ADDRESS, accepted: true },
    { label: '35 碼', address: `${ADDRESS}a`, accepted: false },
    { label: '非 T 開頭', address: `A${ADDRESS.slice(1)}`, accepted: false },
    ...['0', 'O', 'I', 'l'].map((char) => ({
      label: `含 ${char}`,
      address: `${ADDRESS.slice(0, 33)}${char}`,
      accepted: false,
    })),
  ])('C02 地址$label，可否送出：$accepted', ({ address, accepted }) => {
    expect(isAccepted({ address })).toBe(accepted);
  });

  test('C02 地址檢查碼錯誤由後端 400 擋下', async () => {
    const toAddress = `${ADDRESS.slice(0, 33)}k`;
    expect(isAccepted({ address: toAddress })).toBe(true);
    const store = setupWithdraw();
    await store.dispatch(cryptoWithdrawRequest({ ...withdraw.payload, toAddress }));

    await store.replyError(WITHDRAW_URL, 400, '提幣地址不正確');

    expect(store.messages()).toEqual(['提幣地址不正確']);
    expect(navigationRef.goBack).not.toHaveBeenCalled();
  });

  test.each([
    { amount: '0', accepted: false },
    { amount: '-1', accepted: false },
    { amount: '1.', accepted: false },
    { amount: '.5', accepted: false },
    { amount: '1e3', accepted: false },
    { amount: '1,000', accepted: false },
    { amount: '12.123456', accepted: true },
    { amount: '12.1234567', accepted: false },
  ])('C03 數量 $amount，可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted({ amount, available: '10000' })).toBe(accepted);
  });

  test.each([
    { amount: '9.999999', accepted: false },
    { amount: '10', accepted: true },
    { amount: '100', accepted: true },
    { amount: '100.000001', accepted: false },
  ])('C04 最低 10、可用 100，數量 $amount 可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted({ amount })).toBe(accepted);
  });

  test.each([
    { label: '等於費用合計', amount: '2', accepted: false },
    { label: '比費用合計多 0.000001', amount: '2.000001', accepted: true },
  ])('C05 數量$label，可否送出：$accepted', ({ amount, accepted }) => {
    expect(isAccepted({ amount, info: { ...withdrawInfo, minAmount: '0.000001' } })).toBe(accepted);
  });

  test.each([
    { available: '0', filled: '0', accepted: false },
    { available: '0.0000001', filled: '0.000000', accepted: false },
    { available: '12.3456789', filled: '12.345678', accepted: true },
  ])('C06 可用 $available 時「全部」帶入 $filled，可否送出：$accepted', ({ available, filled, accepted }) => {
    expect(toWithdrawableAmount(available)).toBe(filled);
    expect(isAccepted({ amount: filled, available })).toBe(accepted);
  });
});

describe('提幣', () => {
  test('C07 成功後通知一次、重讀餘額並返回上一頁', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);
    expect(JSON.parse(store.requests[0].data)).toEqual(withdraw.payload);

    await store.reply(WITHDRAW_URL, { id: 1, status: 'reviewing' });
    await store.reply(WALLETS_URL, { list: [createWallet('50')] });

    expect(store.messages()).toEqual(['提幣申請已送出']);
    expect(store.getState().wallet.wallets).toEqual([createWallet('50')]);
    expect(navigationRef.goBack).toHaveBeenCalledOnce();
  });

  test('等待回應時使用者已離開提幣頁，成功後不再返回一次', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);
    vi.mocked(navigationRef.getCurrentRoute).mockReturnValue({ key: 'k', name: 'Wallet' });

    await store.reply(WITHDRAW_URL, { id: 1, status: 'reviewing' });

    expect(navigationRef.goBack).not.toHaveBeenCalled();
  });

  test('C08 費用已變更（409）時錯誤一次並重取費用，不自動重送', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);

    await store.replyError(WITHDRAW_URL, 409, '手續費已變更');
    await store.reply(WITHDRAW_INFO_URL, { ...withdrawInfo, fee: '2' });

    expect(store.getState().wallet.withdrawInfo.data?.fee).toBe('2');
    expect(store.getState().wallet.withdrawing).toBe(false);
    expect(store.messages()).toEqual(['手續費已變更']);
    expect(store.requestCountOf(WITHDRAW_URL)).toBe(1);
  });

  test('C08 費用已變更且重取也失敗時，保留舊值且只有一則錯誤', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);

    await store.replyError(WITHDRAW_URL, 409, '手續費已變更');
    await store.replyError(WITHDRAW_INFO_URL, 500, '系統忙碌中');

    expect(store.getState().wallet.withdrawInfo).toEqual(toLoaded(withdrawInfo));
    expect(store.getState().wallet.withdrawing).toBe(false);
    expect(store.messages()).toEqual(['手續費已變更']);
  });

  const expectWithdrawFailed = async (store: ReturnType<typeof setupStore>, message: string) => {
    await store.advance(60_000);
    expect(navigationRef.goBack).not.toHaveBeenCalled();
    expect(store.requestCountOf(WITHDRAW_URL)).toBe(1);
    expect(store.getState().wallet.withdrawing).toBe(false);
    expect(store.messages()).toEqual([message]);
  };

  test.each([400, 403, 429, 500])('C09 提幣回 %i 時不返回、不自動重送，錯誤一次', async (status) => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);

    await store.replyError(WITHDRAW_URL, status, '後端訊息');

    await expectWithdrawFailed(store, '後端訊息');
  });

  test('C09 提幣逾時時不返回、不自動重送，錯誤一次', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);

    await store.replyConnectionError(WITHDRAW_URL, timeoutError());

    await expectWithdrawFailed(store, '連線逾時，請稍後再試');
  });

  test('C10 連續送出兩次只呼叫一次 API，成功後畫面切換完成前也不會再送', async () => {
    const store = setupWithdraw();
    await store.dispatch(withdraw);
    await store.dispatch(withdraw);
    await store.reply(WITHDRAW_URL, { id: 1, status: 'reviewing' });

    await store.dispatch(withdraw);

    expect(store.requestCountOf(WITHDRAW_URL)).toBe(1);
    await store.advance(SUBMIT_COOLDOWN_MS);
    expect(store.getState().wallet.withdrawing).toBe(false);
  });
});
