import type { FiatDepositItem } from '@/interfaces/wallet';
import type { Tone } from '@/theme';

export const FIAT_DEPOSIT_STATUS: Record<FiatDepositItem['status'], { label: string; tone: Tone; note: string }> = {
  pending: { label: '待付款', tone: 'warning', note: '訂單已建立，USDT 已記入鎖定額度。完成付款後轉為可用。' },
  paid: { label: '已完成', tone: 'success', note: '已收到付款成功通知，依實付金額換算的 USDT 已由鎖定轉為可用。' },
  failed: { label: '失敗', tone: 'muted', note: '付款未完成，本筆鎖定額度已移除，可用餘額不變。' },
  expired: { label: '已逾期', tone: 'muted', note: '逾期未付款，本筆鎖定額度已移除，可用餘額不變。' },
};
