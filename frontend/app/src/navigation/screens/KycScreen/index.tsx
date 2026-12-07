// 實名檢查（示意資料：欄位內容與照片不會送出或保存）
import * as React from 'react';
import { useNavigation } from '@react-navigation/native';
import { demoApi, Kyc } from '@/apis/demo/demoApi';
import { Button, Card, Chip, DemoActions, ErrorText, Field, Hint, Loading, Screen } from '@/components/kit';
import { KYC_META } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors } from '@/theme';

const ID_NUMBER_RE = /^[A-Z]\d{9}$/;

export default function KycScreen({ note }: { note?: string }) {
  const navigation = useNavigation<any>();
  const userId = useAppSelector((s) => s.auth.user?.id) ?? 0;
  const loader = React.useCallback(() => demoApi.getKyc(userId), [userId]);
  const { data, loading } = useFocusData(loader);
  const [changed, setChanged] = React.useState<Kyc | null>(null);

  const [name, setName] = React.useState('');
  const [idNumber, setIdNumber] = React.useState('');
  const [front, setFront] = React.useState(false);
  const [back, setBack] = React.useState(false);
  const [error, setError] = React.useState('');

  const kyc = changed ?? data;
  if (!kyc) return <Screen title="實名檢查">{loading ? <Loading /> : <Hint>無法載入</Hint>}</Screen>;

  const meta = KYC_META[kyc.status];
  const editable = kyc.status === 'none' || kyc.status === 'rejected';

  const submit = async () => {
    if (!name.trim()) return setError('請輸入姓名');
    if (!ID_NUMBER_RE.test(idNumber)) return setError('身分證字號格式不正確');
    if (!front || !back) return setError('請選擇身分證正反面照片');
    setError('');
    setChanged(await demoApi.submitKyc(userId));
  };

  const review = async (approved: boolean) => setChanged(await demoApi.reviewKyc(userId, approved));

  const footer = editable ? (
    <Button label={kyc.status === 'rejected' ? '重新送出' : '送出審核'} onPress={submit} />
  ) : kyc.status === 'review' ? (
    <DemoActions title="Demo 操作：模擬後台審核">
      <Button label="審核通過" variant="demo" onPress={() => review(true)} />
      <Button label="駁回" variant="demo" onPress={() => review(false)} />
    </DemoActions>
  ) : (
    <Button label="回到市場" onPress={() => navigation.popTo('Tabs', { screen: 'Trade' })} />
  );

  return (
    <Screen title="實名檢查" footer={footer}>
      {note && kyc.status !== 'passed' ? <ErrorText>{note}</ErrorText> : null}
      <Card>
        <Chip tone={meta.tone} label={meta.label} />
        <Hint>
          {kyc.rejectReason ? `駁回原因：${kyc.rejectReason}。` : ''}
          {meta.text}
        </Hint>
      </Card>
      {editable ? (
        <>
          <Hint style={{ color: colors.warning }}>Demo 版本：請使用測試資料，不要上傳真實證件。</Hint>
          <Card>
            <Field label="姓名" value={name} onChangeText={setName} placeholder="測試姓名" />
            <Field
              label="身分證字號"
              value={idNumber}
              onChangeText={(v) => setIdNumber(v.trim().toUpperCase().slice(0, 10))}
              placeholder="例如 A123456789（測試值）"
              autoCapitalize="characters"
            />
          </Card>
          <Card title="身分證照片（測試圖片）">
            <Button label={front ? '正面已選擇（示意）' : '選擇正面照片'} variant="outline" onPress={() => setFront(true)} />
            <Button label={back ? '反面已選擇（示意）' : '選擇反面照片'} variant="outline" onPress={() => setBack(true)} />
          </Card>
          <ErrorText>{error}</ErrorText>
        </>
      ) : null}
    </Screen>
  );
}
