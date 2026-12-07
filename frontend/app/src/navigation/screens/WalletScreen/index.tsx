import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { listingsApi } from '@/apis/listingsApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, Chip, DemoActions, Heading, Hint, Num, Row, Screen } from '@/components/kit';
import { buildFundRecords } from '@/constants/walletRecords';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchLedgersRequest, fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { ListingItem } from '@/interfaces/listing';
import { colors } from '@/theme';
import { formatUsdt, sum } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

export default function WalletScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const { wallets, walletsLoading, ledgers } = useAppSelector((s) => s.wallet);
  const wallet = wallets.find((w) => w.currency === 'USDT');

  const loader = React.useCallback(async () => {
    dispatch(fetchWalletsRequest());
    dispatch(fetchLedgersRequest({ currency: 'USDT', limit: 30 }));
    const [withdrawals, listings, topups] = await Promise.all([
      walletApi.listCryptoWithdrawals(30, 0),
      listingsApi.mine({ limit: 100 }),
      demoApi.listTopups(userId),
    ]);
    // 本版不提供掛單管理；既有賣單仍鎖定著額度，保留取消入口讓使用者取回
    const openListings = listings.filter(
      (l) => l.type === 'sell' && (l.status === 'active' || l.status === 'paused'),
    );
    return { withdrawals: withdrawals.list, openListings, topups };
  }, [dispatch, userId]);
  const { data, reload } = useFocusData(loader);

  const withdrawals = data?.withdrawals ?? [];
  const topups = data?.topups ?? [];
  const openTopups = topups.filter((t) => t.status === 'pending' || t.status === 'confirming');
  const withdrawing = sum(
    withdrawals.filter((w) => w.status === 'pending' || w.status === 'broadcasting').map((w) => w.amount),
  );
  const records = buildFundRecords(ledgers, withdrawals, topups);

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
    <Screen refreshing={walletsLoading} onRefresh={reload}>
      <Heading title="錢包" />
      <CurrencySelect />
      <Card>
        <Hint>可用 USDT</Hint>
        <Num style={styles.available}>{wallet ? formatUsdt(wallet.availableBalance) : '—'}</Num>
        <Row label="鎖定 USDT" value={wallet ? formatUsdt(wallet.frozenBalance) : '—'} mono />
        <Row label="其中提幣中" value={data ? formatUsdt(withdrawing) : '—'} mono />
        <Row
          label="充值待入帳（示意，不計入鎖定）"
          value={formatUsdt(sum(openTopups.map((t) => t.usdt)))}
          mono
        />
        <View style={styles.actions}>
          <Button label="充值" onPress={() => navigation.navigate('CryptoDeposit')} style={styles.flex} />
          <Button
            label="提幣"
            variant="outline"
            onPress={() => navigation.navigate('CryptoWithdraw')}
            style={styles.flex}
          />
        </View>
      </Card>

      {openTopups.length > 0 ? (
        <DemoActions title={`有 ${openTopups.length} 筆信用卡充值（示意）尚未入帳`}>
          <Button
            label="點此查看"
            variant="demo"
            onPress={() => navigation.navigate('Topup', { id: openTopups[0].id })}
          />
        </DemoActions>
      ) : null}

      {data?.openListings.length ? (
        <Card title="仍在鎖定中的掛單">
          {data.openListings.map((listing) => (
            <View key={listing.id} style={styles.record}>
              <View style={styles.flex}>
                <Text style={styles.title}>AD-{listing.id}</Text>
                <Hint>剩餘 {formatUsdt(listing.remainingAmount)} USDT</Hint>
              </View>
              <TouchableOpacity onPress={() => cancelListing(listing)} accessibilityRole="button" style={styles.cancel}>
                <Text style={styles.cancelText}>取消掛單</Text>
              </TouchableOpacity>
            </View>
          ))}
        </Card>
      ) : null}

      <Card title="資金紀錄">
        {records.length === 0 ? <Hint>尚無紀錄</Hint> : null}
        {records.map((record) => (
          <View key={record.key} style={styles.record}>
            <View style={styles.flex}>
              <Text style={styles.title}>{record.title}</Text>
              <Num style={styles.time}>{formatShortTime(record.time)}</Num>
            </View>
            <View style={styles.right}>
              <Num>{record.amount}</Num>
              <Chip {...record.status} />
            </View>
          </View>
        ))}
      </Card>
    </Screen>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  available: { fontSize: 34, fontWeight: '600' },
  actions: { flexDirection: 'row', gap: 10 },
  record: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingTop: 10,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  title: { fontSize: 14, color: colors.textPrimary },
  time: { fontSize: 12, color: colors.textSecondary },
  right: { alignItems: 'flex-end', gap: 4 },
  cancel: { minHeight: 44, justifyContent: 'center' },
  cancelText: { fontSize: 14, color: colors.danger },
});
