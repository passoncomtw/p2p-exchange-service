import * as React from 'react';
import { Alert, Clipboard, Linking, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { CheckIcon, CloseIcon, CopyIcon } from '@/components/icons';
import { Button, Card, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { ACTIVE_ORDER_STATUSES, ORDER_STATUS_META, displayMerchantName, flowText, sideLabel } from '@/constants/orderStatus';
import { useCountdown } from '@/hooks/useCountdown';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { Order, OrderPaymentMethod, OrderPaymentResponse } from '@/interfaces/order';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import { formatOptionalUsdt, formatTwd, formatUsdt } from '@/utils/decimal';
import { formatCountdown } from '@/utils/format';

interface OrderView {
  order: Order;
  merchantName: string;
  userSells: boolean;
}

export default function V1OrderDetailScreen() {
  const orderId: number = useRoute<any>().params?.id;
  const dispatch = useAppDispatch();
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [acting, setActing] = React.useState(false);

  const loader = React.useCallback(async () => {
    const order = await p2pOrdersApi.getById(orderId);
    return { order, merchantName: displayMerchantName(order) };
  }, [orderId]);
  const { data, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, ORDER_EVENTS);

  if (!data) {
    return <Screen title="訂單">{loading ? <Loading /> : <Hint>無法取得訂單</Hint>}</Screen>;
  }

  const cancel = async () => {
    setActing(true);
    try {
      await p2pOrdersApi.cancel(data.order.id, '');
      dispatch(pushNotification({ type: 'success', message: '訂單已取消' }));
    } catch (e: any) {
      const message = e?.response?.data?.message || '操作失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      await reload();
      setActing(false);
    }
  };

  const confirm = async () => {
    setActing(true);
    try {
      await p2pOrdersApi.confirm(data.order.id);
      dispatch(pushNotification({ type: 'success', message: '已確認放行' }));
    } catch (e: any) {
      const message = e?.response?.data?.message || '操作失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      await reload();
      setActing(false);
    }
  };

  return (
    <OrderStage
      {...data}
      userSells={data.order.sellerId === userId}
      acting={acting}
      onCancel={cancel}
      onConfirm={confirm}
      reload={reload}
      refreshing={loading}
    />
  );
}

interface StageProps extends OrderView {
  acting: boolean;
  onCancel: () => void;
  onConfirm: () => void;
  reload?: () => void;
  refreshing?: boolean;
}

function OrderStage(props: StageProps) {
  return ACTIVE_ORDER_STATUSES.includes(props.order.status) ? (
    <WaitingRelease {...props} />
  ) : (
    <OrderResult {...props} />
  );
}

function WaitingRelease({ order, merchantName, userSells, acting, onCancel, onConfirm, reload, refreshing }: StageProps) {
  const navigation = useNavigation<any>();
  const dispatch = useAppDispatch();
  const [paymentMethod, setPaymentMethod] = React.useState<'atm' | 'credit'>('atm');
  const [creatingPayment, setCreatingPayment] = React.useState(false);
  const [existingPayment, setExistingPayment] = React.useState<OrderPaymentResponse | null>(null);

  const isEcpayBuyer = !userSells && order.paymentChannel === 'ecpay';

  React.useEffect(() => {
    if (isEcpayBuyer && order.status === 'matched') {
      p2pOrdersApi.getPayment(order.id).then(setExistingPayment).catch(() => {});
    }
  }, [isEcpayBuyer, order.id, order.status]);

  const handlePay = async () => {
    setCreatingPayment(true);
    try {
      const form = await p2pOrdersApi.createPayment(order.id, paymentMethod);
      await Linking.openURL(form.pageUrl);
      if (paymentMethod === 'atm') {
        const payment = await p2pOrdersApi.getPayment(order.id);
        setExistingPayment(payment);
      }
    } catch (e: any) {
      const message = e?.response?.data?.message || '建立付款失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      setCreatingPayment(false);
    }
  };

  const confirmCancel = () => {
    Alert.alert('', '確定要取消這筆訂單？', [
      { text: '返回', style: 'cancel' },
      { text: '確定', style: 'destructive', onPress: onCancel },
    ]);
  };

  const confirmRelease = () => {
    Alert.alert('', '確定要放行這筆訂單？請確認已收到款項。', [
      { text: '返回', style: 'cancel' },
      { text: '確認放行', onPress: onConfirm },
    ]);
  };

  const isManualBuyer = !userSells && order.paymentChannel === 'manual';
  const footer = userSells && order.status === 'paid' ? (
    <Button label="確認放行" disabled={acting} onPress={confirmRelease} />
  ) : isEcpayBuyer && order.status === 'matched' ? (
    <Button label="前往付款" disabled={creatingPayment || acting} onPress={handlePay} />
  ) : !isManualBuyer && order.status === 'matched' ? (
    <Button label="取消訂單" variant="outline" disabled={acting} onPress={confirmCancel} />
  ) : undefined;

  return (
    <Screen
      title="等待商家放行"
      onBack={() => navigation.popTo('Tabs', { screen: 'Orders' })}
      refreshing={refreshing}
      onRefresh={reload}
      footer={footer}
    >
      <Card style={styles.summary}>
        <Hint>{sideLabel(userSells)}</Hint>
        <Num style={styles.amount}>{formatUsdt(order.cryptoAmount)} USDT</Num>
        <Hint>
          訂單金額 <Text style={textStyles.num}>NT$ {formatTwd(order.totalAmount)}</Text> · 單價{' '}
          <Text style={textStyles.num}>{Number(order.price).toFixed(2)}</Text>
        </Hint>
        <Hint style={styles.waitNote}>
          {userSells ? '商家放行後，鎖定的 USDT 轉入商家錢包' : '商家放行後，USDT 轉入你的錢包'}
        </Hint>
      </Card>
      <Card style={styles.details}>
        <Row label="訂單類型" value={`${sideLabel(userSells)} USDT`} />
        <Row label="額度流向" value={flowText(userSells)} />
        <Row label="商家" value={merchantName} />
        <Row label="訂單編號" value={order.orderNo} mono />
      </Card>
      {!userSells && order.paymentChannel === 'manual' && order.paymentMethod && order.status === 'matched' ? (
        <ManualPaymentCard paymentMethod={order.paymentMethod} onCancel={confirmCancel} acting={acting} />
      ) : isEcpayBuyer && order.status === 'matched' ? (
        <EcpayPaymentCard
          paymentMethod={paymentMethod}
          onSelectMethod={setPaymentMethod}
          existingPayment={existingPayment}
          onCancel={confirmCancel}
          acting={acting}
        />
      ) : null}
      <Card style={styles.steps}>
        <Step state="done" title="建立訂單" sub={userSells ? '你的 USDT 已鎖定' : '數量已自掛單保留'} />
        <ReleaseStep order={order} reload={reload} />
        <Step state="todo" title={userSells ? 'USDT 轉入商家錢包' : 'USDT 到帳'} />
      </Card>
    </Screen>
  );
}

function ReleaseStep({ order, reload }: { order: Order; reload?: () => void }) {
  // 放行時限自下單起算
  const deadline = order.releaseDeadline ?? order.paymentDeadline;
  const seconds = useCountdown(deadline, reload);
  const limitMinutes = Math.round(
    (new Date(order.paymentDeadline).getTime() - new Date(order.createdAt).getTime()) / 60000,
  );
  return (
    <Step
      state="now"
      title="商家確認並放行"
      sub={
        seconds > 0
          ? `進行中，剩 ${formatCountdown(seconds)} 達放行時限`
          : `已超過 ${limitMinutes} 分鐘放行時限`
      }
    />
  );
}

interface ManualPaymentCardProps {
  paymentMethod: OrderPaymentMethod;
  onCancel: () => void;
  acting: boolean;
}

function ManualPaymentCard({ paymentMethod, onCancel, acting }: ManualPaymentCardProps) {
  const dispatch = useAppDispatch();

  const copyAccount = () => {
    Clipboard.setString(paymentMethod.accountNumber);
    dispatch(pushNotification({ type: 'success', message: '帳號已複製' }));
  };

  return (
    <Card style={paymentCardStyles.card}>
      <Text style={[textStyles.label, paymentCardStyles.title]}>匯款帳號</Text>
      <Row label="銀行" value={paymentMethod.bankName} />
      <Row label="戶名" value={paymentMethod.accountName} />
      <View style={paymentCardStyles.accountRow}>
        <Row label="帳號" value={paymentMethod.accountNumber} mono />
        <TouchableOpacity onPress={copyAccount} style={paymentCardStyles.copy}>
          <CopyIcon size={18} color={colors.primary} />
        </TouchableOpacity>
      </View>
      <Button label="取消訂單" variant="outline" style={paymentCardStyles.cancelBtn} disabled={acting} onPress={onCancel} />
    </Card>
  );
}

interface EcpayPaymentCardProps {
  paymentMethod: 'atm' | 'credit';
  onSelectMethod: (m: 'atm' | 'credit') => void;
  existingPayment: OrderPaymentResponse | null;
  onCancel: () => void;
  acting: boolean;
}

function EcpayPaymentCard({ paymentMethod, onSelectMethod, existingPayment, onCancel, acting }: EcpayPaymentCardProps) {
  const dispatch = useAppDispatch();
  const hasPendingAtm = existingPayment?.method === 'atm' && existingPayment?.status === 'pending';

  const copyAccount = () => {
    if (existingPayment?.virtualAccount) {
      Clipboard.setString(existingPayment.virtualAccount);
      dispatch(pushNotification({ type: 'success', message: '虛擬帳號已複製' }));
    }
  };

  return (
    <Card style={paymentCardStyles.card}>
      {hasPendingAtm ? (
        <>
          <Text style={[textStyles.label, paymentCardStyles.title]}>ATM 付款資訊</Text>
          {existingPayment.bankCode ? (
            <Row label="銀行代碼" value={existingPayment.bankCode} mono />
          ) : null}
          {existingPayment.virtualAccount ? (
            <View style={paymentCardStyles.accountRow}>
              <Row label="虛擬帳號" value={existingPayment.virtualAccount} mono />
              <TouchableOpacity onPress={copyAccount} style={paymentCardStyles.copy}>
                <CopyIcon size={18} color={colors.primary} />
              </TouchableOpacity>
            </View>
          ) : (
            <Hint>ATM 虛擬帳號處理中，請稍後重新整理</Hint>
          )}
          {existingPayment.expireAt ? (
            <Row label="繳費期限" value={new Date(existingPayment.expireAt).toLocaleDateString('zh-TW')} />
          ) : null}
        </>
      ) : (
        <>
          <Text style={[textStyles.label, paymentCardStyles.title]}>選擇付款方式</Text>
          <View style={paymentCardStyles.methods}>
            {(['atm', 'credit'] as const).map((m) => (
              <TouchableOpacity
                key={m}
                style={[paymentCardStyles.method, paymentMethod === m && paymentCardStyles.methodSelected]}
                onPress={() => onSelectMethod(m)}
              >
                <Text style={[textStyles.label, paymentMethod === m && paymentCardStyles.methodTextSelected]}>
                  {m === 'atm' ? 'ATM 虛擬帳號' : '信用卡'}
                </Text>
              </TouchableOpacity>
            ))}
          </View>
        </>
      )}
      <Button label="取消訂單" variant="outline" style={paymentCardStyles.cancelBtn} disabled={acting} onPress={onCancel} />
    </Card>
  );
}

const paymentCardStyles = StyleSheet.create({
  card: { paddingVertical: spacing.xl, gap: spacing.md },
  title: { color: colors.textStrong },
  methods: { flexDirection: 'row', gap: spacing.sm },
  method: {
    flex: 1,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.sm,
    borderRadius: 8,
    borderWidth: 1.5,
    borderColor: colors.borderInput,
    alignItems: 'center',
  },
  methodSelected: { borderColor: colors.primary, backgroundColor: colors.primarySoft },
  methodTextSelected: { color: colors.primary },
  accountRow: { flexDirection: 'row', alignItems: 'center', flex: 1 },
  copy: { padding: spacing.sm },
  cancelBtn: { marginTop: spacing.sm },
});

function Step({ state, title, sub }: { state: 'done' | 'now' | 'todo'; title: string; sub?: string }) {
  return (
    <View style={styles.step}>
      <View style={[styles.dot, dotStyles[state]]}>
        {state === 'done' ? <CheckIcon size={13} color={colors.textInverse} /> : null}
      </View>
      <View style={styles.stepText}>
        <Text style={[textStyles.label, stepTitleStyles[state]]}>{title}</Text>
        {sub ? <Text style={textStyles.caption}>{sub}</Text> : null}
      </View>
    </View>
  );
}

function OrderResult({ order, merchantName, userSells }: StageProps) {
  const navigation = useNavigation<any>();
  const insets = useSafeAreaInsets();
  const completed = order.status === 'completed';
  const side = userSells ? 'sell' : 'buy';
  const goMarket = () => navigation.popTo('Tabs', { screen: 'Trade', params: { side } });

  return (
    <Screen
      contentStyle={{
        ...styles.result,
        ...(completed ? null : styles.resultClosed),
        paddingBottom: Math.max(insets.bottom, spacing.footerBottom),
      }}
    >
      <View style={[styles.resultIcon, completed ? styles.resultIconDone : null]}>
        {completed ? (
          <CheckIcon size={32} color={colors.success} />
        ) : (
          <CloseIcon size={30} strokeWidth={2.5} color={colors.textStrong} />
        )}
      </View>
      <Text style={textStyles.resultTitle}>
        {completed ? (userSells ? 'USDT 已轉給商家' : 'USDT 已到帳') : ORDER_STATUS_META[order.status].label}
      </Text>
      {completed ? (
        <Num style={[styles.received, userSells && styles.sent]}>
          {userSells ? '−' : '+'}
          {formatOptionalUsdt(order.releasedAmount)} USDT
        </Num>
      ) : (
        <Text style={styles.closedNote}>
          {userSells ? '訂單已取消，鎖定的 USDT 已退回你的可用餘額。' : '訂單已取消，保留的數量已退回掛單。'}
        </Text>
      )}
      <Card style={styles.resultCard}>
        <Row label="訂單類型" value={`${sideLabel(userSells)} USDT`} />
        <Row
          label="額度流向"
          value={
            completed ? flowText(userSells) : userSells ? '你的鎖定額度 → 退回你的可用' : '保留數量 → 退回掛單'
          }
        />
        {completed ? null : <Row label="數量" value={`${formatUsdt(order.cryptoAmount)} USDT`} mono />}
        <Row label="訂單金額" value={`NT$ ${formatTwd(order.totalAmount)}`} mono />
        <Row label="商家" value={merchantName} />
        {completed ? <Row label="手續費" value={formatTwd(order.totalFee)} mono /> : null}
        <Row label="訂單編號" value={order.orderNo} mono />
      </Card>
      {completed ? (
        <View style={styles.actions}>
          <Button
            label={`繼續${sideLabel(userSells)}`}
            variant="outline"
            style={styles.flex}
            onPress={goMarket}
          />
          <Button
            label="查看錢包"
            style={styles.flex}
            onPress={() => navigation.popTo('Tabs', { screen: 'Wallet' })}
          />
        </View>
      ) : (
        <Button label="回到掛單" style={styles.fullWidth} onPress={goMarket} />
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  fullWidth: { alignSelf: 'stretch' },
  actions: { flexDirection: 'row', gap: spacing.md, alignSelf: 'stretch' },
  summary: { paddingVertical: spacing.xxxl, gap: spacing.xs },
  amount: { fontFamily: fonts.monoBold, fontSize: fontSize.numXl },
  waitNote: { lineHeight: 21 },
  details: { paddingVertical: spacing.xl },
  steps: { paddingVertical: 18, gap: 18 },
  step: { flexDirection: 'row', alignItems: 'flex-start', gap: spacing.lg },
  stepText: { flex: 1, gap: spacing.xxs },
  dot: { width: 24, height: 24, borderRadius: 12, alignItems: 'center', justifyContent: 'center' },
  result: {
    flexGrow: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: spacing.footerBottom,
    gap: spacing.xxl,
  },
  resultClosed: { gap: spacing.xl },
  resultIcon: {
    width: 64,
    height: 64,
    borderRadius: 32,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.bgMuted,
  },
  resultIconDone: { backgroundColor: colors.successSoft },
  received: { fontFamily: fonts.monoBold, fontSize: fontSize.numHero, color: colors.success },
  sent: { color: colors.textPrimary },
  closedNote: { ...textStyles.body, lineHeight: 22, color: colors.textStrong, textAlign: 'center' },
  resultCard: { alignSelf: 'stretch', paddingVertical: spacing.xl },
});

const dotStyles = StyleSheet.create({
  done: { backgroundColor: colors.success },
  now: { borderWidth: 2, borderColor: colors.primary },
  todo: { borderWidth: 2, borderColor: colors.borderInput },
});

const stepTitleStyles = StyleSheet.create({
  done: { color: colors.textPrimary },
  now: { color: colors.primary },
  todo: { color: colors.textSecondary },
});
