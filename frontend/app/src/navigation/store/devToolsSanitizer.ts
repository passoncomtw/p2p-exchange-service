import type { Action } from '@reduxjs/toolkit';
import { submitKycRequest } from './actions/kycActions';

/** 實名送審的 payload 含身分證字號與照片，不傳給 Redux DevTools */
export const sanitizeAction = <A extends Action<string>>(action: A): A =>
  submitKycRequest.match(action) ? { ...action, payload: '<已過濾>' } : action;
