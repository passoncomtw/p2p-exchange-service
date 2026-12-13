import type { Order } from '@/interfaces/order';
import type { Tone } from '@/theme';

const WAITING = { label: '待商家放行', tone: 'info' } as const;
const CANCELLED = { label: '已取消', tone: 'muted' } as const;

export const ORDER_STATUS_META: Record<Order['status'], { label: string; tone: Tone }> = {
  matched: WAITING,
  paid: WAITING,
  releasing: WAITING,
  completed: { label: '已完成', tone: 'success' },
  cancelled: CANCELLED,
  timeout: CANCELLED,
};

export const ACTIVE_ORDER_STATUSES: Order['status'][] = ['matched', 'paid', 'releasing'];

/** userSells：使用者出售 USDT 給商家 */
export const sideLabel = (userSells: boolean) => (userSells ? '出售' : '購買');

export const flowText = (userSells: boolean) =>
  userSells ? '你的鎖定額度 → 商家可用' : '商家鎖定額度 → 你的可用';

/** 後端回傳掛單擁有者的商戶名稱；擁有者不是商家時為空字串，不顯示內部編號 */
export const displayMerchantName = (order: Pick<Order, 'merchantName'>) => order.merchantName || '商家';
