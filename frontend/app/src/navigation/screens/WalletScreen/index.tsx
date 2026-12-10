import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, Chip, Hint, Num, Screen } from '@/components/kit';
import { buildFundRecords, sumOpenTopupLocks, sumWithdrawing } from '@/constants/walletRecords';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { BALANCE_EVENTS } from '@/constants/realtime';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchLedgersRequest, fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { ListingItem } from '@/interfaces/listing';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { compare, formatUsdt, sum } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

const PAGE_SIZE = 30;

export default function WalletScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const { wallets, walletsLoading, ledgers, ledgersTotal } = useAppSelector((s) => s.wallet);
  const wallet = wallets.find((w) => w.currency === 'USDT');
  const [limit, setLimit] = React.useState(PAGE_SIZE);

  const loader = React.useCallback(async () => {
    dispatch(fetchWalletsRequest());
    dispatch(fetchLedgersRequest({ currency: 'USDT', limit }));
    const [withdrawals, listings, topups, deposits] = await Promise.all([
      walletApi.listCryptoWithdrawals(limit, 0),
      listingsApi.mine({ limit: 100 }),
      walletApi.listFiatDeposits(limit, 0),
      walletApi.listCryptoDeposits(limit, 0),
    ]);
    // 本版不提供掛單管理；既有賣單仍鎖定著額度，保留取消入口讓使用者取回
    const openListings = listings.filter(
      (l) => l.type === 'sell' && (l.status === 'active' || l.status === 'paused'),
    );
    return {
      withdrawals: withdrawals.list,
      openListings,
      topups: topups.list,
      deposits: deposits.list,
      hasMore: [withdrawals.total, topups.total, deposits.total].some((total) => total > limit),
    };
  }, [dispatch, limit]);
  const { data, reload } = useFocusData(loader);
  useRealtimeReload(reload, BALANCE_EVENTS);

  const withdrawals = data?.withdrawals ?? [];
  const topups = data?.topups ?? [];
  const deposits = data?.deposits ?? [];
  const openTopups = topups.filter((t) => t.status === 'pending');
  const withdrawing = sumWithdrawing(withdrawals);
  const topupLocked = sumOpenTopupLocks(topups);
  const otherLocked = wallet
    ? sum([wallet.frozenBalance, `-${withdrawing}`, `-${topupLocked}`])
    : '0';
  const records = buildFundRecords(ledgers, withdrawals, topups, deposits);
  const hasMore = ledgersTotal > limit || Boolean(data?.hasMore);

  const cancelListing = (listing: ListingItem) => {
    Alert.alert('', '確定要取消掛單？剩餘數量會退回可用餘額。', [
      { text: '返回', style: 'cancel' },
      {
        text: '取消掛單',
        style: 'destructive',
        onPress: async () => {
          try {
            await listingsApi.cancel(listing.id);
            dispatch(pushNotification({ type: 'success', message: '掛單已取消' }));
          } catch (e: any) {
            const message = e?.response?.data?.message || '取消失敗，請稍後再試';
            dispatch(pushNotification({ type: 'error', message }));
          }
          reload();
        },
      },
    ]);
  };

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
            <Text style={styles.subText}>提幣中</Text>
            <Num style={styles.subValue}>{data ? formatUsdt(withdrawing) : '—'}</Num>
          </View>
          <View style={[styles.between, styles.sub]}>
            <Text style={styles.subText}>充值待入帳</Text>
            <Num style={styles.subValue}>{data ? formatUsdt(topupLocked) : '—'}</Num>
          </View>
          <View style={[styles.between, styles.sub]}>
            <Text style={styles.subText}>其他鎖定（掛單與訂單）</Text>
            <Num style={styles.subValue}>
              {wallet && data ? formatUsdt(compare(otherLocked, '0') > 0 ? otherLocked : '0') : '—'}
            </Num>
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
          onPress={() => navigation.navigate('CryptoDeposit')}
          accessibilityRole="button"
        >
          <Text style={styles.openTopupText}>有 {openTopups.length} 筆信用卡充值待付款，點此查看</Text>
        </TouchableOpacity>
      ) : null}

      <Text style={styles.sectionTitle}>資金紀錄</Text>
      {records.length === 0 ? <Hint style={styles.empty}>尚無紀錄</Hint> : null}
      {records.map((record) => (
        <View key={record.key} style={styles.record}>
          <View style={styles.recordText}>
            <Text style={textStyles.body}>{record.title}</Text>
            <Num style={styles.time}>{formatShortTime(record.time)}</Num>
            {record.detail ? <Hint>{record.detail}</Hint> : null}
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

      {data?.openListings.length ? (
        <Card>
          <Text style={textStyles.label}>仍在鎖定中的掛單</Text>
          {data.openListings.map((listing) => (
            <View key={listing.id} style={styles.listing}>
              <View style={styles.recordText}>
                <Text style={textStyles.body}>AD-{listing.id}</Text>
                <Hint>剩餘 {formatUsdt(listing.remainingAmount)} USDT</Hint>
              </View>
              <TouchableOpacity onPress={() => cancelListing(listing)} accessibilityRole="button" style={styles.cancel}>
                <Text style={styles.cancelText}>取消掛單</Text>
              </TouchableOpacity>
            </View>
          ))}
        </Card>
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
  listing: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  cancel: { minHeight: 44, justifyContent: 'center' },
  cancelText: { ...textStyles.body, color: colors.danger },
});
