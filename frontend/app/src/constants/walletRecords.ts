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

// 提幣與信用卡充值改以各自的紀錄呈現（含狀態），其流水不重複列出
const LEDGER_HIDDEN = ['crypto_withdraw', 'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release'];

const REVIEWING = { label: '審核中', tone: 'warning' } as const;
const PENDING = { label: '待入帳', tone: 'warning' } as const;
const DONE = { label: '已完成', tone: 'success' } as const;
const UNFINISHED = { label: '未完成', tone: 'muted' } as const;

const WITHDRAW_STATUS: Record<CryptoWithdrawalItem['status'], FundRecord['status']> = {
  reviewing: REVIEWING,
  processing: { label: '處理中', tone: 'info' },
  completed: DONE,
  rejected: { label: '已駁回', tone: 'muted' },
  failed: UNFINISHED,
};

const TOPUP_STATUS: Record<FiatDepositItem['status'], FundRecord['status']> = {
  pending: PENDING,
  paid: DONE,
  failed: UNFINISHED,
  expired: UNFINISHED,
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

const signed = (amount: string) => `${isPositive(amount) ? '+' : '−'}${formatUsdt(amount.replace(/^-/, ''))}`;

export function buildFundRecords(
  ledgers: WalletLedgerItem[],
  withdrawals: CryptoWithdrawalItem[],
  topups: FiatDepositItem[],
  deposits: CryptoDepositItem[],
  /** 訂單編號對應的商家名稱 */
  orderMerchants: Map<string, string>,
): FundRecord[] {
  const withdrawalOrderNos = new Set(withdrawals.map((w) => w.orderNo));
  const ledgerTitle = (l: WalletLedgerItem) => {
    const merchant = l.refOrderNo ? orderMerchants.get(l.refOrderNo) : undefined;
    if (merchant) return isPositive(l.amount) ? `向 ${merchant} 購買` : `出售給 ${merchant}`;
    return LEDGER_TITLE[l.type] ?? l.type;
  };
  return [
    ...ledgers
      .filter((l) => !LEDGER_HIDDEN.includes(l.type) && !(l.refOrderNo && withdrawalOrderNos.has(l.refOrderNo)))
      .map((l, i) => ({
        key: `ledger-${i}`,
        title: ledgerTitle(l),
        time: l.createdAt,
        amount: signed(l.amount),
        kind: isPositive(l.amount) ? ('in' as const) : ('out' as const),
        status: DONE,
      })),
    ...withdrawals.map((w) => ({
      key: `withdraw-${w.id}`,
      title: `提幣到 ${w.toAddress.slice(0, 4)}…${w.toAddress.slice(-4)}`,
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
        time: d.createdAt,
        amount: signed(d.amount),
        kind: 'in' as const,
        status: d.status === 'pending' ? PENDING : UNFINISHED,
      })),
    // 改版前的舊訂單沒有 USDT 數量，不列出
    ...topups
      .filter((t) => (t.creditedUsdt ?? t.lockedUsdt) !== null)
      .map((t) => ({
        key: `topup-${t.id}`,
        title: '充值（信用卡）',
        time: t.createdAt,
        amount: signed(t.creditedUsdt ?? t.lockedUsdt ?? '0'),
        kind: 'in' as const,
        status: TOPUP_STATUS[t.status],
      })),
  ].sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime());
}
