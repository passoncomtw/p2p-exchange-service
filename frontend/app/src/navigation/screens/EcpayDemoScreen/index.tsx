// 第三方付款頁示意：不收集任何卡片資料，也不會改變訂單狀態或餘額。
import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi, PayMethod } from '@/apis/demo/demoApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { ChevronDownIcon, CloseIcon, LockIcon } from '@/components/icons';
import { Button, Loading, Num, Row, Screen } from '@/components/kit';
import { useCountdown } from '@/hooks/useCountdown';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { formatTwd, formatUsdt } from '@/utils/decimal';
import { formatCountdown } from '@/utils/format';

type Params =
  | { kind: 'order'; orderId: number; method: PayMethod }
  | { kind: 'topup'; topupId: string };

const BANKS = ['[合作銀行 A]', '[合作銀行 B]'];

const METHODS: { value: PayMethod; label: string }[] = [
  { value: 'atm', label: 'ATM 虛擬帳號' },
  { value: 'card', label: '信用卡' },
];

export default function EcpayDemoScreen() {
  const navigation = useNavigation<any>();
  const dispatch = useAppDispatch();
  const params = useRoute<any>().params as Params;
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const [method, setMethod] = React.useState<PayMethod>(params.kind === 'order' ? params.method : 'card');
  const [verifying, setVerifying] = React.useState(false);

  const loader = React.useCallback(async () => {
    if (params.kind === 'order') {
      const order = await p2pOrdersApi.getById(params.orderId);
      return { no: order.orderNo, twd: order.totalAmount, usdt: order.cryptoAmount, deadline: order.paymentDeadline };
    }
    const topup = (await demoApi.listTopups(userId)).find((t) => t.id === params.topupId);
    return topup ? { no: topup.id, twd: topup.twd, usdt: topup.usdt, deadline: null } : null;
  }, [params, userId]);
  const { data, loading } = useFocusData(loader);

  const close = async () => {
    if (params.kind === 'topup') {
      navigation.replace('Topup', { id: params.topupId });
      return;
    }
    await demoApi.setPayMethod(params.orderId, method).catch(() => {});
    navigation.replace('OrderDetail', { id: params.orderId });
  };

  const submit = async () => {
    if (method === 'card' && !verifying) return setVerifying(true);
    if (params.kind === 'topup') {
      await demoApi.updateTopup(params.topupId, 'confirming');
    } else if (method === 'card') {
      dispatch(pushNotification({ type: 'info', message: '示意頁面：未扣款，訂單狀態未變更' }));
    }
    await close();
  };

  const primaryLabel = verifying
    ? '完成驗證並付款'
    : method === 'card'
      ? `確認付款 NT$ ${data ? formatTwd(data.twd) : ''}`
      : '取得虛擬帳號';

  return (
    <Screen
      style={styles.screen}
      contentStyle={styles.content}
      header={
        <View style={styles.header}>
          <TouchableOpacity
            style={styles.close}
            onPress={close}
            accessibilityRole="button"
            accessibilityLabel="關閉付款頁，返回 App"
          >
            <CloseIcon size={20} color={colors.textPrimary} />
          </TouchableOpacity>
          <View style={styles.headerText}>
            <Text style={styles.title}>綠界付款</Text>
            <Text style={styles.subtitle} numberOfLines={1}>
              第三方付款頁（示意，實際畫面由綠界提供）
            </Text>
          </View>
          <View style={styles.lock}>
            <LockIcon size={18} color={colors.success} />
          </View>
        </View>
      }
      footer={
        <>
          <Button label={primaryLabel} variant="dark" onPress={submit} disabled={!data} />
          <Button label="取消付款，返回 App" variant="text" onPress={close} />
        </>
      }
    >
      {loading && !data ? <Loading /> : null}
      {data ? (
        <View style={styles.section}>
          <Row label="商店" value="[平台名稱]" />
          <Row
            label="商品"
            value={
              <>
                USDT <Text style={textStyles.num}>{formatUsdt(data.usdt)}</Text>
              </>
            }
          />
          <Row label="訂單編號" value={data.no} mono />
          <View style={styles.total}>
            <Row label="付款金額" value={`NT$ ${formatTwd(data.twd)}`} mono valueStyle={styles.totalValue} />
          </View>
        </View>
      ) : null}

      {verifying ? (
        <View style={[styles.section, styles.sectionLoose]}>
          <Text style={styles.sectionTitle}>3D 驗證</Text>
          <Text style={styles.description}>發卡銀行已傳送簡訊驗證碼至你的手機。</Text>
          <View style={[styles.placeholder, styles.otp]}>
            <Num style={styles.otpText}>[簡訊驗證碼]</Num>
          </View>
          <Text style={textStyles.caption}>驗證頁面由發卡銀行提供（示意）</Text>
        </View>
      ) : (
        <>
          {params.kind === 'order' ? (
            <View style={styles.tabs}>
              {METHODS.map((m) => {
                const on = method === m.value;
                return (
                  <TouchableOpacity
                    key={m.value}
                    style={[styles.tab, on && styles.tabOn]}
                    onPress={() => setMethod(m.value)}
                    accessibilityRole="radio"
                    accessibilityState={{ checked: on }}
                  >
                    <Text style={[styles.tabText, on && styles.tabTextOn]}>{m.label}</Text>
                  </TouchableOpacity>
                );
              })}
            </View>
          ) : null}
          {method === 'atm' ? (
            <AtmSection deadline={data?.deadline ?? null} />
          ) : (
            <View style={[styles.section, styles.sectionLoose]}>
              <Text style={styles.sectionTitle}>信用卡</Text>
              <Placeholder label="卡號" text="[卡號輸入欄]" />
              <View style={styles.split}>
                <View style={styles.half}>
                  <Placeholder label="有效期限" text="MM / YY" />
                </View>
                <View style={styles.half}>
                  <Placeholder label="安全碼" text="[3 碼]" />
                </View>
              </View>
              <Text style={[textStyles.caption, styles.caption]}>
                卡號由綠界頁面收取，平台不經手、不儲存。送出後將進行 3D 驗證。
              </Text>
            </View>
          )}
        </>
      )}
    </Screen>
  );
}

function AtmSection({ deadline }: { deadline: string | null }) {
  const [bank, setBank] = React.useState(BANKS[0]);
  const [open, setOpen] = React.useState(false);
  return (
    <View style={styles.section}>
      <Text style={styles.sectionTitle}>ATM 虛擬帳號</Text>
      <Text style={styles.fieldLabel}>轉帳銀行</Text>
      <TouchableOpacity
        style={styles.select}
        onPress={() => setOpen((v) => !v)}
        accessibilityRole="button"
        accessibilityLabel="轉帳銀行"
        accessibilityState={{ expanded: open }}
      >
        <Text style={textStyles.bodyLg}>{bank}</Text>
        <ChevronDownIcon size={16} color={colors.textPrimary} />
      </TouchableOpacity>
      {open
        ? BANKS.map((name) => (
            <TouchableOpacity
              key={name}
              style={styles.option}
              onPress={() => {
                setBank(name);
                setOpen(false);
              }}
              accessibilityRole="menuitem"
            >
              <Text style={textStyles.bodyLg}>{name}</Text>
            </TouchableOpacity>
          ))
        : null}
      {deadline ? <AtmDeadline deadline={deadline} /> : null}
    </View>
  );
}

function AtmDeadline({ deadline }: { deadline: string }) {
  const seconds = useCountdown(deadline);
  return (
    <Text style={[textStyles.caption, styles.caption]}>
      取得虛擬帳號後請於 <Text style={textStyles.num}>{formatCountdown(seconds)}</Text>{' '}
      內完成轉帳；虛擬帳號僅限本筆訂單使用。
    </Text>
  );
}

function Placeholder({ label, text }: { label: string; text: string }) {
  return (
    <View style={styles.labeled}>
      <Text style={styles.fieldLabel}>{label}</Text>
      <View style={styles.placeholder}>
        <Num style={styles.placeholderText}>{text}</Num>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: colors.bgMuted },
  content: { gap: spacing.lg },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.sm,
    backgroundColor: colors.bgCard,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderStrong,
  },
  close: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  headerText: { flexShrink: 1, gap: 1 },
  title: { fontFamily: fonts.bold, fontSize: fontSize.xl, color: colors.textPrimary },
  subtitle: { ...textStyles.caption, fontSize: fontSize.caption },
  lock: { marginLeft: 'auto', marginRight: spacing.sm },
  section: { backgroundColor: colors.bgCard, borderRadius: radius.lg, padding: spacing.xxl, gap: spacing.md },
  sectionLoose: { gap: spacing.lg },
  sectionTitle: { fontFamily: fonts.bold, fontSize: fontSize.md, color: colors.textPrimary },
  total: { paddingTop: spacing.md, borderTopWidth: 1, borderTopColor: colors.borderSoft },
  totalValue: { fontFamily: fonts.monoBold, fontSize: fontSize.display },
  tabs: { flexDirection: 'row', gap: spacing.sm },
  tab: {
    flex: 1,
    minHeight: 46,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.borderInput,
    backgroundColor: colors.bgCard,
  },
  tabOn: { borderWidth: 2, borderColor: colors.textPrimary },
  tabText: { ...textStyles.body, color: colors.textStrong },
  tabTextOn: { fontFamily: fonts.bold, color: colors.textPrimary },
  fieldLabel: { ...textStyles.small, color: colors.textStrong },
  select: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    height: 46,
    paddingHorizontal: spacing.md,
    borderRadius: radius.sm,
    borderWidth: 1,
    borderColor: colors.borderInput,
  },
  option: { minHeight: 40, justifyContent: 'center', paddingHorizontal: spacing.md },
  caption: { lineHeight: 19 },
  description: { ...textStyles.small, lineHeight: 21, color: colors.textStrong },
  labeled: { gap: 6 },
  split: { flexDirection: 'row', gap: spacing.md },
  half: { flex: 1 },
  placeholder: {
    height: 46,
    justifyContent: 'center',
    paddingHorizontal: spacing.lg,
    borderRadius: radius.sm,
    borderWidth: 1,
    borderColor: colors.borderInput,
  },
  placeholderText: { fontSize: fontSize.lg, color: colors.textPlaceholder },
  otp: { height: 50 },
  otpText: { fontSize: fontSize.num, letterSpacing: 3.6, color: colors.textPlaceholder },
});
