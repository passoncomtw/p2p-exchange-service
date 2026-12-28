import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  ListListingsParams,
  ListListingsResponse,
  MarketListingItem,
} from '@/interfaces/listing';

export const listingsApi = {
  // 未指定 type 時後端只回可成交的賣單
  list: async (params?: ListListingsParams): Promise<MarketListingItem[]> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListListingsResponse<MarketListingItem>>>(
      '/app/listings',
      { params }
    );
    return response.data.data.list ?? [];
  },

  getById: async (id: number): Promise<MarketListingItem> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<MarketListingItem>>(
      `/app/listings/${id}`
    );
    return response.data.data;
  },
};
