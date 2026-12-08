import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoMerchant } from '@/apis/demo/demoApi';
import { listingsApi } from '@/apis/listingsApi';
import { Button, Card, Heading, Hint, Loading, Num, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd } from '@/utils/decimal';

export default function V1TradeMarketScreen() {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);

  // 本版只提供向商家購買（賣單），且僅列出仍可下單的掛單
  const loader = React.useCallback(async () => {
    const list = await listingsApi.list({ type: 'sell', status: 'active', limit: 100 });
    return list.filter(
      (l) =>
        l.userId !== userId &&
        maxOrderTwd(l.remainingAmount, l.price, l.maxOrderFiat) >= Number(l.minOrderFiat),
    );
  }, [userId]);
  const { data, loading, reload } = useFocusData(loader);

  return (
    <Screen refreshing={loading && !!data} onRefresh={reload} contentStyle={styles.content}>
      <Heading title="購買 USDT" subtitle="以新台幣向商家購買，交易不收手續費" />
      {loading && !data ? <Loading /> : null}
      {data?.length === 0 ? <Hint style={styles.empty}>目前沒有可購買的掛單</Hint> : null}
      {data?.map((listing) => {
        const merchant = demoMerchant(listing.userId);
        return (
          <Card key={listing.id} style={styles.card}>
            <View style={styles.between}>
              <View style={styles.merchant}>
                <View style={styles.avatar}>
                  <Text style={styles.avatarText}>{merchant.initial}</Text>
                </View>
                <View style={styles.stack}>
                  <Text style={textStyles.itemTitle}>{merchant.name}</Text>
                  <Text style={textStyles.caption}>成交 {merchant.deals} 筆</Text>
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
        );
      })}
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
