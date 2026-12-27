import type { UnknownAction } from '@reduxjs/toolkit';
import { expectSaga } from 'redux-saga-test-plan';
import * as matchers from 'redux-saga-test-plan/matchers';
import { dynamic, type StaticProvider } from 'redux-saga-test-plan/providers';
import { vi } from 'vitest';
import rootReducer from '@/navigation/store/rootReducer';
import rootSaga from '@/navigation/store/sagas';
import { initialState, type RootState } from './fixtures';

type AnyFunction = (...args: any[]) => any;

/** watcher 不會自行結束；API 皆為假資料，微任務清空後即可停止 */
const SETTLE_MS = 10;

/** 永遠不回應的 API */
export const pending = () => new Promise<never>(() => {});

/** 以 replacement 取代 saga 內對 api 的 call */
export const mockApi = (api: AnyFunction, replacement: AnyFunction): StaticProvider => [
  matchers.call.fn(api),
  dynamic(({ args }: { args: unknown[] }) => replacement(...args)),
];

interface RunOptions {
  state?: RootState;
  providers?: StaticProvider[];
  saga?: AnyFunction;
}

/** 以真實 reducer 與 saga 執行一連串 action，回傳最後的 state 與 saga 送出的 action */
export async function runSaga(
  actions: UnknownAction[],
  { state = initialState, providers = [], saga = rootSaga }: RunOptions = {},
) {
  const recordAction = vi.fn();
  const recordingReducer = (current: RootState | undefined, action: UnknownAction) => {
    recordAction(action);
    return rootReducer(current, action);
  };

  const plan = expectSaga(saga).withReducer(recordingReducer as typeof rootReducer, state).provide(providers);
  actions.forEach((action) => plan.dispatch(action));
  const { storeState } = await plan.silentRun(SETTLE_MS);

  const dispatchedTypes: string[] = recordAction.mock.calls.map(([action]) => action.type);
  return { state: storeState as RootState, dispatchedTypes };
}

export const messagesOf = (state: RootState) => state.notification.queue.map(({ message }) => message);
