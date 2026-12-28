import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';
import type { SystemSettings } from '@/apis/systemSettingsApi';
import type { ExchangeRate } from '@/interfaces/exchangeRate';
import { emptyResource, toFailed, toLoaded, toLoading, type Resource } from './resource';

interface SettingsState {
  system: Resource<SystemSettings>;
  exchangeRate: Resource<ExchangeRate>;
}

const initialState: SettingsState = {
  system: emptyResource(),
  exchangeRate: emptyResource(),
};

const settingsSlice = createSlice({
  name: 'settings',
  initialState,
  reducers: {
    fetchSettingsStart(state) {
      state.system = toLoading(state.system);
    },
    fetchSettingsSuccess(state, action: PayloadAction<SystemSettings>) {
      state.system = toLoaded(action.payload);
    },
    fetchSettingsFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.system = toFailed(state.system, action.payload);
    },
    fetchExchangeRateStart(state) {
      state.exchangeRate = toLoading(state.exchangeRate);
    },
    fetchExchangeRateSuccess(state, action: PayloadAction<ExchangeRate>) {
      state.exchangeRate = toLoaded(action.payload);
    },
    fetchExchangeRateFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.exchangeRate = toFailed(state.exchangeRate, action.payload);
    },
  },
});

export const {
  fetchSettingsStart,
  fetchSettingsSuccess,
  fetchSettingsFailure,
  fetchExchangeRateStart,
  fetchExchangeRateSuccess,
  fetchExchangeRateFailure,
} = settingsSlice.actions;

export default settingsSlice.reducer;
