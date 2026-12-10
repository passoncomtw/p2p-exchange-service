import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';

export interface SystemSettings {
  paymentTimeLimitMinutes: number;
}

export const systemSettingsApi = {
  get: async (): Promise<SystemSettings> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<SystemSettings>>('/app/system-settings');
    return response.data.data;
  },
};
