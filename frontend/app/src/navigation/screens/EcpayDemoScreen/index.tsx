// 第三方付款頁示意：不收集任何卡片資料，也不會改變訂單狀態或餘額。
import * as React from 'react';
import { StyleSheet, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { p2pOrdersApi } from '@/apis/p2pOrdersApi';
import { Button, Card, DemoActions, Hint, Loading, Num, Row, Screen, Segmented } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors } from '@/theme';
import { formatTwd, formatUsdt } from '@/utils/decimal';

type Params =
  | { kind: 'order'; orderId: number; method: 'atm' | 'card' }
  | { kind: 'topup'; topupId: string };

export default function EcpayDemoScreen() {
  const navigation = useNavigation<any>();
  const dispatch = useAppDispatch();
  const params = useRoute<any>().params as Params;
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const [method, setMethod] = React.useState(params.kind === 'order' ? params.method : 'card');
  const [verifying, setVerifying] = React.useState(false);

  const loader = React.useCallback(async () => {
    if (params.kind === 'order') {
      const order = await p2pOrdersApi.getById(params.orderId);
      return { no: order.orderNo, twd: order.totalAmount, usdt: order.cryptoAmount };
    }
    const topup = (await demoApi.listTopups(userId)).find((t) => t.id === params.topupId);
    return topup ? { no: topup.id, twd: topup.twd, usdt: topup.usdt } : null;
  }, [params, userId]);
  const { data, loading } = useFocusData(loader);

  const close = () => {
    if (params.kind === 'order') navigation.replace('OrderDetail', { id: params.orderId });
    else navigation.replace('Topup', { id: params.topupId });
  };

  const submit = async () => {
    if (method === 'card' && !verifying) return setVerifying(true);
    if (params.kind === 'topup') {
      await demoApi.updateTopup(params.topupId, 'confirming');
    } else if (method === 'card') {
      dispatch(pushNotification({ type: 'info', message: '示意頁面：未扣款，訂單狀態未變更' }));
    }
    close();
  };

  const primaryLabel = verifying
    ? '完成驗證（示意）'
    : method === 'card'
      ? `確認付款 NT$ ${data ? formatTwd(data.twd) : ''}（示意）`
      : '取得虛擬帳號（示意）';

  return (
    <Screen
      title="綠界付款（示意）"
      onBack={close}
      footer={
        <>
          <Button label={primaryLabel} onPress={submit} disabled={!data} />
          <Button label="取消付款，返回 App" variant="text" onPress={close} />
        </>
      }
    >
      <DemoActions title="第三方付款頁（原型示意，實際畫面由綠界提供）。不會扣款。">{null}</DemoActions>
      {loading && !data ? <Loading /> : null}
      {data ? (
        <Card>
          <Row label="商店" value="[平台名稱]" />
          <Row label="商品" value={`USDT ${formatUsdt(data.usdt)}`} />
          <Row label="訂單編號" value={data.no} mono />
          <Row label="付款金額" value={`NT$ ${formatTwd(data.twd)}`} mono />
        </Card>
      ) : null}

      {verifying ? (
        <Card title="3D 驗證">
          <Hint>發卡銀行已傳送簡訊驗證碼至你的手機。</Hint>
          <Placeholder text="[簡訊驗證碼]" />
          <Hint>驗證頁面由發卡銀行提供（示意）</Hint>
        </Card>
      ) : (
        <>
          {params.kind === 'order' ? (
            <Segmented
              options={[
                { value: 'atm', label: 'ATM 虛擬帳號' },
                { value: 'card', label: '信用卡' },
              ]}
              value={method}
              onChange={setMethod}
            />
          ) : null}
          {method === 'atm' ? (
            <Card title="ATM 虛擬帳號">
              <Hint>轉帳銀行</Hint>
              <Placeholder text="[合作銀行 A]" />
              <Hint>虛擬帳號僅限本筆訂單使用。</Hint>
            </Card>
          ) : (
            <Card title="信用卡">
              <Hint>卡號</Hint>
              <Placeholder text="[卡號輸入欄]" />
              <View style={styles.split}>
                <View style={styles.half}>
                  <Hint>有效期限</Hint>
                  <Placeholder text="MM / YY" />
                </View>
                <View style={styles.half}>
                  <Hint>安全碼</Hint>
                  <Placeholder text="[3 碼]" />
                </View>
              </View>
              <Hint>卡號由綠界頁面收取，平台不經手、不儲存。送出後將進行 3D 驗證。</Hint>
            </Card>
          )}
        </>
      )}
    </Screen>
  );
}

function Placeholder({ text }: { text: string }) {
  return (
    <View style={styles.placeholder}>
      <Num style={styles.placeholderText}>{text}</Num>
    </View>
  );
}

const styles = StyleSheet.create({
  split: { flexDirection: 'row', gap: 10 },
  half: { flex: 1, gap: 6 },
  placeholder: {
    minHeight: 44,
    justifyContent: 'center',
    paddingHorizontal: 12,
    borderRadius: 10,
    borderWidth: 1,
    borderColor: colors.borderInput,
    borderStyle: 'dashed',
  },
  placeholderText: { color: colors.textPlaceholder },
});
