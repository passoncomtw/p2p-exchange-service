import { configureStore, type Middleware, type UnknownAction } from '@reduxjs/toolkit';
import type { AxiosResponse, InternalAxiosRequestConfig } from 'axios';
import createSagaMiddleware from 'redux-saga';
import { vi } from 'vitest';
import httpClient, { setStoreRef } from '@/apis/httpClient';
import rootReducer from '@/navigation/store/rootReducer';
import rootSaga from '@/navigation/store/sagas';
import { httpError, initialState, type RootState } from './fixtures';

interface PendingRequest {
  config: InternalAxiosRequestConfig;
  resolve: (response: AxiosResponse) => void;
  reject: (error: unknown) => void;
}

/** 收到請求後停住，由測試決定何時、以什麼內容回應 */
function installFakeServer() {
  const requests: InternalAxiosRequestConfig[] = [];
  const pendingRequests: PendingRequest[] = [];

  httpClient.defaults.adapter = (config) =>
    new Promise((resolve, reject) => {
      requests.push(config);
      pendingRequests.push({ config, resolve, reject });
    });

  const takePending = (url: string, order: 'oldest' | 'newest' = 'oldest'): PendingRequest => {
    const isTarget = ({ config }: PendingRequest) => config.url === url;
    const index = order === 'oldest' ? pendingRequests.findIndex(isTarget) : pendingRequests.findLastIndex(isTarget);
    if (index < 0) throw new Error(`沒有等待回應的請求：${url}`);
    return pendingRequests.splice(index, 1)[0];
  };

  return { requests, takePending };
}

/** 真實 store、rootSaga 與 httpClient，搭配假時鐘與假 adapter；用於競態與攔截器案例 */
export function setupStore(preloaded: Partial<RootState> = {}) {
  vi.useFakeTimers();
  const { requests, takePending } = installFakeServer();
  const dispatchedTypes: string[] = [];
  const recordAction: Middleware = () => (next) => (action) => {
    dispatchedTypes.push((action as UnknownAction).type);
    return next(action);
  };
  // rootSaga 因未接住的例外終止時不輸出到 console，由測試檢查後續行為
  const sagaMiddleware = createSagaMiddleware({ onError: () => {} });
  const store = configureStore({
    reducer: rootReducer,
    preloadedState: { ...initialState, ...preloaded },
    middleware: (getDefaultMiddleware) => getDefaultMiddleware().concat(sagaMiddleware, recordAction),
  });
  setStoreRef(store);
  sagaMiddleware.run(rootSaga);

  const advance = (ms: number) => vi.advanceTimersByTimeAsync(ms);
  const flush = () => advance(0);

  return {
    requests,
    dispatchedTypes,
    advance,
    flush,
    getState: store.getState,
    countOf: (type: string) => dispatchedTypes.filter((dispatched) => dispatched === type).length,
    /** 送出 action 並等到同步可完成的步驟都執行完 */
    async dispatch(action: UnknownAction) {
      store.dispatch(action);
      await flush();
    },
    /** 成功回應尚未回應的同網址請求，預設為最早送出的一筆 */
    async reply(url: string, data: unknown, order?: 'oldest' | 'newest') {
      const { config, resolve } = takePending(url, order);
      resolve({
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
        data: { code: 'SUCCESS', message: 'ok', data },
      });
      await flush();
    },
    /** 以 HTTP 錯誤回應最早送出且尚未回應的同網址請求 */
    async replyError(url: string, status: number, message: string) {
      const { config, reject } = takePending(url);
      reject(httpError(status, { code: 'ERROR', message, data: null }, config));
      await flush();
    },
    /** 最早送出且尚未回應的同網址請求逾時或斷線 */
    async replyConnectionError(url: string, error: Error) {
      takePending(url).reject(error);
      await flush();
    },
    /** 已送出的同網址請求數 */
    requestCountOf: (url: string) => requests.filter((config) => config.url === url).length,
    messages: () => store.getState().notification.queue.map(({ message }) => message),
  };
}
