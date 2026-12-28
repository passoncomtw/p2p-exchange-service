import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { Button, Card, Chip, Heading, Hint, Loading, Num, Screen, Segmented } from '@/components/kit';
import { ACTIVE_ORDER_STATUSES, ORDER_STATUS_META, displayMerchantName, flowText, sideLabel } from '@/constants/orderStatus';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchOrdersRequest } from '@/navigation/store/actions/orderActions';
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
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [tab, setTab] = React.useState<Tab>('active');

  const [limit, setLimit] = React.useState(PAGE_SIZE);

  const { data, loading, error } = useAppSelector((s) => s.orders.list);
  const reload = React.useCallback(() => {
    dispatch(fetchOrdersRequest({ limit }));
  }, [dispatch, limit]);
  useFocusReload(reload);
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
        testID="orders-tab"
      />
      {!data && !error ? <Loading /> : null}
      {rows?.length === 0 ? <Text style={styles.empty}>沒有這類訂單</Text> : null}
      {rows?.map((order) => {
        const userSells = order.sellerId === userId;
        const closed = TAB_STATUSES.closed.includes(order.status);
        return (
          <TouchableOpacity
            key={order.id}
            onPress={() => navigation.navigate('OrderDetail', { id: order.id })}
            accessibilityRole="button"
            testID={`orders-item-${order.id}`}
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
                  {displayMerchantName(order)} · NT${' '}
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
