import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Button, ErrorText, Field, Screen } from '@/components/kit';
import { CheckIcon } from '@/components/icons';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { loginRequest, registerRequest } from '@/navigation/store/actions/authActions';
import { clearError } from '@/navigation/store/slices/authSlices';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';
import { isValidPassword } from '@/shared/validation/password';
import { normalizePhone } from '@/shared/validation/phone';

export default function RegisterScreen() {
  const navigation = useNavigation();
  const dispatch = useAppDispatch();
  const insets = useSafeAreaInsets();
  const { loading, error: apiError } = useAppSelector((s) => s.auth);
  const [phone, setPhone] = React.useState('');
  const [password, setPassword] = React.useState('');
  const [agreed, setAgreed] = React.useState(false);
  const [error, setError] = React.useState('');
  const submittingRef = React.useRef(false);

  React.useEffect(() => {
    dispatch(clearError());
  }, [dispatch]);

  React.useEffect(() => {
    if (!submittingRef.current || loading) return;
    submittingRef.current = false;
    // 註冊成功後直接以剛輸入的帳密登入
    if (!apiError) {
      navigation.goBack();
      dispatch(loginRequest({ account: normalizePhone(phone)!, password }));
    }
  }, [loading, apiError, navigation, dispatch, phone, password]);

  const handleRegister = () => {
    const normalizedPhone = normalizePhone(phone);
    if (!normalizedPhone) return setError('請輸入 09 開頭的 10 碼手機號碼');
    if (!isValidPassword(password)) return setError('密碼需為 8 至 72 碼，含英文與數字');
    if (!agreed) return setError('請先同意服務條款與隱私權政策');
    setError('');
    submittingRef.current = true;
    dispatch(registerRequest({ phone: normalizedPhone, password, agreedTerms: agreed }));
  };

  return (
    <View style={[styles.safe, { paddingTop: insets.top }]}>
      <Screen
        title="手機號碼註冊"
        style={styles.screen}
        contentStyle={styles.content}
        footer={<Button label="註冊並登入" onPress={handleRegister} loading={loading} textStyle={styles.submitText} style={styles.submit} testID="register-submit-button" />}
      >
        <Field
          label="手機號碼"
          prefix="+886"
          mono
          boxStyle={styles.inputBox}
          value={phone}
          onChangeText={(v) => {
            setPhone(v);
            setError('');
          }}
          placeholder="0912345678"
          keyboardType="phone-pad"
          testID="register-phone-input"
        />
        <Field
          label="設定密碼"
          boxStyle={styles.inputBox}
          value={password}
          onChangeText={(v) => {
            setPassword(v);
            setError('');
          }}
          placeholder="至少 8 碼，含英文與數字"
          secureTextEntry
          testID="register-password-input"
        />
        <TouchableOpacity
          style={styles.agree}
          onPress={() => {
            setAgreed((v) => !v);
            setError('');
          }}
          accessibilityRole="checkbox"
          accessibilityState={{ checked: agreed }}
          testID="register-agree-checkbox"
        >
          <View style={[styles.checkbox, agreed && styles.checkboxOn]}>
            {agreed ? <CheckIcon size={14} color={colors.textInverse} /> : null}
          </View>
          {/* 條款內容尚未提供，僅呈現樣式、不可點開 */}
          <Text style={styles.agreeText}>
            我已閱讀並同意 <Text style={styles.terms}>服務條款</Text> 與 <Text style={styles.terms}>隱私權政策</Text>
          </Text>
        </TouchableOpacity>
        <ErrorText>{error}</ErrorText>
      </Screen>
    </View>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: colors.bgCard },
  screen: { backgroundColor: colors.bgCard },
  content: { padding: 24, gap: spacing.xxl },
  // 設計稿輸入框為內容高 50 加上下邊框
  inputBox: { height: 52 },
  // Footer 預設左右 16，設計稿此頁為 24
  submit: { marginHorizontal: spacing.sm },
  submitText: { fontSize: fontSize.xl },
  agree: { flexDirection: 'row', alignItems: 'flex-start', gap: spacing.md },
  checkbox: {
    width: 20,
    height: 20,
    marginTop: 1,
    borderRadius: radius.chip,
    borderWidth: 1,
    borderColor: colors.borderDashed,
    alignItems: 'center',
    justifyContent: 'center',
  },
  checkboxOn: { backgroundColor: colors.primary, borderColor: colors.primary },
  agreeText: { ...textStyles.body, flex: 1, lineHeight: 21 },
  terms: { color: colors.primary, textDecorationLine: 'underline' },
});
