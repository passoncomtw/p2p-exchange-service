import * as React from 'react';
import { Alert } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, ErrorText, Field, Hint, Loading, Row, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchWalletsRequest } from '@/navigation/store/actions/walletActions';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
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
    if (!AMOUNT_RE.test(amount) || !isPositive(amount)) return '請輸入有效數量（最多 6 位小數）';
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
        <Button label="送出提幣申請" onPress={confirmWithdraw} disabled={!valid} loading={submitting} />
      }
    >
      <CurrencySelect />
      <Card>
        <Field
          label="提幣地址"
          value={address}
          onChangeText={(v) => setAddress(v.trim())}
          placeholder="T 開頭的 TRC20 地址"
        />
        <Row label="網路" value="TRC20" />
        <Field
          label="數量（USDT）"
          value={amount}
          onChangeText={(v) => setAmount(v.trim())}
          keyboardType="decimal-pad"
          placeholder={`最低 ${MIN_AMOUNT}`}
          right={<Button label="全部" variant="text" onPress={fillAll} />}
        />
        <Hint>可用 {formatUsdt(available)} USDT</Hint>
        <Row label="平台手續費" value="目前未收取" />
        <Row label="鏈上網路費" value="目前不自提幣數量扣除" />
        <Row label="預估到帳" value={`${valid ? amount : '0'} USDT`} mono />
        <ErrorText>{error}</ErrorText>
      </Card>
      <Hint>送出後金額轉入鎖定，系統自動出金（本版後端尚未提供人工審核）。</Hint>
    </Screen>
  );
}
