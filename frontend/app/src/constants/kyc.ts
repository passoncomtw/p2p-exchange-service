import type { KycStatus } from '@/interfaces/kyc';
import type { Tone } from '@/theme';

export const KYC_META: Record<KycStatus, { label: string; tone: Tone; text: string }> = {
  none: { label: '未送出', tone: 'muted', text: '送出實名資料並通過後台審核後，才能下單、充值與提幣。' },
  pending: { label: '審核中', tone: 'warning', text: '資料已送出，由後台人工審核。' },
  approved: { label: '已通過', tone: 'success', text: '可以下單、充值與提幣。' },
  rejected: { label: '已駁回', tone: 'danger', text: '修正後可重新送出。' },
};

/** 只有已通過可使用下單、充值與提幣 */
export const isKycApproved = (status: KycStatus | undefined) => status === 'approved';

const ID_LETTER_CODES: Record<string, number> = {
  A: 10, B: 11, C: 12, D: 13, E: 14, F: 15, G: 16, H: 17, I: 34, J: 18, K: 19, L: 20, M: 21,
  N: 22, O: 35, P: 23, Q: 24, R: 25, S: 26, T: 27, U: 28, V: 29, W: 32, X: 30, Y: 31, Z: 33,
};

/** 中華民國國民身分證字號（1 英文字母 + 1 或 2 + 8 位數字，檢查碼正確）；規則與後端相同 */
export function isValidIdNumber(value: string): boolean {
  const id = value.trim().toUpperCase();
  if (!/^[A-Z][12]\d{8}$/.test(id)) return false;
  const code = ID_LETTER_CODES[id[0]];
  let sum = Math.floor(code / 10) + (code % 10) * 9;
  for (let i = 1; i < 10; i++) {
    sum += Number(id[i]) * (i === 9 ? 1 : 9 - i);
  }
  return sum % 10 === 0;
}
