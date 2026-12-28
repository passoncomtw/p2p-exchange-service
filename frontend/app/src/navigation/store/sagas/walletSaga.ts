import { all, call, delay, fork, put, select, takeLatest, takeLeading } from 'redux-saga/effects';
import { SagaIterator } from 'redux-saga';
import { PayloadAction } from '@reduxjs/toolkit';
import logger from '@pkg/logger';
import { handleSagaError } from '@pkg/utils/sagaHelpers';
import { walletApi } from '@/apis/walletApi';
import { leaveCryptoWithdraw, leaveFiatDeposit, openCreatedFiatDeposit } from '@/navigation/navigationActions';
import type { CryptoWithdrawInfo, FiatDepositResponse, ListWalletLedgersParams } from '@/interfaces/wallet';
import { fetchKycRequest } from '../actions/kycActions';
import {
  cancelFiatDepositRequest,
  createFiatDepositRequest,
  cryptoWithdrawRequest,
  fetchCryptoDepositInfoRequest,
  fetchCryptoWithdrawInfoRequest,
  fetchFiatDepositRequest,
  fetchFiatPaymentUrlRequest,
  fetchFundRecordsRequest,
  fetchLedgersRequest,
  fetchWalletsRequest,
} from '../actions/walletActions';
import { selectKycApproved } from '../selectors';
import { pushNotification } from '../slices/notificationSlice';
import {
  cancelFiatDepositFailure,
  cancelFiatDepositStart,
  cancelFiatDepositSuccess,
  createFiatDepositFailure,
  createFiatDepositStart,
  createFiatDepositSuccess,
  cryptoWithdrawFailure,
  cryptoWithdrawStart,
  cryptoWithdrawSuccess,
  fetchCryptoDepositInfoFailure,
  fetchCryptoDepositInfoStart,
  fetchCryptoDepositInfoSuccess,
  fetchCryptoDepositsFailure,
  fetchCryptoDepositsStart,
  fetchCryptoDepositsSuccess,
  fetchCryptoWithdrawInfoFailure,
  fetchCryptoWithdrawInfoStart,
  fetchCryptoWithdrawInfoSuccess,
  fetchFiatDepositFailure,
  fetchFiatDepositsFailure,
  fetchFiatDepositsStart,
  fetchFiatDepositsSuccess,
  fetchFiatDepositStart,
  fetchFiatDepositSuccess,
  fetchFiatPaymentUrlFailure,
  fetchFiatPaymentUrlStart,
  fetchFiatPaymentUrlSuccess,
  fetchWithdrawalsFailure,
  fetchWithdrawalsStart,
  fetchWithdrawalsSuccess,
  type RecordPage,
  fetchWalletsStart,
  fetchWalletsSuccess,
  fetchWalletsFailure,
  fetchLedgersStart,
  fetchLedgersSuccess,
  fetchLedgersFailure,
} from '../slices/walletSlice';
import { fetchResource, SUBMIT_COOLDOWN_MS, takeLatestBy } from './requestHelpers';

function* fetchWalletsSaga(): SagaIterator {
  yield put(fetchWalletsStart());
  try {
    const data = yield call(walletApi.listWallets);
    logger.info('取得錢包列表成功', { count: data.list?.length });
    yield put(fetchWalletsSuccess(data.list ?? []));
  } catch (error: any) {
    const errorResult = handleSagaError(error, '取得錢包列表失敗');
    yield put(fetchWalletsFailure(errorResult));
  }
}

function* fetchLedgersSaga(action: PayloadAction<ListWalletLedgersParams>): SagaIterator {
  yield put(fetchLedgersStart());
  try {
    const data = yield call(walletApi.listLedgers, action.payload);
    logger.info('取得帳本記錄成功', { currency: action.payload.currency, total: data.total });
    yield put(fetchLedgersSuccess({ list: data.list ?? [], total: data.total ?? 0 }));
  } catch (error: any) {
    const errorResult = handleSagaError(error, '取得帳本記錄失敗');
    yield put(fetchLedgersFailure(errorResult));
  }
}

const toRecordPage = <T>({ list, total }: RecordPage<T>): RecordPage<T> => ({ list: list ?? [], total: total ?? 0 });

const withdrawalsHandlers = {
  start: fetchWithdrawalsStart(),
  success: (page: Parameters<typeof fetchWithdrawalsSuccess>[0]) => fetchWithdrawalsSuccess(toRecordPage(page)),
  failure: fetchWithdrawalsFailure,
  context: '取得提幣紀錄失敗',
};

const fiatDepositsHandlers = {
  start: fetchFiatDepositsStart(),
  success: (page: Parameters<typeof fetchFiatDepositsSuccess>[0]) => fetchFiatDepositsSuccess(toRecordPage(page)),
  failure: fetchFiatDepositsFailure,
  context: '取得充值紀錄失敗',
};

const cryptoDepositsHandlers = {
  start: fetchCryptoDepositsStart(),
  success: (page: Parameters<typeof fetchCryptoDepositsSuccess>[0]) => fetchCryptoDepositsSuccess(toRecordPage(page)),
  failure: fetchCryptoDepositsFailure,
  context: '取得鏈上充值紀錄失敗',
};

/** 三種紀錄各自成功或失敗，其中一種失敗不影響其他 */
function* fetchFundRecordsSaga({ payload: { limit } }: ReturnType<typeof fetchFundRecordsRequest>) {
  yield all([
    fetchResource(withdrawalsHandlers, walletApi.listCryptoWithdrawals, limit),
    fetchResource(fiatDepositsHandlers, walletApi.listFiatDeposits, limit),
    fetchResource(cryptoDepositsHandlers, walletApi.listCryptoDeposits, limit),
  ]);
}

/** 未通過實名不取得充值地址 */
function* fetchCryptoDepositInfoSaga() {
  const approved: boolean = yield select(selectKycApproved);
  if (!approved) return;
  yield* fetchResource(
    {
      start: fetchCryptoDepositInfoStart(),
      success: fetchCryptoDepositInfoSuccess,
      failure: fetchCryptoDepositInfoFailure,
      context: '取得充值地址失敗',
    },
    walletApi.getCryptoDepositInfo,
  );
}

function* fetchCryptoWithdrawInfoSaga() {
  yield* fetchResource(
    {
      start: fetchCryptoWithdrawInfoStart(),
      success: fetchCryptoWithdrawInfoSuccess,
      failure: fetchCryptoWithdrawInfoFailure,
      context: '取得提幣手續費失敗',
    },
    walletApi.getCryptoWithdrawInfo,
  );
}

/** 手續費已變更時重新取得，讓使用者依新費用確認；失敗時保留舊值，不再多一則錯誤 */
function* refreshWithdrawInfo() {
  try {
    const info: CryptoWithdrawInfo = yield call(walletApi.getCryptoWithdrawInfo);
    yield put(fetchCryptoWithdrawInfoSuccess(info));
  } catch (error) {
    logger.warn('重新取得提幣手續費失敗', error);
  }
}

function* cryptoWithdrawSaga({ payload }: ReturnType<typeof cryptoWithdrawRequest>) {
  yield put(cryptoWithdrawStart());
  try {
    yield call(walletApi.cryptoWithdraw, payload);
  } catch (error) {
    // 逾時不代表未成立，不自動重送
    const errorResult = handleSagaError(error, '提幣失敗');
    if (errorResult.statusCode === 409) yield call(refreshWithdrawInfo);
    yield put(cryptoWithdrawFailure(errorResult));
    return;
  }
  yield put(pushNotification({ type: 'success', message: '提幣申請已送出' }));
  yield put(fetchWalletsRequest());
  yield call(leaveCryptoWithdraw);
  yield delay(SUBMIT_COOLDOWN_MS);
  yield put(cryptoWithdrawSuccess());
}

function* fetchFiatDepositSaga({ payload: id }: ReturnType<typeof fetchFiatDepositRequest>) {
  yield* fetchResource(
    {
      start: fetchFiatDepositStart(id),
      success: fetchFiatDepositSuccess,
      failure: (error) => fetchFiatDepositFailure({ ...error, id }),
      context: '取得充值訂單失敗',
    },
    walletApi.getFiatDeposit,
    id,
  );
}

const FIAT_DEPOSIT_CREATED_MESSAGE = {
  atm: '充值訂單已建立，請依畫面指示匯款',
  credit: '充值訂單已建立，請於 30 分鐘內完成付款',
};

function* createFiatDepositSaga({ payload }: ReturnType<typeof createFiatDepositRequest>) {
  yield put(createFiatDepositStart());
  let deposit: FiatDepositResponse;
  try {
    deposit = yield call(walletApi.fiatDeposit, payload);
  } catch (error) {
    const errorResult = handleSagaError(error, '建立充值訂單失敗');
    yield put(createFiatDepositFailure(errorResult));
    // 實名狀態可能已改變
    if (errorResult.statusCode === 403) yield put(fetchKycRequest());
    return;
  }
  yield put(pushNotification({ type: 'success', message: FIAT_DEPOSIT_CREATED_MESSAGE[payload.method] }));
  yield call(openCreatedFiatDeposit, deposit.id);
  yield delay(SUBMIT_COOLDOWN_MS);
  yield put(createFiatDepositSuccess());
}

function* cancelFiatDepositSaga({ payload: id }: ReturnType<typeof cancelFiatDepositRequest>) {
  yield put(cancelFiatDepositStart());
  try {
    yield call(walletApi.cancelFiatDeposit, id);
    yield put(cancelFiatDepositSuccess());
    yield put(pushNotification({ type: 'success', message: '充值訂單已取消' }));
    yield call(leaveFiatDeposit, id);
  } catch (error) {
    yield put(cancelFiatDepositFailure(handleSagaError(error, '取消失敗')));
  }
  // 失敗可能是已付款，成功與否都以後端狀態為準
  yield put(fetchFiatDepositRequest(id));
}

function* fetchFiatPaymentUrlSaga({ payload: id }: ReturnType<typeof fetchFiatPaymentUrlRequest>) {
  yield* fetchResource(
    {
      start: fetchFiatPaymentUrlStart(),
      success: fetchFiatPaymentUrlSuccess,
      failure: fetchFiatPaymentUrlFailure,
      context: '取得付款連結失敗',
    },
    walletApi.refreshFiatDepositPaymentURL,
    id,
  );
}

export function* watchWalletSagas(): SagaIterator {
  yield takeLatest(fetchWalletsRequest.type, fetchWalletsSaga);
  yield takeLatest(fetchLedgersRequest.type, fetchLedgersSaga);
  yield takeLatest(fetchFundRecordsRequest.type, fetchFundRecordsSaga);
  yield takeLatest(fetchCryptoDepositInfoRequest.type, fetchCryptoDepositInfoSaga);
  yield takeLatest(fetchCryptoWithdrawInfoRequest.type, fetchCryptoWithdrawInfoSaga);
  yield fork(
    takeLatestBy<ReturnType<typeof fetchFiatDepositRequest>>,
    fetchFiatDepositRequest.type,
    ({ payload: id }) => id,
    fetchFiatDepositSaga,
  );
  // 重取會讓前一個連結失效，等前一次完成
  yield takeLeading(fetchFiatPaymentUrlRequest.type, fetchFiatPaymentUrlSaga);
  yield takeLeading(cryptoWithdrawRequest.type, cryptoWithdrawSaga);
  yield takeLeading(createFiatDepositRequest.type, createFiatDepositSaga);
  yield takeLeading(cancelFiatDepositRequest.type, cancelFiatDepositSaga);
}
