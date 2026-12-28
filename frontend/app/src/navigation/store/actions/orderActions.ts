import { createAction } from '@reduxjs/toolkit';
import type { CreateOrderParams } from '@/interfaces/order';

export interface CreateOrderRequest extends CreateOrderParams {
  userSells: boolean;
}

export const fetchOrdersRequest = createAction<{ limit: number }>('orders/fetchOrdersRequest');
export const fetchOrderRequest = createAction<number>('orders/fetchOrderRequest');
export const fetchOrderUsageRequest = createAction('orders/fetchOrderUsageRequest');
export const createOrderRequest = createAction<CreateOrderRequest>('orders/createOrderRequest');
export const cancelOrderRequest = createAction<number>('orders/cancelOrderRequest');
export const confirmOrderRequest = createAction<number>('orders/confirmOrderRequest');
