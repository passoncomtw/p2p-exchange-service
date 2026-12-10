import * as React from 'react';
import { StyleSheet, Text } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { walletApi } from '@/apis/walletApi';
import { Card, Chip, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { FIAT_DEPOSIT_STATUS } from '@/constants/fiatDeposit';
import { WALLET_EVENTS } from '@/constants/realtime';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { fontSize, spacing, textStyles } from '@/theme';
import { formatOptionalTwd, formatOptionalUsdt, formatTwd } from '@/utils/decimal';

// 後端沒有單筆查詢，取最近的充值紀錄後以 id 比對
const LOOKUP_LIMIT = 100;

export default function FiatDepositScreen({ route }: any) {
  const id: number = route.params.id;
  const navigation = useNavigation();

  const loader = React.useCallback(
    async () => (await walletApi.listFiatDeposits(LOOKUP_LIMIT)).list.find((d) => d.id === id) ?? null,
    [id],
  );
  const { data: deposit, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, WALLET_EVENTS);

  const back = () => navigation.goBack();

  if (!deposit) {
    return (
      <Screen title="充值訂單" onBack={back}>
        {loading ? <Loading /> : <Hint>無法取得充值訂單</Hint>}
      </Screen>
    );
  }

  const status = FIAT_DEPOSIT_STATUS[deposit.status];
  const pending = deposit.status === 'pending';

  return (
    <Screen title="信用卡充值訂單" onBack={back} refreshing={loading} onRefresh={reload}>
      <Card style={styles.summary}>
        <Chip tone={status.tone} label={status.label} style={styles.chip} />
        <Num style={styles.amount}>{`NT$ ${formatTwd(deposit.amount)}`}</Num>
        <Text style={styles.note}>{status.note}</Text>
      </Card>
      <Card style={styles.details}>
        <Row label="訂單金額" value={`NT$ ${formatTwd(deposit.amount)}`} mono />
        <Row label="實付金額" value={formatOptionalTwd(deposit.paidAmount)} mono />
        <Row
          label="取得數量（依實付換算）"
          value={`${formatOptionalUsdt(deposit.creditedUsdt ?? (pending ? deposit.lockedUsdt : null))} USDT`}
          mono
        />
        <Row label="訂單匯率" value={deposit.exchangeRate ?? '—'} mono />
        <Row label="付款方式" value="信用卡（綠界）" />
        <Row label="訂單編號" value={deposit.merchantTradeNo} mono />
      </Card>
      {pending ? <Hint>付款頁連結只能開啟一次；若尚未完成付款，請於訂單逾期後重新建立。</Hint> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  summary: { alignItems: 'center', gap: spacing.md },
  chip: { alignSelf: 'center' },
  amount: { fontSize: fontSize.num },
  note: { ...textStyles.caption, textAlign: 'center', lineHeight: 19 },
  details: { gap: spacing.md },
});
