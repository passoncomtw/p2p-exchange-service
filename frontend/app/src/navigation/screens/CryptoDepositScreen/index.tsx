import * as React from 'react';
import { Clipboard, Pressable, StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import * as WebBrowser from 'expo-web-browser';
import QRCode from 'react-native-qrcode-svg';
import { exchangeRateApi } from '@/apis/exchangeRateApi';
import { kycApi } from '@/apis/kycApi';
import { walletApi } from '@/apis/walletApi';
import CurrencySelect from '@/components/CurrencySelect';
import { Bullets, Button, Card, Chip, ErrorText, Field, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { FIAT_DEPOSIT_STATUS } from '@/constants/fiatDeposit';
import { isKycApproved } from '@/constants/kyc';
import { useCountdown } from '@/hooks/useCountdown';
import { useFocusData } from '@/hooks/useFocusData';
import { useRealtimeReload } from '@/hooks/useRealtimeReload';
import { WALLET_EVENTS } from '@/constants/realtime';
import KycScreen from '@/navigation/screens/KycScreen';
import { useAppDispatch } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { CryptoDepositInfo, CryptoDepositItem, FiatDepositItem } from '@/interfaces/wallet';
import { EXCHANGE_RATE_SOURCE_LABEL } from '@/interfaces/exchangeRate';
import { colors, fonts, fontSize, radius, spacing, textStyles, type Tone } from '@/theme';
import { formatTwd, formatUsdt, twdToUsdt } from '@/utils/decimal';
import { formatCountdown, formatShortTime } from '@/utils/format';

const TOPUP_MIN = 100;
const TOPUP_MAX = 50000;

type Tab = 'chain' | 'card';

const DEPOSIT_STATUS: Record<CryptoDepositItem['status'], { label: string; tone: Tone }> = {
  pending: { label: '確認中', tone: 'warning' },
  confirmed: { label: '已入帳', tone: 'success' },
  failed: { label: '失敗', tone: 'muted' },
};

export default function CryptoDepositScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const [tab, setTab] = React.useState<Tab>('chain');
  const [amount, setAmount] = React.useState('');

  const kycLoader = React.useCallback(() => kycApi.getStatus(), []);
  const { data: kyc, loading, reload: reloadKyc } = useFocusData(kycLoader);
  const [submitting, setSubmitting] = React.useState(false);
  const passed = isKycApproved(kyc?.status);

  // 匯率取自後端；讀取失敗或不可用時不能建立信用卡充值訂單，不影響鏈上充值
  const rateLoader = React.useCallback(() => exchangeRateApi.get(), []);
  const { data: exchangeRate, loading: rateLoading } = useFocusData(rateLoader);

  // 未通過實名不取得充值地址
  const infoLoader = React.useCallback(
    async () => (passed ? walletApi.getCryptoDepositInfo() : null),
    [passed],
  );
  const { data: info, loading: infoLoading } = useFocusData(infoLoader);

  const depositsLoader = React.useCallback(
    async () => (passed ? (await walletApi.listCryptoDeposits()).list : null),
    [passed],
  );
  const { data: deposits, loading: depositsLoading, reload: reloadDeposits } = useFocusData(depositsLoader);

  const fiatLoader = React.useCallback(
    async () => (passed ? (await walletApi.listFiatDeposits()).list : null),
    [passed],
  );
  const { data: fiatDeposits, loading: fiatLoading, reload: reloadFiat } = useFocusData(fiatLoader);

  const reloadRecords = React.useCallback(() => {
    reloadDeposits();
    reloadFiat();
  }, [reloadDeposits, reloadFiat]);
  useRealtimeReload(reloadRecords, WALLET_EVENTS);

  const openDeposit = (id: number) => navigation.navigate('FiatDeposit', { id });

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
    if (exchangeRate) return '超過 3 小時未更新，暫停信用卡充值';
    return rateLoading ? '載入中' : '無法取得匯率';
  };
  const usdt = valid ? twdToUsdt(amount, rate) : '0';

  const pendingDeposit = fiatDeposits?.find((d) => d.status === 'pending') ?? null;

  // 付款結果以綠界通知為準，不依瀏覽器結果判定；關閉付款頁後重新讀取記錄
  const createDeposit = async () => {
    setSubmitting(true);
    try {
      const deposit = await walletApi.fiatDeposit({ amount });
      setAmount('');
      dispatch(pushNotification({ type: 'success', message: '充值訂單已建立，請於 30 分鐘內完成付款' }));
      await WebBrowser.openBrowserAsync(deposit.paymentUrl);
      openDeposit(deposit.id);
    } catch (e: any) {
      const status = e?.response?.status;
      const message = e?.response?.data?.message || '建立充值訂單失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
      if (status === 403) reloadKyc();
    } finally {
      setSubmitting(false);
      reloadFiat();
    }
  };

  return (
    <Screen
      title="充值 USDT"
      footer={
        tab === 'card' ? (
          <Button
            label="建立充值訂單"
            onPress={createDeposit}
            disabled={!valid || pendingDeposit !== null}
            loading={submitting}
            textStyle={styles.submitText}
          />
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
        trackColor={colors.segmentTrackAlt}
        itemHeight={44}
      />
      {tab === 'chain' ? (
        <>
          {info ? <ChainDeposit info={info} /> : infoLoading ? <Loading /> : <Hint>無法取得充值地址</Hint>}
          <DepositRecords deposits={deposits} loading={depositsLoading} />
        </>
      ) : (
        <>
          {pendingDeposit ? <PendingDeposit deposit={pendingDeposit} onExpire={reloadFiat} onOpen={openDeposit} /> : null}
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
                value={rate !== null ? `1 USDT = NT$ ${rate}` : '暫不可用'}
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
                label="預計取得（參考）"
                value={`${formatUsdt(usdt)} USDT`}
                mono
                size={fontSize.md}
                labelStyle={styles.estimate}
              />
            </View>
            <Row label="付款方式" value="信用卡（綠界）" size={fontSize.md} />
          </Card>
          <Bullets
            items={[
              '僅支援信用卡，金額為新台幣整數',
              '建立訂單後 USDT 先記入鎖定額度，不能使用',
              '收到綠界付款成功通知後轉為可用；付款失敗或逾期則移除',
              '建立訂單後請於 30 分鐘內完成付款，逾期訂單自動失效',
              '實際取得的 USDT 以建立訂單時鎖定的匯率為準',
            ]}
          />
          <FiatDepositRecords deposits={fiatDeposits} loading={fiatLoading} onOpen={openDeposit} />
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
        <View style={styles.network}>
          <Row label="網路" value={`TRC20（${info.network}）`} />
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

function PendingDeposit({
  deposit,
  onExpire,
  onOpen,
}: {
  deposit: FiatDepositItem;
  onExpire: () => void;
  onOpen: (id: number) => void;
}) {
  const seconds = useCountdown(deposit.expiresAt ?? deposit.createdAt, onExpire);
  return (
    <Card style={styles.pending}>
      <Text style={textStyles.label}>您有一筆待付款的充值訂單</Text>
      <Row label="金額" value={`NT$ ${formatTwd(deposit.amount)}`} mono size={fontSize.md} />
      {deposit.lockedUsdt ? (
        <Row label="預計取得" value={`${formatUsdt(deposit.lockedUsdt)} USDT`} mono size={fontSize.md} />
      ) : null}
      <Row label="剩餘付款時間" value={formatCountdown(seconds)} mono size={fontSize.md} />
      <Hint>付款頁連結只能開啟一次；若尚未完成付款，請於訂單逾期後重新建立。</Hint>
      <Button label="查看訂單" variant="outline" onPress={() => onOpen(deposit.id)} />
    </Card>
  );
}

function FiatDepositRecords({
  deposits,
  loading,
  onOpen,
}: {
  deposits: FiatDepositItem[] | null;
  loading: boolean;
  onOpen: (id: number) => void;
}) {
  const empty = () => {
    if (deposits) return <Hint>尚無充值記錄</Hint>;
    return loading ? <Loading /> : <Hint>無法取得充值記錄</Hint>;
  };
  return (
    <Card>
      <Text style={textStyles.label}>信用卡充值記錄</Text>
      {deposits?.length
        ? deposits.map((deposit) => (
            <Pressable
              key={deposit.id}
              style={styles.record}
              onPress={() => onOpen(deposit.id)}
              accessibilityRole="button"
            >
              <View style={styles.recordText}>
                <Num style={styles.orderNo}>{`NT$ ${formatTwd(deposit.amount)}`}</Num>
                <Num style={styles.time}>{`建立 ${formatShortTime(deposit.createdAt)}`}</Num>
                {deposit.expiresAt ? <Num style={styles.time}>{`到期 ${formatShortTime(deposit.expiresAt)}`}</Num> : null}
              </View>
              <View style={styles.recordAmount}>
                {deposit.creditedUsdt ? (
                  <Num>{`取得 ${formatUsdt(deposit.creditedUsdt)} USDT`}</Num>
                ) : deposit.lockedUsdt ? (
                  <Num>{`鎖定 ${formatUsdt(deposit.lockedUsdt)} USDT`}</Num>
                ) : null}
                <Chip
                  tone={FIAT_DEPOSIT_STATUS[deposit.status].tone}
                  label={FIAT_DEPOSIT_STATUS[deposit.status].label}
                  style={styles.chip}
                />
              </View>
            </Pressable>
          ))
        : empty()}
    </Card>
  );
}

function DepositRecords({ deposits, loading }: { deposits: CryptoDepositItem[] | null; loading: boolean }) {
  const empty = () => {
    if (deposits) return <Hint>尚無充值記錄</Hint>;
    return loading ? <Loading /> : <Hint>無法取得充值記錄</Hint>;
  };
  return (
    <Card>
      <Text style={textStyles.label}>鏈上充值記錄</Text>
      {deposits?.length
        ? deposits.map((deposit) => (
            <View key={deposit.id} style={styles.record}>
              <View style={styles.recordText}>
                <Num style={styles.orderNo}>{deposit.orderNo}</Num>
                <Num style={styles.time}>{formatShortTime(deposit.createdAt)}</Num>
              </View>
              <View style={styles.recordAmount}>
                <Num>{`${formatUsdt(deposit.amount)} USDT`}</Num>
                <Chip {...DEPOSIT_STATUS[deposit.status]} style={styles.chip} />
              </View>
            </View>
          ))
        : empty()}
    </Card>
  );
}

const styles = StyleSheet.create({
  submitText: { fontSize: fontSize.xl },
  form: { gap: spacing.xl },
  pending: { gap: spacing.md },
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
  network: { alignSelf: 'stretch', paddingHorizontal: spacing.xl },
  record: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  recordText: { flex: 1, gap: spacing.xs },
  orderNo: { fontSize: fontSize.sm },
  time: { fontSize: fontSize.xs, color: colors.textSecondary },
  recordAmount: { alignItems: 'flex-end', gap: spacing.xs },
  chip: { alignSelf: 'flex-end' },
});
