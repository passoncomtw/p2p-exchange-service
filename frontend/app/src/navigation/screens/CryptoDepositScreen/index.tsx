import * as React from 'react';
import { Clipboard, StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import QRCode from 'react-native-qrcode-svg';
import { exchangeRateApi } from '@/apis/exchangeRateApi';
import { kycApi } from '@/apis/kycApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Bullets, Button, Card, ErrorText, Field, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { isKycApproved } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { CryptoDepositInfo } from '@/interfaces/wallet';
import { EXCHANGE_RATE_SOURCE_LABEL } from '@/interfaces/exchangeRate';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatUsdt, twdToUsdt } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

const TOPUP_MIN = 100;
const TOPUP_MAX = 50000;

type Tab = 'chain' | 'card' | 'bank';

const TABS: { value: Tab; label: string }[] = [
  { value: 'chain', label: '鏈上轉入' },
  { value: 'card', label: '信用卡' },
  { value: 'bank', label: '帳戶匯款' },
];

export default function CryptoDepositScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const [tab, setTab] = React.useState<Tab>('chain');
  const [amount, setAmount] = React.useState('');

  const kycLoader = React.useCallback(() => kycApi.getStatus(), []);
  const { data: kyc, loading, reload: reloadKyc } = useFocusData(kycLoader);
  const [submitting, setSubmitting] = React.useState(false);
  const passed = isKycApproved(kyc?.status);

  // 匯率取自後端；讀取失敗或不可用時不能建立充值訂單，不影響鏈上充值
  const rateLoader = React.useCallback(() => exchangeRateApi.get(), []);
  const { data: exchangeRate, loading: rateLoading } = useFocusData(rateLoader);

  // 未通過實名不取得充值地址
  const infoLoader = React.useCallback(
    async () => (passed ? walletApi.getCryptoDepositInfo() : null),
    [passed],
  );
  const { data: info, loading: infoLoading } = useFocusData(infoLoader);

  if (!kyc) {
    return <Screen title="充值 USDT">{loading ? <Loading /> : <Hint>無法取得充值資訊</Hint>}</Screen>;
  }
  if (!passed) return <KycScreen note="完成實名檢查後才能充值" />;

  const rate = exchangeRate?.available && exchangeRate.rate ? exchangeRate.rate : null;
  const error = (() => {
    if (amount === '') return '';
    if (!/^\d+$/.test(amount)) return '請輸入整數金額';
    const value = Number(amount);
    return value < TOPUP_MIN || value > TOPUP_MAX ? '金額須介於 NT$ 100 – 50,000' : '';
  })();
  const valid = amount !== '' && !error && rate !== null;
  const rateStatus = () => {
    if (rate !== null && exchangeRate?.updatedAt) return `更新於 ${formatShortTime(exchangeRate.updatedAt)}`;
    if (exchangeRate) return '超過 3 小時未更新，暫停充值';
    return rateLoading ? '載入中' : '無法取得匯率';
  };
  const usdt = valid ? twdToUsdt(amount, rate) : '0';

  const createDeposit = async () => {
    // 帳戶匯款後端尚未提供：只開啟示意訂單畫面，不建立訂單
    if (tab === 'bank') {
      dispatch(pushNotification({ type: 'info', message: '帳戶匯款尚未開放，以下為示意畫面，沒有建立訂單' }));
      navigation.navigate('FiatDeposit', { sample: { amount, usdt, rate } });
      setAmount('');
      return;
    }
    setSubmitting(true);
    try {
      const deposit = await walletApi.fiatDeposit({ amount });
      setAmount('');
      dispatch(pushNotification({ type: 'success', message: '充值訂單已建立，請於 30 分鐘內完成付款' }));
      navigation.navigate('FiatDeposit', { id: deposit.id, paymentUrl: deposit.paymentUrl });
    } catch (e: any) {
      const status = e?.response?.status;
      const message = e?.response?.data?.message || '建立充值訂單失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      if (status === 403) reloadKyc();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Screen
      title="充值 USDT"
      footer={
        tab === 'chain' ? undefined : (
          <Button
            label="建立充值訂單"
            onPress={createDeposit}
            disabled={!valid}
            loading={submitting}
            textStyle={styles.submitText}
          />
        )
      }
    >
      <CurrencySelect />
      <Segmented options={TABS} value={tab} onChange={setTab} trackColor={colors.segmentTrackAlt} itemHeight={44} />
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
          <Card style={styles.form}>
            <View style={styles.amountField}>
              <Field
                label="支付金額（NT$）"
                value={amount}
                onChangeText={(v) => setAmount(v.trim())}
                keyboardType="number-pad"
                placeholder="100 – 50,000"
                invalid={!!error}
                mono
                boxStyle={styles.amountBox}
                style={styles.amountInput}
              />
              <ErrorText>{error}</ErrorText>
            </View>
            <View style={styles.rates}>
              <Row
                label="匯率"
                value={rate !== null ? `1 USDT = NT$ ${Number(rate).toFixed(2)}` : '暫不可用'}
                mono={rate !== null}
                size={fontSize.md}
              />
              <Row
                label={
                  exchangeRate
                    ? `每小時同步 · ${EXCHANGE_RATE_SOURCE_LABEL[exchangeRate.source] ?? exchangeRate.source}`
                    : '每小時同步'
                }
                value={rateStatus()}
                mono={rate !== null}
                size={fontSize.xs}
                valueStyle={styles.secondary}
              />
              <Row
                label="預計取得"
                value={`${formatUsdt(usdt)} USDT`}
                mono
                size={fontSize.md}
                labelStyle={styles.estimate}
              />
            </View>
            <Row
              label="付款方式"
              value={tab === 'bank' ? '帳戶匯款（綠界 ATM 虛擬帳號）' : '信用卡（綠界）'}
              size={fontSize.md}
            />
          </Card>
          <Bullets
            items={[
              '建立訂單時固定匯率，之後匯率變動不影響本筆',
              '建立訂單後 USDT 先記入鎖定額度，不能使用',
              '收到綠界付款成功通知後轉為可用；付款失敗或逾期則移除',
            ]}
          />
        </>
      )}
    </Screen>
  );
}

function ChainDeposit({ info }: { info: CryptoDepositInfo }) {
  const [copied, setCopied] = React.useState('');
  // 只有後端明確回覆不需 memo 才隱藏，欄位缺漏時漏填 memo 會無法入帳
  const memoRequired = info.memoRequired !== false;
  const copy = (value: string, key: string) => {
    Clipboard.setString(value);
    setCopied(key);
  };
  return (
    <>
      <Card style={styles.address}>
        <View style={styles.qr} accessibilityLabel="充值地址 QR Code">
          <QRCode value={info.address} size={168} backgroundColor={colors.bgCard} color={colors.textPrimary} />
        </View>
        <View style={styles.addressBox}>
          <Text style={textStyles.caption}>{memoRequired ? 'TRC20 充值地址' : '您的專屬 TRC20 充值地址'}</Text>
          <Num style={styles.addressValue}>{info.address}</Num>
        </View>
        {/* 共用收款地址以 Memo 識別使用者，缺少會無法入帳 */}
        {memoRequired ? (
          <View style={styles.addressBox}>
            <Text style={textStyles.caption}>備註 Memo（必填）</Text>
            <Num style={styles.addressValue}>{info.memo}</Num>
          </View>
        ) : null}
        <Button
          label={copied === 'address' ? '已複製地址' : '複製地址'}
          onPress={() => copy(info.address, 'address')}
          style={styles.copy}
        />
        {memoRequired ? (
          <Button
            label={copied === 'memo' ? '已複製 Memo' : '複製 Memo'}
            variant="outline"
            onPress={() => copy(info.memo, 'memo')}
            style={styles.copy}
          />
        ) : null}
      </Card>
      <Bullets
        items={[
          ...(memoRequired ? ['轉帳時務必填寫備註 Memo，否則無法入帳'] : []),
          '只支援 TRC20 網路的 USDT，其他幣種或網路無法找回',
          '鏈上確認後自動計入可用餘額',
        ]}
      />
    </>
  );
}

const styles = StyleSheet.create({
  submitText: { fontSize: fontSize.xl },
  form: { gap: spacing.xl },
  amountField: { gap: 6 },
  amountBox: { height: 48 },
  amountInput: { fontSize: fontSize.num },
  rates: { gap: spacing.sm, paddingTop: spacing.lg, borderTopWidth: 1, borderTopColor: colors.borderSoft },
  secondary: { color: colors.textSecondary },
  estimate: { fontFamily: fonts.medium, color: colors.textPrimary },
  address: { alignItems: 'center', paddingVertical: spacing.xxxl, gap: spacing.xl },
  qr: { width: 168, height: 168 },
  addressBox: {
    alignSelf: 'stretch',
    gap: spacing.xs,
    paddingVertical: spacing.lg,
    paddingHorizontal: spacing.xl,
    borderRadius: radius.md,
    backgroundColor: colors.bgContent,
  },
  addressValue: { fontSize: fontSize.md },
  copy: { alignSelf: 'stretch', minHeight: 46, borderRadius: radius.md },
});
