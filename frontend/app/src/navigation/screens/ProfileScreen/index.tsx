import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { Button, Card, Chip, Heading, Num, Screen } from '@/components/kit';
import { KYC_META } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { logoutRequest } from '@/navigation/store/actions/authActions';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';
import { maskPhone, normalizePhone } from '@/utils/format';

export default function ProfileScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const user = useAppSelector((s) => s.auth.user);
  const userId = user?.id ?? 0;
  const account = user?.account ?? '';
  const phone = normalizePhone(account);

  const loader = React.useCallback(() => demoApi.getKyc(userId), [userId]);
  const { data: kyc, reload } = useFocusData(loader);

  const resetKyc = async () => {
    await demoApi.resetKyc(userId);
    reload();
  };

  const handleLogout = () => {
    Alert.alert('確認登出', '您確定要登出嗎？', [
      { text: '取消', style: 'cancel' },
      { text: '登出', style: 'destructive', onPress: () => dispatch(logoutRequest()) },
    ]);
  };

  return (
    <Screen contentStyle={styles.content}>
      <Heading title="我的" />
      <Card style={styles.card}>
        <View style={styles.row}>
          <Text style={textStyles.body}>{phone ? '帳號（手機）' : '帳號'}</Text>
          <Num style={styles.account}>{phone ? maskPhone(phone) : account}</Num>
        </View>
        <TouchableOpacity
          style={[styles.row, styles.divider]}
          onPress={() => navigation.navigate('Kyc')}
          accessibilityRole="button"
        >
          <Text style={textStyles.body}>實名檢查</Text>
          {kyc ? <Chip {...KYC_META[kyc.status]} style={styles.chip} /> : null}
        </TouchableOpacity>
      </Card>
      <Button
        label="原型：重設為未實名"
        variant="demo"
        onPress={resetKyc}
        style={styles.reset}
        textStyle={styles.resetText}
      />
      <Button label="登出" variant="outline" onPress={handleLogout} style={styles.logout} textStyle={styles.logoutText} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { paddingTop: spacing.tabScreenTop },
  card: { paddingVertical: spacing.xs, gap: 0 },
  row: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', minHeight: 56 },
  divider: { borderTopWidth: 1, borderTopColor: colors.borderSoft },
  account: { fontSize: fontSize.md, color: colors.textStrong },
  chip: { alignSelf: 'center' },
  reset: { flexGrow: 0, minHeight: 40 },
  resetText: { fontSize: fontSize.sm },
  logout: { minHeight: 46, borderRadius: radius.md },
  logoutText: { color: colors.danger },
});
