import * as React from 'react';
import { Alert, AppState, Clipboard, StyleSheet, Text, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import * as WebBrowser from 'expo-web-browser';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { CheckIcon, CloseIcon } from '@/components/icons';
import { Bullets, Button, Card, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { ORDER_STATUS_META } from '@/constants/orderStatus';
import { useCountdown } from '@/hooks/useCountdown';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { ORDER_EVENTS } from '@/constants/realtime';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { Order, OrderPayment, OrderPaymentMethod } from '@/interfaces/order';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatOptionalTwd, formatOptionalUsdt, formatTwd, formatUsdt } from '@/utils/decimal';
import { formatCountdown } from '@/utils/format';

type Action = (title: string, run: () => Promise<void>, success: string) => void;

const ECPAY_METHOD_OPTIONS: { value: OrderPaymentMethod; label: string }[] = [
  { value: 'atm', label: 'ATM 虛擬帳號' },
  { value: 'credit', label: '信用卡' },
];

const ECPAY_METHOD_LABEL: Record<OrderPaymentMethod, string> = {
  atm: '綠界 ATM 虛擬帳號',
  credit: '綠界信用卡',
};

const ECPAY_NOTICE = [
  '請轉入與訂單完全相同的金額；少付依實付金額計算放行數量，多付部分由客服人工處理；逾時後付款不會成交，以人工退款處理。',
  '付款結果以綠界通知為準，確認後本頁會轉為等待放行',
  '付款完成後就不能取消訂單',
];

function paymentLabel(order: Order, payment: OrderPayment | null) {
  if (order.paymentChannel !== 'ecpay') return '買方自行轉帳';
  return payment ? ECPAY_METHOD_LABEL[payment.method] : '綠界';
}

/** App 回到前景時重新查詢（例如從綠界付款頁返回） */
function useReloadOnForeground(reload: () => void) {
  React.useEffect(() => {
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active') reload();
    });
    return () => subscription.remove();
  }, [reload]);
}

export default function V1OrderDetailScreen() {
  const dispatch = useAppDispatch();
  const orderId: number = useRoute<any>().params?.id;
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [acting, setActing] = React.useState(false);

  const loader = React.useCallback(async () => {
    const order = await p2pOrdersApi.getById(orderId);
    // 綠界付款資訊只有買方可查詢；賣方不呼叫付款端點
    const isBuyer = order.buyerId === userId;
    const payment = isBuyer && order.paymentChannel === 'ecpay' ? await p2pOrdersApi.getPayment(order.id) : null;
    const merchantNames = await listingsApi.merchantNames([order.listingId]);
    const merchantName = merchantNames.get(order.listingId) ?? `商家 #${order.sellerId}`;
    return { order, payment, merchantName };
  }, [orderId, userId]);
  const { data, loading, reload } = useFocusData(loader);
  useReloadOnForeground(reload);
  useRealtimeReload(reload, ORDER_EVENTS);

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

  const { order, payment, merchantName } = data;
  const isSeller = order.sellerId === userId;
  const shared = { order, payment, isSeller, acting, confirmAction, reload, refreshing: loading };

  if (order.status === 'matched') return <PendingPayment {...shared} />;
  if (order.status === 'paid' || order.status === 'releasing') return <WaitingRelease {...shared} />;
  return <OrderResult order={order} payment={payment} isSeller={isSeller} merchantName={merchantName} />;
}

interface StageProps {
  order: Order;
  payment: OrderPayment | null;
  isSeller: boolean;
  acting: boolean;
  confirmAction: Action;
  reload: () => void;
  refreshing: boolean;
}

function useBackToOrders() {
  const navigation = useNavigation<any>();
  return () => navigation.popTo('Tabs', { screen: 'Orders' });
}

function PendingPayment({ order, payment, isSeller, acting, confirmAction, reload, refreshing }: StageProps) {
  const back = useBackToOrders();
  const seconds = useCountdown(order.paymentDeadline, reload);
  const amount = formatTwd(order.totalAmount);
  const isEcpay = order.paymentChannel === 'ecpay';

  const cancelButton = (
    <Button
      label="取消訂單"
      variant="outline"
      disabled={acting}
      style={styles.flex}
      onPress={() =>
        confirmAction('確定要取消這筆訂單？', () => p2pOrdersApi.cancel(order.id, ''), '訂單已取消')
      }
    />
  );

  const summary = (
    <View style={styles.summary}>
      {seconds > 0 ? (
        <Text style={styles.countdown}>
          請在 <Text style={styles.countdownTime}>{formatCountdown(seconds)}</Text> 內完成付款
        </Text>
      ) : (
        <Text style={styles.countdown}>已超過付款時限</Text>
      )}
      <Text style={textStyles.subtitle}>應付金額</Text>
      <Num style={styles.payAmount}>NT$ {amount}</Num>
      <Hint>
        {isSeller ? '出售' : '購買'} <Text style={textStyles.num}>{formatUsdt(order.cryptoAmount)}</Text> USDT ·
        單價 <Text style={textStyles.num}>{Number(order.price).toFixed(2)}</Text>
      </Hint>
    </View>
  );

  const orderNo = (
    <View style={styles.orderNo}>
      <Row label="訂單編號" value={order.orderNo} mono size={fontSize.xs} valueStyle={styles.secondary} />
    </View>
  );

  if (isEcpay && !isSeller) {
    return (
      <EcpayPendingPayment
        order={order}
        payment={payment}
        acting={acting}
        expired={seconds === 0}
        cancelButton={cancelButton}
        reload={reload}
        refreshing={refreshing}
        header={summary}
        footerNote={orderNo}
      />
    );
  }

  const markPaid = () =>
    confirmAction(
      '確定已實際付款？送出後商家即可放行，且訂單不能取消。',
      () => p2pOrdersApi.markPaid(order.id),
      '已通知商家確認收款',
    );

  // 綠界訂單的賣方只能等待；manual 訂單維持買方回報付款、雙方可取消
  const footer = isEcpay ? undefined : isSeller ? (
    <View style={styles.actions}>{cancelButton}</View>
  ) : (
    <View style={styles.actions}>
      {cancelButton}
      <Button label="我已完成付款" loading={acting} style={styles.primaryAction} onPress={markPaid} />
    </View>
  );

  return (
    <Screen
      title="訂單待付款"
      onBack={back}
      refreshing={refreshing}
      onRefresh={reload}
      header={summary}
      footer={footer}
    >
      {isSeller ? (
        <Hint>{isEcpay ? '等待買方透過綠界付款；綠界確認付款後會轉為待放行。' : '等待買方付款。'}</Hint>
      ) : (
        <View style={styles.notice}>
          <Text style={styles.noticeTitle}>付款須知</Text>
          <Bullets
            color={colors.warningDeep}
            items={[
              '轉帳金額須與應付金額完全一致',
              '實際付款完成後，按「我已完成付款」通知商家放行',
              '付款完成後就不能取消訂單',
            ]}
          />
        </View>
      )}
      {orderNo}
    </Screen>
  );
}

function EcpayPendingPayment({
  order,
  payment,
  acting,
  expired,
  cancelButton,
  reload,
  refreshing,
  header,
  footerNote,
}: {
  order: Order;
  payment: OrderPayment | null;
  acting: boolean;
  expired: boolean;
  cancelButton: React.ReactNode;
  reload: () => void;
  refreshing: boolean;
  header: React.ReactNode;
  footerNote: React.ReactNode;
}) {
  const dispatch = useAppDispatch();
  const back = useBackToOrders();
  const pending = payment?.status === 'pending' ? payment : null;
  const [method, setMethod] = React.useState<OrderPaymentMethod>(pending?.method ?? 'atm');
  const [opening, setOpening] = React.useState(false);
  const [accountCopied, setAccountCopied] = React.useState(false);
  const atmAccount =
    pending?.method === 'atm' && pending.bankCode && pending.virtualAccount
      ? { bankCode: pending.bankCode, virtualAccount: pending.virtualAccount }
      : null;

  const copyVirtualAccount = (virtualAccount: string) => {
    Clipboard.setString(virtualAccount);
    setAccountCopied(true);
  };

  // 每次點擊都重新取得付款頁連結（一次性）；付款結果以綠界通知為準，不依瀏覽器結果判定
  const openPaymentPage = async () => {
    setOpening(true);
    try {
      const start = await p2pOrdersApi.createPayment(order.id, method);
      await WebBrowser.openBrowserAsync(start.pageUrl);
    } catch (e: any) {
      const message = e?.response?.data?.message || '無法開啟付款頁，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      setOpening(false);
      reload();
    }
  };

  return (
    <Screen
      title="訂單待付款"
      onBack={back}
      refreshing={refreshing}
      onRefresh={reload}
      header={header}
      footer={
        <View style={styles.actions}>
          {cancelButton}
          <Button
            label="前往付款頁"
            loading={opening}
            disabled={acting || expired}
            style={styles.primaryAction}
            onPress={openPaymentPage}
          />
        </View>
      }
    >
      <Card style={styles.methodCard}>
        <Text style={textStyles.label}>付款方式（綠界）</Text>
        <Segmented options={ECPAY_METHOD_OPTIONS} value={method} onChange={setMethod} />
        {method === 'atm' ? (
          atmAccount ? (
            <View>
              <AccountRow label="銀行代碼" value={atmAccount.bankCode} />
              <AccountRow label="虛擬帳號" value={atmAccount.virtualAccount} />
              <AccountRow label="轉帳金額" value={`NT$ ${formatTwd(order.totalAmount)}`} />
              <Button
                label={accountCopied ? '已複製虛擬帳號' : '複製虛擬帳號'}
                variant="outline"
                onPress={() => copyVirtualAccount(atmAccount.virtualAccount)}
                style={styles.copyButton}
              />
              <Text style={[textStyles.caption, styles.copyHint]}>虛擬帳號僅限本筆訂單。</Text>
            </View>
          ) : (
            <Text style={styles.description}>
              按「前往付款頁」在綠界頁面選擇銀行取得虛擬帳號；取號後回到本頁即可看到帳號。
            </Text>
          )
        ) : (
          <Text style={styles.description}>按「前往付款頁」在綠界頁面輸入卡號並完成 3D 驗證。</Text>
        )}
      </Card>
      <View style={styles.notice}>
        <Text style={styles.noticeTitle}>付款須知</Text>
        <Bullets color={colors.warningDeep} items={ECPAY_NOTICE} />
      </View>
      {footerNote}
    </Screen>
  );
}

function AccountRow({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.copyRow}>
      <Text style={textStyles.caption}>{label}</Text>
      <Text selectable style={[textStyles.num, styles.copyValue]}>
        {value}
      </Text>
    </View>
  );
}

function WaitingRelease({ order, payment, isSeller, acting, confirmAction, reload, refreshing }: StageProps) {
  const back = useBackToOrders();
  const isEcpay = order.paymentChannel === 'ecpay';

  return (
    <Screen
      title="等待商家放行"
      onBack={back}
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
      <Card style={styles.paidCard}>
        {/* 手動付款的訂單沒有實付金額，改以訂單金額為主 */}
        {order.paidAmount === null ? (
          <>
            <Hint>訂單金額</Hint>
            <Num style={styles.paidAmount}>NT$ {formatTwd(order.totalAmount)}</Num>
          </>
        ) : (
          <>
            <Hint>實付金額</Hint>
            <Num style={styles.paidAmount}>{formatOptionalTwd(order.paidAmount)}</Num>
            <Hint>
              訂單金額 <Text style={styles.secondaryNum}>NT$ {formatTwd(order.totalAmount)}</Text>
            </Hint>
          </>
        )}
        <Hint>付款方式 {paymentLabel(order, payment)}</Hint>
        <Hint>
          商家放行後，<Text style={styles.secondaryNum}>{formatOptionalUsdt(order.releasableAmount)}</Text> USDT 將轉入
          {isSeller ? '買方' : '你的'}錢包
        </Hint>
      </Card>
      <Card style={styles.steps}>
        <Step state="done" title="建立訂單" sub="數量已自掛單保留" />
        {isEcpay ? (
          <Step state="done" title="綠界已確認付款" sub="已通知商家放行" />
        ) : (
          <Step state="done" title="買方已回報付款" sub="已通知商家放行" />
        )}
        {order.releaseDeadline ? (
          <ReleaseStep deadline={order.releaseDeadline} />
        ) : (
          <Step state="now" title="商家確認收款並放行" sub="進行中" />
        )}
        <Step state="todo" title="USDT 到帳" />
      </Card>
    </Screen>
  );
}

function ReleaseStep({ deadline }: { deadline: string }) {
  const seconds = useCountdown(deadline);
  return (
    <Step
      state="now"
      title="商家確認收款並放行"
      sub={
        seconds > 0
          ? `進行中，剩 ${formatCountdown(seconds)} 達放行時限`
          : '已超過放行時限，仍可放行'
      }
    />
  );
}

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

function OrderResult({
  order,
  payment,
  isSeller,
  merchantName,
}: {
  order: Order;
  payment: OrderPayment | null;
  isSeller: boolean;
  merchantName: string;
}) {
  const navigation = useNavigation<any>();
  const insets = useSafeAreaInsets();
  const completed = order.status === 'completed';
  const goTab = (screen: string) => navigation.popTo('Tabs', { screen });
  const limitMinutes = Math.round(
    (new Date(order.paymentDeadline).getTime() - new Date(order.createdAt).getTime()) / 60000,
  );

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
        {completed ? (isSeller ? '訂單已完成' : 'USDT 已到帳') : ORDER_STATUS_META[order.status].label}
      </Text>
      {completed ? (
        <Num style={styles.received}>
          {isSeller ? '−' : '+'}
          {formatOptionalUsdt(order.releasedAmount)} USDT
        </Num>
      ) : (
        <Text style={styles.closedNote}>
          {order.status === 'timeout'
            ? `超過 ${limitMinutes} 分鐘未付款，訂單已自動取消。`
            : '訂單已取消，保留的數量已退回掛單。'}
        </Text>
      )}
      <Card style={styles.resultCard}>
        <Row label="訂單金額" value={`NT$ ${formatTwd(order.totalAmount)}`} mono />
        {completed ? <Row label="實付金額" value={formatOptionalTwd(order.paidAmount)} mono /> : null}
        <Row label="商家" value={merchantName} />
        {completed ? (
          <>
            <Row label="付款方式" value={paymentLabel(order, payment)} />
            <Row label="手續費" value={formatTwd(order.totalFee)} mono />
          </>
        ) : null}
        <Row label="訂單編號" value={order.orderNo} mono />
      </Card>
      {completed ? (
        <View style={[styles.actions, styles.fullWidth]}>
          <Button label="繼續購買" variant="outline" style={styles.flex} onPress={() => goTab('Trade')} />
          <Button label="查看錢包" style={styles.flex} onPress={() => goTab('Wallet')} />
        </View>
      ) : (
        <Button label="回到掛單" style={styles.fullWidth} onPress={() => goTab('Trade')} />
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  fullWidth: { alignSelf: 'stretch' },
  actions: { flexDirection: 'row', gap: spacing.md },
  primaryAction: { flex: 2 },
  secondary: { color: colors.textSecondary },
  secondaryNum: { ...textStyles.num, color: colors.textSecondary },
  summary: {
    gap: spacing.xs,
    paddingHorizontal: spacing.xxxl,
    paddingTop: spacing.xxl,
    paddingBottom: spacing.xxxl,
    backgroundColor: colors.bgCard,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderCard,
  },
  countdown: { fontFamily: fonts.medium, fontSize: fontSize.sm, color: colors.warning },
  countdownTime: { fontFamily: fonts.mono, fontSize: fontSize.lg },
  payAmount: { fontFamily: fonts.monoBold, fontSize: fontSize.numPay },
  methodCard: { gap: spacing.lg },
  description: { ...textStyles.small, lineHeight: 21, color: colors.textStrong },
  copyRow: {
    gap: spacing.xxs,
    paddingVertical: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  copyValue: { fontSize: fontSize.lg },
  copyButton: { alignSelf: 'stretch', minHeight: 46, borderRadius: radius.md, marginTop: spacing.md },
  copyHint: { lineHeight: 19, paddingTop: spacing.xs },
  notice: {
    backgroundColor: colors.warningSoft,
    borderRadius: radius.lg,
    paddingVertical: spacing.xl,
    paddingHorizontal: spacing.xxl,
    gap: 6,
  },
  noticeTitle: { fontFamily: fonts.medium, fontSize: fontSize.sm, color: colors.warningStrong },
  orderNo: { paddingHorizontal: spacing.xs },
  paidCard: { paddingVertical: spacing.xxxl, gap: spacing.xs },
  paidAmount: { fontFamily: fonts.monoBold, fontSize: fontSize.numXl },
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
