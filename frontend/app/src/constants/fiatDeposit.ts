import type { FiatDepositItem } from '@/interfaces/wallet';
import type { Tone } from '@/theme';

const UNFINISHED = {
  tone: 'muted',
  label: '充值未完成',
  note: '付款失敗或逾期，本筆鎖定額度已移除，可用餘額不變。',
} as const;

export const FIAT_DEPOSIT_STATUS: Record<FiatDepositItem['status'], { label: string; tone: Tone; note: string }> = {
  pending: { label: '待付款', tone: 'warning', note: '訂單已建立，USDT 已記入鎖定額度。完成付款後轉為可用。' },
  paid: { label: '充值成功', tone: 'success', note: '已收到付款成功通知，依實付金額換算的 USDT 已由鎖定轉為可用。' },
  failed: UNFINISHED,
  expired: UNFINISHED,
  cancelled: UNFINISHED,
};
