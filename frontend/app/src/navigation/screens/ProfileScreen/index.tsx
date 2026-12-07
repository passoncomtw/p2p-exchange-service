import * as React from 'react';
import { Alert, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { demoApi } from '@/apis/demo/demoApi';
import { Button, Card, Chip, Heading, Row, Screen } from '@/components/kit';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { KYC_META } from '@/constants/kyc';
import { useFocusData } from '@/hooks/useFocusData';
import { useAppDispatch, useAppSelector } from '@/navigation/store/hooks';
import { logoutRequest } from '@/navigation/store/actions/authActions';
import { colors } from '@/theme';
import { maskPhone, normalizePhone } from '@/utils/format';

export default function ProfileScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<any>();
  const user = useAppSelector((s) => s.auth.user);
  const userId = user?.id ?? 0;
  const account = user?.account ?? '';
  const phone = normalizePhone(account);

  const loader = React.useCallback(() => demoApi.getKyc(userId), [userId]);
  const { data: kyc } = useFocusData(loader);

  const handleLogout = () => {
    Alert.alert('確認登出', '您確定要登出嗎？', [
      { text: '取消', style: 'cancel' },
      { text: '登出', style: 'destructive', onPress: () => dispatch(logoutRequest()) },
    ]);
  };

  return (
    <Screen>
      <Heading title="我的" />
      <Card>
        <Row label={phone ? '帳號（手機）' : '帳號'} value={phone ? maskPhone(phone) : account} mono />
        <TouchableOpacity style={styles.kyc} onPress={() => navigation.navigate('Kyc')} accessibilityRole="button">
          <Text style={styles.kycLabel}>實名檢查</Text>
          <View style={styles.kycRight}>
            {kyc ? <Chip {...KYC_META[kyc.status]} /> : null}
            <IconSymbol name="chevron-forward" size={16} color={colors.textSecondary} />
          </View>
        </TouchableOpacity>
      </Card>
      <Button label="登出" variant="danger" onPress={handleLogout} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  kyc: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    minHeight: 44,
    borderTopWidth: 1,
    borderTopColor: colors.borderSoft,
  },
  kycLabel: { fontSize: 14, color: colors.textPrimary },
  kycRight: { flexDirection: 'row', alignItems: 'center', gap: 8 },
});
