// 實名檢查：查詢狀態與送審。照片可拍攝、自相簿選取，Demo 另提供內建測試圖片。
import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity } from 'react-native';
import { useNavigation, useRoute } from '@react-navigation/native';
import { Button, Card, Chip, ErrorText, Field, Hint, Loading, Screen } from '@/components/kit';
import { KYC_META } from '@/constants/kyc';
import { KYC_TEST_BACK_IMAGE, KYC_TEST_FRONT_IMAGE, KYC_TEST_IMAGE_MIME } from '@/constants/kycTestImages';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { pickKycPhoto, type KycPhoto, type KycPhotoSource } from '@/utils/kycPhoto';
import { fetchKycRequest, submitKycRequest } from '@/navigation/store/actions/kycActions';
import { validateKycSubmission } from '@/rules/kycRules';
import type { KycStatusResponse } from '@/interfaces/kyc';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';

const TEST_FRONT: KycPhoto = { base64: KYC_TEST_FRONT_IMAGE, mimeType: KYC_TEST_IMAGE_MIME };
const TEST_BACK: KycPhoto = { base64: KYC_TEST_BACK_IMAGE, mimeType: KYC_TEST_IMAGE_MIME };

export default function KycScreen({ note: gateNote }: { note?: string }) {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const routeNote: string | undefined = useRoute<any>().params?.note;
  const note = gateNote ?? routeNote;
  const { data: kyc, error } = useAppSelector((s) => s.kyc.status);

  const reload = React.useCallback(() => {
    dispatch(fetchKycRequest());
  }, [dispatch]);
  useFocusReload(reload);

  if (!kyc) return <Screen title="實名檢查">{error ? <Hint>無法載入</Hint> : <Loading />}</Screen>;

  // 送審成功後表單卸載，身分證字號與照片隨之清除
  if (kyc.status === 'none' || kyc.status === 'rejected') return <KycForm kyc={kyc} note={note} />;

  const footer =
    kyc.status === 'approved' ? (
      <Button
        label="回到掛單"
        onPress={() => navigation.popTo('Tabs', { screen: 'Trade' })}
        textStyle={styles.submitText}
      />
    ) : undefined;

  return (
    <Screen title="實名檢查" footer={footer}>
      <KycSummary kyc={kyc} note={kyc.status === 'approved' ? undefined : note} />
    </Screen>
  );
}

interface KycViewProps {
  kyc: KycStatusResponse;
  note?: string;
}

function KycSummary({ kyc, note }: KycViewProps) {
  const meta = KYC_META[kyc.status];
  return (
    <>
      {note ? (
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
      </Card>
    </>
  );
}

function KycForm({ kyc, note }: KycViewProps) {
  const dispatch = useAppDispatch();
  const submitting = useAppSelector((s) => s.kyc.submitting);
  const [name, setName] = React.useState('');
  const [idNumber, setIdNumber] = React.useState('');
  const [front, setFront] = React.useState<KycPhoto | null>(null);
  const [back, setBack] = React.useState<KycPhoto | null>(null);
  const [error, setError] = React.useState('');

  const submission = {
    name: name.trim(),
    idNumber,
    frontPhoto: front?.base64 ?? '',
    backPhoto: back?.base64 ?? '',
  };
  const problem = validateKycSubmission(submission);

  const submit = () => {
    setError(problem);
    if (!problem) dispatch(submitKycRequest(submission));
  };

  const footer = (
    <Button
      label={kyc.status === 'rejected' ? '重新送出' : '送出審核'}
      onPress={submit}
      dimmed={problem !== ''}
      loading={submitting}
      textStyle={styles.submitText}
    />
  );

  const choose = async (source: KycPhotoSource, select: (photo: KycPhoto) => void) => {
    setError('');
    try {
      const picked = await pickKycPhoto(source);
      if (picked) select(picked);
    } catch (e: any) {
      setError(e.message);
    }
  };

  // 畫面只有一個按鈕，照片來源以選單挑選
  const photoField = (value: KycPhoto | null, label: string, sample: KycPhoto, select: (photo: KycPhoto) => void) => (
    <TouchableOpacity
      style={styles.photo}
      accessibilityRole="button"
      onPress={() =>
        Alert.alert(`${label}照片`, 'Demo 版本請使用測試圖片', [
          {
            text: '測試圖片',
            onPress: () => {
              select(sample);
              setError('');
            },
          },
          { text: '拍照', onPress: () => choose('camera', select) },
          { text: '相簿', onPress: () => choose('library', select) },
          { text: '取消', style: 'cancel' },
        ])
      }
    >
      <Text style={textStyles.body}>{value ? `${label}已選擇` : `選擇${label}照片`}</Text>
    </TouchableOpacity>
  );

  return (
    <Screen title="實名檢查" footer={footer}>
      <KycSummary kyc={kyc} note={note} />
      <Text style={[styles.banner, styles.demoBanner]}>
        Demo 版本：請使用測試資料，不要上傳真實證件。
      </Text>
      <Card style={styles.form}>
        <Text style={textStyles.label}>姓名</Text>
        <Field
          accessibilityLabel="姓名"
          value={name}
          onChangeText={(v) => {
            setName(v);
            setError('');
          }}
          placeholder="測試姓名"
          boxStyle={styles.inputBox}
        />
        <Text style={textStyles.label}>身分證字號</Text>
        <Field
          accessibilityLabel="身分證字號"
          value={idNumber}
          onChangeText={(v) => {
            setIdNumber(v.trim().toUpperCase().slice(0, 10));
            setError('');
          }}
          placeholder="例如 A123456789（測試值）"
          autoCapitalize="characters"
          boxStyle={styles.inputBox}
        />
      </Card>
      <Card style={styles.form}>
        <Text style={textStyles.label}>身分證照片（測試圖片）</Text>
        {photoField(front, '正面', TEST_FRONT, setFront)}
        {photoField(back, '反面', TEST_BACK, setBack)}
      </Card>
      <ErrorText>{error}</ErrorText>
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
  // 設計稿為內容高 50 加上下邊框
  inputBox: { height: 52 },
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
