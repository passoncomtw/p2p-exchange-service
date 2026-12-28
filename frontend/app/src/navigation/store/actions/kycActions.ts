import { createAction } from '@reduxjs/toolkit';
import type { SubmitKycRequest } from '@/interfaces/kyc';

export const fetchKycRequest = createAction('kyc/fetchKycRequest');
/** payload 含身分證字號與照片，不得寫入 state 或 log；DevTools 由 devToolsSanitizer 過濾 */
export const submitKycRequest = createAction<SubmitKycRequest>('kyc/submitKycRequest');
