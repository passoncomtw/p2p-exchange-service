import * as React from 'react';
import { Alert, Clipboard, StyleSheet, Text, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { Button, Card, Heading, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { ORDER_STATUS_META } from '@/constants/orderStatus';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { Order } from '@/interfaces/order';
import { colors } from '@/theme';
import { formatTwd, formatUsdt } from '@/utils/decimal';
import { formatCountdown, formatShortTime } from '@/utils/format';

type Action = (title: string, run: () => Promise<void>, success: string) => void;

export default function V1OrderDetailScreen() {
  const dispatch = useAppDispatch();
  const orderId: number = useRoute<any>().params?.id;
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [acting, setActing] = React.useState(false);

  const loader = React.useCallback(async () => {
    const [order, payment] = await Promise.all([
      p2pOrdersApi.getById(orderId),
      demoApi.getPaymentInstructions(),
    ]);
    return { order, payment };
  }, [orderId]);
  const { data, loading, reload } = useFocusData(loader);

  // 會異動資金或訂單狀態的操作一律先經使用者確認
  const confirmAction: Action = (title, run, success) => {
    Alert.alert('', title, [
      { text: '返回', style: 'cancel' },
      {
        text: '確定',
        style: 'destructive',
        onPress: async () => {
          setActing(true);
          try {
            await run();
            dispatch(pushNotification({ type: 'success', message: success }));
          } catch (e: any) {
            const message = e?.response?.data?.message || '操作失敗，請稍後再試';
            dispatch(pushNotification({ type: 'error', message }));
          } finally {
            await reload();
            setActing(false);
          }
        },
      },
    ]);
  };

  if (!data) {
    return <Screen title="訂單">{loading ? <Loading /> : <Hint>無法取得訂單</Hint>}</Screen>;
  }

  const { order, payment } = data;
  const isSeller = order.sellerId === userId;
  const shared = { order, isSeller, acting, confirmAction, reload, refreshing: loading };

  if (order.status === 'matched') return <PendingPayment {...shared} payment={payment} />;
  if (order.status === 'paid' || order.status === 'releasing') return <WaitingRelease {...shared} />;
  return <OrderResult order={order} isSeller={isSeller} />;
}

interface StageProps {
  order: Order;
  isSeller: boolean;
  acting: boolean;
  confirmAction: Action;
  reload: () => void;
  refreshing: boolean;
}

function useCountdown(deadline: string, onExpire: () => void) {
  const remaining = () => Math.max(0, Math.floor((new Date(deadline).getTime() - Date.now()) / 1000));
  const [seconds, setSeconds] = React.useState(remaining);
  const expireRef = React.useRef(onExpire);
  expireRef.current = onExpire;

  React.useEffect(() => {
    if (remaining() === 0) return;
    const timer = setInterval(() => {
      const next = remaining();
      setSeconds(next);
      if (next === 0) {
        clearInterval(timer);
        expireRef.current();
      }
    }, 1000);
    return () => clearInterval(timer);
  }, [deadline]);

  return seconds;
}

function PendingPayment({
  order,
  isSeller,
  acting,
  confirmAction,
  reload,
  refreshing,
  payment,
}: StageProps & { payment: { bankCode: string; virtualAccount: string } }) {
  const navigation = useNavigation<any>();
  const seconds = useCountdown(order.paymentDeadline, reload);
  const [copied, setCopied] = React.useState('');
  const amount = formatTwd(order.totalAmount);

  const cancelButton = (
    <Button
      label="取消訂單"
      variant="danger"
      disabled={acting}
      onPress={() =>
        confirmAction('確定要取消這筆訂單？', () => p2pOrdersApi.cancel(order.id, ''), '訂單已取消')
      }
    />
  );

  const copyRows = [
    { label: '銀行代碼', value: payment.bankCode },
    { label: '虛擬帳號', value: payment.virtualAccount },
    { label: '繳費金額', value: `NT$ ${amount}` },
  ];

  return (
    <Screen
      title="訂單待付款"
      refreshing={refreshing}
      onRefresh={reload}
      header={
        <View style={styles.summary}>
          <Text style={styles.countdown}>
            {seconds > 0 ? `請在 ${formatCountdown(seconds)} 內完成付款` : '已超過付款時限'}
          </Text>
          <Hint>應付金額</Hint>
          <Num style={styles.amount}>NT$ {amount}</Num>
          <Hint>
            {isSeller ? '出售' : '購買'} {formatUsdt(order.cryptoAmount)} USDT · 單價{' '}
            {Number(order.price).toFixed(2)}
          </Hint>
        </View>
      }
      footer={
        isSeller ? (
          cancelButton
        ) : (
          <>
            <Button
              label="我已完成付款"
              loading={acting}
              onPress={() =>
                confirmAction(
                  '確定已實際付款？送出後商家即可放行，且訂單不能取消。',
                  () => p2pOrdersApi.markPaid(order.id),
                  '已通知商家確認收款',
                )
              }
            />
            <Button
              label="前往綠界付款（示意）"
              variant="demo"
              disabled={acting}
              onPress={() =>
                navigation.replace('EcpayDemo', { kind: 'order', orderId: order.id, method: 'card' })
              }
            />
            {cancelButton}
          </>
        )
      }
    >
      {isSeller ? (
        <Hint>等待買方付款。</Hint>
      ) : (
        <>
          <Card title="綠界 ATM 虛擬帳號（示意資料）">
            {copyRows.map((row) => (
              <View key={row.label} style={styles.copyRow}>
                <View style={styles.flex}>
                  <Hint>{row.label}</Hint>
                  <Num style={styles.copyValue}>{row.value}</Num>
                </View>
                <Button
                  label={copied === row.label ? '已複製' : '複製'}
                  variant="text"
                  onPress={() => {
                    Clipboard.setString(row.value);
                    setCopied(row.label);
                  }}
                />
              </View>
            ))}
          </Card>
          <Card title="付款須知">
            <Hint>綠界尚未串接，上方虛擬帳號僅為示意，請勿轉帳至該帳號</Hint>
            <Hint>實際付款完成後，按「我已完成付款」通知商家放行</Hint>
            <Hint>付款完成後就不能取消訂單</Hint>
          </Card>
        </>
      )}
      <Row label="訂單編號" value={order.orderNo} mono />
    </Screen>
  );
}

function WaitingRelease({ order, isSeller, acting, confirmAction, reload, refreshing }: StageProps) {
  const steps = [
    { title: '建立訂單', sub: '數量已自掛單保留', state: 'done' },
    { title: '買方已回報付款', sub: '已通知商家放行', state: 'done' },
    { title: '商家確認收款並放行', sub: '進行中', state: 'now' },
    { title: 'USDT 到帳', sub: '', state: 'todo' },
  ];

  return (
    <Screen
      title="等待商家放行"
      refreshing={refreshing}
      onRefresh={reload}
      footer={
        isSeller && order.status === 'paid' ? (
          <Button
            label="確認收款並放行"
            loading={acting}
            onPress={() =>
              confirmAction(
                '確定已收到款項？放行後 USDT 轉給買方且無法撤回。',
                () => p2pOrdersApi.confirm(order.id),
                '已放行',
              )
            }
          />
        ) : undefined
      }
    >
      <Card>
        <Hint>訂單金額</Hint>
        <Num style={styles.amount}>NT$ {formatTwd(order.totalAmount)}</Num>
        <Row label="實付金額" value="—（綠界尚未串接）" />
        <Hint>商家放行後，{formatUsdt(order.cryptoAmount)} USDT 將轉入{isSeller ? '買方' : '你的'}錢包</Hint>
      </Card>
      <Card>
        {steps.map((step) => (
          <View key={step.title} style={styles.step}>
            <IconSymbol
              name={step.state === 'done' ? 'checkmark-circle' : 'ellipse-outline'}
              size={24}
              color={
                step.state === 'done' ? colors.success : step.state === 'now' ? colors.primary : colors.borderInput
              }
            />
            <View style={styles.flex}>
              <Text style={[styles.stepTitle, step.state === 'now' && styles.stepNow]}>{step.title}</Text>
              {step.sub ? <Hint>{step.sub}</Hint> : null}
            </View>
          </View>
        ))}
      </Card>
      <Row label="訂單編號" value={order.orderNo} mono />
    </Screen>
  );
}

function OrderResult({ order, isSeller }: { order: Order; isSeller: boolean }) {
  const navigation = useNavigation<any>();
  const completed = order.status === 'completed';
  const goTab = (screen: string) => navigation.popTo('Tabs', { screen });

  return (
    <Screen
      title="訂單"
      footer={
        completed ? (
          <>
            <Button label="查看錢包" onPress={() => goTab('Wallet')} />
            <Button label="繼續購買" variant="outline" onPress={() => goTab('Trade')} />
          </>
        ) : (
          <Button label="回到市場" onPress={() => goTab('Trade')} />
        )
      }
    >
      <View style={styles.result}>
        <IconSymbol
          name={completed ? 'checkmark-circle' : 'close-circle'}
          size={64}
          color={completed ? colors.success : colors.textSecondary}
        />
        <Heading
          title={completed ? (isSeller ? '訂單已完成' : 'USDT 已到帳') : ORDER_STATUS_META[order.status].label}
        />
        {completed ? (
          <Num style={styles.amount}>
            {isSeller ? '−' : '+'}
            {formatUsdt(order.cryptoAmount)} USDT
          </Num>
        ) : (
          <Hint>
            {order.status === 'timeout'
              ? '超過付款時限，訂單已自動取消。'
              : '訂單已取消，保留的數量已退回掛單。'}
          </Hint>
        )}
      </View>
      <Card>
        <Row label="訂單金額" value={`NT$ ${formatTwd(order.totalAmount)}`} mono />
        <Row label="手續費" value={formatTwd(order.totalFee)} mono />
        <Row label="訂單編號" value={order.orderNo} mono />
        <Row label="建立時間" value={formatShortTime(order.createdAt)} mono />
      </Card>
    </Screen>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  summary: {
    gap: 4,
    paddingHorizontal: 20,
    paddingVertical: 16,
    backgroundColor: colors.bgCard,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderCard,
  },
  countdown: { fontSize: 14, fontWeight: '500', color: colors.warning },
  amount: { fontSize: 30, fontWeight: '600' },
  copyRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingTop: 8,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  copyValue: { fontSize: 15 },
  step: { flexDirection: 'row', gap: 12 },
  stepTitle: { fontSize: 14, color: colors.textPrimary },
  stepNow: { color: colors.primary, fontWeight: '500' },
  result: { alignItems: 'center', gap: 8, paddingVertical: 12 },
});
