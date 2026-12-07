// 信用卡充值訂單（示意資料，不會變動實際餘額）
import * as React from 'react';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi, TopupStatus } from '@/apis/demo/demoApi';
import { Button, Card, Chip, DemoActions, Hint, Loading, Num, Row, Screen } from '@/components/kit';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppSelector } from '@/navigation/store/hooks';
import type { Tone } from '@/theme';
import { formatTwd, formatUsdt } from '@/utils/decimal';

const STATUS_META: Record<TopupStatus, { label: string; tone: Tone; note: string }> = {
  pending: { label: '待付款', tone: 'warning', note: '訂單已建立，USDT 記入鎖定額度。完成付款後轉為可用。' },
  confirming: { label: '等待付款結果', tone: 'info', note: '正在等待綠界回傳付款結果，這段期間金額維持鎖定。' },
  paid: { label: '充值成功', tone: 'success', note: '已收到付款成功通知，USDT 由鎖定轉為可用。' },
  failed: { label: '充值未完成', tone: 'muted', note: '付款失敗或逾期，本筆鎖定額度已移除。' },
};

export default function TopupScreen() {
  const navigation = useNavigation<any>();
  const id: string = useRoute<any>().params?.id;
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;

  const loader = React.useCallback(
    async () => (await demoApi.listTopups(userId)).find((t) => t.id === id) ?? null,
    [id, userId],
  );
  const { data: topup, loading, reload } = useFocusData(loader);

  const goWallet = () => navigation.popTo('Tabs', { screen: 'Wallet' });

  if (!topup) {
    return <Screen title="信用卡充值">{loading ? <Loading /> : <Hint>查無此充值訂單</Hint>}</Screen>;
  }

  const meta = STATUS_META[topup.status];
  const simulate = async (status: TopupStatus) => {
    await demoApi.updateTopup(topup.id, status);
    reload();
  };

  return (
    <Screen
      title="信用卡充值"
      footer={
        <>
          {topup.status === 'pending' ? (
            <Button
              label="前往綠界付款（示意）"
              onPress={() => navigation.replace('EcpayDemo', { kind: 'topup', topupId: topup.id })}
            />
          ) : null}
          {topup.status === 'confirming' ? (
            <DemoActions title="Demo 操作：模擬綠界回調">
              <Button label="付款成功" variant="demo" onPress={() => simulate('paid')} />
              <Button label="失敗或逾期" variant="demo" onPress={() => simulate('failed')} />
            </DemoActions>
          ) : null}
          <Button label="返回錢包" variant="outline" onPress={goWallet} />
        </>
      }
    >
      <DemoActions title="示意資料：不會扣款，實際錢包餘額不會變動">{null}</DemoActions>
      <Card>
        <Chip tone={meta.tone} label={`${meta.label}（示意）`} />
        <Num style={{ fontSize: 30, fontWeight: '600' }}>NT$ {formatTwd(topup.twd)}</Num>
        <Hint>{meta.note}</Hint>
      </Card>
      <Card>
        <Row label="訂單金額" value={`NT$ ${formatTwd(topup.twd)}`} mono />
        <Row label="實付金額" value={topup.status === 'paid' ? `NT$ ${formatTwd(topup.twd)}` : '—'} mono />
        <Row label="取得數量（依實付換算）" value={`${formatUsdt(topup.usdt)} USDT`} mono />
        <Row label="訂單匯率" value={topup.rate} mono />
        <Row label="付款方式" value="信用卡（綠界）" />
        <Row label="訂單編號" value={topup.id} mono />
      </Card>
    </Screen>
  );
}
