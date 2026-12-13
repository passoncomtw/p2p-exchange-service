import { all, takeLatest } from 'redux-saga/effects'
import { loadProfile, signIn } from 'src/slices/authSlice'
import { loadProfileSaga, signInSaga } from 'src/sagas/authSaga'

export default function* rootSaga() {
  yield all([
    takeLatest(signIn.type, signInSaga),
    takeLatest(loadProfile.type, loadProfileSaga),
  ])
}
