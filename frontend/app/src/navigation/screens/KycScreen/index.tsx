// 實名檢查（示意資料：欄位內容與照片不會送出或保存）
import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { demoApi, Kyc } from '@/apis/demo/demoApi';
import { Button, Card, Chip, DemoActions, ErrorText, Field, Hint, Loading, Screen } from '@/components/kit';
import { KYC_META } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppSelector } from '@/navigation/store/hooks';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';

const ID_NUMBER_RE = /^[A-Z]\d{9}$/;

export default function KycScreen({ note: gateNote }: { note?: string }) {
  const navigation = useNavigation<any>();
  const routeNote: string | undefined = useRoute<any>().params?.note;
  const note = gateNote ?? routeNote;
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

  const complete = !!name.trim() && ID_NUMBER_RE.test(idNumber) && front && back;

  const footer = editable ? (
    <Button
      label={kyc.status === 'rejected' ? '重新送出' : '送出審核'}
      onPress={submit}
      dimmed={!complete}
      textStyle={styles.submitText}
    />
  ) : kyc.status === 'review' ? (
    <DemoActions title="原型操作：模擬後台審核">
      <Button label="審核通過" variant="demo" onPress={() => review(true)} />
      <Button label="駁回" variant="demo" onPress={() => review(false)} />
    </DemoActions>
  ) : (
    <Button
      label="回到市場"
      onPress={() => navigation.popTo('Tabs', { screen: 'Trade' })}
      textStyle={styles.submitText}
    />
  );

  const photo = (selected: boolean, label: string, select: () => void) => (
    <TouchableOpacity
      style={styles.photo}
      onPress={() => {
        select();
        setError('');
      }}
      accessibilityRole="button"
    >
      <Text style={textStyles.body}>{selected ? `${label}已選擇` : `選擇${label}照片`}</Text>
    </TouchableOpacity>
  );

  return (
    <Screen title="實名檢查" footer={footer}>
      {note && kyc.status !== 'passed' ? (
        <Text style={[styles.banner, styles.noteBanner]} accessibilityRole="alert">
          {note}
        </Text>
      ) : null}
      <Card style={styles.status}>
        <Chip tone={meta.tone} label={meta.label} />
        <Text style={styles.statusText}>
          {kyc.rejectReason ? `駁回原因：${kyc.rejectReason}。` : ''}
          {meta.text}
        </Text>
      </Card>
      {editable ? (
        <>
          <Text style={[styles.banner, styles.demoBanner]}>Demo 版本：請使用測試資料，不要上傳真實證件。</Text>
          <Card style={styles.form}>
            <Field
              label="姓名"
              value={name}
              onChangeText={(v) => {
                setName(v);
                setError('');
              }}
              placeholder="測試姓名"
            />
            <Field
              label="身分證字號"
              value={idNumber}
              onChangeText={(v) => {
                setIdNumber(v.trim().toUpperCase().slice(0, 10));
                setError('');
              }}
              placeholder="例如 A123456789（測試值）"
              autoCapitalize="characters"
              mono
            />
          </Card>
          <Card style={styles.form}>
            <Text style={textStyles.label}>身分證照片（測試圖片）</Text>
            {photo(front, '正面', () => setFront(true))}
            {photo(back, '反面', () => setBack(true))}
          </Card>
          <ErrorText>{error}</ErrorText>
        </>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  submitText: { fontSize: fontSize.xl },
  banner: {
    ...textStyles.small,
    lineHeight: 21,
    paddingVertical: spacing.lg,
    paddingHorizontal: spacing.xl,
    borderRadius: radius.md,
    overflow: 'hidden',
  },
  noteBanner: { backgroundColor: colors.warningSoft, color: colors.warning },
  demoBanner: { backgroundColor: colors.dangerSoft, color: colors.dangerStrong },
  status: { paddingVertical: spacing.xl, gap: 6 },
  statusText: { ...textStyles.small, lineHeight: 21, color: colors.textStrong },
  form: { paddingVertical: spacing.xl },
  photo: {
    minHeight: 46,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: colors.borderDashed,
    backgroundColor: colors.bgSubtle,
  },
});
