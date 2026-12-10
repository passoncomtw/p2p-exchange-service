import { all, takeLatest } from 'redux-saga/effects'
import { loadProfile, rejectInactive, signIn } from 'src/slices/authSlice'
import { loadProfileSaga, rejectInactiveSaga, signInSaga } from 'src/sagas/authSaga'

export default function* rootSaga() {
  yield all([
    takeLatest(signIn.type, signInSaga),
    takeLatest(loadProfile.type, loadProfileSaga),
    takeLatest(rejectInactive.type, rejectInactiveSaga),
  ])
}
