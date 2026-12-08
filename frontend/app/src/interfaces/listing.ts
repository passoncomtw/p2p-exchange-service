export interface ListingItem {
  id: number;
  userId: number;
  type: 'buy' | 'sell';
  cryptoCurrency: string;
  fiatCurrency: string;
  totalAmount: number;
  remainingAmount: number;
  price: number;
  minOrderFiat: number;
  maxOrderFiat: number;
  platformFeeBase: number;
  platformFeeRate: number;
  paymentFeeBase: number;
  paymentFeeRate: number;
  paymentTimeLimit: number;
  paymentMethodId: number | null;
  status: 'active' | 'paused' | 'completed' | 'cancelled';
  createdAt: string;
}

/** 市場列表與掛單詳情：附商戶名稱與該商家已完成訂單數 */
export interface MarketListingItem extends ListingItem {
  merchantName: string;
  completedOrders: number;
}

export interface CreateListingParams {
  type: 'buy' | 'sell';
  cryptoCurrency?: string;
  fiatCurrency?: string;
  totalAmount: string | number;
  price: string | number;
  minOrderFiat: string | number;
  maxOrderFiat: string | number;
  paymentTimeLimit?: number;
  paymentMethodId?: number | null;
}

export interface ListListingsParams {
  type?: 'buy' | 'sell';
  status?: string;
  limit?: number;
  offset?: number;
}

export interface ListListingsResponse<T extends ListingItem = ListingItem> {
  list: T[];
}
