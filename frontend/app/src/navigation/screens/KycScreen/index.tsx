// 實名檢查：查詢狀態與送審。Demo 只使用內建測試圖片，不提供相簿或相機選圖。
import * as React from 'react';
import { Image, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { kycApi } from '@/apis/kycApi';
import { Button, Card, Chip, ErrorText, Field, Hint, Loading, Screen } from '@/components/kit';
import { KYC_META, isValidIdNumber } from '@/constants/kyc';
import { KYC_TEST_BACK_IMAGE, KYC_TEST_FRONT_IMAGE, KYC_TEST_IMAGE_MIME } from '@/constants/kycTestImages';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import type { KycStatusResponse } from '@/interfaces/kyc';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';

const NAME_MAX_LENGTH = 50;

const testImageUri = (base64: string) => `data:${KYC_TEST_IMAGE_MIME};base64,${base64}`;

export default function KycScreen({ note: gateNote }: { note?: string }) {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const routeNote: string | undefined = useRoute<any>().params?.note;
  const note = gateNote ?? routeNote;
  const loader = React.useCallback(() => kycApi.getStatus(), []);
  const { data, loading } = useFocusData(loader);
  const [submitted, setSubmitted] = React.useState<KycStatusResponse | null>(null);

  const [name, setName] = React.useState('');
  const [idNumber, setIdNumber] = React.useState('');
  const [front, setFront] = React.useState(false);
  const [back, setBack] = React.useState(false);
  const [error, setError] = React.useState('');
  const [submitting, setSubmitting] = React.useState(false);

  // 重新取得焦點後以伺服器最新狀態為準
  React.useEffect(() => setSubmitted(null), [data]);

  const kyc = submitted ?? data;
  if (!kyc) return <Screen title="實名檢查">{loading ? <Loading /> : <Hint>無法載入</Hint>}</Screen>;

  const meta = KYC_META[kyc.status];
  const editable = kyc.status === 'none' || kyc.status === 'rejected';
  const trimmedName = name.trim();
  const nameValid = trimmedName !== '' && Array.from(trimmedName).length <= NAME_MAX_LENGTH;
  const complete = nameValid && isValidIdNumber(idNumber) && front && back;

  const submit = async () => {
    if (!nameValid) return setError(`請輸入姓名（1 至 ${NAME_MAX_LENGTH} 字）`);
    if (!isValidIdNumber(idNumber)) return setError('身分證字號格式不正確');
    if (!front || !back) return setError('請選擇身分證正反面測試圖片');
    setError('');
    setSubmitting(true);
    try {
      const result = await kycApi.submit({
        name: trimmedName,
        idNumber,
        frontPhoto: KYC_TEST_FRONT_IMAGE,
        backPhoto: KYC_TEST_BACK_IMAGE,
      });
      setSubmitted(result);
      setName('');
      setIdNumber('');
      setFront(false);
      setBack(false);
      dispatch(pushNotification({ type: 'success', message: '實名資料已送出，等待審核' }));
    } catch (e: any) {
      const message = e?.response?.data?.message || '送出失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      setSubmitting(false);
    }
  };

  const footer = editable ? (
    <Button
      label={kyc.status === 'rejected' ? '重新送出' : '送出審核'}
      onPress={submit}
      dimmed={!complete}
      loading={submitting}
      textStyle={styles.submitText}
    />
  ) : (
    <Button
      label="回到市場"
      onPress={() => navigation.popTo('Tabs', { screen: 'Trade' })}
      textStyle={styles.submitText}
    />
  );

  const photo = (selected: boolean, label: string, base64: string, select: () => void) => (
    <TouchableOpacity
      style={styles.photo}
      onPress={() => {
        select();
        setError('');
      }}
      accessibilityRole="button"
      accessibilityLabel={selected ? `${label}已選擇測試圖片` : `使用${label}測試圖片`}
    >
      {selected ? (
        <View style={styles.photoSelected}>
          <Image source={{ uri: testImageUri(base64) }} style={styles.photoImage} resizeMode="contain" />
          <Text style={textStyles.caption}>{`${label}：測試圖片`}</Text>
        </View>
      ) : (
        <Text style={textStyles.body}>{`使用${label}測試圖片`}</Text>
      )}
    </TouchableOpacity>
  );

  return (
    <Screen title="實名檢查" footer={footer}>
      {note && kyc.status !== 'approved' ? (
        <Text style={[styles.banner, styles.noteBanner]} accessibilityRole="alert">
          {note}
        </Text>
      ) : null}
      <Card style={styles.status}>
        <Chip tone={meta.tone} label={meta.label} />
        <Text style={styles.statusText}>
          {kyc.status === 'rejected' && kyc.rejectReason ? `駁回原因：${kyc.rejectReason}。` : ''}
          {meta.text}
        </Text>
        {kyc.maskedIdNumber ? <Text style={textStyles.caption}>{`身分證字號：${kyc.maskedIdNumber}`}</Text> : null}
      </Card>
      {editable ? (
        <>
          <Text style={[styles.banner, styles.demoBanner]}>
            Demo 版本：只使用測試資料，不要輸入或上傳真實證件與個人資料。
          </Text>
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
            <Text style={textStyles.label}>身分證照片（Demo 使用內建測試圖片）</Text>
            {photo(front, '正面', KYC_TEST_FRONT_IMAGE, () => setFront(true))}
            {photo(back, '反面', KYC_TEST_BACK_IMAGE, () => setBack(true))}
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
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: colors.borderDashed,
    backgroundColor: colors.bgSubtle,
  },
  photoSelected: { alignItems: 'center', gap: spacing.xs },
  photoImage: { width: 164, height: 52 },
});
