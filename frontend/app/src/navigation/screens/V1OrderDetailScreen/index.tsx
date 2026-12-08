import * as React from 'react';
import { Alert, Clipboard, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  demoApi,
  demoMerchant,
  PAY_METHOD_LABEL,
  PayMethod,
  RELEASE_LIMIT_MINUTES,
} from '@/apis/demo/demoApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { CheckIcon, CloseIcon, CopyIcon } from '@/components/icons';
import { Bullets, Button, Card, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { ORDER_STATUS_META } from '@/constants/orderStatus';
import { useCountdown } from '@/hooks/useCountdown';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { Order } from '@/interfaces/order';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt } from '@/utils/decimal';
import { formatCountdown } from '@/utils/format';

type Action = (title: string, run: () => Promise<void>, success: string) => void;

export default function V1OrderDetailScreen() {
  const dispatch = useAppDispatch();
  const orderId: number = useRoute<any>().params?.id;
  const userId = useAppSelector((s) => s.auth.user?.id);
  const [acting, setActing] = React.useState(false);

  const loader = React.useCallback(async () => {
    const [order, payment, method] = await Promise.all([
      p2pOrdersApi.getById(orderId),
      demoApi.getPaymentInstructions(),
      demoApi.getPayMethod(orderId),
    ]);
    return { order, payment, method };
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

  const { order, payment, method } = data;
  const isSeller = order.sellerId === userId;
  const shared = { order, isSeller, acting, confirmAction, reload, refreshing: loading };

  if (order.status === 'matched') return <PendingPayment {...shared} payment={payment} method={method} />;
  if (order.status === 'paid' || order.status === 'releasing') {
    return <WaitingRelease {...shared} method={method} />;
  }
  return <OrderResult order={order} isSeller={isSeller} method={method} />;
}

interface StageProps {
  order: Order;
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

function PendingPayment({
  order,
  isSeller,
  acting,
  confirmAction,
  reload,
  refreshing,
  payment,
  method,
}: StageProps & { payment: { bankCode: string; virtualAccount: string }; method: PayMethod }) {
  const navigation = useNavigation<any>();
  const back = useBackToOrders();
  const seconds = useCountdown(order.paymentDeadline, reload);
  const [copied, setCopied] = React.useState('');
  const amount = formatTwd(order.totalAmount);
  const isCard = method === 'card';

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

  const markPaid = () =>
    confirmAction(
      '確定已實際付款？送出後商家即可放行，且訂單不能取消。',
      () => p2pOrdersApi.markPaid(order.id),
      '已通知商家確認收款',
    );

  const footer = isSeller ? (
    <View style={styles.actions}>{cancelButton}</View>
  ) : (
    <>
      <View style={styles.actions}>
        {cancelButton}
        {isCard ? (
          <Button
            label="前往綠界付款"
            disabled={acting}
            style={styles.primaryAction}
            onPress={() =>
              navigation.replace('EcpayDemo', { kind: 'order', orderId: order.id, method: 'card' })
            }
          />
        ) : (
          <Button label="我已完成付款" loading={acting} style={styles.primaryAction} onPress={markPaid} />
        )}
      </View>
      {isCard ? <Button label="我已完成付款" variant="outline" disabled={acting} onPress={markPaid} /> : null}
    </>
  );

  const copyRows = [
    { label: '銀行代碼', value: payment.bankCode },
    { label: '虛擬帳號', value: payment.virtualAccount },
    { label: '繳費金額', value: `NT$ ${amount}` },
  ];

  return (
    <Screen
      title="訂單待付款"
      onBack={back}
      refreshing={refreshing}
      onRefresh={reload}
      header={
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
      }
      footer={footer}
    >
      {isSeller ? (
        <Hint>等待買方付款。</Hint>
      ) : (
        <>
          {isCard ? (
            <Card style={styles.noteCard}>
              <Text style={textStyles.label}>信用卡付款（綠界）</Text>
              <Text style={styles.description}>點下方按鈕前往綠界付款頁輸入卡號，完成 3D 驗證後自動回到 App。</Text>
            </Card>
          ) : (
            <Card style={styles.atmCard}>
              <Text style={styles.atmTitle}>綠界 ATM 虛擬帳號</Text>
              {copyRows.map((row) => (
                <View key={row.label} style={styles.copyRow}>
                  <View style={styles.copyText}>
                    <Text style={textStyles.caption}>{row.label}</Text>
                    <Num style={styles.copyValue}>{row.value}</Num>
                  </View>
                  <TouchableOpacity
                    style={styles.copyButton}
                    accessibilityRole="button"
                    accessibilityLabel={`複製${row.label}`}
                    onPress={() => {
                      Clipboard.setString(row.value);
                      setCopied(row.label);
                    }}
                  >
                    <CopyIcon size={18} color={colors.primary} />
                    <Text style={styles.copyLabel}>{copied === row.label ? '已複製' : '複製'}</Text>
                  </TouchableOpacity>
                </View>
              ))}
            </Card>
          )}
          <View style={styles.notice}>
            <Text style={styles.noticeTitle}>付款須知</Text>
            <Bullets
              color={colors.warningDeep}
              items={[
                isCard ? '請使用本人信用卡，完成 3D 驗證' : '虛擬帳號僅限本筆訂單，轉帳金額須與應付金額完全一致',
                '實際付款完成後，按「我已完成付款」通知商家放行',
                '付款完成後就不能取消訂單',
              ]}
            />
          </View>
        </>
      )}
      <View style={styles.orderNo}>
        <Row label="訂單編號" value={order.orderNo} mono size={fontSize.xs} valueStyle={styles.secondary} />
      </View>
    </Screen>
  );
}

function WaitingRelease({
  order,
  isSeller,
  acting,
  confirmAction,
  reload,
  refreshing,
  method,
}: StageProps & { method: PayMethod }) {
  const back = useBackToOrders();
  const releaseDeadline = order.paidAt
    ? new Date(order.paidAt).getTime() + RELEASE_LIMIT_MINUTES * 60000
    : null;
  const settlement = demoApi.getSettlement(order.totalAmount);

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
        <Hint>實付金額</Hint>
        {/* 賣方須自行核對入帳，不顯示示意的實付金額 */}
        <Num style={styles.paidAmount}>{isSeller ? '—' : `NT$ ${formatTwd(settlement.paidAmount)}`}</Num>
        <Hint>
          訂單金額 <Text style={textStyles.num}>NT$ {formatTwd(order.totalAmount)}</Text>
        </Hint>
        {isSeller ? null : (
          <Hint>
            {PAY_METHOD_LABEL[method]} · 綠界交易編號 <Text style={textStyles.num}>{settlement.tradeNo}</Text>
          </Hint>
        )}
        <Hint>
          商家放行後，依實付金額換算的 <Text style={styles.secondaryNum}>{formatUsdt(order.cryptoAmount)}</Text> USDT
          將轉入{isSeller ? '買方' : '你的'}錢包
        </Hint>
      </Card>
      <Card style={styles.steps}>
        <Step state="done" title="建立訂單" sub="數量已自掛單保留" />
        <Step state="done" title="買方已回報付款" sub="已通知商家放行" />
        {releaseDeadline ? (
          <ReleaseStep deadline={releaseDeadline} />
        ) : (
          <Step state="now" title="商家確認收款並放行" sub="進行中" />
        )}
        <Step state="todo" title="USDT 到帳" />
      </Card>
    </Screen>
  );
}

function ReleaseStep({ deadline }: { deadline: number }) {
  const seconds = useCountdown(deadline);
  return (
    <Step
      state="now"
      title="商家確認收款並放行"
      sub={
        seconds > 0
          ? `進行中，剩 ${formatCountdown(seconds)} 達放行時限`
          : `已超過 ${RELEASE_LIMIT_MINUTES} 分鐘放行時限`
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

function OrderResult({ order, isSeller, method }: { order: Order; isSeller: boolean; method: PayMethod }) {
  const navigation = useNavigation<any>();
  const insets = useSafeAreaInsets();
  const completed = order.status === 'completed';
  const goTab = (screen: string) => navigation.popTo('Tabs', { screen });
  const merchant = demoMerchant(order.sellerId);
  const settlement = demoApi.getSettlement(order.totalAmount);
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
          {formatUsdt(order.cryptoAmount)} USDT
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
        {completed ? (
          <Row label="實付金額" value={isSeller ? '—' : `NT$ ${formatTwd(settlement.paidAmount)}`} mono />
        ) : null}
        <Row label="商家" value={merchant.name} />
        {completed ? (
          <>
            <Row label="付款方式" value={PAY_METHOD_LABEL[method]} />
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
        <Button label="回到市場" style={styles.fullWidth} onPress={() => goTab('Trade')} />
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
  noteCard: { gap: spacing.sm },
  description: { ...textStyles.small, lineHeight: 21, color: colors.textStrong },
  atmCard: { paddingVertical: 6, gap: 0 },
  atmTitle: { ...textStyles.label, marginTop: spacing.md, marginBottom: spacing.xs },
  copyRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.lg,
    minHeight: 52,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  copyText: { flex: 1, gap: spacing.xxs },
  copyValue: { fontSize: fontSize.lg },
  copyButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    minWidth: 44,
    minHeight: 44,
  },
  copyLabel: { ...textStyles.small, color: colors.primary },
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
