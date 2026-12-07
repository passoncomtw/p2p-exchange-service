import * as React from 'react';
import { View, StyleSheet } from 'react-native';

import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { NavigationContainer } from '@react-navigation/native';
import { useTranslation } from 'react-i18next';
import { colors } from '@/theme';

import { DemoStrip } from '@/components/kit';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { useAppSelector } from '@/navigation/store/hooks';
import { navigationRef } from '@/navigation/navigationRef';
import V1LoginScreen from './screens/V1LoginScreen';
import RegisterScreen from './screens/RegisterScreen';
import V1TradeMarketScreen from './screens/V1TradeMarketScreen';
import V1OrdersTabScreen from './screens/V1OrdersTabScreen';
import V1ListingDetailScreen from './screens/V1ListingDetailScreen';
import V1OrderDetailScreen from './screens/V1OrderDetailScreen';
import EcpayDemoScreen from './screens/EcpayDemoScreen';
import WalletScreen from './screens/WalletScreen';
import ProfileScreen from './screens/ProfileScreen';
import KycScreen from './screens/KycScreen';
import CryptoDepositScreen from './screens/CryptoDepositScreen';
import CryptoWithdrawScreen from './screens/CryptoWithdrawScreen';
import TopupScreen from './screens/TopupScreen';

const Tab = createBottomTabNavigator();
const RootStack = createNativeStackNavigator();
const MainStack = createNativeStackNavigator();

function V1Tabs() {
  const { t } = useTranslation();
  const tabs = [
    { name: 'Trade', component: V1TradeMarketScreen, title: t('order.nav.market'), icon: 'storefront-outline' },
    { name: 'Orders', component: V1OrdersTabScreen, title: t('order.nav.orders'), icon: 'receipt-outline' },
    { name: 'Wallet', component: WalletScreen, title: t('order.nav.wallet'), icon: 'wallet-outline' },
    { name: 'Profile', component: ProfileScreen, title: t('order.nav.profile'), icon: 'person-outline' },
  ] as const;
  return (
    <Tab.Navigator
      screenOptions={{
        headerShown: false,
        tabBarActiveTintColor: colors.primary,
        tabBarInactiveTintColor: colors.textSecondary,
      }}
    >
      {tabs.map(({ name, component, title, icon }) => (
        <Tab.Screen
          key={name}
          name={name}
          component={component}
          options={{
            title,
            tabBarIcon: ({ color }) => <IconSymbol name={icon} size={22} color={color} />,
          }}
        />
      ))}
    </Tab.Navigator>
  );
}

// 登入後的每個畫面都顯示 Demo 標示；各畫面自行繪製標題列
function MainNavigator() {
  return (
    <View style={styles.shell}>
      <DemoStrip />
      <MainStack.Navigator screenOptions={{ headerShown: false }}>
        <MainStack.Screen name="Tabs" component={V1Tabs} />
        <MainStack.Screen name="ListingDetail" component={V1ListingDetailScreen} />
        <MainStack.Screen name="EcpayDemo" component={EcpayDemoScreen} />
        <MainStack.Screen name="OrderDetail" component={V1OrderDetailScreen} />
        <MainStack.Screen name="CryptoDeposit" component={CryptoDepositScreen} />
        <MainStack.Screen name="Topup" component={TopupScreen} />
        <MainStack.Screen name="CryptoWithdraw" component={CryptoWithdrawScreen} />
        <MainStack.Screen name="Kyc">{() => <KycScreen />}</MainStack.Screen>
      </MainStack.Navigator>
    </View>
  );
}

function RootNavigator() {
  const isAuthenticated = useAppSelector((s) => s.auth.isAuthenticated);
  return (
    <RootStack.Navigator screenOptions={{ headerShown: false }}>
      {isAuthenticated ? (
        <RootStack.Screen name="Main" component={MainNavigator} />
      ) : (
        <>
          <RootStack.Screen
            name="Login"
            component={V1LoginScreen}
            options={{ animationTypeForReplace: 'pop' }}
          />
          <RootStack.Screen name="Register" component={RegisterScreen} />
        </>
      )}
    </RootStack.Navigator>
  );
}

export function V1Navigation(props: any) {
  return (
    <NavigationContainer ref={navigationRef} {...props}>
      <RootNavigator />
    </NavigationContainer>
  );
}

export default V1Navigation;

const styles = StyleSheet.create({
  shell: { flex: 1, backgroundColor: colors.bgContent },
});
