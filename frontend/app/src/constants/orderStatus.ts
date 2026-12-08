import type { Order } from '@/interfaces/order';
import type { Tone } from '@/theme';

export const ORDER_STATUS_META: Record<Order['status'], { label: string; tone: Tone }> = {
  matched: { label: '待付款', tone: 'warning' },
  paid: { label: '待商家放行', tone: 'info' },
  releasing: { label: '放行中', tone: 'info' },
  completed: { label: '已完成', tone: 'success' },
  cancelled: { label: '已取消', tone: 'muted' },
  timeout: { label: '逾時取消', tone: 'muted' },
};

export const ACTIVE_ORDER_STATUSES: Order['status'][] = ['matched', 'paid', 'releasing'];
