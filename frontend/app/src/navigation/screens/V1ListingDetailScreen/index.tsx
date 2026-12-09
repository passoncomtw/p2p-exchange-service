import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { kycApi } from '@/apis/kycApi';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Num, Row, Screen } from '@/components/kit';
import { isKycApproved } from '@/constants/kyc';
import { ACTIVE_ORDER_STATUSES } from '@/constants/orderStatus';
import type { OrderPaymentMethod } from '@/interfaces/order';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd, minOrderTwd, twdToUsdt } from '@/utils/decimal';

const DAILY_CANCEL_LIMIT = 3;

const PAY_METHODS: { value: OrderPaymentMethod; label: string; sub: string }[] = [
  { value: 'atm', label: 'ATM 虛擬帳號', sub: '每筆訂單專屬帳號' },
  { value: 'credit', label: '信用卡', sub: '前往綠界付款頁，3D 驗證' },
];

export default function V1ListingDetailScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const listingId: number = useRoute<any>().params?.id;

  const loader = React.useCallback(async () => {
    const [listing, orders, kyc] = await Promise.all([
      listingsApi.getById(listingId),
      p2pOrdersApi.list({ role: 'buyer', limit: 100 }),
      kycApi.getStatus(),
    ]);
    return { listing, orders, kyc };
  }, [listingId]);
  const { data, loading } = useFocusData(loader);

  const [amount, setAmount] = React.useState('');
  const [method, setMethod] = React.useState<OrderPaymentMethod>('atm');
  const [submitting, setSubmitting] = React.useState(false);

  if (!data) {
    return <Screen title="購買 USDT">{loading ? <Loading /> : <Hint>無法取得掛單</Hint>}</Screen>;
  }

  const { listing, orders, kyc } = data;
  const min = minOrderTwd(listing.minOrderFiat);
  const max = maxOrderTwd(listing.remainingAmount, listing.price, listing.maxOrderFiat);
  const twd = amount.replace(/,/g, '');
  const kycPassed = isKycApproved(kyc.status);

  const today = new Date().toDateString();
  const cancelsToday = orders.filter(
    (o) =>
      (o.status === 'cancelled' || o.status === 'timeout') &&
      new Date(o.cancelledAt ?? o.createdAt).toDateString() === today,
  ).length;

  const error = (() => {
    if (!kycPassed) return '完成實名檢查後才能下單';
    if (listing.status !== 'active') return '此掛單已無法下單';
    if (orders.some((o) => ACTIVE_ORDER_STATUSES.includes(o.status))) {
      return '你有一筆進行中的訂單，完成或取消後才能再下單';
    }
    if (cancelsToday >= DAILY_CANCEL_LIMIT) return '今日已取消 3 次，暫停下單至明日';
    if (twd === '') return '';
    if (!/^\d+$/.test(twd) || Number(twd) <= 0) return '請輸入整數金額（新台幣元）';
    if (Number(twd) < min) return `低於單筆最低限額 NT$ ${formatTwd(min)}`;
    if (Number(twd) > max) return `超過可下單上限 NT$ ${formatTwd(max)}（受掛單剩餘數量限制）`;
    return '';
  })();
  const valid = twd !== '' && !error;

  const placeOrder = async () => {
    setSubmitting(true);
    try {
      const result = await p2pOrdersApi.create({
        listingId: listing.id,
        fiatAmount: BigInt(twd).toString(),
      });
      dispatch(pushNotification({ type: 'success', message: '訂單已建立' }));
      await startEcpayPayment(result.id);
      navigation.replace('OrderDetail', { id: result.id });
    } catch (e: any) {
      const message = e?.response?.data?.message || '下單失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      setSubmitting(false);
    }
  };

  // 綠界付款的訂單以選擇的方式建立付款；失敗時仍進入訂單頁，可在待付款頁重新選擇並前往付款
  const startEcpayPayment = async (orderId: number) => {
    try {
      const order = await p2pOrdersApi.getById(orderId);
      if (order.paymentChannel === 'ecpay') await p2pOrdersApi.createPayment(orderId, method);
    } catch (e: any) {
      const message = e?.response?.data?.message || '建立付款失敗，請在訂單頁重新前往付款';
      dispatch(pushNotification({ type: 'error', message }));
    }
  };

  return (
    <Screen
      title="購買 USDT"
      footer={
        <Button
          label="下單購買"
          onPress={placeOrder}
          disabled={!valid}
          loading={submitting}
          textStyle={styles.submitText}
        />
      }
    >
      <Card style={styles.card}>
        <Row label="商家" value={listing.merchantName} />
        <Row label="商家成交" value={`${listing.completedOrders} 筆`} />
        <Row
          label="單價"
          mono
          value={
            <>
              {Number(listing.price).toFixed(2)} <Text style={styles.unit}>TWD</Text>
            </>
          }
          valueStyle={styles.price}
        />
        <Row label="剩餘可購" value={`${formatUsdt(listing.remainingAmount)} USDT`} mono />
        <Row label="單筆限額" value={`NT$ ${formatTwd(min)} – ${formatTwd(max)}`} mono />
        <Row label="付款方式" value="綠界 ATM 虛擬帳號／信用卡" />
      </Card>

      <Card style={styles.card}>
        <Field
          label="支付金額"
          value={amount}
          onChangeText={setAmount}
          keyboardType="number-pad"
          placeholder={`${formatTwd(min)} – ${formatTwd(max)}`}
          invalid={!!error}
          mono
          boxStyle={styles.amountBox}
          style={styles.amountInput}
          right={
            <>
              <Text style={styles.currency}>TWD</Text>
              <InlineButton label="最大" onPress={() => setAmount(String(max))} />
            </>
          }
        />
        <ErrorText>{error}</ErrorText>
        {!kycPassed ? (
          <TouchableOpacity
            style={styles.kycButton}
            onPress={() => navigation.navigate('Kyc', { note: '完成實名檢查後才能下單' })}
            accessibilityRole="button"
          >
            <Text style={styles.kycButtonText}>前往實名檢查</Text>
          </TouchableOpacity>
        ) : null}
        <Row label="手續費" value="NT$ 0" mono />
        <View style={styles.receive}>
          <Hint>將獲得</Hint>
          <Num style={styles.receiveValue}>
            {valid ? formatUsdt(twdToUsdt(twd, listing.price)) : '0.00'} USDT
          </Num>
        </View>
      </Card>

      <View style={styles.fieldset}>
        <View style={styles.legend}>
          <View style={styles.legendBg} />
          <Text style={textStyles.label}>付款方式（綠界）</Text>
        </View>
        {PAY_METHODS.map((m) => {
          const on = method === m.value;
          return (
            <TouchableOpacity
              key={m.value}
              style={styles.method}
              onPress={() => setMethod(m.value)}
              accessibilityRole="radio"
              accessibilityState={{ checked: on }}
            >
              <View style={[styles.radio, on && styles.radioOn]}>
                {on ? <View style={styles.radioDot} /> : null}
              </View>
              <View style={styles.methodText}>
                <Text style={textStyles.bodyLg}>{m.label}</Text>
                <Text style={textStyles.caption}>{m.sub}</Text>
              </View>
            </TouchableOpacity>
          );
        })}
      </View>

      <Text style={styles.note}>
        下單後，此數量會從掛單中為你保留；逾付款時限未付款，訂單將自動取消並退回掛單。當日取消（含逾時）達 3
        次將暫停下單。
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { gap: spacing.lg },
  submitText: { fontSize: fontSize.xl },
  price: { fontFamily: fonts.monoBold, fontSize: fontSize.price },
  unit: { fontFamily: fonts.mono, fontSize: fontSize.sm, color: colors.textSecondary },
  amountBox: { height: 52, borderWidth: 1.5, paddingLeft: spacing.xl, paddingRight: spacing.sm },
  amountInput: { fontSize: fontSize.heading },
  currency: { ...textStyles.body, color: colors.textSecondary },
  kycButton: {
    minHeight: 44,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.primary,
  },
  kycButtonText: { ...textStyles.body, color: colors.primary },
  receive: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'baseline',
    paddingTop: spacing.lg,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  receiveValue: { fontFamily: fonts.monoBold, fontSize: fontSize.num },
  fieldset: {
    marginTop: spacing.md,
    paddingTop: spacing.lg,
    paddingHorizontal: spacing.xxl,
    paddingBottom: spacing.xl,
    gap: spacing.xs,
    backgroundColor: colors.bgCard,
    borderWidth: 1,
    borderColor: colors.borderCard,
    borderRadius: radius.xl,
  },
  legend: { position: 'absolute', top: -11, left: spacing.lg, paddingHorizontal: spacing.xs },
  legendBg: { position: 'absolute', top: '50%', bottom: 0, left: 0, right: 0, backgroundColor: colors.bgCard },
  method: { flexDirection: 'row', alignItems: 'center', gap: spacing.lg, minHeight: 52 },
  methodText: { flex: 1, gap: spacing.xxs },
  radio: {
    width: 20,
    height: 20,
    borderRadius: 10,
    borderWidth: 2,
    borderColor: colors.borderDashed,
    alignItems: 'center',
    justifyContent: 'center',
  },
  radioOn: { borderColor: colors.primary },
  radioDot: { width: 10, height: 10, borderRadius: 5, backgroundColor: colors.primary },
  note: { ...textStyles.caption, lineHeight: 19 },
});
