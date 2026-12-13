import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';

export interface SystemSettings {
  paymentTimeLimitMinutes: number;
  releaseTimeoutMinutes: number;
  /** 平台單筆下單下限（新台幣元，decimal 字串） */
  orderMinFiat: string;
  /** 平台單筆下單上限（新台幣元，decimal 字串） */
  orderMaxFiat: string;
  maxDailyCancellations: number;
  maxActiveOrders: number;
  cardDepositMinFiat: number;
  cardDepositMaxFiat: number;
  withdrawFee: string;
  withdrawNetworkFee: string;
  minWithdrawAmount: string;
}

export const systemSettingsApi = {
  get: async (): Promise<SystemSettings> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<SystemSettings>>('/app/system-settings');
    return response.data.data;
  },
};
