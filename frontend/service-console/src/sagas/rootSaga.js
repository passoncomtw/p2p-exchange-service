import { all, takeEvery, takeLatest } from 'redux-saga/effects'
import { loadProfile, passwordChanged, signIn, signInError, signOut } from 'src/slices/authSlice'
import { dropPassword } from 'src/utils/pendingPassword'
import { loadProfileSaga, signInSaga } from 'src/sagas/authSaga'

export default function* rootSaga() {
  yield all([
    takeLatest(signIn.type, signInSaga),
    takeLatest(loadProfile.type, loadProfileSaga),
    takeEvery([passwordChanged.type, signInError.type, signOut.type], dropPassword),
  ])
}
