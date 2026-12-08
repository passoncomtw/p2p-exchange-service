// 後端尚無 API 的功能（信用卡充值、綠界付款資訊）一律由此層提供示意資料。
// 後端完成後只需改寫本檔。這裡的任何操作都不會異動實際餘額或訂單。
import AsyncStorage from '@react-native-async-storage/async-storage';

export type TopupStatus = 'pending' | 'confirming' | 'paid' | 'failed';

export interface Topup {
  id: string;
  userId: number;
  twd: string;
  usdt: string;
  rate: string;
  status: TopupStatus;
  createdAt: string;
}

export type PayMethod = 'atm' | 'card';

export const PAY_METHOD_LABEL: Record<PayMethod, string> = {
  atm: '綠界 ATM 虛擬帳號',
  card: '綠界信用卡',
};

/** 商家放行時限（分鐘） */
export const RELEASE_LIMIT_MINUTES = 15;

/** 後端未提供商家名稱與成交筆數 */
export const demoMerchant = (userId: number) => ({
  name: `商家 #${userId}`,
  initial: '商',
  deals: '[筆數]',
});

const payMethodKey = (orderId: number) => `demo:paymethod:${orderId}`;
let topups: Topup[] = [];

export const demoApi = {
  // 訂單 API 沒有綠界付款方式欄位
  setPayMethod: (orderId: number, method: PayMethod) =>
    AsyncStorage.setItem(payMethodKey(orderId), method),

  getPayMethod: async (orderId: number): Promise<PayMethod> =>
    (await AsyncStorage.getItem(payMethodKey(orderId))) === 'card' ? 'card' : 'atm',

  // 示意：實付金額與訂單金額相同
  getSettlement: (orderAmount: number) => ({ paidAmount: orderAmount, tradeNo: '[綠界交易編號]' }),

  createTopup: async (userId: number, twd: string, usdt: string, rate: string): Promise<Topup> => {
    const topup: Topup = {
      id: `DEMO-D${Date.now()}`,
      userId,
      twd,
      usdt,
      rate,
      status: 'pending',
      createdAt: new Date().toISOString(),
    };
    topups = [topup, ...topups];
    return topup;
  },

  listTopups: async (userId: number): Promise<Topup[]> => topups.filter((t) => t.userId === userId),

  updateTopup: async (id: string, status: TopupStatus): Promise<void> => {
    topups = topups.map((t) => (t.id === id ? { ...t, status } : t));
  },

  getPaymentInstructions: async () => ({
    bankCode: '[銀行代碼]',
    virtualAccount: '[16 碼虛擬帳號]',
  }),
};
