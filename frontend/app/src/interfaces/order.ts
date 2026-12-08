export interface Order {
  id: number;
  orderNo: string;
  listingId: number;
  listingType: 'buy' | 'sell';
  sellerId: number;
  buyerId: number;
  cryptoCurrency: string;
  fiatCurrency: string;
  cryptoAmount: number;
  price: number;
  fiatAmount: number;
  platformFeeBase: number;
  platformFeeAmount: number;
  paymentFeeBase: number;
  paymentFeeAmount: number;
  totalFee: number;
  totalAmount: number;
  paymentMethodId: number;
  status: 'matched' | 'paid' | 'releasing' | 'completed' | 'cancelled' | 'timeout';
  paymentDeadline: string;
  paidAt: string | null;
  confirmedAt: string | null;
  completedAt: string | null;
  cancelledAt: string | null;
  cancelReason: string | null;
  createdAt: string;
}

export interface ListOrdersParams {
  role?: 'buyer' | 'seller';
  status?: string;
  limit?: number;
  offset?: number;
}

export interface ListOrdersResponse {
  list: Order[];
}

export interface CreateOrderParams {
  listingId: number;
  /** 新台幣金額（元），正整數字串；可得 USDT 由後端依單價換算 */
  fiatAmount: string;
}
