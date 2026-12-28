import type { Action } from '@reduxjs/toolkit';
import { call, delay, fork, put, take, takeLatest, takeLeading } from 'redux-saga/effects';
import { handleSagaError } from '@pkg/utils/sagaHelpers';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { ACTIVE_ORDER_STATUSES } from '@/constants/orderStatus';
import { openCreatedOrder } from '@/navigation/navigationActions';
import {
  cancelOrderRequest,
  confirmOrderRequest,
  createOrderRequest,
  fetchOrderRequest,
  fetchOrdersRequest,
  fetchOrderUsageRequest,
} from '../actions/orderActions';
import { pushNotification } from '../slices/notificationSlice';
import {
  createOrderFailure,
  createOrderStart,
  createOrderSuccess,
  fetchOrderFailure,
  fetchOrdersFailure,
  fetchOrdersStart,
  fetchOrdersSuccess,
  fetchOrderStart,
  fetchOrderSuccess,
  fetchOrderUsageFailure,
  fetchOrderUsageStart,
  fetchOrderUsageSuccess,
  orderActionFailure,
  orderActionSettled,
  orderActionStart,
} from '../slices/ordersSlice';
import { fetchResource, SUBMIT_COOLDOWN_MS, takeLatestBy } from './requestHelpers';

function* fetchOrdersSaga({ payload: { limit } }: ReturnType<typeof fetchOrdersRequest>) {
  yield* fetchResource(
    {
      start: fetchOrdersStart(),
      success: fetchOrdersSuccess,
      failure: fetchOrdersFailure,
      context: '取得訂單失敗',
    },
    p2pOrdersApi.list,
    limit,
  );
}

function* fetchOrderSaga({ payload: id }: ReturnType<typeof fetchOrderRequest>) {
  yield* fetchResource(
    {
      start: fetchOrderStart(id),
      success: fetchOrderSuccess,
      failure: (error) => fetchOrderFailure({ ...error, id }),
      context: '取得訂單失敗',
    },
    p2pOrdersApi.getById,
    id,
  );
}

function* fetchOrderUsageSaga() {
  yield* fetchResource(
    {
      start: fetchOrderUsageStart(),
      success: ({ list, cancelledToday }) =>
        fetchOrderUsageSuccess({
          activeOrders: list.filter(({ status }) => ACTIVE_ORDER_STATUSES.includes(status)).length,
          cancelledToday,
        }),
      failure: fetchOrderUsageFailure,
      context: '取得下單限制失敗',
    },
    p2pOrdersApi.listBought,
  );
}

function* createOrderSaga({ payload }: ReturnType<typeof createOrderRequest>) {
  const { listingId, fiatAmount, userSells } = payload;
  yield put(createOrderStart());
  let created: { id: number };
  try {
    created = yield call(p2pOrdersApi.create, { listingId, fiatAmount });
  } catch (error) {
    // 逾時不代表未成立，不自動重送
    yield put(createOrderFailure(handleSagaError(error, '下單失敗')));
    return;
  }
  yield put(pushNotification({ type: 'success', message: userSells ? '出售訂單已建立' : '訂單已建立' }));
  yield call(openCreatedOrder, listingId, created.id);
  yield delay(SUBMIT_COOLDOWN_MS);
  yield put(createOrderSuccess());
}

const isFetched = (id: number) => (action: Action) =>
  (fetchOrderSuccess.match(action) || fetchOrderFailure.match(action)) && action.payload.id === id;

function* actOnOrder(id: number, act: () => Promise<void>, doneMessage: string) {
  yield put(orderActionStart());
  try {
    yield call(act);
    yield put(pushNotification({ type: 'success', message: doneMessage }));
  } catch (error) {
    yield put(orderActionFailure(handleSagaError(error, '操作失敗')));
  }
  // 失敗可能是訂單狀態已改變，成功與否都重讀；經由 watcher 讀取，不會被較舊的回應覆蓋
  yield put(fetchOrderRequest(id));
  yield take(isFetched(id));
  yield put(orderActionSettled());
}

function* orderActionSaga(action: ReturnType<typeof cancelOrderRequest | typeof confirmOrderRequest>) {
  const { payload: id } = action;
  if (cancelOrderRequest.match(action)) {
    yield* actOnOrder(id, () => p2pOrdersApi.cancel(id, ''), '訂單已取消');
  } else {
    yield* actOnOrder(id, () => p2pOrdersApi.confirm(id), '已確認放行');
  }
}

export function* watchOrdersSagas() {
  yield takeLatest(fetchOrdersRequest.type, fetchOrdersSaga);
  yield takeLatest(fetchOrderUsageRequest.type, fetchOrderUsageSaga);
  yield fork(
    takeLatestBy<ReturnType<typeof fetchOrderRequest>>,
    fetchOrderRequest.type,
    ({ payload: id }) => id,
    fetchOrderSaga,
  );
  yield takeLeading(createOrderRequest.type, createOrderSaga);
  yield takeLeading([cancelOrderRequest.type, confirmOrderRequest.type], orderActionSaga);
}
