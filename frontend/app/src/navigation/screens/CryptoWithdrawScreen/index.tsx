import * as React from 'react';
import { Alert, StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { kycApi } from '@/apis/kycApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, ErrorText, Field, Hint, InlineButton, Loading, Row, Screen } from '@/components/kit';
import { isKycApproved } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { BALANCE_EVENTS } from '@/constants/realtime';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, spacing, textStyles } from '@/theme';
import type { CryptoWithdrawInfo } from '@/interfaces/wallet';
import { compare, formatUsdt, isPositive, sum } from '@/utils/decimal';

const TRON_ADDRESS_RE = /^T[1-9A-HJ-NP-Za-km-z]{33}$/;
const AMOUNT_RE = /^\d+(\.\d{1,6})?$/;

export default function CryptoWithdrawScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation();
  const wallet = useAppSelector((s) => s.wallet.wallets.find((w) => w.currency === 'USDT'));
  const available = wallet?.availableBalance ?? '0';

  const [address, setAddress] = React.useState('');
  const [amount, setAmount] = React.useState('');
  const [submitting, setSubmitting] = React.useState(false);

  const [info, setInfo] = React.useState<CryptoWithdrawInfo | null>(null);

  const loader = React.useCallback(async () => {
    dispatch(fetchWalletsRequest());
    const [status, withdrawInfo] = await Promise.all([kycApi.getStatus(), walletApi.getCryptoWithdrawInfo()]);
    setInfo(withdrawInfo);
    return status;
  }, [dispatch]);
  const { data: kyc, loading, reload } = useFocusData(loader);
  useRealtimeReload(reload, BALANCE_EVENTS);

  if (!kyc || !info) return <Screen title="提幣">{loading ? <Loading /> : <Hint>無法載入</Hint>}</Screen>;
  if (!isKycApproved(kyc.status)) return <KycScreen note="完成實名檢查後才能提幣" />;

  const negate = (value: string) => `-${value}`;
  const receive =
    amount !== '' && AMOUNT_RE.test(amount)
      ? sum([amount, negate(info.fee), negate(info.networkFee)])
      : null;

  const error = (() => {
    if (address !== '' && !TRON_ADDRESS_RE.test(address)) {
      return '地址格式不正確（TRC20 地址為 T 開頭、34 碼）';
    }
    if (amount === '') return '';
    if (/^\d+\.\d{7,}$/.test(amount)) return '最多只能輸入 6 位小數';
    if (!AMOUNT_RE.test(amount) || !isPositive(amount)) return '請輸入有效數量';
    if (compare(amount, info.minAmount) < 0) return `最低提幣數量為 ${formatUsdt(info.minAmount)} USDT（含手續費）`;
    if (!isPositive(sum([amount, negate(info.fee), negate(info.networkFee)]))) return '數量須大於手續費與網路費';
    if (compare(amount, available) > 0) return '超過可用餘額';
    return '';
  })();
  const valid = address !== '' && amount !== '' && !error;

  const withdraw = async () => {
    setSubmitting(true);
    try {
      await walletApi.cryptoWithdraw({ toAddress: address, amount, expectedFee: info.fee, expectedNetworkFee: info.networkFee });
      dispatch(pushNotification({ type: 'success', message: '提幣申請已送出' }));
      dispatch(fetchWalletsRequest());
      navigation.goBack();
    } catch (e: any) {
      const message = e?.response?.data?.message || '提幣失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      if (e?.response?.status === 409) {
        // 手續費已變更：重新取得費用，讓使用者依新費用確認
        try {
          setInfo(await walletApi.getCryptoWithdrawInfo());
        } catch {
          // 取得失敗時保留原畫面，下次進入會重新載入
        }
      }
      setSubmitting(false);
    }
  };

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
