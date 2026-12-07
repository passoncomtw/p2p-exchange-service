import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { Button, ErrorText, Field, Hint, Screen } from '@/components/kit';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { registerRequest } from '@/navigation/store/actions/authActions';
import { clearError } from '@/navigation/store/slices/authSlices';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';
import { colors } from '@/theme';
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
    <SafeAreaView style={styles.safe}>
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
            <IconSymbol name={agreed ? 'checkbox' : 'square-outline'} size={22} color={colors.primary} />
            <Text style={styles.agreeText}>我同意服務條款</Text>
          </TouchableOpacity>
          <ErrorText>{error}</ErrorText>
          <Button label="註冊" onPress={handleRegister} loading={loading} />
        </View>
      </Screen>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: colors.bgContent },
  form: { gap: 14 },
  agree: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 44 },
  agreeText: { fontSize: 14, color: colors.textPrimary },
});
