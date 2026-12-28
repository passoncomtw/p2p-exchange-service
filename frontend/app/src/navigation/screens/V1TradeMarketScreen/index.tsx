import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { Button, Card, Heading, Hint, Loading, Num, Screen, Segmented } from '@/components/kit';
import { sideLabel } from '@/constants/orderStatus';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import type { TradeSide } from '@/interfaces/listing';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchListingsRequest } from '@/navigation/store/actions/listingActions';
import { filterOrderableListings } from '@/rules/listingRules';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd } from '@/utils/decimal';

const PAGE_SIZE = 20;

const SIDE_OPTIONS: { value: TradeSide; label: string }[] = [
  { value: 'buy', label: '購買 USDT' },
  { value: 'sell', label: '出售 USDT' },
];

export default function V1TradeMarketScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);
  // 交易方向存在路由參數，訂單結果頁可直接帶回
  const side: TradeSide = useRoute<any>().params?.side ?? 'buy';
  const setSide = (next: TradeSide) => navigation.setParams({ side: next });
  const [limit, setLimit] = React.useState(PAGE_SIZE);
  const userSells = side === 'sell';

  const { data, loading, error } = useAppSelector((s) => s.listings.market[side]);
  const listings = data ? filterOrderableListings(data.listings, userId) : null;
  const reload = React.useCallback(() => {
    dispatch(fetchListingsRequest({ side, limit }));
  }, [dispatch, side, limit]);
  useFocusReload(reload);
  useRealtimeReload(reload, ORDER_EVENTS);

  return (
    <Screen refreshing={loading && !!data} onRefresh={reload} contentStyle={styles.content}>
      <Heading
        title={`${sideLabel(userSells)} USDT`}
        subtitle={userSells ? '出售給商家，交易不收手續費' : '向商家購買，交易不收手續費'}
      />
      <Segmented options={SIDE_OPTIONS} value={side} onChange={setSide} testID="trade-market-side" />
      {!data && !error ? <Loading /> : null}
      {listings?.length === 0 ? (
        <Hint style={styles.empty}>目前沒有可{sideLabel(userSells)}的掛單</Hint>
      ) : null}
      {listings?.map((listing) => (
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
              testID={`trade-market-listing-${listing.id}`}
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
