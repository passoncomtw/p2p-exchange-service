import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';

export interface SystemSettings {
  paymentTimeLimitMinutes: number;
  releaseTimeoutMinutes: number;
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
