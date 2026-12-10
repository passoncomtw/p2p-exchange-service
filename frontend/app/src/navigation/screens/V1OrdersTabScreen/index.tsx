import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { Button, Card, Chip, Heading, Hint, Loading, Num, Screen, Segmented } from '@/components/kit';
import { ACTIVE_ORDER_STATUSES, ORDER_STATUS_META, flowText, sideLabel } from '@/constants/orderStatus';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppSelector } from '@/navigation/store/hooks';
import type { Order } from '@/interfaces/order';
import { colors, fontSize, spacing, textStyles } from '@/theme';
import { formatOptionalUsdt, formatTwd, formatUsdt } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

const PAGE_SIZE = 20;

type Tab = 'active' | 'done' | 'closed';

const TAB_STATUSES: Record<Tab, Order['status'][]> = {
  active: ACTIVE_ORDER_STATUSES,
  done: ['completed'],
  closed: ['cancelled', 'timeout'],
};

export default function V1OrdersTabScreen() {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [tab, setTab] = React.useState<Tab>('active');

  // 訂單不含商家名稱，改以訂單的掛單查詢
  const [limit, setLimit] = React.useState(PAGE_SIZE);

  const loader = React.useCallback(async () => {
    const orders = await p2pOrdersApi.list({ limit });
    const merchantNames = await listingsApi.merchantNames(orders.map((o) => o.listingId));
    // 買賣兩方各取 limit 筆，任一方取滿代表可能還有更舊的訂單
    const hasMore = [true, false].some(
      (selling) => orders.filter((o) => (o.sellerId === userId) === selling).length >= limit,
    );
    return { orders, merchantNames, hasMore };
  }, [userId, limit]);
  const { data, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, ORDER_EVENTS);
  const rows = data?.orders.filter((o) => TAB_STATUSES[tab].includes(o.status));

  return (
    <Screen refreshing={loading && !!data} onRefresh={reload} contentStyle={styles.content}>
      <Heading title="我的訂單" />
      <Segmented
        options={[
          { value: 'active', label: '進行中' },
          { value: 'done', label: '已完成' },
          { value: 'closed', label: '已取消' },
        ]}
        value={tab}
        onChange={setTab}
      />
      {loading && !data ? <Loading /> : null}
      {rows?.length === 0 ? <Text style={styles.empty}>沒有這類訂單</Text> : null}
      {rows?.map((order) => {
        const userSells = order.sellerId === userId;
        const closed = TAB_STATUSES.closed.includes(order.status);
        return (
          <TouchableOpacity
            key={order.id}
            onPress={() => navigation.navigate('OrderDetail', { id: order.id })}
            accessibilityRole="button"
          >
            <Card style={styles.card}>
              <View style={styles.between}>
                <Text style={textStyles.itemTitle}>
                  {sideLabel(userSells)}{' '}
                  <Text style={textStyles.num}>
                    {order.status === 'completed'
                      ? formatOptionalUsdt(order.releasedAmount)
                      : formatUsdt(order.cryptoAmount)}
                  </Text>{' '}
                  USDT
                </Text>
                <Chip {...ORDER_STATUS_META[order.status]} />
              </View>
              <View style={styles.between}>
                <Hint>
                  {data?.merchantNames.get(order.listingId) ?? `商家 #${order.sellerId}`} · NT${' '}
                  <Text style={textStyles.num}>{formatTwd(order.totalAmount)}</Text>
                </Hint>
                <Num style={styles.time}>{formatShortTime(order.createdAt)}</Num>
              </View>
              <Text style={textStyles.caption}>
                {closed ? (userSells ? '鎖定額度已退回你的可用' : '保留數量已退回掛單') : flowText(userSells)}
              </Text>
            </Card>
          </TouchableOpacity>
        );
      })}
      {data?.hasMore ? (
        <Button label="載入更多" variant="outline" onPress={() => setLimit((v) => v + PAGE_SIZE)} />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { paddingTop: spacing.tabScreenTop, gap: spacing.lg },
  empty: { ...textStyles.subtitle, textAlign: 'center', marginVertical: spacing.footerBottom },
  card: { paddingVertical: spacing.xl },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: spacing.lg },
  time: { fontSize: fontSize.sm, color: colors.textSecondary },
});
