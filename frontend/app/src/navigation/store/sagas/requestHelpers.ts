import type { UnknownAction } from '@reduxjs/toolkit';
import type { Task } from 'redux-saga';
import { call, cancel, fork, put, take } from 'redux-saga/effects';
import { handleSagaError, type SagaErrorResult } from '@pkg/utils/sagaHelpers';

/** 送出成功到畫面切換完成之間仍維持送出中，避免連點再送一次 */
export const SUBMIT_COOLDOWN_MS = 500;

interface FetchHandlers<T> {
  start: UnknownAction;
  success: (data: T) => UnknownAction;
  failure: (error: SagaErrorResult) => UnknownAction;
  /** 失敗時顯示的動作名稱，例如「取得訂單失敗」 */
  context: string;
}

/** 讀取資料的共同流程：start -> API -> success 或 failure；沒有資料視為失敗 */
export function* fetchResource<Args extends unknown[], T>(
  { start, success, failure, context }: FetchHandlers<T>,
  api: (...args: Args) => Promise<T>,
  ...args: Args
) {
  yield put(start);
  try {
    const data: T | null = yield call(api, ...args);
    if (data === null || data === undefined) throw new Error('回應沒有資料');
    yield put(success(data));
  } catch (error) {
    yield put(failure(handleSagaError(error, context)));
  }
}

/** 相同 key 只保留最後一次請求，不同 key 互不影響 */
export function* takeLatestBy<A extends UnknownAction>(
  type: string,
  keyOf: (action: A) => string | number,
  worker: (action: A) => Generator,
) {
  const tasks = new Map<string | number, Task>();
  while (true) {
    const action: A = yield take(type);
    const key = keyOf(action);
    const previous = tasks.get(key);
    if (previous) yield cancel(previous);
    tasks.set(key, yield fork(worker, action));
  }
}
