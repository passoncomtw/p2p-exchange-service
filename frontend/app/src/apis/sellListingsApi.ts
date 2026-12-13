import { listingsApi } from './listingsApi';
import type { MarketListingItem } from '@/interfaces/listing';

export const sellListingsApi = {
  list: async (): Promise<MarketListingItem[]> => listingsApi.list({ type: 'buy' }),
  getById: async (id: number): Promise<MarketListingItem> => listingsApi.getById(id),
};
