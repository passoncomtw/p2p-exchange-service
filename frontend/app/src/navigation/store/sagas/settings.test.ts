import { describe, expect, test } from 'vitest';
import type { ExchangeRate } from '@/interfaces/exchangeRate';
import { getUsableRate } from '@/rules/fiatDepositRules';
import { depositInfo, kycState, loggedInAuth, settings } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchExchangeRateRequest, fetchSettingsRequest } from '../actions/settingsActions';
import { fetchCryptoDepositInfoRequest } from '../actions/walletActions';
import { toLoaded } from '../slices/resource';

const SETTINGS_URL = '/app/system-settings';
const RATE_URL = '/app/exchange-rate';
const DEPOSIT_INFO_URL = '/app/wallets/crypto/deposit-info';

describe('設定與匯率', () => {
  test('T01 設定讀取成功後存入', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchSettingsRequest());

    await store.reply(SETTINGS_URL, settings);

    expect(store.getState().settings.system).toEqual(toLoaded(settings));
  });

  test('T01 設定讀取失敗時保留上次的值並通知一次', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchSettingsRequest());
    await store.reply(SETTINGS_URL, settings);
    await store.dispatch(fetchSettingsRequest());

    await store.replyError(SETTINGS_URL, 500, '系統忙碌中');

    expect(store.getState().settings.system).toEqual({ data: settings, loading: false, error: '系統忙碌中' });
    expect(store.messages()).toEqual(['系統忙碌中']);
  });

  test.each<{ label: string; exchangeRate: unknown }>([
    { label: 'available=false', exchangeRate: { available: false, source: 'binance_currency' } },
    { label: 'rate=null', exchangeRate: { available: true, source: 'binance_currency', rate: null } },
    { label: 'rate=0', exchangeRate: { available: true, source: 'binance_currency', rate: '0' } },
    {
      label: '過期（後端標示不可用但仍附上舊匯率）',
      exchangeRate: { available: false, source: 'binance_currency', rate: '32.5', updatedAt: '2026-01-01T00:00:00Z' },
    },
  ])('T02 匯率不可用時不能建立法幣充值，不影響鏈上充值：$label', async ({ exchangeRate }) => {
    const store = setupStore(kycState('approved'));
    await store.dispatch(fetchExchangeRateRequest());
    await store.dispatch(fetchCryptoDepositInfoRequest());

    await store.reply(RATE_URL, exchangeRate);
    await store.reply(DEPOSIT_INFO_URL, depositInfo);

    expect(getUsableRate(store.getState().settings.exchangeRate.data)).toBeNull();
    expect(store.getState().wallet.depositInfo.data).toEqual(depositInfo);
  });

  test('匯率可用時回傳後端的匯率字串', () => {
    const exchangeRate: ExchangeRate = { available: true, source: 'binance_currency', rate: '32.5' };

    expect(getUsableRate(exchangeRate)).toBe('32.5');
  });

  test('回應沒有資料時視為失敗，畫面不會一直停在載入中', async () => {
    const store = setupStore({ auth: loggedInAuth() });
    await store.dispatch(fetchSettingsRequest());

    await store.reply(SETTINGS_URL, null);

    expect(store.getState().settings.system).toEqual({
      data: null,
      loading: false,
      error: '取得系統設定失敗，請稍後再試',
    });
  });
});
