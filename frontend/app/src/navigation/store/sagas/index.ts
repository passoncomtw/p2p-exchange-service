import { all, fork } from 'redux-saga/effects';
import { watchAuthSagas } from './authSagas';
import { watchErrorSaga } from './errorSaga';
import { watchWalletSagas } from './walletSaga';

export default function* rootSaga() {
  yield all([
    fork(watchAuthSagas),
    fork(watchErrorSaga),
    fork(watchWalletSagas),
  ]);
}
