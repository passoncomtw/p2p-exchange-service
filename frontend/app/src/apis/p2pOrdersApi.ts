import { fetchUntilExhausted, MAX_PAGE_SIZE } from './fetchUpTo';
import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  Order,
  OrderList,
  OrderRole,
  ListOrdersParams,
  ListOrdersResponse,
  CreateOrderParams,
} from '@/interfaces/order';

const fetchPage = async (params: ListOrdersParams): Promise<ListOrdersResponse> => {
  const response = await httpClientWithAuth.getWithToken<ApiResponse<ListOrdersResponse>>(
    '/app/orders',
    { params }
  );
  return response.data.data;
};

export const p2pOrdersApi = {
  // 後端不帶 role 的查詢會失敗，因此分別查詢買賣兩方後合併；兩方各取 limit 筆，超過單次上限時分批
  list: async (limit: number): Promise<OrderList> => {
    const listByRole = (role: OrderRole) =>
      fetchUntilExhausted(limit, async (pageLimit, offset) =>
        (await fetchPage({ role, limit: pageLimit, offset })).list ?? [],
      );
    const [bought, sold] = await Promise.all([listByRole('buyer'), listByRole('seller')]);
    return {
      orders: [...bought, ...sold].sort((a, b) => b.createdAt.localeCompare(a.createdAt)),
      // 任一方取滿代表可能還有更舊的訂單
      hasMore: bought.length >= limit || sold.length >= limit,
    };
  },

  /** 下單前檢查用：本人買入的訂單與今日取消次數 */
  listBought: (): Promise<ListOrdersResponse> => fetchPage({ role: 'buyer', limit: MAX_PAGE_SIZE }),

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
};
