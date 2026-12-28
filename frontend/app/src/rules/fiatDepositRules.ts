import type { ExchangeRate } from '@/interfaces/exchangeRate';
import { isPositive } from '@/utils/decimal';

export interface FiatDepositLimits {
  min: number;
  max: number;
}

/** 可用於建立充值訂單的匯率；後端標示不可用（例如過期）或沒有有效數值時為 null */
export const getUsableRate = (exchangeRate: ExchangeRate | null): string | null =>
  exchangeRate?.available && exchangeRate.rate && isPositive(exchangeRate.rate) ? exchangeRate.rate : null;

/** 回傳不能建立充值訂單的原因；空字串代表沒有問題（尚未輸入金額也不算錯誤） */
export function validateFiatDepositAmount(amount: string, { min, max }: FiatDepositLimits): string {
  if (amount === '') return '';
  if (!/^\d+$/.test(amount)) return '請輸入整數金額';
  const value = Number(amount);
  return value < min || value > max ? `金額須介於 NT$ ${min.toLocaleString()} – ${max.toLocaleString()}` : '';
}
