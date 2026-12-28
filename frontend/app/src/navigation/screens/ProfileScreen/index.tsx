import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { Button, Card, Chip, Heading, Num, Screen } from '@/components/kit';
import { KYC_META } from '@/constants/kyc';
import { useFocusReload } from '@/hooks/useFocusReload';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { logoutRequest } from '@/navigation/store/actions/authActions';
import { fetchKycRequest } from '@/navigation/store/actions/kycActions';
import { colors, fontSize, radius, spacing, textStyles } from '@/theme';
import { maskPhone, normalizePhone } from '@/shared/validation/phone';

export default function ProfileScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const user = useAppSelector((s) => s.auth.user);
  const account = user?.account ?? '';
  const phone = normalizePhone(account);

  const kyc = useAppSelector((s) => s.kyc.status.data);
  const reload = React.useCallback(() => {
    dispatch(fetchKycRequest());
  }, [dispatch]);
  useFocusReload(reload);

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
          <Num style={styles.account} testID="profile-account">{phone ? maskPhone(phone) : account}</Num>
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
      <Button label="登出" variant="outline" onPress={handleLogout} style={styles.logout} textStyle={styles.logoutText} testID="profile-logout-button" />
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
  logout: { minHeight: 46, borderRadius: radius.md },
  logoutText: { color: colors.danger },
});
