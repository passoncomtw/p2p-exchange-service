import type { KycStatus } from '@/apis/demo/demoApi';
import type { Tone } from '@/theme';

export const KYC_META: Record<KycStatus, { label: string; tone: Tone; text: string }> = {
  none: { label: '未送出', tone: 'muted', text: '送出實名資料並通過後台審核後，才能下單、充值與提幣。' },
  review: { label: '審核中', tone: 'warning', text: '資料已送出，由後台人工審核。' },
  passed: { label: '已通過', tone: 'success', text: '可以下單、充值與提幣。' },
  rejected: { label: '已駁回', tone: 'danger', text: '修正後可重新送出。' },
};
