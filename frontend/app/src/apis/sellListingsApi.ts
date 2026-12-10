// 出售 USDT（商家買幣掛單）後端尚未提供，先用設計稿的示意資料；有 API 後只需替換本檔。
import type { MarketListingItem } from '@/interfaces/listing';

const sample = (
  id: number,
  merchantName: string,
  completedOrders: number,
  price: number,
  remainingAmount: number,
  minOrderFiat: number,
  maxOrderFiat: number,
): MarketListingItem => ({
  id,
  userId: 0,
  type: 'buy',
  cryptoCurrency: 'USDT',
  fiatCurrency: 'TWD',
  totalAmount: remainingAmount,
  remainingAmount,
  price,
  minOrderFiat,
  maxOrderFiat,
  platformFeeBase: 0,
  platformFeeRate: 0,
  paymentFeeBase: 0,
  paymentFeeRate: 0,
  paymentTimeLimit: 15,
  paymentMethodId: null,
  status: 'active',
  createdAt: '2026-10-17T00:00:00Z',
  merchantName,
  completedOrders,
});

const SAMPLE_LISTINGS = [
  sample(10244, '金穗兌換', 1284, 32.38, 12000, 1000, 100000),
  sample(10233, '海港數位', 862, 32.34, 5000, 3000, 80000),
  sample(10226, '晨光資產', 2031, 32.3, 20000, 20000, 200000),
];

export const sellListingsApi = {
  list: async (): Promise<MarketListingItem[]> => SAMPLE_LISTINGS,
  getById: async (id: number): Promise<MarketListingItem> => {
    const listing = SAMPLE_LISTINGS.find((l) => l.id === id);
    if (!listing) throw new Error('listing not found');
    return listing;
  },
};
