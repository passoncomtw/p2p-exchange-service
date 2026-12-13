import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { sellListingsApi } from '@/apis/sellListingsApi';
import { Button, Card, Heading, Hint, Loading, Num, Screen, Segmented } from '@/components/kit';
import { sideLabel } from '@/constants/orderStatus';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd, minOrderTwd } from '@/utils/decimal';

const PAGE_SIZE = 20;

type Side = 'buy' | 'sell';

const SIDE_OPTIONS: { value: Side; label: string }[] = [
  { value: 'buy', label: '購買 USDT' },
  { value: 'sell', label: '出售 USDT' },
];

export default function V1TradeMarketScreen() {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);
  // 交易方向存在路由參數，訂單結果頁可直接帶回
  const side: Side = useRoute<any>().params?.side ?? 'buy';
  const setSide = (next: Side) => navigation.setParams({ side: next });
  const [limit, setLimit] = React.useState(PAGE_SIZE);
  const userSells = side === 'sell';

  const loader = React.useCallback(async () => {
    const list = userSells ? await sellListingsApi.list() : await listingsApi.list({ limit });
    // 剩餘數量換算後低於單筆下限的掛單無法下單，不列出
    const listings = list.filter(
      (l) => l.userId !== userId && maxOrderTwd(l.remainingAmount, l.price, l.maxOrderFiat) >= minOrderTwd(l.minOrderFiat),
    );
    return { side, listings, hasMore: !userSells && list.length >= limit };
  }, [userId, limit, side, userSells]);
  const { data, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, ORDER_EVENTS);

  // 切換方向後、新資料回來前不顯示另一方向的掛單
  const current = data?.side === side ? data : null;

  return (
    <Screen refreshing={loading && !!current} onRefresh={reload} contentStyle={styles.content}>
      <Heading
        title={`${sideLabel(userSells)} USDT`}
        subtitle={userSells ? '出售給商家，交易不收手續費' : '向商家購買，交易不收手續費'}
      />
      <Segmented options={SIDE_OPTIONS} value={side} onChange={setSide} />
      {loading && !current ? <Loading /> : null}
      {current?.listings.length === 0 ? (
        <Hint style={styles.empty}>目前沒有可{sideLabel(userSells)}的掛單</Hint>
      ) : null}
      {current?.listings.map((listing) => (
        <Card key={listing.id} style={styles.card}>
          <View style={styles.between}>
            <View style={styles.merchant}>
              <View style={styles.avatar}>
                <Text style={styles.avatarText}>{listing.merchantName.charAt(0)}</Text>
              </View>
              <View style={styles.stack}>
                <Text style={textStyles.itemTitle}>{listing.merchantName}</Text>
                <Text style={textStyles.caption}>成交 {formatTwd(listing.completedOrders)} 筆</Text>
              </View>
            </View>
            <Num style={styles.id}>AD-{listing.id}</Num>
          </View>
          <View style={styles.priceRow}>
            <View style={styles.stack}>
              <Text style={textStyles.caption}>單價 TWD / USDT</Text>
              <Num style={styles.price}>{Number(listing.price).toFixed(2)}</Num>
            </View>
            <Button
              label={sideLabel(userSells)}
              onPress={() => navigation.navigate('ListingDetail', { id: listing.id, side })}
              style={styles.action}
            />
          </View>
          <View style={styles.meta}>
            <View style={styles.metaItem}>
              <Text style={textStyles.caption}>{userSells ? '剩餘可出售' : '剩餘可購'}</Text>
              <Num style={styles.metaValue}>{formatUsdt(listing.remainingAmount)} USDT</Num>
            </View>
            <View style={styles.metaItem}>
              <Text style={textStyles.caption}>單筆限額</Text>
              <Num style={styles.metaValue}>
                NT$ {formatTwd(listing.minOrderFiat)} –{' '}
                {formatTwd(maxOrderTwd(listing.remainingAmount, listing.price, listing.maxOrderFiat))}
              </Num>
            </View>
          </View>
        </Card>
      ))}
      {current?.hasMore ? (
        <Button label="載入更多" variant="outline" onPress={() => setLimit((v) => v + PAGE_SIZE)} />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { paddingTop: spacing.tabScreenTop },
  empty: { textAlign: 'center', marginTop: 40 },
  card: { gap: spacing.xl },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  merchant: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  stack: { gap: spacing.xxs },
  avatar: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: colors.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: { color: colors.primary, fontFamily: fonts.bold, fontSize: fontSize.lg },
  id: { fontSize: fontSize.xs, color: colors.textSecondary },
  priceRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-end', gap: spacing.lg },
  price: { fontFamily: fonts.monoBold, fontSize: fontSize.numLg, lineHeight: 29 },
  action: { minHeight: 44, paddingHorizontal: 22, borderRadius: radius.md },
  meta: {
    flexDirection: 'row',
    gap: spacing.sm,
    paddingTop: spacing.lg,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  metaItem: { flex: 1, gap: spacing.xxs },
  metaValue: { fontSize: fontSize.sm },
});
