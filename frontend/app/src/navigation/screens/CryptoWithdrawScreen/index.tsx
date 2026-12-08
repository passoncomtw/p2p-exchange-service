import * as React from 'react';
import { Alert, StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Row, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import { compare, formatUsdt, isPositive } from '@/utils/decimal';

const MIN_AMOUNT = '10';
const TRON_ADDRESS_RE = /^T[1-9A-HJ-NP-Za-km-z]{33}$/;
const AMOUNT_RE = /^\d+(\.\d{1,6})?$/;

export default function CryptoWithdrawScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation();
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const wallet = useAppSelector((s) => s.wallet.wallets.find((w) => w.currency === 'USDT'));
  const available = wallet?.availableBalance ?? '0';

  const [address, setAddress] = React.useState('');
  const [amount, setAmount] = React.useState('');
  const [submitting, setSubmitting] = React.useState(false);

  const loader = React.useCallback(async () => {
    dispatch(fetchWalletsRequest());
    return demoApi.getKyc(userId);
  }, [dispatch, userId]);
  const { data: kyc, loading } = useFocusData(loader);

  if (!kyc) return <Screen title="提幣">{loading ? <Loading /> : <Hint>無法載入</Hint>}</Screen>;
  if (kyc.status !== 'passed') return <KycScreen note="完成實名檢查後才能提幣" />;

  const error = (() => {
    if (address !== '' && !TRON_ADDRESS_RE.test(address)) {
      return '地址格式不正確（TRC20 地址為 T 開頭、34 碼）';
    }
    if (amount === '') return '';
    if (!AMOUNT_RE.test(amount) || !isPositive(amount)) return '請輸入有效數量';
    if (compare(amount, MIN_AMOUNT) < 0) return `最低提幣數量為 ${MIN_AMOUNT} USDT`;
    if (compare(amount, available) > 0) return '超過可用餘額';
    return '';
  })();
  const valid = address !== '' && amount !== '' && !error;

  const withdraw = async () => {
    setSubmitting(true);
    try {
      await walletApi.cryptoWithdraw({ toAddress: address, amount });
      dispatch(pushNotification({ type: 'success', message: '提幣申請已送出' }));
      dispatch(fetchWalletsRequest());
      navigation.goBack();
    } catch (e: any) {
      const message = e?.response?.data?.message || '提幣失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      setSubmitting(false);
    }
  };

  const confirmWithdraw = () => {
    Alert.alert('確認提幣', `提幣 ${amount} USDT 至\n${address}`, [
      { text: '返回', style: 'cancel' },
      { text: '確認', onPress: withdraw },
    ]);
  };

  // 「全部」取可用餘額並捨去到鏈上 6 位
  const fillAll = () => setAmount(/^\d+(\.\d{0,6})?/.exec(available)?.[0] ?? '');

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
            right={<InlineButton label="全部" onPress={fillAll} />}
          />
          <Text style={textStyles.caption}>
            可用 <Text style={textStyles.num}>{formatUsdt(available)}</Text> USDT
          </Text>
        </View>
        <View style={styles.fees}>
          <Row label="平台手續費" value="[平台費率]" size={fontSize.md} />
          <Row label="鏈上網路費" value="依實際（約 [金額] USDT）" size={fontSize.md} />
          <Row
            label="預估到帳"
            value="數量 − 平台費 − 網路費"
            size={fontSize.md}
            labelStyle={styles.estimate}
            valueStyle={styles.estimate}
          />
        </View>
        <ErrorText>{error}</ErrorText>
      </Card>
      <Text style={styles.note}>
        送出後金額轉入「提幣審核中」。[門檻] USDT 以下自動通過並出金；超過門檻由營運審核，駁回時退回可用餘額。
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  submitText: { fontSize: fontSize.xl },
  form: { gap: spacing.xl },
  inputBox: { height: 48 },
  addressInput: { fontSize: fontSize.md },
  amount: { gap: 6 },
  amountBox: { height: 48, paddingRight: spacing.sm },
  amountInput: { fontSize: fontSize.num },
  fees: { gap: spacing.sm, paddingTop: spacing.lg, borderTopWidth: 1, borderTopColor: colors.borderSoft },
  estimate: { fontFamily: fonts.medium, color: colors.textPrimary },
  note: { ...textStyles.caption, lineHeight: 19 },
});
