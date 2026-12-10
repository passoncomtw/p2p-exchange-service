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

/** 綠界付款方式 */
export type OrderPaymentMethod = 'atm' | 'credit';

/** 訂單目前的綠界付款（僅買方可查詢）；ATM 取號完成後才有銀行代碼與虛擬帳號 */
export interface OrderPayment {
  merchantTradeNo: string;
  method: OrderPaymentMethod;
  status: 'pending' | 'paid' | 'void';
  amount: number;
  bankCode?: string;
  virtualAccount?: string;
  expireAt?: string;
  paidAt?: string;
  createdAt: string;
}

/** 建立綠界付款的回應；pageUrl 為一次性付款頁連結（5 分鐘內有效、開啟一次即失效） */
export interface OrderPaymentStart {
  merchantTradeNo: string;
  method: OrderPaymentMethod;
  status: 'pending';
  amount: number;
  pageUrl: string;
}
