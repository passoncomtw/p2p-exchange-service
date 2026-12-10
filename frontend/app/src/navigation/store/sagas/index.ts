import { all, fork } from 'redux-saga/effects';
import { watchAuthSagas } from './authSagas';
import { watchOrdersSagas } from './ordersSaga';
import { watchErrorSaga } from './errorSaga';
import { watchWalletSagas } from './walletSaga';

export default function* rootSaga() {
  yield all([
    fork(watchAuthSagas),
    fork(watchOrdersSagas),
    fork(watchErrorSaga),
    fork(watchWalletSagas),
  ]);
}
