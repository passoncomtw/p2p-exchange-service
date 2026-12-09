import type { CryptoDepositItem, CryptoWithdrawalItem, FiatDepositItem, WalletLedgerItem } from '@/interfaces/wallet';
import type { Tone } from '@/theme';
import { formatUsdt, isPositive, sum } from '@/utils/decimal';

export interface FundRecord {
  key: string;
  title: string;
  time: string;
  amount: string;
  kind: 'in' | 'out';
  status: { label: string; tone: Tone };
  detail?: string;
}

const LEDGER_TITLE: Record<string, string> = {
  transfer_in: '購買入帳',
  transfer_out: '轉出',
  crypto_deposit: '充值（TRC20）',
  deposit: '充值',
  freeze: '轉入鎖定',
  unfreeze: '解除鎖定',
  fee_deduct: '手續費',
  withdraw: '提幣扣款',
};

const WITHDRAW_STATUS: Record<CryptoWithdrawalItem['status'], FundRecord['status']> = {
  reviewing: { label: '審核中', tone: 'warning' },
  processing: { label: '處理中', tone: 'info' },
  completed: { label: '已完成', tone: 'success' },
  rejected: { label: '已駁回', tone: 'muted' },
  failed: { label: '失敗', tone: 'muted' },
};

/** 信用卡待付款訂單鎖定的 USDT */
export const sumOpenTopupLocks = (topups: FiatDepositItem[]) =>
  sum(topups.filter((t) => t.status === 'pending').map((t) => t.lockedUsdt ?? '0'));

/** 仍佔用額度的提幣（審核中與處理中）金額加總 */
export const sumWithdrawing = (withdrawals: CryptoWithdrawalItem[]) =>
  sum(
    withdrawals
      .filter((w) => w.status === 'reviewing' || w.status === 'processing')
      .map((w) => w.amount),
  );

const TOPUP_STATUS: Record<FiatDepositItem['status'], FundRecord['status']> = {
  pending: { label: '待付款', tone: 'warning' },
  paid: { label: '已完成', tone: 'success' },
  failed: { label: '未完成', tone: 'muted' },
  expired: { label: '已逾期', tone: 'muted' },
};

const CRYPTO_DEPOSIT_STATUS: Record<CryptoDepositItem['status'], FundRecord['status']> = {
  pending: { label: '待入帳', tone: 'warning' },
  confirmed: { label: '已完成', tone: 'success' },
  failed: { label: '失敗', tone: 'muted' },
};

const withdrawalDetail = (w: CryptoWithdrawalItem) =>
  [
    `單號 ${w.orderNo}`,
    `手續費 ${formatUsdt(w.fee)}，預估到帳 ${formatUsdt(w.receiveAmount)}`,
    w.status === 'rejected' && w.rejectReason ? `駁回原因：${w.rejectReason}` : null,
  ]
    .filter(Boolean)
    .join('\n');

const signed = (amount: string) => `${isPositive(amount) ? '+' : ''}${formatUsdt(amount)}`;

export function buildFundRecords(
  ledgers: WalletLedgerItem[],
  withdrawals: CryptoWithdrawalItem[],
  topups: FiatDepositItem[],
  deposits: CryptoDepositItem[],
): FundRecord[] {
  // 提幣改以提幣紀錄呈現（含費用與狀態），其鎖定、解除、扣款與手續費流水不重複列出
  const withdrawalOrderNos = new Set(withdrawals.map((w) => w.orderNo));
  return [
    ...ledgers
      .filter((l) => l.type !== 'crypto_withdraw' && !(l.refOrderNo && withdrawalOrderNos.has(l.refOrderNo)))
      .map((l, i) => ({
        key: `ledger-${i}`,
        title: LEDGER_TITLE[l.type] ?? l.type,
        time: l.createdAt,
        amount: signed(l.amount),
        kind: isPositive(l.amount) ? ('in' as const) : ('out' as const),
        status: { label: '已完成', tone: 'success' as Tone },
      })),
    ...withdrawals.map((w) => ({
      key: `withdraw-${w.id}`,
      title: `提幣到 ${w.toAddress.slice(0, 4)}…${w.toAddress.slice(-4)}`,
      detail: withdrawalDetail(w),
      time: w.createdAt,
      amount: `−${formatUsdt(w.amount)}`,
      kind: 'out' as const,
      status: WITHDRAW_STATUS[w.status],
    })),
    // 已確認的鏈上充值已有錢包流水，這裡只列待入帳與失敗的
    ...deposits
      .filter((d) => d.status !== 'confirmed')
      .map((d) => ({
        key: `deposit-${d.id}`,
        title: '充值（TRC20）',
        detail: `單號 ${d.orderNo}`,
        time: d.createdAt,
        amount: signed(d.amount),
        kind: 'in' as const,
        status: CRYPTO_DEPOSIT_STATUS[d.status],
      })),
    // 已入帳的信用卡充值已有錢包流水，這裡只列尚未入帳的訂單
    ...topups
      .filter((t) => t.status !== 'paid' && t.lockedUsdt !== null)
      .map((t) => ({
        key: `topup-${t.id}`,
        title: '充值（信用卡）',
        time: t.createdAt,
        amount: signed(t.lockedUsdt ?? '0'),
        kind: 'in' as const,
        status: TOPUP_STATUS[t.status],
      })),
  ].sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime());
}
