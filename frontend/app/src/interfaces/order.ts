export interface OrderPaymentMethod {
  bankName: string;
  accountName: string;
  accountNumber: string;
}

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
  /** 綠界確認的實付金額（新台幣）；manual 或尚未付款為 null */
  paidAmount: string | null;
  /** 實際到帳數量，只有 completed 有值 */
  releasedAmount: string | null;
  /** 預計放行數量，只有 paid 有值 */
  releasableAmount: string | null;
  paymentMethodId: number;
  /** manual：買方線下付款後自行回報；ecpay：經綠界付款，由綠界確認後轉為待放行 */
  paymentChannel: 'manual' | 'ecpay';
  status: 'matched' | 'paid' | 'releasing' | 'completed' | 'cancelled' | 'timeout';
  paymentDeadline: string;
  paidAt: string | null;
  confirmedAt: string | null;
  completedAt: string | null;
  cancelledAt: string | null;
  cancelReason: string | null;
  /** 放行期限：轉為 paid 時由後端依系統設定寫入；尚未付款為 null */
  releaseDeadline: string | null;
  /** paid 訂單已超過放行期限（仍可放行） */
  releaseOverdue: boolean;
  createdAt: string;
  /** 掛單擁有者商家名稱；擁有者非商家時為空字串 */
  merchantName: string;
  /** 收款帳戶詳情；paymentMethodId 為 null 或 paymentChannel 非 manual 時為 null */
  paymentMethod: OrderPaymentMethod | null;
}

export interface ListOrdersParams {
  role?: 'buyer' | 'seller';
  status?: string;
  limit?: number;
  offset?: number;
}

export interface ListOrdersResponse {
  list: Order[];
  /** 本人今日計入每日取消上限的次數（不受 role/status/分頁影響） */
  cancelledToday: number;
}

export interface CreateOrderParams {
  listingId: number;
  /** 新台幣金額（元），正整數字串；可得 USDT 由後端依單價換算 */
  fiatAmount: string;
}

export interface OrderPaymentFormResponse {
  merchantTradeNo: string;
  method: 'atm' | 'credit';
  status: 'pending';
  amount: number;
  paymentUrl: string;
  formParams: Record<string, string>;
  pageUrl: string;
}

export interface OrderPaymentResponse {
  merchantTradeNo: string;
  method: 'atm' | 'credit';
  status: 'pending' | 'paid' | 'void';
  amount: number;
  bankCode?: string;
  virtualAccount?: string;
  expireAt?: string;
  paidAt?: string;
  createdAt: string;
}
