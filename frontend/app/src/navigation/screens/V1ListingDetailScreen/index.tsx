import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Num, Row, Screen } from '@/components/kit';
import { flowText, sideLabel } from '@/constants/orderStatus';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchKycRequest } from '@/navigation/store/actions/kycActions';
import { fetchListingRequest } from '@/navigation/store/actions/listingActions';
import { createOrderRequest, fetchOrderUsageRequest } from '@/navigation/store/actions/orderActions';
import { fetchSettingsRequest } from '@/navigation/store/actions/settingsActions';
import { fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { selectKycApproved, selectUsdtWallet } from '@/navigation/store/selectors';
import { getOrderLimits, validateOrder } from '@/rules/orderRules';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt, twdToUsdt } from '@/utils/decimal';

export default function V1ListingDetailScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const params = useRoute<any>().params;
  const listingId: number = params?.id;
  const userSells = params?.side === 'sell';
  const title = `${sideLabel(userSells)} USDT`;

  const { data: listing, error: listingError } = useAppSelector((s) => s.listings.byId[listingId]) ?? {};
  const { data: usage, error: usageError } = useAppSelector((s) => s.orders.usage);
  const { data: kyc, error: kycError } = useAppSelector((s) => s.kyc.status);
  const { data: settings, error: settingsError } = useAppSelector((s) => s.settings.system);
  const { walletsLoaded, walletsError } = useAppSelector((s) => s.wallet);
  const available = useAppSelector(selectUsdtWallet)?.availableBalance ?? '0';
  const kycPassed = useAppSelector(selectKycApproved);
  const submitting = useAppSelector((s) => s.orders.creating);

  const reload = React.useCallback(() => {
    dispatch(fetchListingRequest(listingId));
    dispatch(fetchOrderUsageRequest());
    dispatch(fetchKycRequest());
    dispatch(fetchSettingsRequest());
    if (userSells) dispatch(fetchWalletsRequest());
  }, [dispatch, listingId, userSells]);
  useFocusReload(reload);

  const [amount, setAmount] = React.useState('');

  const walletReady = !userSells || walletsLoaded;
  if (!listing || !usage || !kyc || !settings || !walletReady) {
    const failed = listingError || usageError || kycError || settingsError || (userSells && walletsError);
    return <Screen title={title}>{failed ? <Hint>無法取得掛單</Hint> : <Loading />}</Screen>;
  }

  const conditions = { listing, settings, kycStatus: kyc.status, usage, userSells, available };
  const { min, max, listingMax } = getOrderLimits(conditions);
  const twd = amount.replace(/,/g, '');
  const error = validateOrder(conditions, twd);
  const valid = twd !== '' && !error;

  const placeOrder = () =>
    dispatch(createOrderRequest({ listingId: listing.id, fiatAmount: BigInt(twd).toString(), userSells }));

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
          testID="listing-detail-submit-button"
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
          testID="listing-detail-amount-input"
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
          <Num style={styles.receiveValue} testID="listing-detail-receive-usdt">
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
