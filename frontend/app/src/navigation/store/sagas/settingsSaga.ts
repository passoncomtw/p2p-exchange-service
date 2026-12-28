import { takeLatest } from 'redux-saga/effects';
import { exchangeRateApi } from '@/apis/exchangeRateApi';
import { systemSettingsApi } from '@/apis/systemSettingsApi';
import { fetchExchangeRateRequest, fetchSettingsRequest } from '../actions/settingsActions';
import {
  fetchExchangeRateFailure,
  fetchExchangeRateStart,
  fetchExchangeRateSuccess,
  fetchSettingsFailure,
  fetchSettingsStart,
  fetchSettingsSuccess,
} from '../slices/settingsSlice';
import { fetchResource } from './requestHelpers';

const settingsHandlers = {
  start: fetchSettingsStart(),
  success: fetchSettingsSuccess,
  failure: fetchSettingsFailure,
  context: '取得系統設定失敗',
};

const exchangeRateHandlers = {
  start: fetchExchangeRateStart(),
  success: fetchExchangeRateSuccess,
  failure: fetchExchangeRateFailure,
  context: '取得匯率失敗',
};

export function* watchSettingsSagas() {
  yield takeLatest(fetchSettingsRequest.type, () => fetchResource(settingsHandlers, systemSettingsApi.get));
  yield takeLatest(fetchExchangeRateRequest.type, () => fetchResource(exchangeRateHandlers, exchangeRateApi.get));
}
