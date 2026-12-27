import { all, call, fork, race, take } from 'redux-saga/effects';
import { logout } from '../slices/authSlices';
import { watchAuthSagas } from './authSagas';
import { watchErrorSaga } from './errorSaga';
import { watchWalletSagas } from './walletSaga';

/** 登出時取消進行中的資料讀取再重新監聽，避免較晚回來的回應把前一帳號的資料寫回 store */
function* restartOnLogout(watcher: () => Generator) {
  while (true) {
    yield race([call(watcher), take(logout.type)]);
  }
}

export default function* rootSaga() {
  yield all([
    fork(watchAuthSagas),
    fork(watchErrorSaga),
    fork(restartOnLogout, watchWalletSagas),
  ]);
}
