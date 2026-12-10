import * as React from 'react';
import { Clipboard, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import * as WebBrowser from 'expo-web-browser';
import { walletApi } from '@/apis/walletApi';
import { CopyIcon } from '@/components/icons';
import { Button, Card, Chip, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { FIAT_DEPOSIT_STATUS } from '@/constants/fiatDeposit';
import { WALLET_EVENTS } from '@/constants/realtime';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import type { FiatDepositItem } from '@/interfaces/wallet';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import { formatOptionalTwd, formatOptionalUsdt, formatTwd } from '@/utils/decimal';

// 後端沒有單筆查詢，取最近的充值紀錄後以 id 比對
const LOOKUP_LIMIT = 100;

/** 帳戶匯款後端尚未提供，虛擬帳號欄位沿用設計稿的佔位文字 */
const sampleAccountRows = (amount: string) => [
  { label: '銀行代碼', value: '[銀行代碼]' },
  { label: '虛擬帳號', value: '[16 碼虛擬帳號]' },
  { label: '繳費金額', value: `NT$ ${formatTwd(amount)}` },
  { label: '繳費期限', value: '[繳費期限]' },
];

export default function FiatDepositScreen({ route }: any) {
  const { sample } = route.params;
  return sample ? <SampleBankDeposit {...sample} /> : <CardDeposit {...route.params} />;
}

function useBackToWallet() {
  const navigation = useNavigation<any>();
  return () => navigation.popTo('Tabs', { screen: 'Wallet' });
}

function CardDeposit({ id, paymentUrl }: { id: number; paymentUrl?: string }) {
  const back = useBackToWallet();
  // 付款頁連結只能開啟一次
  const [used, setUsed] = React.useState(false);

  const loader = React.useCallback(
    async () => (await walletApi.listFiatDeposits(LOOKUP_LIMIT)).list.find((d) => d.id === id) ?? null,
    [id],
  );
  const { data: deposit, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, WALLET_EVENTS);

  if (!deposit) {
    return (
      <Screen title="充值訂單" onBack={back}>
        {loading ? <Loading /> : <Hint>無法取得充值訂單</Hint>}
      </Screen>
    );
  }

  const pending = deposit.status === 'pending';
  const canPay = pending && !!paymentUrl && !used;

  // 付款結果以綠界通知為準，不依瀏覽器結果判定；關閉付款頁後重新讀取
  const pay = async () => {
    setUsed(true);
    await WebBrowser.openBrowserAsync(paymentUrl!);
    reload();
  };

  return (
    <DepositView
      deposit={deposit}
      payLabel="信用卡（綠界）"
      onPay={canPay ? pay : undefined}
      onBack={back}
      refreshing={loading}
      onRefresh={reload}
    >
      {pending && !canPay ? <Hint>付款頁連結只能開啟一次；若尚未完成付款，請於訂單逾期後重新建立。</Hint> : null}
    </DepositView>
  );
}

function SampleBankDeposit({ amount, usdt, rate }: { amount: string; usdt: string; rate: string }) {
  const back = useBackToWallet();
  const [copied, setCopied] = React.useState('');
  const deposit = {
    amount,
    status: 'pending',
    lockedUsdt: usdt,
    creditedUsdt: null,
    paidAmount: null,
    exchangeRate: rate,
    merchantTradeNo: '示意訂單',
  } as FiatDepositItem;

  return (
    <DepositView
      deposit={deposit}
      payLabel="帳戶匯款（綠界 ATM 虛擬帳號）"
      note="虛擬帳號已產生，請完成轉帳；入帳前金額維持鎖定。"
      onBack={back}
    >
      <Card style={styles.account}>
        <Text style={styles.accountTitle}>綠界 ATM 虛擬帳號</Text>
        {sampleAccountRows(amount).map(({ label, value }) => (
          <View key={label} style={styles.accountRow}>
            <View style={styles.accountText}>
              <Text style={textStyles.caption}>{label}</Text>
              <Num style={styles.accountValue}>{value}</Num>
            </View>
            <TouchableOpacity
              style={styles.copy}
              onPress={() => {
                Clipboard.setString(value);
                setCopied(label);
              }}
              accessibilityRole="button"
              accessibilityLabel={`複製${label}`}
            >
              <CopyIcon size={18} color={colors.primary} />
              <Text style={styles.copyText}>{copied === label ? '已複製' : '複製'}</Text>
            </TouchableOpacity>
          </View>
        ))}
      </Card>
      <Hint style={styles.accountNote}>虛擬帳號僅限本筆充值訂單，轉帳金額須與訂單金額完全一致。</Hint>
    </DepositView>
  );
}

function DepositView({
  deposit,
  payLabel,
  note,
  onPay,
  onBack,
  refreshing,
  onRefresh,
  children,
}: {
  deposit: FiatDepositItem;
  payLabel: string;
  note?: string;
  onPay?: () => void;
  onBack: () => void;
  refreshing?: boolean;
  onRefresh?: () => void;
  children?: React.ReactNode;
}) {
  const status = FIAT_DEPOSIT_STATUS[deposit.status];
  const pending = deposit.status === 'pending';

  return (
    <Screen
      title="充值訂單"
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      footer={
        <>
          {onPay ? <Button label="前往綠界付款" onPress={onPay} /> : null}
          <Button label="返回錢包" variant="outline" onPress={onBack} />
        </>
      }
    >
      <Card style={styles.summary}>
        <Chip tone={status.tone} label={status.label} />
        <Num style={styles.amount}>{`NT$ ${formatTwd(deposit.amount)}`}</Num>
        <Text style={styles.note}>{note ?? status.note}</Text>
      </Card>
      <Card style={styles.details}>
        <Row label="訂單金額" value={`NT$ ${formatTwd(deposit.amount)}`} mono />
        <Row label="實付金額" value={formatOptionalTwd(deposit.paidAmount)} mono />
        <Row
          label="取得數量（依實付換算）"
          value={`${formatOptionalUsdt(deposit.creditedUsdt ?? (pending ? deposit.lockedUsdt : null))} USDT`}
          mono
        />
        <Row
          label="訂單匯率"
          value={deposit.exchangeRate ? Number(deposit.exchangeRate).toFixed(2) : '—'}
          mono
        />
        <Row label="付款方式" value={payLabel} />
        <Row label="訂單編號" value={deposit.merchantTradeNo} mono />
      </Card>
      {children}
    </Screen>
  );
}

const styles = StyleSheet.create({
  summary: { paddingVertical: spacing.xxxl, gap: 6 },
  amount: { fontFamily: fonts.monoBold, fontSize: fontSize.numXxl },
  note: { ...textStyles.small, lineHeight: 21, color: colors.textStrong },
  details: { paddingVertical: spacing.xl },
  account: { paddingVertical: 6, gap: 0 },
  accountTitle: { ...textStyles.label, marginTop: spacing.md, marginBottom: spacing.xs },
  accountRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.lg,
    minHeight: 52,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  accountText: { flex: 1, gap: spacing.xxs },
  accountValue: { fontSize: fontSize.lg },
  copy: { flexDirection: 'row', alignItems: 'center', gap: spacing.xs, minWidth: 44, minHeight: 44 },
  copyText: { fontFamily: fonts.regular, fontSize: fontSize.sm, color: colors.primary },
  accountNote: { fontSize: fontSize.xs, lineHeight: 19 },
});
