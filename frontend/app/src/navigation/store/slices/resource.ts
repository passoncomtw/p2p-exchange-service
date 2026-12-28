import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';

/** 由 API 讀取的一份資料；重新載入與失敗時保留上次的內容 */
export interface Resource<T> {
  data: T | null;
  loading: boolean;
  error: string | null;
}

/** 詳情類資料以 id 為 key 存放，切換時不會顯示上一筆 */
export type ResourceMap<T> = Record<number, Resource<T>>;

/** 針對特定 id 的失敗 */
export type KeyedError = SagaErrorResult & { id: number };

export const emptyResource = <T>(): Resource<T> => ({ data: null, loading: false, error: null });

export const toLoading = <T>(resource?: Resource<T>): Resource<T> => ({
  data: resource?.data ?? null,
  loading: true,
  error: null,
});

export const toLoaded = <T>(data: T): Resource<T> => ({ data, loading: false, error: null });

export const toFailed = <T>(resource: Resource<T> | undefined, { message }: SagaErrorResult): Resource<T> => ({
  data: resource?.data ?? null,
  loading: false,
  error: message,
});
