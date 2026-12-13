import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { kycApi } from '@/apis/kycApi';
import { listingsApi } from '@/apis/listingsApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { sellListingsApi } from '@/apis/sellListingsApi';
import { systemSettingsApi } from '@/apis/systemSettingsApi';
import { walletApi } from '@/apis/walletApi';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Num, Row, Screen } from '@/components/kit';
import { isKycApproved } from '@/constants/kyc';
import { ACTIVE_ORDER_STATUSES, flowText, sideLabel } from '@/constants/orderStatus';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { compare, formatTwd, formatUsdt, maxOrderTwd, minOrderTwd, twdToUsdt } from '@/utils/decimal';

export default function V1ListingDetailScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const params = useRoute<any>().params;
  const listingId: number = params?.id;
  const userSells = params?.side === 'sell';
  const userId = useAppSelector((s) => s.auth.user?.id);
  const title = `${sideLabel(userSells)} USDT`;

  const loader = React.useCallback(async () => {
    const [listing, ordersResp, kyc, settings, wallets] = await Promise.all([
      userSells ? sellListingsApi.getById(listingId) : listingsApi.getById(listingId),
      p2pOrdersApi.list({ role: 'buyer', limit: 100 }),
      kycApi.getStatus(),
      systemSettingsApi.get(),
      userSells ? walletApi.listWallets() : null,
    ]);
    const available = wallets?.list.find((w) => w.currency === 'USDT')?.availableBalance ?? '0';
    return { listing, orders: ordersResp.list, cancelledToday: ordersResp.cancelledToday, kyc, settings, available };
  }, [listingId, userSells]);
  const { data, loading } = useFocusData(loader);

  const [amount, setAmount] = React.useState('');
  const [submitting, setSubmitting] = React.useState(false);

  if (!data) {
    return <Screen title={title}>{loading ? <Loading /> : <Hint>無法取得掛單</Hint>}</Screen>;
  }

  const { listing, orders, cancelledToday, kyc, settings, available } = data;
  // 後端下單同時檢查掛單與平台單筆限額，取兩者較嚴者
  const minFiat = compare(listing.minOrderFiat, settings.orderMinFiat) >= 0 ? listing.minOrderFiat : settings.orderMinFiat;
  const maxFiat = compare(listing.maxOrderFiat, settings.orderMaxFiat) <= 0 ? listing.maxOrderFiat : settings.orderMaxFiat;
  const min = minOrderTwd(minFiat);
  const listingMax = maxOrderTwd(listing.remainingAmount, listing.price, maxFiat);
  // 出售另受可用 USDT 限制
  const walletMax =
    userSells && compare(available, listing.remainingAmount) < 0
      ? maxOrderTwd(available, listing.price, maxFiat)
      : listingMax;
  const max = Math.min(listingMax, walletMax);
  const twd = amount.replace(/,/g, '');
  const kycPassed = isKycApproved(kyc.status);

  const error = (() => {
    if (!kycPassed) return '完成實名檢查後才能下單';
    if (listing.status !== 'active') return '此掛單已無法下單';
    if (orders.filter((o) => ACTIVE_ORDER_STATUSES.includes(o.status)).length >= settings.maxActiveOrders) {
      return '你有一筆進行中的訂單，完成或取消後才能再下單';
    }
    if (cancelledToday >= settings.maxDailyCancellations) {
      return `今日已取消 ${settings.maxDailyCancellations} 次，暫停下單至明日`;
    }
    if (userSells && max < min) return `可用 USDT 不足，未達此掛單單筆最低限額 NT$ ${formatTwd(min)}`;
    if (twd === '') return '';
    if (!/^\d+$/.test(twd) || Number(twd) <= 0) return '請輸入整數金額（新台幣元）';
    if (Number(twd) < min) return `低於單筆最低限額 NT$ ${formatTwd(min)}`;
    if (userSells && Number(twd) > max && walletMax < listingMax) {
      return `可用 USDT 不足，最多可出售 NT$ ${formatTwd(max)}`;
    }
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
      dispatch(pushNotification({ type: 'success', message: userSells ? '出售訂單已建立' : '訂單已建立' }));
      navigation.replace('OrderDetail', { id: result.id });
    } catch (e: any) {
      const message = e?.response?.data?.message || '下單失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      setSubmitting(false);
    }
  };

  return (
    <Screen
      title={title}
      footer={
        <Button
          label={userSells ? '下單出售' : '下單購買'}
          onPress={placeOrder}
          disabled={!valid}
          loading={submitting}
          textStyle={styles.submitText}
        />
      }
    >
      <Card style={styles.card}>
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
        <Row
          label={userSells ? '剩餘可出售' : '剩餘可購'}
          value={`${formatUsdt(listing.remainingAmount)} USDT`}
          mono
        />
        <Row label="單筆限額" value={`NT$ ${formatTwd(min)} – ${formatTwd(listingMax)}`} mono />
        <Row label="額度流向" value={flowText(userSells)} />
        <Row label="放行時限" value={`${settings.paymentTimeLimitMinutes} 分鐘`} />
        {userSells ? (
          <View style={styles.availableRow}>
            <Hint>可用 USDT</Hint>
            <Num style={styles.receiveValue}>{formatUsdt(available)}</Num>
          </View>
        ) : null}
      </Card>

      <Card style={styles.card}>
        <Text style={textStyles.label}>訂單金額</Text>
        <Field
          accessibilityLabel="訂單金額"
          value={amount}
          onChangeText={setAmount}
          keyboardType="number-pad"
          placeholder={`${formatTwd(min)} – ${formatTwd(Math.max(max, 0))}`}
          invalid={!!error}
          mono
          boxStyle={styles.amountBox}
          style={styles.amountInput}
          right={
            <>
              <Text style={styles.currency}>TWD</Text>
              <InlineButton label="最大" onPress={() => setAmount(String(Math.max(max, 0)))} />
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
        <View style={styles.receive}>
          <Hint>{userSells ? '出售數量' : '將獲得'}</Hint>
          <Num style={styles.receiveValue}>
            {valid ? formatUsdt(twdToUsdt(twd, listing.price)) : '0.00'} USDT
          </Num>
        </View>
      </Card>

      <Text style={styles.note}>
        {userSells
          ? '下單後，此數量會自你的可用餘額鎖定，商家放行後轉入商家錢包。放行前可取消，鎖定數量退回可用。'
          : '下單後，此數量會從掛單中為你保留，商家放行後轉入你的錢包。放行前可取消，保留數量退回掛單。'}
        {`當日取消達 ${settings.maxDailyCancellations} 次將暫停下單。`}
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { gap: spacing.lg },
  submitText: { fontSize: fontSize.xl },
  price: { fontFamily: fonts.monoBold, fontSize: fontSize.price },
  unit: { fontFamily: fonts.mono, fontSize: fontSize.sm, color: colors.textSecondary },
  // 設計稿為內容高 52 加上下邊框
  amountBox: { height: 55, borderWidth: 1.5, paddingLeft: spacing.xl, paddingRight: spacing.sm },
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
  note: { ...textStyles.caption, lineHeight: 19 },
  availableRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'baseline',
    paddingTop: spacing.lg,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
});
