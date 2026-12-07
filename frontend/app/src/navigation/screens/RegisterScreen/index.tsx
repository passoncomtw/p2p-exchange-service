import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { Button, DemoStrip, ErrorText, Field, Hint, Screen } from '@/components/kit';
import { CheckIcon } from '@/components/icons';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { registerRequest } from '@/navigation/store/actions/authActions';
import { clearError } from '@/navigation/store/slices/authSlices';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors, radius, spacing, textStyles } from '@/theme';
import { normalizePhone } from '@/utils/format';

const PASSWORD_RE = /^(?=.*[A-Za-z])(?=.*\d).{8,}$/;

export default function RegisterScreen() {
  const navigation = useNavigation();
  const dispatch = useAppDispatch();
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
    if (!apiError) {
      dispatch(pushNotification({ type: 'success', message: '註冊成功，請登入' }));
      navigation.goBack();
    }
  }, [loading, apiError, navigation, dispatch]);

  const handleRegister = () => {
    const account = normalizePhone(phone);
    if (!account) return setError('請輸入有效的台灣手機號碼');
    if (!PASSWORD_RE.test(password)) return setError('密碼至少 8 碼，且須包含英文與數字');
    if (!agreed) return setError('請先同意服務條款');
    setError('');
    submittingRef.current = true;
    dispatch(registerRequest({ account, password, nickname: '', email: '', transactionPassword: '' }));
  };

  return (
    <View style={styles.safe}>
      <DemoStrip />
      <Screen title="註冊">
        <View style={styles.form}>
          <Field
            label="手機號碼（+886）"
            value={phone}
            onChangeText={setPhone}
            placeholder="0912345678"
            keyboardType="phone-pad"
          />
          <Field label="密碼" value={password} onChangeText={setPassword} secureTextEntry />
          <Hint>至少 8 碼，須包含英文與數字</Hint>
          <TouchableOpacity
            style={styles.agree}
            onPress={() => setAgreed((v) => !v)}
            accessibilityRole="checkbox"
            accessibilityState={{ checked: agreed }}
          >
            <View style={[styles.checkbox, agreed && styles.checkboxOn]}>
              {agreed ? <CheckIcon size={14} color={colors.textInverse} /> : null}
            </View>
            <Text style={styles.agreeText}>我同意服務條款</Text>
          </TouchableOpacity>
          <ErrorText>{error}</ErrorText>
          <Button label="註冊" onPress={handleRegister} loading={loading} />
        </View>
      </Screen>
    </View>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  form: { gap: spacing.xl },
  agree: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, minHeight: 44 },
  checkbox: {
    width: 22,
    height: 22,
    borderRadius: radius.chip,
    borderWidth: 2,
    borderColor: colors.primary,
    alignItems: 'center',
    justifyContent: 'center',
  },
  checkboxOn: { backgroundColor: colors.primary },
  agreeText: textStyles.body,
});
