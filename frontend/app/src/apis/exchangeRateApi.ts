import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type { ExchangeRate } from '@/interfaces/exchangeRate';

export const exchangeRateApi = {
  get: async (): Promise<ExchangeRate> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ExchangeRate>>('/app/exchange-rate');
    return response.data.data;
  },
};
