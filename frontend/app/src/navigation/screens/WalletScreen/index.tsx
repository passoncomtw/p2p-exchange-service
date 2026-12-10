import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Chip, Hint, Num, Screen } from '@/components/kit';
import { buildFundRecords, sumOpenTopupLocks, sumWithdrawing } from '@/constants/walletRecords';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { BALANCE_EVENTS } from '@/constants/realtime';
import { ACTIVE_ORDER_STATUSES } from '@/constants/orderStatus';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchLedgersRequest, fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatUsdt, sum } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

const PAGE_SIZE = 30;

export default function WalletScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const { wallets, walletsLoading, ledgers, ledgersTotal } = useAppSelector((s) => s.wallet);
  const wallet = wallets.find((w) => w.currency === 'USDT');
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [limit, setLimit] = React.useState(PAGE_SIZE);

  const loader = React.useCallback(async () => {
    dispatch(fetchWalletsRequest());
    dispatch(fetchLedgersRequest({ currency: 'USDT', limit }));
    const [withdrawals, topups, deposits, orders] = await Promise.all([
      walletApi.listCryptoWithdrawals(limit, 0),
      walletApi.listFiatDeposits(limit, 0),
      walletApi.listCryptoDeposits(limit, 0),
      p2pOrdersApi.list({ limit }),
    ]);
    const names = await listingsApi.merchantNames(orders.map((o) => o.listingId));
    const orderMerchants = new Map(
      orders.flatMap((o) => (names.has(o.listingId) ? [[o.orderNo, names.get(o.listingId)!] as const] : [])),
    );
    // 進行中的出售訂單所鎖定的 USDT
    const orderLocked = sum(
      orders
        .filter((o) => o.sellerId === userId && ACTIVE_ORDER_STATUSES.includes(o.status))
        .map((o) => o.cryptoAmount),
    );
    return {
      withdrawals: withdrawals.list,
      topups: topups.list,
      deposits: deposits.list,
      orderMerchants,
      orderLocked,
      hasMore: [withdrawals.total, topups.total, deposits.total].some((total) => total > limit),
    };
  }, [dispatch, limit, userId]);
  const { data, reload } = useFocusData(loader);
  useRealtimeReload(reload, BALANCE_EVENTS);

  const withdrawals = data?.withdrawals ?? [];
  const topups = data?.topups ?? [];
  const deposits = data?.deposits ?? [];
  const openTopups = topups.filter((t) => t.status === 'pending');
  const withdrawing = sumWithdrawing(withdrawals);
  const topupLocked = sumOpenTopupLocks(topups);
  const records = buildFundRecords(ledgers, withdrawals, topups, deposits, data?.orderMerchants ?? new Map());
  const hasMore = ledgersTotal > limit || Boolean(data?.hasMore);

  return (
    <Screen refreshing={walletsLoading} onRefresh={reload} contentStyle={styles.content}>
      <CurrencySelect style={styles.titleRow} left={<Text style={textStyles.screenTitle}>錢包</Text>} />
      <View style={styles.balance}>
        <View style={styles.available}>
          <Text style={styles.onDark}>可用 USDT</Text>
          <Num style={styles.availableValue}>{wallet ? formatUsdt(wallet.availableBalance) : '—'}</Num>
        </View>
        <View style={styles.locked}>
          <View style={styles.between}>
            <Text style={styles.onDark}>鎖定 USDT</Text>
            <Num style={styles.lockedValue}>{wallet ? formatUsdt(wallet.frozenBalance) : '—'}</Num>
          </View>
          <View style={[styles.between, styles.sub]}>
            <Text style={styles.subText}>提幣審核中</Text>
            <Num style={styles.subValue}>{data ? formatUsdt(withdrawing) : '—'}</Num>
          </View>
          <View style={[styles.between, styles.sub]}>
            <Text style={styles.subText}>出售訂單鎖定</Text>
            <Num style={styles.subValue}>{data ? formatUsdt(data.orderLocked) : '—'}</Num>
          </View>
          <View style={[styles.between, styles.sub]}>
            <Text style={styles.subText}>充值待入帳</Text>
            <Num style={styles.subValue}>{data ? formatUsdt(topupLocked) : '—'}</Num>
          </View>
        </View>
        <View style={styles.actions}>
          <Button
            label="充值"
            onPress={() => navigation.navigate('CryptoDeposit')}
            style={[styles.action, styles.deposit]}
            textStyle={styles.depositText}
          />
          <Button
            label="提幣"
            onPress={() => navigation.navigate('CryptoWithdraw')}
            style={[styles.action, styles.withdraw]}
          />
        </View>
      </View>

      {openTopups.length > 0 ? (
        <TouchableOpacity
          style={styles.openTopup}
          onPress={() => navigation.navigate('FiatDeposit', { id: openTopups[0].id })}
          accessibilityRole="button"
        >
          <Text style={styles.openTopupText}>有 {openTopups.length} 筆充值尚未入帳，點此查看</Text>
        </TouchableOpacity>
      ) : null}

      <Text style={styles.sectionTitle}>資金紀錄</Text>
      {records.length === 0 ? <Hint style={styles.empty}>尚無紀錄</Hint> : null}
      {records.map((record) => (
        <View key={record.key} style={styles.record}>
          <View style={styles.recordText}>
            <Text style={textStyles.body}>{record.title}</Text>
            <Num style={styles.time}>{formatShortTime(record.time)}</Num>
          </View>
          <View style={styles.right}>
            <Num
              style={[
                styles.amount,
                record.kind === 'in' && (record.status.tone === 'success' ? styles.amountIn : styles.amountPending),
              ]}
            >
              {record.amount}
            </Num>
            <Chip {...record.status} style={styles.chip} />
          </View>
        </View>
      ))}

      {hasMore ? (
        <Button label="載入更多" variant="outline" onPress={() => setLimit((v) => v + PAGE_SIZE)} />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { paddingTop: spacing.tabScreenTop },
  titleRow: { marginHorizontal: spacing.xs, marginBottom: spacing.xs },
  balance: { backgroundColor: colors.bgDark, borderRadius: radius.xxl, padding: spacing.xxxl, gap: spacing.xl },
  available: { gap: spacing.xs },
  onDark: { fontFamily: fonts.regular, fontSize: fontSize.sm, color: colors.textOnDark },
  availableValue: { fontFamily: fonts.monoBold, fontSize: fontSize.numHero, color: colors.textInverse },
  locked: { gap: 6, paddingTop: spacing.lg, borderTopWidth: 1, borderTopColor: colors.borderOnDark },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  lockedValue: { fontSize: fontSize.sm, color: colors.textInverse },
  sub: { paddingLeft: spacing.lg },
  subText: { fontFamily: fonts.regular, fontSize: fontSize.xs, color: colors.textOnDark },
  subValue: { fontSize: fontSize.xs, color: colors.textOnDark },
  actions: { flexDirection: 'row', gap: spacing.md },
  action: { flex: 1, minHeight: 46, borderRadius: radius.md },
  deposit: { backgroundColor: colors.bgCard },
  depositText: { color: colors.textPrimary },
  withdraw: { backgroundColor: 'transparent', borderWidth: 1, borderColor: colors.borderButtonOnDark },
  openTopup: {
    minHeight: 52,
    justifyContent: 'center',
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.xxl,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: colors.warningBorder,
    backgroundColor: colors.warningSoft,
  },
  openTopupText: { ...textStyles.small, color: colors.warningStrong },
  sectionTitle: { ...textStyles.itemTitle, marginTop: spacing.sm, marginHorizontal: spacing.xs },
  empty: { marginHorizontal: spacing.xs },
  record: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.lg,
    paddingVertical: spacing.xl,
    paddingHorizontal: spacing.xxl,
    backgroundColor: colors.bgCard,
    borderWidth: 1,
    borderColor: colors.borderCard,
    borderRadius: radius.lg,
  },
  recordText: { flex: 1, gap: spacing.xs },
  time: { fontSize: fontSize.xs, color: colors.textSecondary },
  right: { alignItems: 'flex-end', gap: spacing.xs },
  amount: { fontFamily: fonts.monoBold, fontSize: fontSize.lg },
  amountIn: { color: colors.success },
  amountPending: { color: colors.textSecondary },
  chip: { alignSelf: 'flex-end' },
});
