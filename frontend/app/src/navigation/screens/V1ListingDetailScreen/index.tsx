import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { Button, Card, ErrorText, Field, Hint, Loading, Row, Screen } from '@/components/kit';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { ACTIVE_ORDER_STATUSES } from '@/constants/orderStatus';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors } from '@/theme';
import { formatTwd, formatUsdt, maxOrderTwd, orderUsdtAmount, twdToUsdt } from '@/utils/decimal';

const DAILY_CANCEL_LIMIT = 3;

const PAY_METHODS = [
  { value: 'atm', label: 'ATM 虛擬帳號', sub: '每筆訂單專屬帳號' },
  { value: 'card', label: '信用卡', sub: '前往綠界付款頁，3D 驗證' },
] as const;

export default function V1ListingDetailScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const listingId: number = useRoute<any>().params?.id;
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;

  const loader = React.useCallback(async () => {
    const [listing, orders, kyc] = await Promise.all([
      listingsApi.getById(listingId),
      p2pOrdersApi.list({ role: 'buyer', limit: 100 }),
      demoApi.getKyc(userId),
    ]);
    return { listing, orders, kyc };
  }, [listingId, userId]);
  const { data, loading } = useFocusData(loader);

  const [amount, setAmount] = React.useState('');
  const [method, setMethod] = React.useState<'atm' | 'card'>('atm');
  const [submitting, setSubmitting] = React.useState(false);

  if (!data) {
    return <Screen title="購買 USDT">{loading ? <Loading /> : <Hint>無法取得掛單</Hint>}</Screen>;
  }

  const { listing, orders, kyc } = data;
  const min = Number(listing.minOrderFiat);
  const max = maxOrderTwd(listing.remainingAmount, listing.price, listing.maxOrderFiat);
  const twd = amount.replace(/,/g, '');
  const kycPassed = kyc.status === 'passed';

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
    if (!/^\d+(\.\d{1,2})?$/.test(twd)) return '請輸入有效金額';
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
        cryptoAmount: orderUsdtAmount(twd, listing.price, listing.minOrderFiat),
      });
      dispatch(pushNotification({ type: 'success', message: '訂單已建立' }));
      navigation.replace('EcpayDemo', { kind: 'order', orderId: result.id, method });
    } catch (e: any) {
      const message = e?.response?.data?.message || '下單失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      setSubmitting(false);
    }
  };

  return (
    <Screen
      title="購買 USDT"
      footer={<Button label="下單購買" onPress={placeOrder} disabled={!valid} loading={submitting} />}
    >
      <Card>
        <Row label="單價" value={`${Number(listing.price).toFixed(2)} TWD`} mono />
        <Row label="剩餘可購" value={`${formatUsdt(listing.remainingAmount)} USDT`} mono />
        <Row label="單筆限額" value={`NT$ ${formatTwd(min)} – ${formatTwd(max)}`} mono />
        <Row label="付款方式" value="綠界 ATM 虛擬帳號／信用卡" />
        <Row label="付款時限" value={`${listing.paymentTimeLimit} 分鐘`} />
      </Card>

      <Card>
        <Field
          label="支付金額（TWD）"
          value={amount}
          onChangeText={setAmount}
          keyboardType="decimal-pad"
          placeholder={`${formatTwd(min)} – ${formatTwd(max)}`}
          invalid={!!error && twd !== ''}
          right={<Button label="最大" variant="text" onPress={() => setAmount(String(max))} />}
        />
        <ErrorText>{error}</ErrorText>
        {!kycPassed ? (
          <Button label="前往實名檢查" variant="outline" onPress={() => navigation.navigate('Kyc')} />
        ) : null}
        <Row label="手續費" value="0" mono />
        <Row label="將獲得" value={`${valid ? formatUsdt(twdToUsdt(twd, listing.price)) : '0.00'} USDT`} mono />
      </Card>

      <Card title="付款方式（綠界）">
        {PAY_METHODS.map((m) => (
          <TouchableOpacity
            key={m.value}
            style={styles.method}
            onPress={() => setMethod(m.value)}
            accessibilityRole="radio"
            accessibilityState={{ checked: method === m.value }}
          >
            <IconSymbol
              name={method === m.value ? 'radio-button-on' : 'radio-button-off'}
              size={20}
              color={colors.primary}
            />
            <View>
              <Text style={styles.methodLabel}>{m.label}</Text>
              <Hint>{m.sub}</Hint>
            </View>
          </TouchableOpacity>
        ))}
      </Card>

      <Hint>
        下單後，此數量會從掛單中為你保留 {listing.paymentTimeLimit}{' '}
        分鐘；逾時未付款訂單將自動取消並退回掛單。當日取消（含逾時）達 3 次將暫停下單。
      </Hint>
    </Screen>
  );
}

const styles = StyleSheet.create({
  method: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 48 },
  methodLabel: { fontSize: 15, color: colors.textPrimary },
});
