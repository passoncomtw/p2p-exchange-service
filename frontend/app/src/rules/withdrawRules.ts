import type { CryptoWithdrawInfo } from '@/interfaces/wallet';
import { compare, formatUsdt, isPositive, sum } from '@/utils/decimal';

const TRON_ADDRESS_RE = /^T[1-9A-HJ-NP-Za-km-z]{33}$/;
/** 鏈上 USDT 最多 6 位小數 */
const AMOUNT_RE = /^\d+(\.\d{1,6})?$/;
const TOO_PRECISE_RE = /^\d+\.\d{7,}$/;

interface WithdrawForm {
  address: string;
  amount: string;
}

/** 扣除平台手續費與網路費後的到帳數量；數量格式不正確時為 null */
export const getReceiveAmount = (amount: string, { fee, networkFee }: CryptoWithdrawInfo): string | null =>
  AMOUNT_RE.test(amount) ? sum([amount, `-${fee}`, `-${networkFee}`]) : null;

/** 回傳不能提幣的原因；空字串代表沒有問題（尚未輸入的欄位不算錯誤） */
export function validateWithdraw({ address, amount }: WithdrawForm, info: CryptoWithdrawInfo, available: string): string {
  if (address !== '' && !TRON_ADDRESS_RE.test(address)) return '地址格式不正確（TRC20 地址為 T 開頭、34 碼）';
  if (amount === '') return '';
  if (TOO_PRECISE_RE.test(amount)) return '最多只能輸入 6 位小數';
  const receive = getReceiveAmount(amount, info);
  if (receive === null || !isPositive(amount)) return '請輸入有效數量';
  if (compare(amount, info.minAmount) < 0) return `最低提幣數量為 ${formatUsdt(info.minAmount)} USDT（含手續費）`;
  if (!isPositive(receive)) return '數量須大於手續費與網路費';
  if (compare(amount, available) > 0) return '超過可用餘額';
  return '';
}

/** 「全部」取可用餘額並捨去到鏈上 6 位 */
export const toWithdrawableAmount = (available: string): string => /^\d+(\.\d{0,6})?/.exec(available)?.[0] ?? '';
