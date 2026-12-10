import httpClient, { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  ListingItem,
  ListListingsParams,
  ListListingsResponse,
  MarketListingItem,
} from '@/interfaces/listing';

export const listingsApi = {
  // 後端只回可成交的賣單
  list: async (params?: ListListingsParams): Promise<MarketListingItem[]> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListListingsResponse<MarketListingItem>>>(
      '/app/listings',
      { params }
    );
    return response.data.data.list;
  },

  getById: async (id: number): Promise<MarketListingItem> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<MarketListingItem>>(
      `/app/listings/${id}`
    );
    return response.data.data;
  },

  /** 以訂單的掛單編號查商家名稱；查不到的掛單不列入 */
  merchantNames: async (listingIds: number[]): Promise<Map<number, string>> => {
    const ids = [...new Set(listingIds)];
    const results = await Promise.allSettled(ids.map((id) => listingsApi.getById(id)));
    const names = new Map<number, string>();
    results.forEach((result) => {
      if (result.status === 'fulfilled' && result.value.merchantName) {
        names.set(result.value.id, result.value.merchantName);
      }
    });
    return names;
  },

  mine: async (params?: ListListingsParams): Promise<ListingItem[]> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListListingsResponse>>(
      '/app/listings/mine',
      { params }
    );
    return response.data.data.list;
  },

  cancel: async (id: number): Promise<void> => {
    await httpClientWithAuth.putWithToken(`/app/listings/${id}/cancel`);
  },
};
