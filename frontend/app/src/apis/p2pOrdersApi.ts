import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  Order,
  ListOrdersParams,
  ListOrdersResponse,
  CreateOrderParams,
  OrderPaymentFormResponse,
  OrderPaymentResponse,
} from '@/interfaces/order';

const listByRole = async (params: ListOrdersParams): Promise<ListOrdersResponse> => {
  const response = await httpClientWithAuth.getWithToken<ApiResponse<ListOrdersResponse>>(
    '/app/orders',
    { params }
  );
  return response.data.data;
};

export const p2pOrdersApi = {
  // 後端不帶 role 的查詢會失敗，未指定時分別查詢買賣兩方後合併
  // cancelledToday 不受 role 影響，取 buyer 查詢的值
  list: async (params?: ListOrdersParams): Promise<ListOrdersResponse> => {
    if (params?.role) return listByRole(params);
    const [bought, sold] = await Promise.all([
      listByRole({ ...params, role: 'buyer' }),
      listByRole({ ...params, role: 'seller' }),
    ]);
    return {
      list: [...bought.list, ...sold.list].sort((a, b) => b.createdAt.localeCompare(a.createdAt)),
      cancelledToday: bought.cancelledToday,
    };
  },

  getById: async (id: number): Promise<Order> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<Order>>(
      `/app/orders/${id}`
    );
    return response.data.data;
  },

  create: async (params: CreateOrderParams): Promise<{ id: number; orderNo: string }> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<{ id: number; orderNo: string }>>(
      '/app/orders',
      { listingId: params.listingId, fiatAmount: params.fiatAmount }
    );
    return response.data.data;
  },

  cancel: async (id: number, reason: string): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/orders/${id}/cancel`, { reason });
  },

  confirm: async (id: number): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/orders/${id}/confirm`, {});
  },

  createPayment: async (id: number, method: 'atm' | 'credit'): Promise<OrderPaymentFormResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<OrderPaymentFormResponse>>(
      `/app/orders/${id}/payment`,
      { method }
    );
    return response.data.data;
  },

  getPayment: async (id: number): Promise<OrderPaymentResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<OrderPaymentResponse>>(
      `/app/orders/${id}/payment`
    );
    return response.data.data;
  },
};
