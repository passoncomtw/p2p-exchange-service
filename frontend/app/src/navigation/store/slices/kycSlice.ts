import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';
import type { KycStatusResponse } from '@/interfaces/kyc';
import { emptyResource, toFailed, toLoaded, toLoading, type Resource } from './resource';

/** 只存狀態；送審內容（身分證字號、照片）不得寫入 */
interface KycState {
  status: Resource<KycStatusResponse>;
  submitting: boolean;
}

const initialState: KycState = {
  status: emptyResource(),
  submitting: false,
};

const kycSlice = createSlice({
  name: 'kyc',
  initialState,
  reducers: {
    fetchKycStart(state) {
      state.status = toLoading(state.status);
    },
    fetchKycSuccess(state, action: PayloadAction<KycStatusResponse>) {
      state.status = toLoaded(action.payload);
    },
    fetchKycFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.status = toFailed(state.status, action.payload);
    },
    submitKycStart(state) {
      state.submitting = true;
    },
    submitKycSuccess(state, action: PayloadAction<KycStatusResponse>) {
      state.submitting = false;
      state.status = toLoaded(action.payload);
    },
    submitKycFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.submitting = false;
    },
  },
});

export const {
  fetchKycStart,
  fetchKycSuccess,
  fetchKycFailure,
  submitKycStart,
  submitKycSuccess,
  submitKycFailure,
} = kycSlice.actions;

export default kycSlice.reducer;
