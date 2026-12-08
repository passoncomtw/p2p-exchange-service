import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  Order,
  ListOrdersParams,
  ListOrdersResponse,
  CreateOrderParams,
  OrderPayment,
  OrderPaymentMethod,
  OrderPaymentStart,
} from '@/interfaces/order';

const listByRole = async (params: ListOrdersParams): Promise<Order[]> => {
  const response = await httpClientWithAuth.getWithToken<ApiResponse<ListOrdersResponse>>(
    '/app/orders',
    { params }
  );
  return response.data.data.list;
};

export const p2pOrdersApi = {
  // 後端不帶 role 的查詢會失敗，未指定時分別查詢買賣兩方後合併
  list: async (params?: ListOrdersParams): Promise<Order[]> => {
    if (params?.role) return listByRole(params);
    const [bought, sold] = await Promise.all([
      listByRole({ ...params, role: 'buyer' }),
      listByRole({ ...params, role: 'seller' }),
    ]);
    return [...bought, ...sold].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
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

  markPaid: async (id: number): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/orders/${id}/pay`);
  },

  confirm: async (id: number): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/orders/${id}/confirm`);
  },

  cancel: async (id: number, reason: string): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/orders/${id}/cancel`, { reason });
  },

  /** 以指定方式建立（或沿用）綠界付款，每次呼叫都取得新的付款頁連結。僅買方可呼叫。 */
  createPayment: async (id: number, method: OrderPaymentMethod): Promise<OrderPaymentStart> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<OrderPaymentStart>>(
      `/app/orders/${id}/payment`,
      { method }
    );
    return response.data.data;
  },

  /** 訂單目前的綠界付款；尚未建立付款時回傳 null。僅買方可呼叫。 */
  getPayment: async (id: number): Promise<OrderPayment | null> => {
    try {
      const response = await httpClientWithAuth.getWithToken<ApiResponse<OrderPayment>>(
        `/app/orders/${id}/payment`
      );
      return response.data.data;
    } catch (error: any) {
      if (error?.response?.status === 404) return null;
      throw error;
    }
  },
};
