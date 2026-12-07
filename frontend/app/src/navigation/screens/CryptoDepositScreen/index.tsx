import * as React from 'react';
import { Clipboard, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import QRCode from 'react-native-qrcode-svg';
import { demoApi, Kyc, Rate } from '@/apis/demo/demoApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Button, Card, ErrorText, Field, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppSelector } from '@/navigation/store/hooks';
import type { CryptoDepositInfo } from '@/interfaces/wallet';
import { colors } from '@/theme';
import { formatUsdt, twdToUsdt } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

const TOPUP_MIN = 100;
const TOPUP_MAX = 50000;

type Tab = 'chain' | 'card';

export default function CryptoDepositScreen() {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const [tab, setTab] = React.useState<Tab>('chain');
  const [amount, setAmount] = React.useState('');

  const loader = React.useCallback(async (): Promise<{ kyc: Kyc; rate: Rate }> => {
    const [kyc, rate] = await Promise.all([demoApi.getKyc(userId), demoApi.getRate()]);
    return { kyc, rate };
  }, [userId]);
  const { data, loading } = useFocusData(loader);
  const passed = data?.kyc.status === 'passed';

  // 未通過實名不取得充值地址
  const infoLoader = React.useCallback(
    async () => (passed ? walletApi.getCryptoDepositInfo() : null),
    [passed],
  );
  const { data: info, loading: infoLoading } = useFocusData(infoLoader);

  if (!data) {
    return <Screen title="充值 USDT">{loading ? <Loading /> : <Hint>無法取得充值資訊</Hint>}</Screen>;
  }
  if (!passed) return <KycScreen note="完成實名檢查後才能充值" />;

  const { rate } = data;
  const error = (() => {
    if (amount === '') return '';
    if (!/^\d+$/.test(amount)) return '請輸入整數金額';
    const value = Number(amount);
    return value < TOPUP_MIN || value > TOPUP_MAX ? '金額須介於 NT$ 100 – 50,000' : '';
  })();
  const valid = amount !== '' && !error;
  const usdt = valid ? twdToUsdt(amount, rate.rate) : '0';

  const createTopup = async () => {
    const topup = await demoApi.createTopup(userId, amount, usdt, rate.rate);
    setAmount('');
    navigation.replace('Topup', { id: topup.id });
  };

  return (
    <Screen
      title="充值 USDT"
      footer={
        tab === 'card' ? (
          <Button label="建立充值訂單（示意）" onPress={createTopup} disabled={!valid} />
        ) : undefined
      }
    >
      <CurrencySelect />
      <Segmented
        options={[
          { value: 'chain', label: '鏈上轉入 USDT' },
          { value: 'card', label: '信用卡（新台幣）' },
        ]}
        value={tab}
        onChange={setTab}
      />
      {tab === 'chain' ? (
        info ? (
          <ChainDeposit info={info} />
        ) : infoLoading ? (
          <Loading />
        ) : (
          <Hint>無法取得充值地址</Hint>
        )
      ) : (
        <>
          <Card>
            <Field
              label="支付金額（NT$）"
              value={amount}
              onChangeText={(v) => setAmount(v.trim())}
              keyboardType="number-pad"
              placeholder="100 – 50,000"
              invalid={!!error}
            />
            <ErrorText>{error}</ErrorText>
            <Row label="匯率（示意）" value={`1 USDT = NT$ ${rate.rate}`} mono />
            <Row label={`每小時同步 · ${rate.source}`} value={`更新於 ${formatShortTime(rate.updatedAt)}`} />
            <Row label="預計取得" value={`${formatUsdt(usdt)} USDT`} mono />
            <Row label="付款方式" value="信用卡（綠界）" />
          </Card>
          <Hint>此功能為示意資料：不會扣款，也不會變動實際餘額。</Hint>
          <Hint>建立訂單時固定匯率，之後匯率變動不影響本筆</Hint>
          <Hint>建立訂單後 USDT 先記入鎖定額度，收到綠界付款成功通知後轉為可用</Hint>
        </>
      )}
    </Screen>
  );
}

function ChainDeposit({ info }: { info: CryptoDepositInfo }) {
  const [copied, setCopied] = React.useState('');
  const rows = [
    { label: 'TRC20 充值地址', value: info.address },
    { label: '備註 Memo（必填）', value: info.memo },
  ];
  return (
    <>
      <Card>
        <View style={styles.qr} accessibilityLabel="充值地址 QR Code">
          <QRCode value={info.address} size={160} backgroundColor={colors.bgCard} color={colors.textPrimary} />
        </View>
        {rows.map((row) => (
          <View key={row.label} style={styles.copyRow}>
            <Hint>{row.label}</Hint>
            <Num style={styles.value}>{row.value}</Num>
            <Button
              label={copied === row.label ? '已複製' : '複製'}
              variant="outline"
              onPress={() => {
                Clipboard.setString(row.value);
                setCopied(row.label);
              }}
            />
          </View>
        ))}
      </Card>
      <Hint style={styles.warning}>轉帳時務必填寫備註 Memo，否則無法入帳</Hint>
      <Hint>只支援 TRC20（{info.network}）網路的 USDT，其他幣種或網路無法找回</Hint>
      <Hint>鏈上確認後自動計入可用餘額</Hint>
    </>
  );
}

const styles = StyleSheet.create({
  qr: { alignSelf: 'center', padding: 8 },
  copyRow: { gap: 6 },
  value: { fontSize: 14 },
  warning: { color: colors.warning },
});
