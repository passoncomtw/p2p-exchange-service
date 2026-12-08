// 後端尚無 API 的功能（信用卡充值、商家名稱等）一律由此層提供示意資料。
// 後端完成後只需改寫本檔。這裡的任何操作都不會異動實際餘額或訂單。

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

/** 商家放行時限（分鐘） */
export const RELEASE_LIMIT_MINUTES = 15;

/** 後端未提供商家名稱與成交筆數 */
export const demoMerchant = (userId: number) => ({
  name: `商家 #${userId}`,
  initial: '商',
  deals: '[筆數]',
});

let topups: Topup[] = [];

export const demoApi = {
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
};
