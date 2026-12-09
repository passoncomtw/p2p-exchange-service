import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type { KycStatusResponse, SubmitKycRequest } from '@/interfaces/kyc';

// 送審內容含兩張照片，逾時放寬到 30 秒
const SUBMIT_TIMEOUT_MS = 30000;

export const kycApi = {
  getStatus: async (): Promise<KycStatusResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<KycStatusResponse>>('/app/kyc');
    return response.data.data;
  },

  submit: async (req: SubmitKycRequest): Promise<KycStatusResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<KycStatusResponse>>('/app/kyc', req, {
      timeout: SUBMIT_TIMEOUT_MS,
    });
    return response.data.data;
  },
};
