import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useNavigation } from '@react-navigation/native';
import { Button, ErrorText, Field, Screen } from '@/components/kit';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { loginRequest } from '@/navigation/store/actions/authActions';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';
import { normalizePhone } from '@/shared/validation/phone';

export default function V1LoginScreen() {
  const navigation = useNavigation<any>();
  const dispatch = useAppDispatch();
  const insets = useSafeAreaInsets();
  const loading = useAppSelector((s) => s.auth.loading);
  const [account, setAccount] = React.useState('');
  const [password, setPassword] = React.useState('');
  const [error, setError] = React.useState('');

  const handleLogin = () => {
    if (!account.trim()) return setError('請輸入 09 開頭的 10 碼手機號碼');
    if (!password) return setError('請輸入密碼');
    // 手機格式送正規化號碼（後端比對手機號碼），其他既有帳號名原樣送出（後端比對帳號名）
    dispatch(loginRequest({ account: normalizePhone(account) ?? account.trim(), password }));
  };

  return (
    <Screen
      style={styles.screen}
      contentStyle={{ ...styles.content, paddingTop: Math.max(72, insets.top) }}
    >
      <View style={styles.header}>
        <View style={styles.logo} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
          <Text style={styles.logoText}>T⇄U</Text>
        </View>
        <Text style={styles.title} accessibilityRole="header">登入</Text>
        <Text style={textStyles.subtitle}>用手機號碼登入，買賣 USDT</Text>
      </View>
      <View style={styles.form}>
        {/* 保留預設鍵盤：非手機格式的既有帳號仍需能輸入 */}
        <Field
          label="手機號碼"
          prefix="+886"
          mono
          boxStyle={styles.inputBox}
          value={account}
          onChangeText={(v) => {
            setAccount(v);
            setError('');
          }}
          placeholder="0912345678"
          textContentType="username"
        />
        <Field
          label="密碼"
          boxStyle={styles.inputBox}
          value={password}
          onChangeText={(v) => {
            setPassword(v);
            setError('');
          }}
          secureTextEntry
          textContentType="password"
        />
        <ErrorText>{error}</ErrorText>
        <Button label="登入" onPress={handleLogin} loading={loading} textStyle={styles.submitText} />
      </View>
      <View style={styles.register}>
        <Text style={styles.registerHint}>還沒有帳號？</Text>
        <TouchableOpacity
          style={styles.registerButton}
          onPress={() => navigation.navigate('Register')}
          accessibilityRole="button"
        >
          <Text style={styles.registerLink}>用手機號碼註冊</Text>
        </TouchableOpacity>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: colors.bgCard },
  content: { flexGrow: 1, paddingHorizontal: 24, paddingBottom: 32, gap: 28 },
  header: { gap: spacing.sm },
  logo: {
    width: 48,
    height: 48,
    borderRadius: radius.lg,
    backgroundColor: colors.bgDark,
    alignItems: 'center',
    justifyContent: 'center',
  },
  logoText: { fontFamily: fonts.monoBold, fontSize: fontSize.lg, color: colors.textInverse },
  title: { fontFamily: fonts.bold, fontSize: fontSize.numLg, color: colors.textPrimary },
  form: { gap: spacing.xxl },
  // 設計稿輸入框為內容高 50 加上下邊框
  inputBox: { height: 52 },
  submitText: { fontSize: fontSize.xl },
  register: {
    marginTop: 'auto',
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
    gap: 6,
  },
  registerHint: { ...textStyles.body, color: colors.textStrong },
  registerButton: { minHeight: 44, justifyContent: 'center', paddingHorizontal: spacing.sm },
  registerLink: { fontFamily: fonts.medium, fontSize: fontSize.md, color: colors.primary },
});
