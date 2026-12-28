import * as React from 'react';
import { Alert, StyleSheet, Text, View } from 'react-native';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Row, Screen } from '@/components/kit';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { BALANCE_EVENTS } from '@/constants/realtime';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchKycRequest } from '@/navigation/store/actions/kycActions';
import {
  cryptoWithdrawRequest,
  fetchCryptoWithdrawInfoRequest,
  fetchWalletsRequest,
} from '@/navigation/store/actions/walletActions';
import { selectKycApproved, selectUsdtWallet } from '@/navigation/store/selectors';
import { getReceiveAmount, toWithdrawableAmount, validateWithdraw } from '@/rules/withdrawRules';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import { formatUsdt, isPositive } from '@/utils/decimal';

export default function CryptoWithdrawScreen() {
  const dispatch = useAppDispatch();
  const available = useAppSelector(selectUsdtWallet)?.availableBalance ?? '0';
  const { data: info, error: infoError } = useAppSelector((s) => s.wallet.withdrawInfo);
  const { data: kyc, error: kycError } = useAppSelector((s) => s.kyc.status);
  const passed = useAppSelector(selectKycApproved);
  const submitting = useAppSelector((s) => s.wallet.withdrawing);

  const [address, setAddress] = React.useState('');
  const [amount, setAmount] = React.useState('');

  const reload = React.useCallback(() => {
    dispatch(fetchWalletsRequest());
    dispatch(fetchKycRequest());
    dispatch(fetchCryptoWithdrawInfoRequest());
  }, [dispatch]);
  useFocusReload(reload);
  useRealtimeReload(reload, BALANCE_EVENTS);

  if (!kyc || !info) {
    return <Screen title="提幣">{kycError || infoError ? <Hint>無法載入</Hint> : <Loading />}</Screen>;
  }
  if (!passed) return <KycScreen note="完成實名檢查後才能提幣" />;

  const receive = getReceiveAmount(amount, info);
  const error = validateWithdraw({ address, amount }, info, available);
  const valid = address !== '' && amount !== '' && !error;

  const withdraw = () =>
    dispatch(
      cryptoWithdrawRequest({
        toAddress: address,
        amount,
        expectedFee: info.fee,
        expectedNetworkFee: info.networkFee,
      }),
    );

  const confirmWithdraw = () => {
    Alert.alert(
      '確認提幣',
      `扣除 ${amount} USDT（平台手續費 ${formatUsdt(info.fee)}，鏈上網路費 ${formatUsdt(info.networkFee)}）\n預估到帳 ${formatUsdt(receive ?? '0')} USDT\n至 ${address}`,
      [
        { text: '返回', style: 'cancel' },
        { text: '確認', onPress: withdraw },
      ],
    );
  };

  return (
    <Screen
      title="提幣"
      footer={
        <Button
          label="送出提幣申請"
          onPress={confirmWithdraw}
          disabled={!valid}
          loading={submitting}
          textStyle={styles.submitText}
        />
      }
    >
      <CurrencySelect />
      <Card style={styles.form}>
        <Field
          label="提幣地址"
          value={address}
          onChangeText={(v) => setAddress(v.trim())}
          placeholder="T 開頭的 TRC20 地址"
          mono
          boxStyle={styles.inputBox}
          style={styles.addressInput}
        />
        <Row label="網路" value="TRC20" size={fontSize.md} />
        <View style={styles.amount}>
          <Field
            label="數量（USDT）"
            value={amount}
            onChangeText={(v) => setAmount(v.trim())}
            keyboardType="decimal-pad"
            mono
            boxStyle={styles.amountBox}
            style={styles.amountInput}
            right={<InlineButton label="全部" onPress={() => setAmount(toWithdrawableAmount(available))} />}
          />
          <Text style={textStyles.caption}>
            可用 <Text style={textStyles.num}>{formatUsdt(available)}</Text> USDT
          </Text>
        </View>
        <View style={styles.fees}>
          <Row label="平台手續費" value={`${formatUsdt(info.fee)} USDT`} size={fontSize.md} />
          <Row label="鏈上網路費" value={`${formatUsdt(info.networkFee)} USDT`} size={fontSize.md} />
          <Row
            label="預估到帳"
            value={receive !== null && isPositive(receive) ? `${formatUsdt(receive)} USDT` : '—'}
            size={fontSize.md}
            labelStyle={styles.estimate}
            valueStyle={styles.estimate}
          />
        </View>
        <ErrorText>{error}</ErrorText>
      </Card>
      <Text style={styles.note}>
        送出後金額轉入「提幣審核中」。小額自動通過並出金；超過門檻由營運審核，駁回時退回可用餘額。
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  submitText: { fontSize: fontSize.xl },
  form: { gap: spacing.xl },
  // 設計稿為內容高 48 加上下邊框
  inputBox: { height: 50 },
  addressInput: { fontSize: fontSize.md },
  amount: { gap: 6 },
  amountBox: { height: 50, paddingRight: spacing.sm },
  amountInput: { fontSize: fontSize.num },
  fees: { gap: spacing.sm, paddingTop: spacing.lg, borderTopWidth: 1, borderTopColor: colors.borderSoft },
  estimate: { fontFamily: fonts.medium, color: colors.textPrimary },
  note: { ...textStyles.caption, lineHeight: 19 },
});
