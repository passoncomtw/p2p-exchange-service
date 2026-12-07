import * as React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { Button, DemoStrip, ErrorText, Field, Heading, Screen } from '@/components/kit';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { loginRequest } from '@/navigation/store/actions/authActions';
import { colors, spacing, textStyles } from '@/theme';
import { normalizePhone } from '@/utils/format';

export default function V1LoginScreen() {
  const navigation = useNavigation<any>();
  const dispatch = useAppDispatch();
  const loading = useAppSelector((s) => s.auth.loading);
  const [account, setAccount] = React.useState('');
  const [password, setPassword] = React.useState('');
  const [error, setError] = React.useState('');

  const handleLogin = () => {
    if (!account.trim() || !password) {
      setError('請輸入手機號碼與密碼');
      return;
    }
    // 後端以 username 識別，非手機格式的既有帳號原樣送出
    dispatch(loginRequest({ account: normalizePhone(account) ?? account.trim(), password }));
  };

  return (
    <View style={styles.safe}>
      <DemoStrip />
      <Screen contentStyle={styles.content}>
        <Heading title="登入" subtitle="以手機號碼與密碼登入" />
        <View style={styles.form}>
          <Field
            label="手機號碼（+886）或既有帳號"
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
            value={password}
            onChangeText={(v) => {
              setPassword(v);
              setError('');
            }}
            secureTextEntry
            textContentType="password"
          />
          <ErrorText>{error}</ErrorText>
          <Button label="登入" onPress={handleLogin} loading={loading} />
          <Button label="沒有帳號？註冊" variant="text" textStyle={styles.link} onPress={() => navigation.navigate('Register')} />
          <Text style={styles.note}>本版不含忘記密碼</Text>
        </View>
      </Screen>
    </View>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { paddingTop: spacing.tabScreenTop },
  form: { gap: spacing.xl },
  link: { color: colors.primary },
  note: { ...textStyles.caption, textAlign: 'center' },
});
