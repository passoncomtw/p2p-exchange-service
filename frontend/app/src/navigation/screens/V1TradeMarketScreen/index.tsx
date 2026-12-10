import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { Button, Card, Heading, Hint, Loading, Num, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd, minOrderTwd } from '@/utils/decimal';

const PAGE_SIZE = 20;

export default function V1TradeMarketScreen() {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);

  const [limit, setLimit] = React.useState(PAGE_SIZE);

  const loader = React.useCallback(async () => {
    const list = await listingsApi.list({ limit });
    // 剩餘數量換算後低於單筆下限的掛單無法下單，不列出
    const listings = list.filter(
      (l) => l.userId !== userId && maxOrderTwd(l.remainingAmount, l.price, l.maxOrderFiat) >= minOrderTwd(l.minOrderFiat),
    );
    return { listings, hasMore: list.length >= limit };
  }, [userId, limit]);
  const { data, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, ORDER_EVENTS);

  return (
    <Screen refreshing={loading && !!data} onRefresh={reload} contentStyle={styles.content}>
      <Heading title="購買 USDT" subtitle="以新台幣向商家購買，交易不收手續費" />
      {loading && !data ? <Loading /> : null}
      {data?.listings.length === 0 ? <Hint style={styles.empty}>目前沒有可購買的掛單</Hint> : null}
      {data?.listings.map((listing) => (
        <Card key={listing.id} style={styles.card}>
          <View style={styles.between}>
            <View style={styles.merchant}>
              <View style={styles.avatar}>
                <Text style={styles.avatarText}>{listing.merchantName.charAt(0)}</Text>
              </View>
              <View style={styles.stack}>
                <Text style={textStyles.itemTitle}>{listing.merchantName}</Text>
                <Text style={textStyles.caption}>成交 {listing.completedOrders} 筆</Text>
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
              label="購買"
              onPress={() => navigation.navigate('ListingDetail', { id: listing.id })}
              style={styles.buy}
            />
          </View>
          <View style={styles.meta}>
            <View style={styles.metaItem}>
              <Text style={textStyles.caption}>剩餘可購</Text>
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
      {data?.hasMore ? (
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
  buy: { minHeight: 44, paddingHorizontal: 22, borderRadius: radius.md },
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
