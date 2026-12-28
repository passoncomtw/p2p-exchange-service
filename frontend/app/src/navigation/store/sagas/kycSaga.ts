import { call, put, takeLatest, takeLeading } from 'redux-saga/effects';
import { handleSagaError } from '@pkg/utils/sagaHelpers';
import { kycApi } from '@/apis/kycApi';
import type { KycStatusResponse } from '@/interfaces/kyc';
import { fetchKycRequest, submitKycRequest } from '../actions/kycActions';
import {
  fetchKycFailure,
  fetchKycStart,
  fetchKycSuccess,
  submitKycFailure,
  submitKycStart,
  submitKycSuccess,
} from '../slices/kycSlice';
import { pushNotification } from '../slices/notificationSlice';
import { fetchResource } from './requestHelpers';

const statusHandlers = {
  start: fetchKycStart(),
  success: fetchKycSuccess,
  failure: fetchKycFailure,
  context: '取得實名狀態失敗',
};

function* submitKycSaga({ payload }: ReturnType<typeof submitKycRequest>) {
  yield put(submitKycStart());
  try {
    const status: KycStatusResponse = yield call(kycApi.submit, payload);
    yield put(submitKycSuccess(status));
    yield put(pushNotification({ type: 'success', message: '實名資料已送出，等待審核' }));
  } catch (error) {
    yield put(submitKycFailure(handleSagaError(error, '送出失敗')));
  }
}

export function* watchKycSagas() {
  yield takeLatest(fetchKycRequest.type, () => fetchResource(statusHandlers, kycApi.getStatus));
  yield takeLeading(submitKycRequest.type, submitKycSaga);
}
