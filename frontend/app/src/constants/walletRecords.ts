import type { Topup } from '@/apis/demo/demoApi';
import type { CryptoWithdrawalItem, WalletLedgerItem } from '@/interfaces/wallet';
import type { Tone } from '@/theme';
import { formatUsdt, isPositive } from '@/utils/decimal';

export interface FundRecord {
  key: string;
  title: string;
  time: string;
  amount: string;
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

const WITHDRAW_STATUS: Record<CryptoWithdrawalItem['status'], FundRecord['status']> = {
  pending: { label: '處理中', tone: 'warning' },
  broadcasting: { label: '出金中', tone: 'info' },
  confirmed: { label: '已完成', tone: 'success' },
  failed: { label: '失敗', tone: 'danger' },
};

const TOPUP_STATUS: Record<Topup['status'], FundRecord['status']> = {
  pending: { label: '示意·待付款', tone: 'warning' },
  confirming: { label: '示意·待結果', tone: 'info' },
  paid: { label: '示意·已入帳', tone: 'success' },
  failed: { label: '示意·未完成', tone: 'muted' },
};

const signed = (amount: string) => `${isPositive(amount) ? '+' : ''}${formatUsdt(amount)}`;

export function buildFundRecords(
  ledgers: WalletLedgerItem[],
  withdrawals: CryptoWithdrawalItem[],
  topups: Topup[],
): FundRecord[] {
  return [
    // 提幣改以提幣紀錄呈現，才能顯示狀態
    ...ledgers
      .filter((l) => l.type !== 'crypto_withdraw')
      .map((l, i) => ({
        key: `ledger-${i}`,
        title: LEDGER_TITLE[l.type] ?? l.type,
        time: l.createdAt,
        amount: signed(l.amount),
        status: { label: '已完成', tone: 'success' as Tone },
      })),
    ...withdrawals.map((w) => ({
      key: `withdraw-${w.id}`,
      title: `提幣到 ${w.toAddress.slice(0, 4)}…${w.toAddress.slice(-4)}`,
      time: w.createdAt,
      amount: `−${formatUsdt(w.amount)}`,
      status: WITHDRAW_STATUS[w.status],
    })),
    ...topups.map((t) => ({
      key: t.id,
      title: '充值（信用卡，示意）',
      time: t.createdAt,
      amount: signed(t.usdt),
      status: TOPUP_STATUS[t.status],
    })),
  ].sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime());
}
