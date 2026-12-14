import * as React from 'react';
import { Alert, AppState, Clipboard, Linking, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { useDispatch } from 'react-redux';
import { walletApi } from '@/apis/walletApi';
import { CopyIcon } from '@/components/icons';
import { Button, Card, Chip, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { FIAT_DEPOSIT_STATUS } from '@/constants/fiatDeposit';
import { WALLET_EVENTS } from '@/constants/realtime';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import { formatOptionalTwd, formatOptionalUsdt, formatTwd } from '@/utils/decimal';

export default function FiatDepositScreen({ route }: any) {
  const { id } = route.params;
  const navigation = useNavigation<any>();
  const back = () => navigation.popTo('Tabs', { screen: 'Wallet' });

  const loader = React.useCallback(() => walletApi.getFiatDeposit(id), [id]);
  const { data: deposit, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, WALLET_EVENTS);

  if (!deposit) {
    return (
      <Screen title="充值訂單" onBack={back}>
        {loading ? <Loading /> : <Hint>無法取得充值訂單</Hint>}
      </Screen>
    );
  }

  return deposit.paymentMethod === 'atm' ? (
    <AtmDeposit deposit={deposit} onBack={back} refreshing={loading} onRefresh={reload} />
  ) : (
    <CardDeposit deposit={deposit} onBack={back} refreshing={loading} onRefresh={reload} />
  );
}

function useCancelDeposit(deposit: DepositProps['deposit'], onBack: () => void, onRefresh?: () => void) {
  const [cancelling, setCancelling] = React.useState(false);
  const dispatch = useDispatch();

  const cancel = () => {
    Alert.alert('確認取消', '取消後鎖定的 USDT 將解除，此操作無法復原。', [
      { text: '繼續等待', style: 'cancel' },
      {
        text: '取消訂單',
        style: 'destructive',
        onPress: async () => {
          setCancelling(true);
          try {
            await walletApi.cancelFiatDeposit(deposit.id);
            dispatch(pushNotification({ type: 'success', message: '充值訂單已取消' }));
            onRefresh?.();
            onBack();
          } catch (e: any) {
            const msg = e?.response?.data?.message ?? e?.message ?? '取消失敗，請稍後再試';
            dispatch(pushNotification({ type: 'error', message: msg }));
          } finally {
            setCancelling(false);
          }
        },
      },
    ]);
  };

  return { cancel, cancelling };
}

function CardDeposit({ deposit, onBack, refreshing, onRefresh }: DepositProps) {
  const [used, setUsed] = React.useState(false);
  const [paymentUrl, setPaymentUrl] = React.useState<string | null>(null);
  const [refreshing2, setRefreshing2] = React.useState(false);
  const dispatch = useDispatch();
  const { cancel, cancelling } = useCancelDeposit(deposit, onBack, onRefresh);

  const pending = deposit.status === 'pending';

  const fetchPaymentUrl = async () => {
    setRefreshing2(true);
    try {
      const result = await walletApi.refreshFiatDepositPaymentURL(deposit.id);
      setPaymentUrl(result.paymentUrl);
    } catch (e: any) {
      const msg = e?.response?.data?.message ?? e?.message ?? '取得付款連結失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message: msg }));
    } finally {
      setRefreshing2(false);
    }
  };

  const pay = async () => {
    if (!paymentUrl) return;
    setUsed(true);
    // 開啟系統瀏覽器，確保信用卡輸入鍵盤正常運作（in-app browser 有相容問題）
    const subscription = AppState.addEventListener('change', (nextState) => {
      if (nextState === 'active') {
        onRefresh?.();
        subscription.remove();
      }
    });
    Linking.openURL(paymentUrl);
    setPaymentUrl(null);
  };

  return (
    <DepositView
      deposit={deposit}
      payLabel="信用卡（綠界）"
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      footer={
        <>
          {pending && paymentUrl && !used ? <Button label="前往綠界付款" onPress={pay} /> : null}
          {pending && !paymentUrl ? (
            <Button label="取得付款連結" variant="outline" onPress={fetchPaymentUrl} loading={refreshing2} />
          ) : null}
          {pending ? (
            <Button label="取消訂單" variant="outline" onPress={cancel} loading={cancelling} />
          ) : null}
          <Button label="返回錢包" variant="outline" onPress={onBack} />
        </>
      }
    />
  );
}

function AtmDeposit({ deposit, onBack, refreshing, onRefresh }: DepositProps) {
  const [copied, setCopied] = React.useState('');
  const { cancel, cancelling } = useCancelDeposit(deposit, onBack, onRefresh);
  const pending = deposit.status === 'pending';

  const rows = pending
    ? [
        { label: '銀行代碼', value: deposit.bankCode ?? '—' },
        { label: '虛擬帳號', value: deposit.virtualAccount ?? '—' },
        { label: '繳費金額', value: `NT$ ${formatTwd(deposit.amount)}` },
        { label: '繳費期限', value: deposit.paymentExpireAt ?? '—' },
      ]
    : [];

  return (
    <DepositView
      deposit={deposit}
      payLabel="ATM 虛擬帳號（綠界）"
      note={pending ? '虛擬帳號已產生，請完成轉帳；入帳前金額維持鎖定。' : undefined}
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      footer={
        <>
          {pending ? (
            <Button label="取消訂單" variant="outline" onPress={cancel} loading={cancelling} />
          ) : null}
          <Button label="返回錢包" variant="outline" onPress={onBack} />
        </>
      }
    >
      {pending ? (
        <>
          <Card style={styles.account}>
            <Text style={styles.accountTitle}>綠界 ATM 虛擬帳號</Text>
            {rows.map(({ label, value }) => (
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
        </>
      ) : null}
    </DepositView>
  );
}

type DepositProps = {
  deposit: Awaited<ReturnType<typeof walletApi.getFiatDeposit>>;
  onBack: () => void;
  refreshing?: boolean;
  onRefresh?: () => void;
};

function DepositView({
  deposit,
  payLabel,
  note,
  onBack,
  refreshing,
  onRefresh,
  footer,
  children,
}: DepositProps & {
  payLabel: string;
  note?: string;
  footer?: React.ReactNode;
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
      footer={footer ?? <Button label="返回錢包" variant="outline" onPress={onBack} />}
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
