// 後端尚無 API 的功能（實名檢查、匯率、信用卡充值、綠界付款資訊）一律由此層提供示意資料。
// 後端完成後只需改寫本檔。這裡的任何操作都不會異動實際餘額或訂單。
import AsyncStorage from '@react-native-async-storage/async-storage';

export type KycStatus = 'none' | 'review' | 'passed' | 'rejected';

export interface Kyc {
  status: KycStatus;
  rejectReason?: string;
}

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

export interface Rate {
  rate: string;
  source: string;
  updatedAt: string;
}

const kycKey = (userId: number) => `demo:kyc:${userId}`;
let topups: Topup[] = [];

async function saveKyc(userId: number, kyc: Kyc): Promise<Kyc> {
  await AsyncStorage.setItem(kycKey(userId), JSON.stringify(kyc));
  return kyc;
}

export const demoApi = {
  getKyc: async (userId: number): Promise<Kyc> => {
    const stored = await AsyncStorage.getItem(kycKey(userId));
    return stored ? (JSON.parse(stored) as Kyc) : { status: 'none' };
  },

  // 示意流程不保存姓名、證號與照片
  submitKyc: (userId: number) => saveKyc(userId, { status: 'review' }),

  reviewKyc: (userId: number, approved: boolean) =>
    saveKyc(
      userId,
      approved ? { status: 'passed' } : { status: 'rejected', rejectReason: '[駁回原因]' },
    ),

  getRate: async (): Promise<Rate> => {
    const hour = new Date();
    hour.setMinutes(0, 0, 0);
    return { rate: '32.50', source: '幣安', updatedAt: hour.toISOString() };
  },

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
