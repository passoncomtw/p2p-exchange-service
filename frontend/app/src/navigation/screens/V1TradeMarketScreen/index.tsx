import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { Button, Card, Heading, Hint, Loading, Num, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors } from '@/theme';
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
    <Screen refreshing={loading && !!data} onRefresh={reload}>
      <Heading title="購買 USDT" subtitle="以新台幣向商家購買，交易不收手續費" />
      {loading && !data ? <Loading /> : null}
      {data?.length === 0 ? <Hint style={styles.empty}>目前沒有可購買的掛單</Hint> : null}
      {data?.map((listing) => (
        <Card key={listing.id}>
          <View style={styles.between}>
            <View style={styles.merchant}>
              <View style={styles.avatar}>
                <Text style={styles.avatarText}>商</Text>
              </View>
              <Text style={styles.name}>商家 #{listing.userId}</Text>
            </View>
            <Num style={styles.small}>AD-{listing.id}</Num>
          </View>
          <View style={styles.between}>
            <View>
              <Hint>單價 TWD / USDT</Hint>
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
              <Hint>剩餘可購</Hint>
              <Num style={styles.small}>{formatUsdt(listing.remainingAmount)} USDT</Num>
            </View>
            <View style={styles.metaItem}>
              <Hint>單筆限額</Hint>
              <Num style={styles.small}>
                NT$ {formatTwd(listing.minOrderFiat)} –{' '}
                {formatTwd(maxOrderTwd(listing.remainingAmount, listing.price, listing.maxOrderFiat))}
              </Num>
            </View>
          </View>
        </Card>
      ))}
    </Screen>
  );
}

const styles = StyleSheet.create({
  empty: { textAlign: 'center', marginTop: 40 },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 12 },
  merchant: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  avatar: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: colors.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: { color: colors.primary, fontWeight: '700', fontSize: 15 },
  name: { fontSize: 15, fontWeight: '500', color: colors.textPrimary },
  small: { fontSize: 13 },
  price: { fontSize: 26, fontWeight: '600' },
  buy: { minHeight: 44, paddingHorizontal: 22 },
  meta: { flexDirection: 'row', gap: 8, paddingTop: 12, borderTopWidth: 1, borderTopColor: colors.borderSoft },
  metaItem: { flex: 1, gap: 2 },
});
