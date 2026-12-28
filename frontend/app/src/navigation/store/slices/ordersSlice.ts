import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';
import type { Order, OrderList, OrderUsage } from '@/interfaces/order';
import {
  emptyResource,
  toFailed,
  toLoaded,
  toLoading,
  type KeyedError,
  type Resource,
  type ResourceMap,
} from './resource';

interface OrdersState {
  list: Resource<OrderList>;
  byId: ResourceMap<Order>;
  usage: Resource<OrderUsage>;
  creating: boolean;
  /** 取消或放行進行中，含之後重讀訂單 */
  acting: boolean;
}

const initialState: OrdersState = {
  list: emptyResource(),
  byId: {},
  usage: emptyResource(),
  creating: false,
  acting: false,
};

const ordersSlice = createSlice({
  name: 'orders',
  initialState,
  reducers: {
    fetchOrdersStart(state) {
      state.list = toLoading(state.list);
    },
    fetchOrdersSuccess(state, action: PayloadAction<OrderList>) {
      state.list = toLoaded(action.payload);
    },
    fetchOrdersFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.list = toFailed(state.list, action.payload);
    },
    fetchOrderStart({ byId }, { payload: id }: PayloadAction<number>) {
      byId[id] = toLoading(byId[id]);
    },
    fetchOrderSuccess({ byId }, { payload }: PayloadAction<Order>) {
      byId[payload.id] = toLoaded(payload);
    },
    fetchOrderFailure({ byId }, { payload }: PayloadAction<KeyedError>) {
      byId[payload.id] = toFailed(byId[payload.id], payload);
    },
    fetchOrderUsageStart(state) {
      state.usage = toLoading(state.usage);
    },
    fetchOrderUsageSuccess(state, action: PayloadAction<OrderUsage>) {
      state.usage = toLoaded(action.payload);
    },
    fetchOrderUsageFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.usage = toFailed(state.usage, action.payload);
    },
    createOrderStart(state) {
      state.creating = true;
    },
    createOrderSuccess(state) {
      state.creating = false;
    },
    createOrderFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.creating = false;
    },
    orderActionStart(state) {
      state.acting = true;
    },
    /** 只供 errorSaga 通知；重讀訂單後才由 orderActionSettled 解除 acting */
    orderActionFailure(_state, _action: PayloadAction<SagaErrorResult>) {},
    orderActionSettled(state) {
      state.acting = false;
    },
  },
});

export const {
  fetchOrdersStart,
  fetchOrdersSuccess,
  fetchOrdersFailure,
  fetchOrderStart,
  fetchOrderSuccess,
  fetchOrderFailure,
  fetchOrderUsageStart,
  fetchOrderUsageSuccess,
  fetchOrderUsageFailure,
  createOrderStart,
  createOrderSuccess,
  createOrderFailure,
  orderActionStart,
  orderActionFailure,
  orderActionSettled,
} = ordersSlice.actions;

export default ordersSlice.reducer;
