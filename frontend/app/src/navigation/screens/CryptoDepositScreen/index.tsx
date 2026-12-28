import * as React from 'react';
import { Clipboard, StyleSheet, Text, View } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import QRCode from 'react-native-qrcode-svg';
import CurrencySelect from '@/components/CurrencySelect';
import { Bullets, Button, Card, ErrorText, Field, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { useFocusReload } from '@/hooks/useFocusReload';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { fetchKycRequest } from '@/navigation/store/actions/kycActions';
import { fetchExchangeRateRequest, fetchSettingsRequest } from '@/navigation/store/actions/settingsActions';
import { createFiatDepositRequest, fetchCryptoDepositInfoRequest } from '@/navigation/store/actions/walletActions';
import { selectKycApproved } from '@/navigation/store/selectors';
import { getUsableRate, validateFiatDepositAmount } from '@/rules/fiatDepositRules';
import type { CryptoDepositInfo } from '@/interfaces/wallet';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatUsdt, twdToUsdt } from '@/utils/decimal';
import { formatShortTime } from '@/utils/format';

type Tab = 'chain' | 'card' | 'bank';

const TABS: { value: Tab; label: string }[] = [
  { value: 'chain', label: '鏈上轉入' },
  { value: 'card', label: '信用卡' },
  { value: 'bank', label: '帳戶匯款' },
];

export default function CryptoDepositScreen() {
  const dispatch = useAppDispatch();
  const [tab, setTab] = React.useState<Tab>('chain');
  const [amount, setAmount] = React.useState('');

  const { data: kyc, error: kycError } = useAppSelector((s) => s.kyc.status);
  const passed = useAppSelector(selectKycApproved);
  const settings = useAppSelector((s) => s.settings.system.data);
  const { data: exchangeRate, error: rateError } = useAppSelector((s) => s.settings.exchangeRate);
  const { data: info, error: infoError } = useAppSelector((s) => s.wallet.depositInfo);
  const submitting = useAppSelector((s) => s.wallet.creatingFiatDeposit);

  const reload = React.useCallback(() => {
    dispatch(fetchKycRequest());
    dispatch(fetchSettingsRequest());
    dispatch(fetchExchangeRateRequest());
  }, [dispatch]);
  useFocusReload(reload);

  // 未通過實名不取得充值地址；通過後才讀取
  const reloadInfo = React.useCallback(() => {
    if (passed) dispatch(fetchCryptoDepositInfoRequest());
  }, [dispatch, passed]);
  useFocusReload(reloadInfo);

  // 建立訂單後會離開畫面，返回時不保留上一筆金額
  useFocusEffect(React.useCallback(() => () => setAmount(''), []));

  if (!kyc) {
    return <Screen title="充值 USDT">{kycError ? <Hint>無法取得充值資訊</Hint> : <Loading />}</Screen>;
  }
  if (!passed) return <KycScreen note="完成實名檢查後才能充值" />;

  // 匯率不可用時不能建立充值訂單，不影響鏈上充值
  const rate = getUsableRate(exchangeRate);
  const topupMin = settings?.cardDepositMinFiat ?? 100;
  const topupMax = settings?.cardDepositMaxFiat ?? 50000;
  const error = validateFiatDepositAmount(amount, { min: topupMin, max: topupMax });
  const valid = amount !== '' && !error && rate !== null;
  const rateStatus = () => {
    if (rate !== null && exchangeRate?.updatedAt) return `更新於 ${formatShortTime(exchangeRate.updatedAt)}`;
    if (exchangeRate) return '超過 3 小時未更新，暫停充值';
    return rateError ? '無法取得匯率' : '載入中';
  };
  const usdt = valid ? twdToUsdt(amount, rate) : '0';

  const createDeposit = () =>
    dispatch(createFiatDepositRequest({ amount, method: tab === 'bank' ? 'atm' : 'credit' }));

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
        ) : infoError ? (
          <Hint>無法取得充值地址</Hint>
        ) : (
          <Loading />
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
                placeholder={`${topupMin.toLocaleString()} – ${topupMax.toLocaleString()}`}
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
                label="每小時同步 · 幣安"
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
              value={tab === 'bank' ? 'ATM 虛擬帳號（綠界）' : '信用卡（綠界）'}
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
          <Text style={textStyles.caption}>TRC20 充值地址</Text>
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
  // 設計稿為內容高 48 加上下邊框
  amountBox: { height: 50 },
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
